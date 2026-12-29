package providers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// EmailDelivery is CHASE's provider-neutral outbound email capability.
// Business logic speaks only this contract; vendors (Resend first,
// Postmark/SendGrid later) are replaceable adapters behind it,
// selected by validated configuration at bind time. Gmail customer
// sends do not exist in this contract: the legacy Gmail path is a
// separate reconciliation-only interface plus the corpus fixture
// sender, neither of which is an EmailDelivery adapter.

// EmailOutcome is the neutral provider-outcome vocabulary.
type EmailOutcome string

const (
	EmailApplied    EmailOutcome = "applied"
	EmailNotApplied EmailOutcome = "not_applied"
	EmailUnknown    EmailOutcome = "unknown"
)

// Sentinel classifications the EmailDelivery capability maps to sdk
// outcomes. Adapters return them (wrapped) as errors only for
// transport-level failures; provider outcomes travel in the response.
var (
	ErrEmailOutcomeUnknown    = errors.New("email delivery: outcome unknown")
	ErrEmailOutcomeNotApplied = errors.New("email delivery: not applied")
	ErrReconcileInconclusive  = errors.New("email delivery: reconcile inconclusive")
)

// EmailDeliveryRequest is the complete approved delivery intent. The
// payload-identity fields mirror domain.ApprovalPayload so the
// Notification Worker can recompute the canonical approval digest
// and verify it before invoking the provider adapter.
type EmailDeliveryRequest struct {
	TenantID        string   `json:"tenant_id"`
	Owner           string   `json:"owner"`
	ProposalID      string   `json:"proposal_id"`
	ApprovalID      string   `json:"approval_id"`
	ActionID        string   `json:"action_id"`
	Action          string   `json:"action"`
	InvoiceID       string   `json:"invoice_id"`
	InvoiceNumber   string   `json:"invoice_number"`
	InvoiceRevision int64    `json:"invoice_revision"`
	From            string   `json:"from"`
	Provider        string   `json:"provider"`
	Mode            string   `json:"mode"`
	ProviderVersion string   `json:"provider_version"`
	To              string   `json:"to"`
	Cc              []string `json:"cc,omitempty"`
	Bcc             []string `json:"bcc,omitempty"`
	Subject         string   `json:"subject"`
	TextBody        string   `json:"text_body"`
	HtmlBody        string   `json:"html_body,omitempty"`
	MessageID       string   `json:"message_id"`
	InReplyTo       string   `json:"in_reply_to,omitempty"`
	References      string   `json:"references,omitempty"`
	PayloadDigest   string   `json:"payload_digest"`
	IdempotencyKey  string   `json:"idempotency_key"`
}

// EmailDeliveryResponse is the neutral outcome. ProviderThreadID is
// the provider-native conversation ID (optional; Gmail legacy only)
// and is never conflated with the RFC MessageID.
type EmailDeliveryResponse struct {
	Outcome           EmailOutcome `json:"outcome"`
	Provider          string       `json:"provider"`
	ProviderMessageID string       `json:"provider_message_id,omitempty"`
	ProviderThreadID  string       `json:"provider_thread_id,omitempty"`
	MessageID         string       `json:"message_id,omitempty"`
	ProviderRequestID string       `json:"provider_request_id,omitempty"`
	EffectID          string       `json:"effect_id,omitempty"`
	// AcceptedAt is RFC3339 text (the capability response must stay
	// a closed wire projection; time.Time would be opaque).
	AcceptedAt string `json:"accepted_at,omitempty"`
	Diagnostic        string       `json:"diagnostic,omitempty"`
	Reconciled        bool         `json:"reconciled,omitempty"`
}

// ReconcileRef identifies an existing logical effect for lookup
// without sending another email.
type ReconcileRef struct {
	TenantID          string
	ActionID          string
	EffectID          string
	Provider          string
	ProviderMessageID string
	MessageID         string
	IdempotencyKey    string
}

// AdapterGuarantees declares what an adapter actually guarantees.
// Features a provider does not offer must be declared unsupported,
// never simulated.
type AdapterGuarantees struct {
	Provider               string
	Version                string
	IdempotencyRetention   time.Duration // 0 = no provider idempotency
	ReconcileByProviderID  bool
	ReconcileByMessageID   bool
	SupportsCustomHeaders  bool
	SupportsMessageIDInput bool // provider honors a caller-supplied RFC Message-ID
	ClassificationDoc      string
}

// EmailAdapter is implemented behind the EmailDelivery capability.
// Adapters return explicit outcomes; error is reserved for
// transport/infrastructure failure detail.
type EmailAdapter interface {
	Send(ctx any, conn sdk.Connection, req EmailDeliveryRequest, effectID string) (EmailDeliveryResponse, error)
	Reconcile(ctx any, conn sdk.Connection, ref ReconcileRef) (EmailDeliveryResponse, error)
	Guarantees() AdapterGuarantees
}

// ClassifyEmailOutcome maps capability errors to framework outcomes:
// explicit not-applied stays not-applied; everything ambiguous
// (including unclassified 4xx transport errors) stays unknown.
func ClassifyEmailOutcome(err error) sdk.Outcome {
	if err == nil {
		return sdk.OutcomeApplied
	}
	if errors.Is(err, ErrEmailOutcomeNotApplied) {
		return sdk.OutcomeNotApplied
	}
	if errors.Is(err, ErrEmailOutcomeUnknown) || errors.Is(err, ErrReconcileInconclusive) {
		return sdk.OutcomeUnknown
	}
	return sdk.OutcomeUnknown
}

// IdempotencyKeyFor derives the stable provider idempotency identity
// for one approved logical send: identical on every permitted retry
// of the same approved send, distinct for every new cycle.
func IdempotencyKeyFor(actionID, payloadDigest string) string {
	sum := sha256.Sum256([]byte(actionID + "|" + payloadDigest))
	return "chase-" + hex.EncodeToString(sum[:16])
}
