package providers

import (
	"fmt"
	"strings"
)

const (
	MaxInferencePromptBytes   = 64 * 1024
	MaxInferenceEvidenceItems = 8
	MaxInferenceEvidenceBytes = 8 * 1024
	MaxInferenceResponseBytes = 32 * 1024
	MaxInferenceTokens        = 4096
	MaxInferenceSubjectBytes  = 256
	MaxInferenceBodyBytes     = 32 * 1024
)

func ValidateInferenceRequest(req InferenceRequest) error {
	if strings.TrimSpace(req.Purpose) == "" {
		return fmt.Errorf("inference: purpose required")
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return fmt.Errorf("inference: prompt required")
	}
	if len(req.Prompt) > MaxInferencePromptBytes {
		return fmt.Errorf("inference: prompt exceeds %d bytes", MaxInferencePromptBytes)
	}
	if strings.TrimSpace(req.InvoiceRef) == "" || len(req.InvoiceRef) > 128 {
		return fmt.Errorf("inference: invoice_ref required and bounded")
	}
	if len(req.Evidence) > MaxInferenceEvidenceItems {
		return fmt.Errorf("inference: at most %d evidence passages", MaxInferenceEvidenceItems)
	}
	for _, ev := range req.Evidence {
		if len(ev) > MaxInferenceEvidenceBytes {
			return fmt.Errorf("inference: evidence passage exceeds %d bytes", MaxInferenceEvidenceBytes)
		}
	}
	return nil
}

// ErrInferenceEmptyResponse marks an inference response with an empty
// subject or body. Workers map it to the inference_empty_response
// envelope code so Core can terminate the run deterministically.
var ErrInferenceEmptyResponse = fmt.Errorf("inference: subject and body required")

// ErrInferenceInvalidResponse marks any other structurally invalid
// inference response (oversize fields, NUL bytes). Core classifies it
// permanent (agent_inference_failed) wherever the response is rejected,
// including local validation after a worker returns HTTP 200.
var ErrInferenceInvalidResponse = fmt.Errorf("inference: invalid response")

// ErrInferenceTokenLimit marks a response cut off by the completion
// token budget (finish_reason=length, including empty or partial
// content). Reasoning tokens count against the budget, so this is a
// distinct typed failure from malformed output: retrying the same
// request with the same budget cannot succeed.
var ErrInferenceTokenLimit = fmt.Errorf("inference: token budget exhausted")

func ValidateInferenceResponse(resp InferenceResponse) error {
	if strings.TrimSpace(resp.Subject) == "" || strings.TrimSpace(resp.Body) == "" {
		return fmt.Errorf("%w", ErrInferenceEmptyResponse)
	}
	if len(resp.Subject) > MaxInferenceSubjectBytes {
		return fmt.Errorf("inference: subject exceeds %d bytes: %w", MaxInferenceSubjectBytes, ErrInferenceInvalidResponse)
	}
	if len(resp.Body) > MaxInferenceBodyBytes {
		return fmt.Errorf("inference: body exceeds %d bytes: %w", MaxInferenceBodyBytes, ErrInferenceInvalidResponse)
	}
	if len(resp.Explanation) > MaxInferenceResponseBytes || len(resp.Limitations) > MaxInferenceResponseBytes {
		return fmt.Errorf("inference: explanation/limitations exceeds bound: %w", ErrInferenceInvalidResponse)
	}
	if strings.ContainsRune(resp.Subject, 0) || strings.ContainsRune(resp.Body, 0) {
		return fmt.Errorf("inference: output contains NUL: %w", ErrInferenceInvalidResponse)
	}
	return nil
}
