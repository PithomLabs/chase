package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/pdftext"
	"github.com/pithomlabs/chase/internal/security"
)

type fakeBoxOps struct {
	mu    sync.Mutex
	calls int
	errs  []error
	resp  BoxVerifyResponse
}

func (f *fakeBoxOps) Verify(_ context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls <= len(f.errs) && f.errs[f.calls-1] != nil {
		return BoxVerifyResponse{}, f.errs[f.calls-1]
	}
	resp := f.resp
	if resp.FileID == "" {
		resp.FileID = req.BoxFileID
	}
	if resp.VersionID == "" {
		resp.VersionID = req.BoxVersionID
	}
	resp.Verified = true
	if len(resp.PageTexts) == 0 {
		resp.PageTexts = []string{"ok"}
	}
	return resp, nil
}

func (f *fakeBoxOps) UploadIndex(_ context.Context, _ BoxUploadIndexRequest) (BoxUploadIndexResponse, error) {
	return BoxUploadIndexResponse{}, fmt.Errorf("not implemented in fake")
}

type fakeReplay struct {
	err   error
	mu    sync.Mutex
	calls int
}

func (f *fakeReplay) Check(_ context.Context, _, _, _, _, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.err
}

func TestProviderHTTPErrorExcludesBody(t *testing.T) {
	err := (&ProviderHTTPError{Op: "box.metadata", Status: 502, Body: "SENTINEL-SECRET-BODY"}).Error()
	if strings.Contains(err, "SENTINEL-SECRET-BODY") {
		t.Fatalf("ProviderHTTPError.Error() leaks body: %q", err)
	}
}

func TestProviderClientRetriesTransientBoxVerifyWithFreshToken(t *testing.T) {
	iss, ver := testCoreTokens(t)
	box := &fakeBoxOps{errs: []error{
		&ProviderHTTPError{Op: "box.metadata", Status: 502, Body: "SENTINEL-UPSTREAM-BODY"},
	}}
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var tokens []string
	resolver := func(ctx context.Context, tenant, operation string) (string, error) {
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
	client := NewProviderClient(conn, resolver)
	got, err := client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err != nil || !got.Verified {
		t.Fatalf("BoxVerify after transient = %+v, %v", got, err)
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 2 {
		t.Fatalf("box calls = %d, want 2 (one retry)", calls)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(tokens) != 2 || tokens[0] == tokens[1] {
		t.Fatalf("tokens minted = %d distinct=%v, want 2 distinct (fresh token per attempt)", len(tokens), len(tokens) == 2 && tokens[0] != tokens[1])
	}
}

func TestProviderClientDeterministicBoxErrorNotRetriedAndSanitized(t *testing.T) {
	iss, ver := testCoreTokens(t)
	box := &fakeBoxOps{errs: []error{
		fmt.Errorf("%w: SENTINEL-DETAIL", ErrBoxOutsideRoot),
		fmt.Errorf("%w: SENTINEL-DETAIL", ErrBoxOutsideRoot),
	}}
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewProviderClient(conn, signedResolver(t, iss, ProviderAudience, security.ComponentProvider, "box.verify"))
	_, err = client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err == nil {
		t.Fatal("deterministic box error accepted")
	}
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) {
		t.Fatalf("error type = %T (%v), want *ProviderCallError", err, err)
	}
	if callErr.Code != "box_outside_root" || callErr.Retryable {
		t.Fatalf("call error = %+v, want code box_outside_root retryable=false", callErr)
	}
	if strings.Contains(err.Error(), "SENTINEL-DETAIL") {
		t.Fatalf("error leaks worker detail: %q", err.Error())
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 1 {
		t.Fatalf("box calls = %d, want 1 (no retry on deterministic)", calls)
	}
}

func TestReplayUnavailableMapsToRetryableCallError(t *testing.T) {
	iss, ver := testCoreTokens(t)
	box := &fakeBoxOps{}
	replay := &fakeReplay{err: ErrReplayUnavailable}
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: replay, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewProviderClient(conn, signedResolver(t, iss, ProviderAudience, security.ComponentProvider, "box.verify"))
	_, err = client.BoxVerify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err == nil {
		t.Fatal("replay unavailable accepted")
	}
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) || callErr.Code != "replay_unavailable" || !callErr.Retryable {
		t.Fatalf("error = %T %+v (%v), want replay_unavailable retryable", err, callErr, err)
	}
	box.mu.Lock()
	calls := box.calls
	box.mu.Unlock()
	if calls != 0 {
		t.Fatalf("box calls = %d, want 0 (replay gate precedes backend)", calls)
	}
}

func TestLiveBoxVerifyFolderMetadataFailureIsUpstreamNotOutsideRoot(t *testing.T) {
	pdf := pdftext.BuildPDF("SOW", []string{"Page one text"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files/f1":
			_, _ = io.WriteString(w, `{"id":"f1","type":"file","name":"SOW.pdf","size":99,"parent":{"id":"child","type":"folder"}}`)
		case "/folders/child":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "SENTINEL-UPSTREAM-BODY")
		case "/files/f1/content":
			_, _ = w.Write(pdf)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ops := &LiveBoxOps{Token: "t", BaseURL: server.URL}
	_, err := ops.Verify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err == nil {
		t.Fatal("folder metadata 500 accepted")
	}
	if errors.Is(err, ErrBoxOutsideRoot) {
		t.Fatalf("transient folder failure misclassified as outside-root: %v", err)
	}
	var httpErr *ProviderHTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != 500 {
		t.Fatalf("error = %T (%v), want ProviderHTTPError 500", err, err)
	}
	if strings.Contains(err.Error(), "SENTINEL-UPSTREAM-BODY") {
		t.Fatalf("error leaks upstream body: %q", err.Error())
	}
}
