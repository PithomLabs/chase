package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/providers"
)

func TestClassifyEvidenceErr(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		code      string
		transient bool
	}{
		{"outside root", &providers.ProviderCallError{Op: "/v1/box/verify", Code: "box_outside_root", Status: 422}, "outside_root", false},
		{"rate limited", &providers.ProviderCallError{Op: "/v1/box/verify", Code: "upstream_http_429", Status: 502}, "upstream_http_429", true},
		{"replay unavailable", &providers.ProviderCallError{Op: "/v1/box/verify", Code: "replay_unavailable", Status: 503}, "replay_unavailable", true},
		{"token rejected", &providers.ProviderCallError{Op: "/v1/box/verify", Code: "token_rejected", Status: 401}, "provider_auth", false},
		{"token replay rejected", &providers.ProviderCallError{Op: "/v1/box/verify", Code: "token_replay_rejected", Status: 401}, "provider_auth", false},
		{"upstream 503", &providers.ProviderHTTPError{Op: "box.metadata", Status: 503}, "upstream_http_5xx", true},
		{"upstream 404", &providers.ProviderHTTPError{Op: "box.metadata", Status: 404}, "upstream_http_4xx", false},
		{"deadline", context.DeadlineExceeded, "timeout", true},
		{"wrapped timeout code", fmt.Errorf("wrap: %w", &providers.ProviderCallError{Code: "timeout", Status: 504}), "timeout", true},
		{"malformed class", &providers.ProviderCallError{Code: "malformed_response", FailureClass: "malformed_response", Status: 502}, "malformed_response", true},
		{"gateway transport class", &providers.ProviderCallError{Code: "transport_error", FailureClass: "gateway_transport", Status: 502}, "gateway_transport", true},
		{"worker internal class", &providers.ProviderCallError{Code: "internal_error", FailureClass: "worker_internal", Status: 502}, "worker_internal", true},
		{"upstream class keeps 5xx", &providers.ProviderCallError{Code: "upstream_http_5xx", FailureClass: "upstream_http", UpstreamStatus: 503, Status: 502}, "upstream_http_5xx", true},
		{"validation code beats class", &providers.ProviderCallError{Code: "box_outside_root", FailureClass: "validation_failure", Status: 422}, "outside_root", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, transient := classifyEvidenceErr(tc.err)
			if code != tc.code || transient != tc.transient {
				t.Fatalf("classify = %q/%v, want %q/%v", code, transient, tc.code, tc.transient)
			}
		})
	}
}

func TestEvidenceFailureErrorIsMapping(t *testing.T) {
	unavailable := newEvidenceFailureError(true, []EvidenceFailure{{Stage: "box_fetch", Code: "timeout", Candidate: 1}})
	if !errors.Is(unavailable, ErrEvidenceCheckUnavailable) {
		t.Fatal("unavailable error does not match ErrEvidenceCheckUnavailable")
	}
	if errors.Is(unavailable, ErrEvidenceUnverifiable) {
		t.Fatal("unavailable error must not match ErrEvidenceUnverifiable")
	}
	deterministic := newEvidenceFailureError(false, []EvidenceFailure{{Stage: "box_validation", Code: "hash_mismatch", Candidate: 2}})
	if !errors.Is(deterministic, ErrEvidenceUnverifiable) {
		t.Fatal("deterministic error does not match ErrEvidenceUnverifiable")
	}
	if errors.Is(deterministic, ErrEvidenceCheckUnavailable) {
		t.Fatal("deterministic error must not match ErrEvidenceCheckUnavailable")
	}
}

// Recoverable marks only the strict transient-only search outcome:
// it still matches ErrEvidenceCheckUnavailable, carries the maximum
// clamped Retry-After, and plain unavailable errors stay
// non-recoverable.
func TestEvidenceFailureRecoverableSemantics(t *testing.T) {
	rec := newRecoverableEvidenceFailureError([]EvidenceFailure{
		{Stage: "box_fetch", Code: "upstream_http_429", Candidate: 1, Transient: true, RetryAfter: 30 * time.Second},
		{Stage: "box_fetch", Code: "upstream_http_5xx", Candidate: 2, Transient: true, RetryAfter: 2 * time.Second},
	})
	if !errors.Is(rec, ErrEvidenceCheckUnavailable) {
		t.Fatal("recoverable error must match ErrEvidenceCheckUnavailable")
	}
	if !EvidenceRecoverable(rec) {
		t.Fatal("recoverable error not reported recoverable")
	}
	if got := EvidenceRetryAfter(rec); got != 30*time.Second {
		t.Fatalf("EvidenceRetryAfter = %v, want max 30s", got)
	}
	plain := newEvidenceFailureError(true, []EvidenceFailure{{Stage: "box_fetch", Code: "timeout", Candidate: 1, Transient: true}})
	if EvidenceRecoverable(plain) {
		t.Fatal("plain unavailable error must not be recoverable")
	}
	if EvidenceRecoverable(fmt.Errorf("other")) {
		t.Fatal("foreign error must not be recoverable")
	}
	if got := EvidenceRetryAfter(fmt.Errorf("other")); got != 0 {
		t.Fatalf("foreign error RetryAfter = %v, want 0", got)
	}
	over := newRecoverableEvidenceFailureError([]EvidenceFailure{
		{Stage: "box_fetch", Code: "upstream_http_429", Candidate: 1, Transient: true, RetryAfter: time.Hour},
	})
	if got := EvidenceRetryAfter(over); got != 5*time.Minute {
		t.Fatalf("EvidenceRetryAfter over-clamp = %v, want 5m", got)
	}
}

// Stale discards render distinctly, map to the no-evidence sentinel
// only in the all-stale outcome, are never recoverable, and never
// contribute a Retry-After lease extension.
func TestEvidenceStaleSemantics(t *testing.T) {
	noEv := newNoEvidenceFailureError([]EvidenceFailure{
		{Stage: "box_validation", Code: "version_mismatch", Candidate: 4, Stale: true},
	})
	if !errors.Is(noEv, ErrNoEvidenceCandidate) {
		t.Fatal("all-stale error must match ErrNoEvidenceCandidate")
	}
	if errors.Is(noEv, ErrEvidenceCheckUnavailable) || errors.Is(noEv, ErrEvidenceUnverifiable) {
		t.Fatal("all-stale error must not match unavailable/unverifiable sentinels")
	}
	if EvidenceRecoverable(noEv) {
		t.Fatal("all-stale error must not be recoverable")
	}
	summary := SummarizeEvidenceFailures([]EvidenceFailure{
		{Stage: "box_fetch", Code: "upstream_http_5xx", Candidate: 1, Transient: true},
		{Stage: "box_validation", Code: "version_mismatch", Candidate: 4, Stale: true},
	})
	if !strings.Contains(summary, "c1:box_fetch/upstream_http_5xx") {
		t.Fatalf("summary missing transient entry: %q", summary)
	}
	if !strings.Contains(summary, "c4:stale/box_validation/version_mismatch") {
		t.Fatalf("summary missing stale marker: %q", summary)
	}
	mixed := newRecoverableEvidenceFailureError([]EvidenceFailure{
		{Stage: "box_validation", Code: "version_mismatch", Candidate: 4, Stale: true, RetryAfter: time.Minute},
		{Stage: "box_fetch", Code: "upstream_http_429", Candidate: 1, Transient: true, RetryAfter: 3 * time.Second},
	})
	if got := EvidenceRetryAfter(mixed); got != 3*time.Second {
		t.Fatalf("EvidenceRetryAfter = %v, want 3s (stale entries excluded)", got)
	}
}

func TestSummarizeEvidenceFailuresBounded(t *testing.T) {
	var failures []EvidenceFailure
	for i := 1; i <= 20; i++ {
		failures = append(failures, EvidenceFailure{Stage: "box_fetch", Code: "upstream_http_5xx", Candidate: i})
	}
	summary := summarizeEvidenceFailures(failures)
	if len(summary) > 500 {
		t.Fatalf("summary length = %d, want <= 500: %q", len(summary), summary)
	}
	if !strings.Contains(summary, "c1:box_fetch/upstream_http_5xx") {
		t.Fatalf("summary missing first failure: %q", summary)
	}
	if strings.Contains(summary, "c20:") {
		t.Fatalf("summary not capped at 8 entries: %q", summary)
	}
}
