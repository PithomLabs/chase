package app

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

// DraftFailureClass is the typed classification of an inference draft
// failure: the safe worker/provider code, whether the failure is
// permanent (terminal for the run), and the blocked code Core records
// for permanent failures. Transient failures carry no blocked code.
type DraftFailureClass struct {
	Code        string
	Permanent   bool
	BlockedCode string
}

// ClassifyDraftErr classifies an Inference.Draft error by its typed
// worker/provider code, never by outer HTTP status alone. Permanent
// classes (empty draft, invalid response, upstream 4xx rejections)
// terminate the run; timeouts, transport errors, 429/5xx, and replay
// unavailability stay transient and reclaimable.
func ClassifyDraftErr(err error) DraftFailureClass {
	if errors.Is(err, ErrAgentEmptyDraft) || errors.Is(err, providers.ErrInferenceEmptyResponse) {
		return DraftFailureClass{Code: "inference_empty_response", Permanent: true, BlockedCode: domain.BlockedAgentEmptyDraft}
	}
	if errors.Is(err, providers.ErrInferenceInvalidResponse) {
		return DraftFailureClass{Code: "inference_invalid_response", Permanent: true, BlockedCode: domain.BlockedAgentInferenceFailed}
	}
	if errors.Is(err, providers.ErrInferenceTokenLimit) {
		return DraftFailureClass{Code: "inference_token_limit", Permanent: true, BlockedCode: domain.BlockedAgentInferenceFailed}
	}
	var ce *providers.ProviderCallError
	if errors.As(err, &ce) {
		switch ce.Code {
		case "inference_empty_response":
			return DraftFailureClass{Code: ce.Code, Permanent: true, BlockedCode: domain.BlockedAgentEmptyDraft}
		case "inference_invalid_response", "inference_token_limit":
			return DraftFailureClass{Code: ce.Code, Permanent: true, BlockedCode: domain.BlockedAgentInferenceFailed}
		case "upstream_http_4xx":
			return DraftFailureClass{Code: ce.Code, Permanent: true, BlockedCode: domain.BlockedAgentInferenceFailed}
		default:
			return DraftFailureClass{Code: ce.Code, Permanent: false}
		}
	}
	var he *providers.ProviderHTTPError
	if errors.As(err, &he) {
		code := fmt.Sprintf("http_%d", he.Status)
		// Un-enveloped fallback mirrors the typed policy: client-side
		// 4xx is permanent, except explicitly transient 408/429.
		permanent := he.Status >= 400 && he.Status < 500 &&
			he.Status != http.StatusRequestTimeout && he.Status != http.StatusTooManyRequests
		class := DraftFailureClass{Code: code, Permanent: permanent}
		if permanent {
			class.BlockedCode = domain.BlockedAgentInferenceFailed
		}
		return class
	}
	return DraftFailureClass{Code: "transport_error", Permanent: false}
}
