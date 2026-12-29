package app

import (
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

const (
	AppName = "chase"

	ApprovalSignalName = "chase.send.approval"

	OpDashboardGet      = "chase.dashboard.get"
	OpProposalGet       = "chase.proposal.get"
	OpRunRequest        = "chase.agent.run.request"
	OpProposalSubmit    = "chase.agent.proposal.submit"
	OpProposalPersist   = "chase.agent.proposal.persist"
	OpApprovalFlowStart = "chase.approval.flow.start"
	OpApprovalDecide    = "chase.approval.decide"
	OpEscalate          = "chase.case.escalate"
	OpGmailSendFlow     = "chase.gmail.send.flow"
	OpGmailSync         = "chase.gmail.sync"
	OpGmailBindThread   = "chase.gmail.bind.thread"
	OpStripeCheckout    = "chase.stripe.checkout"
	OpNotificationSend  = "chase.notification.approval"

	PermDashboard      = "chase.case.read"
	PermRunRequest     = "chase.run.request"
	PermProposalSubmit = "chase.proposal.submit"
	PermApprovalDecide = "chase.approval.decide"
	PermEscalate       = "chase.case.escalate"
	PermGmailSend      = "chase.gmail.send"
	PermGmailSync      = "chase.gmail.sync"
	PermGmailBind      = "chase.gmail.bind"
	PermStripeCheckout = "chase.stripe.checkout"
	PermNotify         = "chase.notification.approval"
)

type DashboardInput struct {
	InvoiceID string `json:"invoice_id"`
}

type ProposalInput struct {
	InvoiceID string `json:"invoice_id"`
}

type RunRequestInput struct {
	InvoiceID string `json:"invoice_id"`
	RequestID string `json:"request_id"`
}

type RunRequestOutput struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

type ProposalSubmitInput struct {
	RunID    string               `json:"run_id"`
	Proposal domain.AgentProposal `json:"proposal"`
}

// PreparedProposal is the validated, externally-verified submission
// ready for short-transaction persistence.
type PreparedProposal struct {
	ExistingID      string                 `json:"existing_id,omitempty"`
	Proposal        domain.Proposal        `json:"proposal"`
	Payload         domain.ApprovalPayload `json:"payload"`
	OwnerEmail      string                 `json:"owner_email"`
	InvoiceRevision int64                  `json:"invoice_revision"`
	SowDocumentID   string                 `json:"sow_document_id"`
	SowBoxVersionID string                 `json:"sow_box_version_id"`
	SowContentHash  string                 `json:"sow_content_hash"`
}

// ProposalPersistInput carries a prepared proposal into the
// persistence command (no external calls inside that transaction).
type ProposalPersistInput struct {
	RunID    string            `json:"run_id"`
	Prepared *PreparedProposal `json:"prepared"`
}

// StartApprovalFlowInput retries/resumes approval-flow startup for an
// already persisted proposal, idempotently.
type StartApprovalFlowInput struct {
	ApprovalID string         `json:"approval_id"`
	SendInput  GmailSendInput `json:"send_input"`
}

type StartApprovalFlowOutput struct {
	ExecRef        string `json:"exec_ref"`
	AlreadyStarted bool   `json:"already_started"`
}

type ProposalSubmitOutput struct {
	ProposalID      string         `json:"proposal_id"`
	ApprovalID      string         `json:"approval_id"`
	PayloadDigest   string         `json:"payload_digest"`
	ShortDigest     string         `json:"short_digest"`
	ExecRef         string         `json:"exec_ref,omitempty"`
	AlreadyRecorded bool           `json:"-"`
	SendInput       GmailSendInput `json:"-"`
}

type ApprovalDecision struct {
	Decision      string `json:"decision"` // approve | reject
	Owner         string `json:"owner"`
	PayloadDigest string `json:"payload_digest"`
	Reason        string `json:"reason,omitempty"`
}

type ApprovalView struct {
	ApprovalID    string `json:"approval_id"`
	InvoiceID     string `json:"invoice_id"`
	InvoiceNumber string `json:"invoice_number"`
	Recipient     string `json:"recipient"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	PayloadDigest string `json:"payload_digest"`
	ExpiresAt     string `json:"expires_at"`
	From          string `json:"from,omitempty"`
	Provider      string `json:"provider,omitempty"`
	Mode          string `json:"mode,omitempty"`
}

type ApprovalDecisionInput struct {
	InvoiceID     string `json:"invoice_id"`
	ApprovalID    string `json:"approval_id"`
	Decision      string `json:"decision"` // approve | reject | escalate
	Reason        string `json:"reason,omitempty"`
	PayloadDigest string `json:"payload_digest,omitempty"`
}

type ApprovalDecisionOutput struct {
	ApprovalID string `json:"approval_id"`
	Status     string `json:"status"`
}

type EscalationInput struct {
	InvoiceID string `json:"invoice_id"`
	Reason    string `json:"reason"`
}

type EscalationOutput struct {
	InvoiceID       string `json:"invoice_id"`
	CollectionState string `json:"collection_state"`
	PauseReason     string `json:"pause_reason"`
}

type GmailSendInput struct {
	TenantID        string `json:"tenant_id"`
	InvoiceID       string `json:"invoice_id"`
	ProposalID      string `json:"proposal_id"`
	ApprovalID      string `json:"approval_id"`
	ActionID        string `json:"action_id"`
	Recipient       string `json:"recipient"`
	Subject         string `json:"subject"`
	Body            string `json:"body"`
	PayloadDigest   string `json:"payload_digest"`
	MessageID       string `json:"message_id"`
	Owner           string `json:"owner"`
	InvoiceNumber   string `json:"invoice_number"`
	InvoiceRevision int64  `json:"invoice_revision"`
	Action          string `json:"action"`
	// Approved delivery intent snapshot (E1): populated from the
	// canonical approval payload at flow start and re-validated
	// against the stored digest inside the flow.
	From            string   `json:"from"`
	Provider        string   `json:"provider"`
	Mode            string   `json:"mode"`
	ProviderVersion string   `json:"provider_version"`
	Cc              []string `json:"cc,omitempty"`
	Bcc             []string `json:"bcc,omitempty"`
	HtmlBody        string   `json:"html_body,omitempty"`
	InReplyTo       string   `json:"in_reply_to,omitempty"`
	References      string   `json:"references,omitempty"`
}

type GmailSendOutput struct {
	Status            string `json:"status"`
	ProviderMessageID string `json:"provider_message_id,omitempty"`
	ThreadID          string `json:"thread_id,omitempty"`
	MessageID         string `json:"message_id,omitempty"`
	Provider          string `json:"provider,omitempty"`
	ActionID          string `json:"action_id,omitempty"`
	EffectID          string `json:"effect_id,omitempty"`
}

type StripeCheckoutOutput struct {
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

type StripeCheckoutInput struct {
	Plan       string `json:"plan"`
	CheckoutID string `json:"checkout_id,omitempty"`
}

type GmailSyncInput struct {
	SyncID string `json:"sync_id,omitempty"`
}

type GmailSyncOutput struct {
	Fetched int `json:"fetched"`
}

type GmailBindThreadInput struct {
	ThreadID  string `json:"thread_id"`
	InvoiceID string `json:"invoice_id"`
}

type GmailBindThreadOutput struct {
	ThreadID  string `json:"thread_id"`
	InvoiceID string `json:"invoice_id"`
	ClientID  string `json:"client_id"`
}

type NotificationInput struct {
	InvoiceID string `json:"invoice_id"`
}

type AgentContextOutput struct {
	RunID    string                   `json:"run_id"`
	Invoice  domain.Invoice           `json:"invoice"`
	Client   domain.Client            `json:"client"`
	Messages []providers.GmailMessage `json:"messages"`
	// DisputeFacts are Core-derived from correspondence sent by the
	// verified client-role sender. The agent must submit these verbatim;
	// Core recomputes and replaces them at proposal submission.
	DisputeFacts []domain.DisputeFact `json:"dispute_facts"`
}

type EvidenceSearchInput struct {
	RunID string `json:"run_id"`
	Query string `json:"query"`
}

type EvidenceSearchOutput struct {
	Candidates []domain.EvidenceRef `json:"candidates"`
}

type AgentDraftInput struct {
	Query       string   `json:"query"`
	EvidenceIDs []string `json:"evidence_ids"`
}

type AgentProposalResponse struct {
	Accepted      bool   `json:"accepted"`
	ProposalID    string `json:"proposal_id,omitempty"`
	ApprovalID    string `json:"approval_id,omitempty"`
	PayloadDigest string `json:"payload_digest,omitempty"`
	Status        string `json:"status"`
}

type NowFunc func() time.Time
