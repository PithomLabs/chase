// Package domain contains CHASE's business vocabulary and pure rules.
// It deliberately has no database, HTTP, or provider dependencies.
package domain

import (
	"fmt"
	"time"
)

const (
	// Payment states. A correspondence claim alone never changes these.
	PaymentUnpaid = "unpaid"
	PaymentPaid   = "paid"

	// Collection states for the January 1 demo.
	CollectionDisputed = "disputed"
	CollectionPaused   = "paused"

	// Agent run states. Core owns every transition.
	RunQueued    = "queued"
	RunClaimed   = "claimed"
	RunRunning   = "running"
	RunCompleted = "completed"
	RunFailed    = "failed"

	// Actual step events exposed to the UI.
	StepGmailRetrieving         = "gmail.retrieving"
	StepCorrespondencePreflight = "correspondence.preflight"
	StepEvidenceSearching       = "evidence.searching"
	StepEvidenceVerifying       = "evidence.verifying"
	StepProposalDrafting        = "proposal.drafting"
	StepGmailSend               = "gmail.send"

	// Proposal/approval/action states.
	ProposalPending   = "pending"
	ProposalApproved  = "approved"
	ProposalRejected  = "rejected"
	ProposalEscalated = "escalated"

	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
	ApprovalExpired  = "expired"
	ApprovalConsumed = "consumed"

	ActionPending = "pending"
	ActionApplied = "applied"
	ActionUnknown = "unknown"
	ActionFailed  = "failed"
)

// Document relationship kinds.
const (
	DocGoverningSOW       = "governing_sow"
	DocRateCard           = "rate_card"
	DocInvoice            = "invoice"
	DocDeliveryAcceptance = "delivery_acceptance"
)

// Blocked reasons (the UI's six explicit reasons).
const (
	BlockedGmailExpired                  = "gmail_expired"
	BlockedBoxUnverifiable               = "box_unverifiable"
	BlockedPineconeNoCandidate           = "pinecone_no_candidate"
	BlockedGoverningSOWAmbiguous         = "governing_sow_ambiguous"
	BlockedGoverningEvidenceMissing      = "governing_evidence_missing"
	BlockedApprovalPayloadChanged        = "approval_payload_changed"
	BlockedGmailOutcomeUnknown           = "gmail_outcome_unknown"
	BlockedGmailNoCorrespondence         = "gmail_no_correspondence"
	BlockedGmailDecisionPending          = "gmail_decision_pending"
	BlockedGmailNotApplied               = "gmail_not_applied"
	BlockedEvidenceCheckUnavailable      = "evidence_check_unavailable"
	BlockedClientCorrespondenceUnmatched = "client_correspondence_unmatched"
	BlockedAgentEmptyDraft               = "agent_empty_draft"
	BlockedAgentInvalidProposal          = "agent_invalid_proposal"
	BlockedProposalSubmissionFailed      = "proposal_submission_failed"
	BlockedAgentInferenceFailed          = "agent_inference_failed"
)

// BlockedMessage returns the required user-facing message for a blocked reason.
func BlockedMessage(reason string) string {
	switch reason {
	case BlockedGmailExpired:
		return "Gmail authorization expired — reconnect the mailbox."
	case BlockedBoxUnverifiable:
		return "Box document unverifiable — source/version cross-check failed."
	case BlockedPineconeNoCandidate:
		return "No matching evidence found — Owner review required."
	case BlockedGoverningSOWAmbiguous:
		return "Governing SOW ambiguous — no response can be authorized."
	case BlockedGoverningEvidenceMissing:
		return "No governing agreement found — no response can be authorized."
	case BlockedApprovalPayloadChanged:
		return "Approved message changed — previous approval is invalid."
	case BlockedGmailOutcomeUnknown:
		return "Gmail send outcome UNKNOWN — do not retry automatically."
	case BlockedGmailNoCorrespondence:
		return "No Gmail correspondence found for this case — Owner review required."
	case BlockedGmailDecisionPending:
		return "Gmail sending is disabled — Owner must choose Option A (real send) or Option B (no-send demo)."
	case BlockedGmailNotApplied:
		return "Gmail did not accept the message — nothing was sent. Start a new review to prepare a fresh approval."
	case BlockedEvidenceCheckUnavailable:
		return "Supporting document check could not complete — try again."
	case BlockedClientCorrespondenceUnmatched:
		return "No correspondence from the authorized client sender — owner review required."
	case BlockedAgentEmptyDraft:
		return "Generated response was empty — start a new review."
	case BlockedAgentInvalidProposal:
		return "Submitted response failed validation — start a new review."
	case BlockedProposalSubmissionFailed:
		return "Response submission could not complete — start a new review."
	case BlockedAgentInferenceFailed:
		return "Generated response could not be prepared — owner review required."
	default:
		return "Blocked — Owner review required."
	}
}

type Tenant struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	OwnerEmail string `json:"owner_email"`
	BoxRootID  string `json:"box_root_id"`
	PineconeNS string `json:"pinecone_namespace"`
}

type Client struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	Name         string `json:"name"`
	ContactEmail string `json:"contact_email"`
}

type Invoice struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	ClientID        string    `json:"client_id"`
	Number          string    `json:"number"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	DueDate         time.Time `json:"due_date"`
	PaymentState    string    `json:"payment_state"`
	CollectionState string    `json:"collection_state"`
	PauseReason     string    `json:"pause_reason,omitempty"`
	Revision        int64     `json:"revision"`
}

type Document struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	ClientID     string `json:"client_id"`
	Relationship string `json:"relationship"`
	BoxFolderID  string `json:"box_folder_id"`
	BoxFileID    string `json:"box_file_id"`
	BoxVersionID string `json:"box_version_id"`
	ContentHash  string `json:"content_hash"`
	Verified     bool   `json:"verified"`
	PageCount    int    `json:"page_count"`
}

type GoverningSOW struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	ClientID      string    `json:"client_id"`
	DocumentID    string    `json:"document_id"`
	BoxFileID     string    `json:"box_file_id"`
	BoxVersionID  string    `json:"box_version_id"`
	EffectiveFrom time.Time `json:"effective_from"`
	EffectiveTo   time.Time `json:"effective_to"`
	Active        bool      `json:"active"`
	Verified      bool      `json:"verified"`
}

type EvidenceRef struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	DocumentID   string `json:"document_id"`
	BoxFileID    string `json:"box_file_id"`
	BoxVersionID string `json:"box_version_id"`
	ContentHash  string `json:"content_hash"`
	Page         int    `json:"page"`
	Section      string `json:"section"`
	Passage      string `json:"passage"`
	Verified     bool   `json:"verified"`
	Reason       string `json:"reason"`
}

type GmailConnection struct {
	TenantID     string    `json:"tenant_id"`
	MailboxRole  string    `json:"mailbox_role"`
	OwnerEmail   string    `json:"owner_email"`
	MailboxEmail string    `json:"mailbox_email"`
	GoogleSub    string    `json:"google_sub"`
	Status       string    `json:"status"`
	KeyVersion   string    `json:"key_version"`
	TokenVersion int       `json:"token_version"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type GmailMessageRef struct {
	ID              string `json:"id"`
	ThreadID        string `json:"thread_id"`
	From            string `json:"from"`
	To              string `json:"to"`
	Subject         string `json:"subject"`
	Snippet         string `json:"snippet"`
	RFC822MessageID string `json:"rfc822_message_id,omitempty"`
	// LogicalThreadID is the application-level corpus conversation
	// identity (authoritative corpus delivery records only); the
	// provider ThreadID above remains provenance and is preserved.
	LogicalThreadID string    `json:"logical_thread_id,omitempty"`
	CorpusSeq       int       `json:"corpus_seq,omitempty"`
	ReceivedAt      time.Time `json:"received_at"`
}

type AgentRun struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	InvoiceID  string    `json:"invoice_id"`
	Status     string    `json:"status"`
	ClaimedBy  string    `json:"claimed_by"`
	LeaseUntil time.Time `json:"lease_until"`
	ErrorCode  string    `json:"error_code,omitempty"`
	Revision   int64     `json:"revision"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type AgentRunEvent struct {
	RunID     string    `json:"run_id"`
	Seq       int64     `json:"seq"`
	Step      string    `json:"step"`
	Status    string    `json:"status"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type Proposal struct {
	ID           string        `json:"id"`
	TenantID     string        `json:"tenant_id"`
	RunID        string        `json:"run_id"`
	InvoiceID    string        `json:"invoice_id"`
	BaseRevision int64         `json:"base_revision"`
	ClientEmail  string        `json:"client_email"`
	Subject      string        `json:"subject"`
	Body         string        `json:"body"`
	Action       string        `json:"action"`
	Facts        []DisputeFact `json:"facts"`
	EvidenceRefs []EvidenceRef `json:"evidence_refs"`
	Explanation  string        `json:"explanation"`
	Limitations  string        `json:"limitations"`
	Digest       string        `json:"digest"`
	Status       string        `json:"status"`
	CreatedAt    time.Time     `json:"created_at"`
}

type DisputeFact struct {
	Fact          string `json:"fact"`
	SourceMessage string `json:"source_message"`
	SourceThread  string `json:"source_thread"`
}

// AgentProposal is the only proposal shape Role 2a may return. It carries
// no tenant authority, credentials, arbitrary endpoints, or executable tools.
type AgentProposal struct {
	RunRef       string        `json:"run_ref"`
	InvoiceRef   string        `json:"invoice_ref"`
	BaseRevision int64         `json:"base_revision"`
	DisputeFacts []DisputeFact `json:"dispute_facts"`
	EvidenceRefs []EvidenceRef `json:"evidence_refs"`
	Subject      string        `json:"draft_subject"`
	Body         string        `json:"draft_body"`
	Action       string        `json:"proposed_action"`
	Explanation  string        `json:"explanation"`
	Limitations  string        `json:"limitations"`
}

// DeliveryBinding is the validated sender/provider configuration the
// approval digest binds. It is derived once from host configuration at
// every derivation site (creation, dashboard, bind, apply) so any
// post-approval drift invalidates the approval.
type DeliveryBinding struct {
	From            string `json:"from"`
	Provider        string `json:"provider"`
	Mode            string `json:"mode"`
	ProviderVersion string `json:"provider_version"`
}

type ApprovalPayload struct {
	TenantID        string   `json:"tenant_id"`
	Owner           string   `json:"owner"`
	Action          string   `json:"action"`
	Recipient       string   `json:"recipient"`
	Subject         string   `json:"subject"`
	Body            string   `json:"body"`
	InvoiceID       string   `json:"invoice_id"`
	InvoiceNumber   string   `json:"invoice_number"`
	InvoiceRevision int64    `json:"invoice_revision"`
	From            string   `json:"from"`
	Provider        string   `json:"provider"`
	Mode            string   `json:"mode"`
	ProviderVersion string   `json:"provider_version"`
	Cc              []string `json:"cc"`
	Bcc             []string `json:"bcc"`
	HtmlBody        string   `json:"html_body"`
	MessageID       string   `json:"message_id"`
	InReplyTo       string   `json:"in_reply_to"`
	References      string   `json:"references"`
}

type Approval struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenant_id"`
	ProposalID      string     `json:"proposal_id"`
	Owner           string     `json:"owner"`
	Action          string     `json:"action"`
	Recipient       string     `json:"recipient"`
	Subject         string     `json:"subject"`
	BodyDigest      string     `json:"body_digest"`
	PayloadDigest   string     `json:"payload_digest"`
	FlowExecRef     string     `json:"flow_exec_ref,omitempty"`
	InReplyTo       string     `json:"in_reply_to,omitempty"`
	References      string     `json:"references,omitempty"`
	InvoiceRevision int64      `json:"invoice_revision"`
	Status          string     `json:"status"`
	ExpiresAt       time.Time  `json:"expires_at"`
	ConsumedAt      *time.Time `json:"consumed_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type ExternalAction struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	ApprovalID  string `json:"approval_id"`
	EffectID    string `json:"effect_id"`
	Provider    string `json:"provider"`
	Status      string `json:"status"`
	ProviderRef string `json:"provider_ref"`
	ThreadID    string `json:"thread_id"`
	// RFC822MessageID is the RFC Message-ID identity, distinct from
	// the provider-native ThreadID above.
	RFC822MessageID string    `json:"rfc822_message_id,omitempty"`
	Evidence        string    `json:"evidence"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type UnboundGmailThread struct {
	ThreadID     string    `json:"thread_id"`
	Subject      string    `json:"subject"`
	From         string    `json:"from"`
	Snippet      string    `json:"snippet"`
	ReceivedAt   time.Time `json:"received_at"`
	MessageCount int       `json:"message_count"`
}

type DashboardState struct {
	Tenant           Tenant               `json:"tenant"`
	Client           Client               `json:"client"`
	Invoice          Invoice              `json:"invoice"`
	Run              *AgentRun            `json:"run,omitempty"`
	Events           []AgentRunEvent      `json:"events,omitempty"`
	Proposal         *Proposal            `json:"proposal,omitempty"`
	Approval         *Approval            `json:"approval,omitempty"`
	Action           *ExternalAction      `json:"action,omitempty"`
	GmailConnection  GmailConnection      `json:"gmail_connection"`
	DisputeMessages  []GmailMessageRef    `json:"dispute_messages,omitempty"`
	UnboundThreads   []UnboundGmailThread `json:"unbound_threads,omitempty"`
	BlockedReason    string               `json:"blocked_reason,omitempty"`
	BlockedMessage   string               `json:"blocked_message,omitempty"`
	DeliveryFrom     string               `json:"delivery_from,omitempty"`
	DeliveryProvider string               `json:"delivery_provider,omitempty"`
	DeliveryMode     string               `json:"delivery_mode,omitempty"`
	UIState          string               `json:"ui_state"`
	CSRFToken        string               `json:"csrf_token,omitempty"`
	Corpus           *CorpusDashboard     `json:"corpus,omitempty"`
	// CorrespondenceIncomplete mirrors unresolved Gmail fetch
	// failures; the correspondence shown may be incomplete.
	CorrespondenceIncomplete bool `json:"correspondence_incomplete,omitempty"`
}

// ScenarioIdentity is the canonical immutable identity of one scenario
// revision: which scenario, which revision, under which digest
// algorithm, with which content digest. It originates from the loaded
// and lock-verified scenario and flows unchanged through persistence,
// audit, dashboard projection, and benchmark results. The digest
// proves integrity of the revision's bytes; it is not the identity.
type ScenarioIdentity struct {
	ScenarioID      string `json:"scenario_id"`
	Revision        int    `json:"scenario_revision"`
	DigestAlgorithm string `json:"digest_algorithm"`
	ContentDigest   string `json:"content_digest"`
}

// Validate requires a complete identity: every new delivery record
// must carry all four components.
func (id ScenarioIdentity) Validate() error {
	switch {
	case id.ScenarioID == "":
		return fmt.Errorf("scenario identity: scenario_id is required")
	case id.Revision < 1:
		return fmt.Errorf("scenario identity: revision must be >= 1")
	case id.DigestAlgorithm == "":
		return fmt.Errorf("scenario identity: digest_algorithm is required")
	case len(id.ContentDigest) != 64:
		return fmt.Errorf("scenario identity: content_digest must be a 64-char hex digest")
	}
	for _, r := range id.ContentDigest {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return fmt.Errorf("scenario identity: content_digest must be lowercase hex")
		}
	}
	return nil
}

// CorpusDashboard is the Owner-session projection of the controlled
// demo corpus workflow: sender connection status, the exact delivery
// manifest, and durable per-message delivery progress. It never
// carries credential material.
type CorpusDashboard struct {
	ScenarioID       string                `json:"scenario_id"`
	ScenarioRevision int                   `json:"scenario_revision"`
	ContentDigest    string                `json:"content_digest"`
	Recipient        string                `json:"recipient"`
	Ready            bool                  `json:"ready"`
	Senders          []CorpusSenderStatus  `json:"senders"`
	Manifest         []CorpusManifestEntry `json:"manifest"`
	Generation       int                   `json:"generation,omitempty"`
	Applied          int                   `json:"applied"`
	Total            int                   `json:"total"`
	DeliveryStatus   string                `json:"delivery_status"`
}

type CorpusSenderStatus struct {
	Role   string `json:"role"`
	Email  string `json:"email,omitempty"`
	Status string `json:"status"`
}

type CorpusManifestEntry struct {
	Seq         int    `json:"seq"`
	SenderRole  string `json:"sender_role"`
	ThreadGroup string `json:"thread_group"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
}
