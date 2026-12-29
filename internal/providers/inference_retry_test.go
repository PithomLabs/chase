package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func fakeMetaServer(t *testing.T, finishes []string, calls *int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(calls, 1) - 1
		if int(n) >= len(finishes) {
			n = int64(len(finishes) - 1)
		}
		finish := finishes[n]
		content := `{"subject":"S","body":"B","explanation":"E","limitations":"L"}`
		if finish == "length" {
			content = `{"subject":"S","body":"partial`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message":       map[string]string{"content": content},
				"finish_reason": finish,
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInferRetriesOnceOnTokenLength(t *testing.T) {
	var calls int64
	srv := fakeMetaServer(t, []string{"length", "stop"}, &calls)
	ops, err := NewLiveInferenceOps(srv.URL+"/v1", "test-key", "muse-test")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ops.Infer(context.Background(), InferenceRequest{Purpose: "draft", Prompt: "p", InvoiceRef: "INV-001"})
	if err != nil {
		t.Fatalf("Infer: %v", err)
	}
	if resp.Subject != "S" || resp.Body != "B" {
		t.Fatalf("resp = %+v", resp)
	}
	if got := atomic.LoadInt64(&calls); got != 2 {
		t.Fatalf("calls = %d, want 2 (one retry after length)", got)
	}
}

func TestInferTokenLengthTwiceFailsTyped(t *testing.T) {
	var calls int64
	srv := fakeMetaServer(t, []string{"length", "length"}, &calls)
	ops, err := NewLiveInferenceOps(srv.URL+"/v1", "test-key", "muse-test")
	if err != nil {
		t.Fatal(err)
	}
	_, err = ops.Infer(context.Background(), InferenceRequest{Purpose: "draft", Prompt: "p", InvoiceRef: "INV-001"})
	if !errors.Is(err, ErrInferenceTokenLimit) {
		t.Fatalf("err = %v, want ErrInferenceTokenLimit", err)
	}
	if got := atomic.LoadInt64(&calls); got != 2 {
		t.Fatalf("calls = %d, want exactly 2 attempts (no unbounded retry)", got)
	}
}
