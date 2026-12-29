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
		{"token limit code", &providers.ProviderCallError{Op: "inference", Code: "inference_token_limit", Status: 502}, "inference_token_limit", true, domain.BlockedAgentInferenceFailed},
		{"token limit sentinel", errors.Join(errors.New("wrap"), providers.ErrInferenceTokenLimit), "inference_token_limit", true, domain.BlockedAgentInferenceFailed},
		{"upstream 429", &providers.ProviderCallError{Op: "inference", Code: "upstream_http_429", Status: 502}, "upstream_http_429", false, ""},
		{"upstream 5xx", &providers.ProviderCallError{Op: "inference", Code: "upstream_http_5xx", Status: 503}, "upstream_http_5xx", false, ""},
		{"timeout", &providers.ProviderCallError{Op: "inference", Code: "timeout", Status: 504}, "timeout", false, ""},
		{"replay unavailable", &providers.ProviderCallError{Op: "inference", Code: "replay_unavailable", Status: 502}, "replay_unavailable", false, ""},
		{"wrapped code", errors.Join(errors.New("wrap"), &providers.ProviderCallError{Code: "upstream_http_4xx", Status: 502}), "upstream_http_4xx", true, domain.BlockedAgentInferenceFailed},
		{"http 400", &providers.ProviderHTTPError{Op: "inference", Status: 400}, "http_400", true, domain.BlockedAgentInferenceFailed},
		{"http 401", &providers.ProviderHTTPError{Op: "inference", Status: 401}, "http_401", true, domain.BlockedAgentInferenceFailed},
		{"http 403", &providers.ProviderHTTPError{Op: "inference", Status: 403}, "http_403", true, domain.BlockedAgentInferenceFailed},
		{"http 404", &providers.ProviderHTTPError{Op: "inference", Status: 404}, "http_404", true, domain.BlockedAgentInferenceFailed},
		{"http 408 transient", &providers.ProviderHTTPError{Op: "inference", Status: 408}, "http_408", false, ""},
		{"http 422", &providers.ProviderHTTPError{Op: "inference", Status: 422}, "http_422", true, domain.BlockedAgentInferenceFailed},
		{"http 429 transient", &providers.ProviderHTTPError{Op: "inference", Status: 429}, "http_429", false, ""},
		{"http 499", &providers.ProviderHTTPError{Op: "inference", Status: 499}, "http_499", true, domain.BlockedAgentInferenceFailed},
		{"http 500 transient", &providers.ProviderHTTPError{Op: "inference", Status: 500}, "http_500", false, ""},
		{"http 502", &providers.ProviderHTTPError{Op: "inference", Status: 502}, "http_502", false, ""},
		{"local invalid sentinel", providers.ValidateInferenceResponse(providers.InferenceResponse{Subject: "s", Body: "b\x00"}), "inference_invalid_response", true, domain.BlockedAgentInferenceFailed},
		{"local empty sentinel", providers.ValidateInferenceResponse(providers.InferenceResponse{}), "inference_empty_response", true, domain.BlockedAgentEmptyDraft},
		{"transport", context.DeadlineExceeded, "transport_error", false, ""},
	}
	for _, tc := range cases {
		got := ClassifyDraftErr(tc.err)
		if got.Code != tc.code || got.Permanent != tc.perm || got.BlockedCode != tc.blocked {
			t.Errorf("%s: ClassifyDraftErr = %+v, want code=%q permanent=%v blocked=%q", tc.name, got, tc.code, tc.perm, tc.blocked)
		}
	}
}
