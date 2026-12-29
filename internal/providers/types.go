// Package providers contains CHASE's ordinary Go provider extensions,
// constrained worker HTTP protocols, and local reference implementations.
package providers

import (
	"context"
	"errors"
	"fmt"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

const (
	CapabilityEmailDelivery = "chase.email.delivery"
	ServiceHeader           = "X-Chase-Service-Token"
)

// Adapter configuration versions bound into the approval digest.
// Changing an adapter's declared version invalidates approvals
// created under the previous version (provider configuration drift).
const (
	ResendAdapterVersion = "resend:v1"
	LocalAdapterVersion  = "local:v1"
	GmailAdapterVersion  = "gmail:v1"
)

type BoxVerifyRequest struct {
	TenantID     string `json:"tenant_id"`
	TenantRootID string `json:"tenant_root_id"`
	BoxFileID    string `json:"box_file_id"`
	BoxVersionID string `json:"box_version_id"`
}

type BoxVerifyResponse struct {
	FileID    string   `json:"file_id"`
	VersionID string   `json:"version_id"`
	Name      string   `json:"name"`
	SHA256    string   `json:"sha256"`
	Bytes     int64    `json:"bytes"`
	Pages     int      `json:"pages"`
	PageTexts []string `json:"page_texts,omitempty"`
	Verified  bool     `json:"verified"`
}

type BoxUploadIndexRequest struct {
	TenantID     string `json:"tenant_id"`
	TenantRootID string `json:"tenant_root_id"`
	FolderID     string `json:"folder_id"`
	Name         string `json:"name"`
	Content      string `json:"content"`
}

type BoxUploadIndexResponse struct {
	FileID    string `json:"file_id"`
	VersionID string `json:"version_id"`
	Bytes     int64  `json:"bytes"`
}

type VectorRecord struct {
	ID           string `json:"id"`
	ChunkID      string `json:"chunk_id"`
	Text         string `json:"text"`
	DocumentID   string `json:"document_id"`
	BoxFileID    string `json:"box_file_id"`
	BoxVersionID string `json:"box_version_id"`
	ContentHash  string `json:"content_hash"`
	Page         int    `json:"page"`
	Section      string `json:"section"`
	ChunkIndex   int    `json:"chunk_index"`
}

type PineconeUpsertRequest struct {
	TenantID  string         `json:"tenant_id"`
	Namespace string         `json:"namespace,omitempty"` // caller-selected namespace is rejected by the worker
	Records   []VectorRecord `json:"records"`
}

type PineconeUpsertResponse struct {
	Upserted int `json:"upserted"`
}

type PineconeQueryRequest struct {
	TenantID  string `json:"tenant_id"`
	Namespace string `json:"namespace,omitempty"` // caller-selected namespace is rejected by the worker
	Query     string `json:"query"`
	TopK      int    `json:"top_k"`
}

type PineconeCandidate struct {
	ID           string  `json:"id"`
	ChunkID      string  `json:"chunk_id"`
	Score        float64 `json:"score"`
	Text         string  `json:"text"`
	DocumentID   string  `json:"document_id"`
	BoxFileID    string  `json:"box_file_id"`
	BoxVersionID string  `json:"box_version_id"`
	ContentHash  string  `json:"content_hash"`
	Page         int     `json:"page"`
	Section      string  `json:"section"`
}

type PineconeQueryResponse struct {
	Candidates []PineconeCandidate `json:"candidates"`
}

type StripeCheckoutRequest struct {
	TenantID    string `json:"tenant_id"`
	ClientEmail string `json:"client_email"`
	Plan        string `json:"plan"`
}

type StripeCheckoutResponse struct {
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

const NotificationApprovalNeeded = "approval-needed"

type ResendRequest struct {
	TenantID  string `json:"tenant_id"`
	InvoiceID string `json:"invoice_id"`
	Kind      string `json:"kind"`
}

type ResendMessage struct {
	TenantID string `json:"tenant_id"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Text     string `json:"text"`
	Kind     string `json:"kind"`
}

type ResendResponse struct {
	ProviderID string `json:"provider_id"`
}

type InferenceRequest struct {
	TenantID   string   `json:"tenant_id"`
	Purpose    string   `json:"purpose"`
	Prompt     string   `json:"prompt"`
	Evidence   []string `json:"evidence"`
	InvoiceRef string   `json:"invoice_ref"`
}

type InferenceResponse struct {
	Subject     string `json:"subject"`
	Body        string `json:"body"`
	Explanation string `json:"explanation"`
	Limitations string `json:"limitations"`
}

// GmailSendRequest is the effect payload for an approved Gmail send.
type GmailSendRequest struct {
	TenantID      string `json:"tenant_id"`
	InvoiceID     string `json:"invoice_id"`
	ApprovalID    string `json:"approval_id"`
	ProposalID    string `json:"proposal_id"`
	Recipient     string `json:"recipient"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	PayloadDigest string `json:"payload_digest"`
	MessageID     string `json:"message_id"`
	// ThreadID, when set, joins an existing Gmail thread; InReplyTo and
	// References are RFC 5322 headers set alongside it for reply sends.
	ThreadID   string `json:"thread_id,omitempty"`
	InReplyTo  string `json:"in_reply_to,omitempty"`
	References string `json:"references,omitempty"`
}

type GmailSendResponse struct {
	ProviderMessageID string `json:"provider_message_id"`
	ThreadID          string `json:"thread_id"`
	Status            string `json:"status"`
	EffectID          string `json:"effect_id,omitempty"`
	Reconciled        bool   `json:"reconciled,omitempty"`
}

// ProviderHTTPError is returned by extension adapters when a provider
// endpoint responds with a non-2xx status. It is intentionally conservative
// about application state.
type ProviderHTTPError struct {
	Op     string
	Status int
	Body   string
	// RetryAfter is the provider's minimum wait before the next call
	// (from its Retry-After response header), clamped by the parser.
	// Zero means the provider gave no hint.
	RetryAfter time.Duration
}

func (e *ProviderHTTPError) Error() string {
	// Body is retained for classification by status only; it must never be
	// formatted into errors, events, or logs (it can carry provider internals).
	return fmt.Sprintf("provider %s: HTTP %d", e.Op, e.Status)
}

// ProviderCallError is the typed result of a worker error envelope. Code is
// a safe enum (never provider text); Retryable marks transient read-only
// failures the client may retry with a fresh token.
type ProviderCallError struct {
	Op        string
	Code      string
	Status    int
	Retryable bool
	// RetryAfter is the worker-propagated provider minimum wait
	// (envelope retry_after_ms), clamped. Zero = no hint.
	RetryAfter time.Duration
	// FailureClass is the worker's normalized safe failure class
	// (gateway_transport, transport_error, upstream_http,
	// worker_internal, malformed_response, validation_failure).
	FailureClass string
	// UpstreamStatus is the provider HTTP status when available.
	UpstreamStatus int
	// Transport is the worker-side path kind: gateway, direct, local.
	Transport string
	// RequestID correlates this failure with the worker diagnostic log.
	RequestID string
}

func (e *ProviderCallError) Error() string {
	return fmt.Sprintf("provider %s: %s (HTTP %d)", e.Op, e.Code, e.Status)
}

// Deterministic Box validation failures. Workers map these to non-retryable
// envelope codes; transient transport/upstream failures stay retryable.
var (
	ErrBoxRootRequired     = errors.New("box: tenant root folder required")
	ErrBoxMetadataMismatch = errors.New("box: incomplete or mismatched file metadata")
	ErrBoxOutsideRoot      = errors.New("box: file is outside the registered tenant root")
	ErrBoxExtractionFailed = errors.New("box: page-preserving text extraction failed")
	// ErrMalformedResponse marks a provider response whose body could
	// not be decoded (invalid JSON after a success status). The worker
	// maps it to the malformed_response failure class; bounded
	// read-only retries apply, never acceptance of unverified data.
	ErrMalformedResponse = errors.New("provider: malformed response")
)

func retryableProviderCode(code string, status int) bool {
	switch code {
	case "box_root_required", "box_metadata_mismatch", "box_outside_root",
		"box_extraction_failed", "token_rejected", "token_replay_rejected",
		"inference_empty_response", "inference_invalid_response", "inference_token_limit",
		"upstream_http_4xx", "tenant_mismatch", "bad_request", "unauthorized":
		return false
	case "timeout", "transport_error", "upstream_http_5xx", "upstream_http_429",
		"replay_unavailable", "provider_unavailable", "internal_error", "malformed_response":
		return true
	}
	return status == 429 || status >= 500
}

// ProviderAuthError reports that Core could not obtain provider credentials
// before making the external call. It is a definite not-applied failure.
type ProviderAuthError struct {
	Op     string
	Detail string
}

func (e *ProviderAuthError) Error() string {
	return fmt.Sprintf("provider %s credentials unavailable: %s", e.Op, e.Detail)
}

func ClassifyProviderError(err error) sdk.Outcome {
	if err == nil {
		return sdk.OutcomeApplied
	}
	var authErr *ProviderAuthError
	if errors.As(err, &authErr) {
		return sdk.OutcomeNotApplied
	}
	var pe *ProviderHTTPError
	if errors.As(err, &pe) {
		switch pe.Status {
		case 400, 401, 403, 404, 429:
			return sdk.OutcomeNotApplied
		default:
			return sdk.OutcomeUnknown
		}
	}
	return sdk.OutcomeUnknown
}

func defaultHTTPTimeout() time.Duration { return 15 * time.Second }

var _ = context.Background
