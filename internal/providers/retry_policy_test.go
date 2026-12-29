package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/security"
)

// delayRecorder is a kernel/retry Sleeper that records waits without
// actually sleeping, keeping backoff assertions exact and fast.
type delayRecorder struct {
	mu     sync.Mutex
	delays []time.Duration
}

func (d *delayRecorder) sleep(_ context.Context, wait time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.delays = append(d.delays, wait)
	return nil
}

func (d *delayRecorder) recorded() []time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]time.Duration(nil), d.delays...)
}

func countingResolver(t *testing.T, iss *security.CoreTokenIssuer) (TokenResolver, *[]string, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	var tokens []string
	resolver := func(_ context.Context, tenant, operation string) (string, error) {
		tok, err := iss.Sign(security.CoreTokenClaims{
			Audience: ProviderAudience, Subject: security.ComponentProvider,
			Tenant: tenant, Operations: []string{operation},
			ExpiresAt: time.Now().Add(time.Minute).Unix(),
		})
		if err == nil {
			mu.Lock()
			tokens = append(tokens, tok)
			mu.Unlock()
		}
		return tok, err
	}
	return resolver, &tokens, &mu
}

func boxVerifyClient(t *testing.T, box *fakeBoxOps, sleeper *delayRecorder) (*ProviderClient, TokenResolver) {
	t.Helper()
	iss, ver := testCoreTokens(t)
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	t.Cleanup(ts.Close)
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewProviderClient(conn, signedResolver(t, iss, ProviderAudience, security.ComponentProvider, "box.verify"))
	if sleeper != nil {
		client.retrySleep = sleeper.sleep
	}
	return client, nil
}

func TestParseRetryAfterHeader(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	future := now.Add(90 * time.Second).Format(http.TimeFormat)
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"", 0},
		{"3", 3 * time.Second},
		{" 10 ", 10 * time.Second},
		{"0", 0},
		{"-5", 0},
		{"garbage", 0},
		{"999999", maxRetryAfter},
		{future, 90 * time.Second},
		{now.Add(-time.Minute).Format(http.TimeFormat), 0},
	}
	for _, tc := range cases {
		if got := parseRetryAfterHeaderAt(tc.in, now); got != tc.want {
			t.Fatalf("parseRetryAfterHeaderAt(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// Always-transient upstream: exactly MaxAttempts attempts, exponential
// deterministic delays, a fresh token per attempt, and the typed
// upstream code preserved as the final error.
func TestDoReadOnlyExhaustsAttemptsWithBackoff(t *testing.T) {
	iss, ver := testCoreTokens(t)
	sleeper := &delayRecorder{}
	box := &fakeBoxOps{errs: []error{
		&ProviderHTTPError{Op: "box.metadata", Status: 503, Body: "SENTINEL"},
		&ProviderHTTPError{Op: "box.metadata", Status: 503, Body: "SENTINEL"},
		&ProviderHTTPError{Op: "box.metadata", Status: 503, Body: "SENTINEL"},
		&ProviderHTTPError{Op: "box.metadata", Status: 503, Body: "SENTINEL"},
	}}
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	resolver, tokens, mu := countingResolver(t, iss)
	client := NewProviderClient(conn, resolver)
	client.retrySleep = sleeper.sleep
	_, err = client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) || callErr.Code != "upstream_http_5xx" {
		t.Fatalf("final error = %v, want ProviderCallError upstream_http_5xx", err)
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 4 {
		t.Fatalf("box calls = %d, want 4 (policy MaxAttempts)", calls)
	}
	wantDelays := []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second}
	gotDelays := sleeper.recorded()
	if len(gotDelays) != len(wantDelays) {
		t.Fatalf("delays = %v, want %v", gotDelays, wantDelays)
	}
	for i := range wantDelays {
		if gotDelays[i] != wantDelays[i] {
			t.Fatalf("delays = %v, want %v", gotDelays, wantDelays)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*tokens) != 4 {
		t.Fatalf("tokens minted = %d, want 4 (fresh per attempt)", len(*tokens))
	}
	seen := map[string]bool{}
	for _, tok := range *tokens {
		if seen[tok] {
			t.Fatal("token reused across attempts")
		}
		seen[tok] = true
	}
}

// A provider Retry-After inside the cap is honored in full (never
// shortened to the policy wait).
func TestDoReadOnlyHonorsRetryAfterWithinCap(t *testing.T) {
	sleeper := &delayRecorder{}
	box := &fakeBoxOps{errs: []error{
		&ProviderHTTPError{Op: "box.metadata", Status: 429, Body: "SENTINEL", RetryAfter: 2 * time.Second},
	}}
	client, _ := boxVerifyClient(t, box, sleeper)
	got, err := client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err != nil || !got.Verified {
		t.Fatalf("BoxVerify = %+v, %v; want success after one retry", got, err)
	}
	delays := sleeper.recorded()
	if len(delays) != 1 || delays[0] != 2*time.Second {
		t.Fatalf("delays = %v, want [2s] (Retry-After honored)", delays)
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 2 {
		t.Fatalf("box calls = %d, want 2", calls)
	}
}

// A Retry-After above the kernel cap stops the loop immediately and
// returns the last provider error with its Retry-After intact (the
// lease-reclaim path above this layer honors the full wait). This
// also proves the envelope retry_after_ms round-trip.
func TestDoReadOnlyRetryAfterExceedsCapReturnsLastErr(t *testing.T) {
	sleeper := &delayRecorder{}
	box := &fakeBoxOps{errs: []error{
		&ProviderHTTPError{Op: "box.metadata", Status: 429, Body: "SENTINEL", RetryAfter: 30 * time.Second},
		&ProviderHTTPError{Op: "box.metadata", Status: 429, Body: "SENTINEL", RetryAfter: 30 * time.Second},
	}}
	client, _ := boxVerifyClient(t, box, sleeper)
	_, err := client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) || callErr.Code != "upstream_http_429" {
		t.Fatalf("final error = %v, want ProviderCallError upstream_http_429", err)
	}
	if callErr.RetryAfter != 30*time.Second {
		t.Fatalf("RetryAfter = %v, want 30s preserved through envelope", callErr.RetryAfter)
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 1 {
		t.Fatalf("box calls = %d, want 1 (cap stop before second attempt)", calls)
	}
	if delays := sleeper.recorded(); len(delays) != 0 {
		t.Fatalf("delays = %v, want none (cap exceeded before any wait)", delays)
	}
}

// Worker diagnostics (prompt19): every backend error kind maps to a
// precise safe failure class with upstream status, transport, and a
// correlation request ID in the envelope; bodies never leak.
func TestWriteProviderErrorClassification(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		transport  string
		wantHTTP   int
		wantCode   string
		wantClass  string
		wantStatus int
		wantRetry  int64
	}{
		{"validation outside root", fmtErrorf("detail", ErrBoxOutsideRoot), "gateway", 422, "box_outside_root", "validation_failure", 0, 0},
		{"upstream 503", &ProviderHTTPError{Op: "box.metadata", Status: 503, Body: "SENTINEL-BODY"}, "gateway", 502, "upstream_http_5xx", "upstream_http", 503, 0},
		{"upstream 429 retry-after", &ProviderHTTPError{Op: "box.metadata", Status: 429, Body: "SENTINEL-BODY", RetryAfter: 2 * time.Second}, "direct", 502, "upstream_http_429", "upstream_http", 429, 2000},
		{"malformed", fmtErrorf("bad json", ErrMalformedResponse), "gateway", 502, "malformed_response", "malformed_response", 0, 0},
		{"deadline via gateway", context.DeadlineExceeded, "gateway", 504, "timeout", "gateway_transport", 0, 0},
		{"net error direct", &net.OpError{Op: "dial"}, "direct", 502, "transport_error", "transport_error", 0, 0},
		{"net error gateway", &net.OpError{Op: "dial"}, "gateway", 502, "transport_error", "gateway_transport", 0, 0},
		{"internal", errors.New("boom"), "direct", 502, "internal_error", "worker_internal", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeProviderErrorDiag(rec, tc.err, workerDiag{Operation: "box.verify", Transport: tc.transport, Start: time.Now().Add(-3 * time.Millisecond)})
			if rec.Code != tc.wantHTTP {
				t.Fatalf("http = %d, want %d", rec.Code, tc.wantHTTP)
			}
			var env workerErrorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("envelope decode: %v body=%s", err, rec.Body.String())
			}
			if env.Code != tc.wantCode || env.FailureClass != tc.wantClass || env.UpstreamStatus != tc.wantStatus || env.Transport != tc.transport || env.RetryAfterMs != tc.wantRetry {
				t.Fatalf("envelope = %+v, want code=%s class=%s upstream=%d transport=%s retry_ms=%d", env, tc.wantCode, tc.wantClass, tc.wantStatus, tc.transport, tc.wantRetry)
			}
			if env.RequestID == "" {
				t.Fatal("envelope request_id empty, want correlation id")
			}
			if strings.Contains(rec.Body.String(), "SENTINEL-BODY") {
				t.Fatal("envelope leaks upstream body")
			}
		})
	}
}

func fmtErrorf(detail string, err error) error {
	return fmt.Errorf("%w: %s", err, detail)
}

// Malformed responses propagate through the real client path with
// their class and request ID, and retry boundedly (malformed is a
// retryable envelope code) before surfacing.
func TestProviderClientMalformedClassRoundTrip(t *testing.T) {
	sleeper := &delayRecorder{}
	box := &fakeBoxOps{errs: []error{
		fmtErrorf("bad json", ErrMalformedResponse),
		fmtErrorf("bad json", ErrMalformedResponse),
		fmtErrorf("bad json", ErrMalformedResponse),
		fmtErrorf("bad json", ErrMalformedResponse),
	}}
	client, _ := boxVerifyClient(t, box, sleeper)
	_, err := client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) {
		t.Fatalf("error type = %T (%v), want *ProviderCallError", err, err)
	}
	if callErr.Code != "malformed_response" || callErr.FailureClass != "malformed_response" {
		t.Fatalf("call error = %+v, want malformed_response class", callErr)
	}
	if callErr.RequestID == "" {
		t.Fatal("request_id empty after round-trip")
	}
	if callErr.Transport != "local" {
		t.Fatalf("transport = %q, want local for fake backend", callErr.Transport)
	}
	if !callErr.Retryable {
		t.Fatal("malformed_response must be retryable (bounded)")
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 4 {
		t.Fatalf("box calls = %d, want 4 bounded attempts", calls)
	}
}
