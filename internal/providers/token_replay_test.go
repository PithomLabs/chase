package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type consumeCall struct {
	invocationKey, fingerprint string
}

func TestHTTPReplayCheckerRetriesLostResponseWithSameInvocation(t *testing.T) {
	var mu sync.Mutex
	var calls []consumeCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			InvocationKey      string `json:"invocation_key"`
			RequestFingerprint string `json:"request_fingerprint"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		calls = append(calls, consumeCall{body.InvocationKey, body.RequestFingerprint})
		n := len(calls)
		mu.Unlock()
		if n == 1 {
			// Simulate response lost after Core committed: drop
			// the connection without responding.
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("hijack unsupported")
				return
			}
			conn, _, _ := hj.Hijack()
			_ = conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"consumed":true,"receipt_id":"r1","replayed":true}`))
	}))
	defer srv.Close()
	c := NewHTTPReplayChecker(srv.URL, srv.Client())
	if err := c.Check(context.Background(), "tok", "provider", "pinecone.query", "inv-1", "fp-1"); err != nil {
		t.Fatalf("Check after lost response: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2 (initial + 1 retry)", len(calls))
	}
	if calls[0] != calls[1] || calls[0].invocationKey != "inv-1" || calls[0].fingerprint != "fp-1" {
		t.Fatalf("retry identity drifted: %+v", calls)
	}
}

func TestHTTPReplayCheckerRetryPolicy(t *testing.T) {
	counting := func(status int, calls *int) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*calls++
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{}`))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	// 4xx is never retried and maps to the typed rejection.
	calls := 0
	c := NewHTTPReplayChecker(counting(http.StatusUnauthorized, &calls).URL, nil)
	if err := c.Check(context.Background(), "tok", "provider", "pinecone.query", "inv-1", "fp-1"); !errors.Is(err, ErrReplayRejected) {
		t.Fatalf("401 err = %v, want ErrReplayRejected", err)
	}
	if calls != 1 {
		t.Fatalf("401 calls = %d, want exactly 1 (no retry)", calls)
	}
	// Persistent 503 exhausts exactly 3 attempts as unavailable.
	calls = 0
	c = NewHTTPReplayChecker(counting(http.StatusServiceUnavailable, &calls).URL, nil)
	if err := c.Check(context.Background(), "tok", "provider", "pinecone.query", "inv-1", "fp-1"); !errors.Is(err, ErrReplayUnavailable) {
		t.Fatalf("503 err = %v, want ErrReplayUnavailable", err)
	}
	if calls != 3 {
		t.Fatalf("503 calls = %d, want exactly 3 attempts", calls)
	}
	// Strict (mutating) operations send NO invocation identity.
	var strictBody map[string]any
	strictSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &strictBody)
		_, _ = w.Write([]byte(`{"consumed":true}`))
	}))
	defer strictSrv.Close()
	c = NewHTTPReplayChecker(strictSrv.URL, nil)
	if err := c.Check(context.Background(), "tok", "provider", "stripe.checkout", "", ""); err != nil {
		t.Fatalf("strict check err = %v, want nil", err)
	}
	if _, present := strictBody["invocation_key"]; present {
		t.Fatalf("strict body carried invocation_key: %v", strictBody)
	}
	// Invocation identity on a mutating operation is a programming
	// error and never reaches the network.
	calls = 0
	c = NewHTTPReplayChecker(counting(http.StatusOK, &calls).URL, nil)
	if err := c.Check(context.Background(), "tok", "provider", "stripe.checkout", "inv-1", "fp-1"); !errors.Is(err, ErrReplayUnavailable) {
		t.Fatalf("mutating identity err = %v, want ErrReplayUnavailable", err)
	}
	if calls != 0 {
		t.Fatalf("mutating identity calls = %d, want 0", calls)
	}
}

type fakeTimeoutNetError struct{}

func (fakeTimeoutNetError) Error() string   { return "i/o timeout" }
func (fakeTimeoutNetError) Timeout() bool   { return true }
func (fakeTimeoutNetError) Temporary() bool { return true }

func TestClassifyTransportError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, "none"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"canceled", context.Canceled, "canceled"},
		{"net timeout", fakeTimeoutNetError{}, "timeout"},
		{"dns", &net.DNSError{Err: "no such host", Name: "chase-core.fly.dev"}, "dns"},
		{"refused", errors.New("dial tcp: connect: connection refused"), "refused"},
		{"reset", errors.New("read: connection reset by peer"), "reset"},
		{"tls", errors.New("tls: failed to verify certificate"), "tls"},
		{"eof", io.ErrUnexpectedEOF, "eof"},
		{"other", errors.New("boom"), "transport"},
	}
	for _, tc := range cases {
		if got := classifyTransportError(tc.err); got != tc.want {
			t.Fatalf("%s: classify = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAttemptTracePhaseAttrs(t *testing.T) {
	base := time.Now()
	tr := &attemptTrace{start: base}
	if attrs := tr.phaseAttrs(); len(attrs) != 0 {
		t.Fatalf("empty trace attrs = %v, want none", attrs)
	}
	tr.dnsStart = base
	tr.dnsDone = base.Add(12 * time.Millisecond)
	tr.firstByte = base.Add(90 * time.Millisecond)
	attrs := tr.phaseAttrs()
	want := map[string]int64{"dns_ms": 12, "first_byte_ms": 90}
	found := map[string]int64{}
	for i := 0; i+1 < len(attrs); i += 2 {
		if v, ok := attrs[i+1].(int64); ok {
			found[attrs[i].(string)] = v
		}
	}
	for k, v := range want {
		if found[k] != v {
			t.Fatalf("attrs %v missing %s=%d (found %v)", attrs, k, v, found)
		}
	}
	if _, bad := found["connect_ms"]; bad {
		t.Fatalf("unset connect phase must be omitted: %v", found)
	}
}
