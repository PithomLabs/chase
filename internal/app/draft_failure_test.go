package app

import (
	"context"
	"errors"
	"testing"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

func TestClassifyDraftErr(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		code    string
		perm    bool
		blocked string
	}{
		{"empty", &providers.ProviderCallError{Op: "inference", Code: "inference_empty_response", Status: 502}, "inference_empty_response", true, domain.BlockedAgentEmptyDraft},
		{"invalid", &providers.ProviderCallError{Op: "inference", Code: "inference_invalid_response", Status: 502}, "inference_invalid_response", true, domain.BlockedAgentInferenceFailed},
		{"upstream 4xx", &providers.ProviderCallError{Op: "inference", Code: "upstream_http_4xx", Status: 502}, "upstream_http_4xx", true, domain.BlockedAgentInferenceFailed},
		{"upstream 429", &providers.ProviderCallError{Op: "inference", Code: "upstream_http_429", Status: 502}, "upstream_http_429", false, ""},
		{"upstream 5xx", &providers.ProviderCallError{Op: "inference", Code: "upstream_http_5xx", Status: 503}, "upstream_http_5xx", false, ""},
		{"timeout", &providers.ProviderCallError{Op: "inference", Code: "timeout", Status: 504}, "timeout", false, ""},
		{"replay unavailable", &providers.ProviderCallError{Op: "inference", Code: "replay_unavailable", Status: 502}, "replay_unavailable", false, ""},
		{"wrapped code", errors.Join(errors.New("wrap"), &providers.ProviderCallError{Code: "upstream_http_4xx", Status: 502}), "upstream_http_4xx", true, domain.BlockedAgentInferenceFailed},
		{"http 422", &providers.ProviderHTTPError{Op: "inference", Status: 422}, "http_422", true, domain.BlockedAgentInferenceFailed},
		{"http 502", &providers.ProviderHTTPError{Op: "inference", Status: 502}, "http_502", false, ""},
		{"transport", context.DeadlineExceeded, "transport_error", false, ""},
	}
	for _, tc := range cases {
		got := ClassifyDraftErr(tc.err)
		if got.Code != tc.code || got.Permanent != tc.perm || got.BlockedCode != tc.blocked {
			t.Errorf("%s: ClassifyDraftErr = %+v, want code=%q permanent=%v blocked=%q", tc.name, got, tc.code, tc.perm, tc.blocked)
		}
	}
}
