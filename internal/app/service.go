package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/pdftext"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

var (
	ErrNoEvidenceCandidate      = errors.New("app: no pinecone candidate")
	ErrEvidenceUnverifiable     = errors.New("app: box evidence unverifiable")
	ErrEvidenceCheckUnavailable = errors.New("app: evidence check unavailable")
	ErrInvalidDecision          = errors.New("app: invalid approval decision")
	ErrRunNotActive             = errors.New("app: agent run not active")
	ErrGmailUnavailable         = errors.New("app: gmail authorization unavailable")
	ErrGmailNoCorrespondence    = errors.New("app: no Gmail correspondence for case")

	// ErrAgentEmptyDraft marks an empty inference draft. Core terminates
	// the run with agent_empty_draft instead of letting it reclaim-loop.
	ErrAgentEmptyDraft = errors.New("app: inference returned an empty draft")
)

type Service struct {
	Providers        *providers.ProviderClient
	Notifications    *providers.NotificationClient
	Inference        *providers.InferenceClient
	Gmail            providers.GmailReader
	FetchGmail       func(ctx context.Context, tenantID, clientID, invoiceID string) (int, error)
	SyncGmail        func(ctx context.Context, tenantID string) (int, error)
	GmailSendEnabled bool
	// Delivery is the validated sender/provider binding derived from
	// host configuration; every approval-payload derivation uses it
	// so post-approval configuration drift invalidates the approval.
	Delivery domain.DeliveryBinding
	Clock    func() time.Time
	NewID    func(prefix string) string
}

// buildApprovalPayload is the single canonical derivation used at
// creation, dashboard, bind, and apply time.
func (s *Service) buildApprovalPayload(tenantID, owner string, inv domain.Invoice, client domain.Client, action, subject, body, proposalID, inReplyTo, references string) domain.ApprovalPayload {
	return domain.ApprovalPayloadFor(tenantID, owner, inv, client, action, subject, body,
		s.Delivery, domain.MessageIDFor(proposalID, s.Delivery.From), inReplyTo, references)
}

// payloadFromSendInput rebuilds the canonical payload from the
// durable flow-input snapshot (BindApproval and applyApprovalTx run
// without a Service current-config view; the svc-method validation at
// bind time enforces current-config drift).
func payloadFromSendInput(in GmailSendInput, owner, action string, inv domain.Invoice, client domain.Client) domain.ApprovalPayload {
	return domain.ApprovalPayload{
		TenantID: in.TenantID, Owner: owner, Action: action,
		Recipient: client.ContactEmail, Subject: in.Subject, Body: in.Body,
		InvoiceID: inv.ID, InvoiceNumber: inv.Number, InvoiceRevision: inv.Revision,
		From: in.From, Provider: in.Provider, Mode: in.Mode,
		ProviderVersion: in.ProviderVersion, Cc: in.Cc, Bcc: in.Bcc,
		HtmlBody: in.HtmlBody, MessageID: in.MessageID,
		InReplyTo: in.InReplyTo, References: in.References,
	}
}

// sendInputFromPayload snapshots the approved delivery intent into the
// durable flow input.
func sendInputFromPayload(tenantID string, inv domain.Invoice, proposalID, approvalID string, p domain.ApprovalPayload, digest string) GmailSendInput {
	return GmailSendInput{
		TenantID: tenantID, InvoiceID: inv.ID, ProposalID: proposalID,
		ApprovalID: approvalID, ActionID: "act_" + proposalID,
		Recipient: p.Recipient, Subject: p.Subject, Body: p.Body,
		PayloadDigest: digest, MessageID: p.MessageID,
		Owner: p.Owner, InvoiceNumber: p.InvoiceNumber, InvoiceRevision: p.InvoiceRevision,
		Action: p.Action,
		From:   p.From, Provider: p.Provider, Mode: p.Mode,
		ProviderVersion: p.ProviderVersion, Cc: p.Cc, Bcc: p.Bcc,
		HtmlBody: p.HtmlBody, InReplyTo: p.InReplyTo, References: p.References,
	}
}

func angleMessageID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") {
		return id
	}
	return "<" + id + ">"
}

// latestThreadingHeaders derives In-Reply-To/References from the
// latest case message carrying an RFC Message-ID (empty until ingest
// populates it; never fabricated).
func (s *Service) latestThreadingHeaders(ctx context.Context, q store.Queryer, tenantID, clientID, invoiceID string) (string, string) {
	msgs, err := store.ListGmailMessagesForCase(ctx, q, tenantID, clientID, invoiceID, 10)
	if err != nil {
		return "", ""
	}
	for _, m := range msgs {
		if id := angleMessageID(m.RFC822MessageID); id != "" {
			return id, id
		}
	}
	return "", ""
}

func NewService() *Service {
	return &Service{
		Clock: func() time.Time { return time.Now().UTC() },
		NewID: newRandomID,
	}
}

func newRandomID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) newID(prefix string) string {
	if s.NewID != nil {
		return s.NewID(prefix)
	}
	return newRandomID(prefix)
}

func resolveInvoice(ctx context.Context, q store.Queryer, tenantID, invoiceID string) (domain.Invoice, error) {
	if invoiceID != "" {
		return store.GetInvoice(ctx, q, tenantID, invoiceID)
	}
	return store.PrimaryInvoice(ctx, q, tenantID)
}

func (s *Service) Dashboard(ctx context.Context, q store.Queryer, tenantID, invoiceID string) (domain.DashboardState, error) {
	var out domain.DashboardState
	tenant, err := store.GetTenant(ctx, q, tenantID)
	if err != nil {
		return out, err
	}
	inv, err := resolveInvoice(ctx, q, tenantID, invoiceID)
	if err != nil {
		return out, err
	}
	client, err := store.GetClient(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return out, err
	}
	out.Tenant, out.Invoice, out.Client = tenant, inv, client

	gmailConn, gerr := store.GetGmailConnection(ctx, q, tenantID)
	if gerr != nil && !errors.Is(gerr, store.ErrNotFound) {
		return out, gerr
	}
	if gerr != nil {
		gmailConn = domain.GmailConnection{TenantID: tenantID, Status: "disconnected"}
	}
	out.GmailConnection = gmailConn
	out.DeliveryFrom = s.Delivery.From
	out.DeliveryProvider = s.Delivery.Provider
	out.DeliveryMode = s.Delivery.Mode

	run, err := store.LatestRunForInvoice(ctx, q, tenantID, inv.ID)
	if err != nil {
		return out, err
	}
	out.Run = run
	if run != nil {
		events, err := store.ListRunEvents(ctx, q, tenantID, run.ID)
		if err != nil {
			return out, err
		}
		out.Events = events
	}
	proposal, err := store.LatestProposalForInvoice(ctx, q, tenantID, inv.ID)
	if err != nil {
		return out, err
	}
	out.Proposal = proposal
	if proposal != nil {
		approval, err := store.GetApprovalByProposal(ctx, q, tenantID, proposal.ID)
		if err != nil {
			return out, err
		}
		out.Approval = approval
	}
	action, err := store.GetLatestActionForInvoice(ctx, q, tenantID, inv.ID)
	if err != nil {
		return out, err
	}
	out.Action = action
	msgs, err := store.ListGmailMessagesForCase(ctx, q, tenantID, inv.ClientID, inv.ID, 25)
	if err != nil {
		return out, err
	}
	for _, m := range msgs {
		out.DisputeMessages = append(out.DisputeMessages, m.GmailMessageRef)
	}
	unbound, err := store.ListUnboundGmailThreads(ctx, q, tenantID, 10)
	if err != nil {
		return out, err
	}
	for _, t := range unbound {
		out.UnboundThreads = append(out.UnboundThreads, domain.UnboundGmailThread{
			ThreadID: t.ThreadID, Subject: t.Subject, From: t.From, Snippet: t.Snippet,
			ReceivedAt: t.ReceivedAt, MessageCount: t.MessageCount,
		})
	}

	now := s.now()
	out.UIState = "ready"
	if inv.CollectionState == domain.CollectionPaused {
		out.UIState = "blocked"
		out.BlockedReason = "paused"
		if inv.PauseReason != "" {
			out.BlockedMessage = "Case paused: " + inv.PauseReason
		} else {
			out.BlockedMessage = "Case paused."
		}
		return out, nil
	}
	if action != nil && action.Status == domain.ActionApplied && action.ProviderRef != "" {
		// A run created after this applied send supersedes it: fall
		// through to the normal derivation (running / needs_approval /
		// blocked on the newer run) instead of locking the case in
		// completed forever. Unknown-outcome precedence below is
		// unaffected (it applies to the latest action).
		if run == nil || !run.CreatedAt.After(action.UpdatedAt) {
			out.UIState = "completed"
			return out, nil
		}
	}
	if action != nil && action.Status == domain.ActionUnknown {
		out.UIState = "blocked"
		out.BlockedReason = domain.BlockedGmailOutcomeUnknown
		out.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailOutcomeUnknown)
		return out, nil
	}
	if action != nil && action.Status == domain.ActionFailed {
		out.UIState = "blocked"
		out.BlockedReason = domain.BlockedGmailNotApplied
		out.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailNotApplied)
		return out, nil
	}
	if action != nil && (action.Status == domain.ActionPending || action.Status == "") {
		out.UIState = "running"
		return out, nil
	}
	if gmailConn.Status == "expired" || gmailConn.Status == "revoked" {
		out.UIState = "blocked"
		out.BlockedReason = domain.BlockedGmailExpired
		out.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailExpired)
		return out, nil
	}
	if run != nil && run.Status == domain.RunFailed && run.ErrorCode != "" {
		out.UIState = "blocked"
		out.BlockedReason = run.ErrorCode
		out.BlockedMessage = domain.BlockedMessage(run.ErrorCode)
		return out, nil
	}
	if proposal != nil && out.Approval != nil && out.Approval.Status == domain.ApprovalPending {
		payload := s.buildApprovalPayload(tenantID, out.Approval.Owner, inv, client,
			proposal.Action, proposal.Subject, proposal.Body, proposal.ID,
			out.Approval.InReplyTo, out.Approval.References)
		digest, derr := domain.ComputeApprovalDigest(payload)
		if derr != nil {
			return out, derr
		}
		if digest != out.Approval.PayloadDigest {
			out.UIState = "blocked"
			out.BlockedReason = domain.BlockedApprovalPayloadChanged
			out.BlockedMessage = domain.BlockedMessage(domain.BlockedApprovalPayloadChanged)
			return out, nil
		}
		if now.Before(out.Approval.ExpiresAt) {
			if !s.GmailSendEnabled {
				out.UIState = "blocked"
				out.BlockedReason = domain.BlockedGmailDecisionPending
				out.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailDecisionPending)
				return out, nil
			}
			out.UIState = "needs_approval"
			return out, nil
		}
		out.UIState = "blocked"
		out.BlockedReason = "approval_expired"
		out.BlockedMessage = "Approval expired — request a new run or approval."
		return out, nil
	}
	if run != nil && (run.Status == domain.RunQueued || run.Status == domain.RunClaimed || run.Status == domain.RunRunning) {
		out.UIState = "running"
		return out, nil
	}
	return out, nil
}

func (s *Service) RequestRun(ctx context.Context, q store.Queryer, e store.Execer, tenantID, invoiceID string) (RunRequestOutput, error) {
	inv, err := resolveInvoice(ctx, q, tenantID, invoiceID)
	if err != nil {
		return RunRequestOutput{}, err
	}
	if inv.CollectionState == domain.CollectionPaused {
		return RunRequestOutput{}, fmt.Errorf("app: case is paused")
	}
	if existing, err := store.LatestRunForInvoice(ctx, q, tenantID, inv.ID); err != nil {
		return RunRequestOutput{}, err
	} else if existing != nil && (existing.Status == domain.RunQueued || existing.Status == domain.RunClaimed || existing.Status == domain.RunRunning) {
		return RunRequestOutput{RunID: existing.ID, Status: existing.Status}, nil
	}
	id := s.newID("run_")
	if err := store.CreateAgentRun(ctx, e, tenantID, inv.ID, id); err != nil {
		return RunRequestOutput{}, err
	}
	if err := store.AddAudit(ctx, e, tenantID, "owner", "agent.run.requested", inv.ID, map[string]any{"run_id": id}); err != nil {
		return RunRequestOutput{}, err
	}
	return RunRequestOutput{RunID: id, Status: domain.RunQueued}, nil
}

// AgentContext returns bounded trusted context for a run and records the real
// gmail.retrieving step. Tenant is bound by the caller's run-scoped token.
func (s *Service) AgentContext(ctx context.Context, db store.DB, tenantID, runID string) (AgentContextOutput, error) {
	var out AgentContextOutput
	run, err := store.GetRun(ctx, db, tenantID, runID)
	if err != nil {
		return out, err
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return out, ErrRunNotActive
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepGmailRetrieving, "running", "retrieving bounded correspondence"); err != nil {
		return out, err
	}
	inv, err := store.GetInvoice(ctx, db, tenantID, run.InvoiceID)
	if err != nil {
		return out, err
	}
	client, err := store.GetClient(ctx, db, tenantID, inv.ClientID)
	if err != nil {
		return out, err
	}
	conn, cerr := store.GetGmailConnection(ctx, db, tenantID)
	if cerr != nil || conn.Status != "connected" {
		status := "disconnected"
		if cerr == nil {
			status = conn.Status
		}
		return out, fmt.Errorf("%w: mailbox connection is %s", ErrGmailUnavailable, status)
	}
	msgs, err := store.ListGmailMessagesForCase(ctx, db, tenantID, client.ID, inv.ID, 25)
	if err != nil {
		return out, err
	}
	if len(msgs) == 0 && s.FetchGmail != nil {
		if _, ferr := s.FetchGmail(ctx, tenantID, client.ID, inv.ID); ferr != nil {
			return out, fmt.Errorf("%w: %v", ErrGmailUnavailable, ferr)
		}
		msgs, err = store.ListGmailMessagesForCase(ctx, db, tenantID, client.ID, inv.ID, 25)
		if err != nil {
			return out, err
		}
	}
	if len(msgs) == 0 {
		return out, ErrGmailNoCorrespondence
	}
	out.RunID = runID
	out.Invoice = inv
	out.Client = client
	for _, m := range msgs {
		out.Messages = append(out.Messages, providers.GmailMessage{
			ID: m.ID, ThreadID: m.ThreadID, From: m.From, To: m.To,
			Subject: m.Subject, Snippet: m.Snippet, Body: m.BodyText,
			ReceivedAt: m.ReceivedAt,
		})
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepGmailRetrieving, "completed", fmt.Sprintf("%d messages", len(out.Messages))); err != nil {
		return out, err
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepCorrespondencePreflight, "running", "checking authorized client correspondence"); err != nil {
		return out, err
	}
	authorized, ok := authorizedClientSender(ctx, db, tenantID)
	if !ok {
		return out, ErrClientCorrespondenceUnmatched
	}
	eligible := eligibleClientMessages(out.Messages, authorized)
	out.DisputeFacts = deriveDisputeFacts(eligible)
	if len(out.DisputeFacts) == 0 {
		return out, ErrClientCorrespondenceUnmatched
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepCorrespondencePreflight, "completed", fmt.Sprintf("%d eligible messages", len(eligible))); err != nil {
		return out, err
	}
	return out, nil
}

// EvidenceFailure is a safe, operator-visible classification of why one
// evidence candidate (or the Pinecone query, Candidate 0) failed. Stage and
// Code are fixed enums; no provider text, URLs, or document content appear.
type EvidenceFailure struct {
	Stage     string
	Code      string
	Candidate int
	Transient bool
	// Stale marks a discarded stale-discovery candidate: its
	// pre-fetch metadata disagreed with the registered document.
	// Stale candidates are never evidence and never count as
	// permanent source failures. Always non-transient.
	Stale bool
	// RetryAfter is the provider's clamped minimum wait carried from
	// the typed provider error. Zero means no hint.
	RetryAfter time.Duration
}

// evidenceFailureError carries safe per-candidate failures while matching
// exactly one sentinel: deterministic mismatch (ErrEvidenceUnverifiable)
// or transient provider unavailability (ErrEvidenceCheckUnavailable).
type evidenceFailureError struct {
	unavailable bool
	failures    []EvidenceFailure
	// recoverable marks the strict transient-only search outcome:
	// every failure is transient, so the run may resume on a later
	// claim cycle instead of terminal-blocking. It is never set for
	// mixed/permanent outcomes or the draft-time re-verification path.
	recoverable bool
	// noEvidence marks the all-stale-discarded outcome: candidates
	// existed but every one was discarded as stale discovery, so
	// there is no evidence to verify. Matches
	// ErrNoEvidenceCandidate (terminal, fail closed).
	noEvidence bool
}

func newEvidenceFailureError(unavailable bool, failures []EvidenceFailure) error {
	return &evidenceFailureError{unavailable: unavailable, failures: failures}
}

func newRecoverableEvidenceFailureError(failures []EvidenceFailure) error {
	return &evidenceFailureError{unavailable: true, recoverable: true, failures: failures}
}

func newNoEvidenceFailureError(failures []EvidenceFailure) error {
	return &evidenceFailureError{noEvidence: true, failures: failures}
}

// Evidence transient-failure bounds per run: recovery stops after
// three CONSECUTIVE transient failures (a successful evidence
// operation resets the consecutive counter) or six total transient
// failures in the run's lifetime, whichever comes first. The
// ceiling keeps intermittent flapping bounded without letting
// sporadic infrastructure failures interleaved with successes
// exhaust a run prematurely.
const (
	MaxConsecutiveEvidenceTransientFailures = 3
	MaxEvidenceTransientFailuresPerRun      = 6
)

// EvidenceRecoverable reports whether err is a strict transient-only
// evidence-search failure the run may recover from on reclaim.
func EvidenceRecoverable(err error) bool {
	var efe *evidenceFailureError
	if errors.As(err, &efe) {
		return efe.recoverable
	}
	return false
}

// EvidenceRetryAfter returns the maximum clamped provider minimum wait
// across the typed evidence failures (0 = no hint).
func EvidenceRetryAfter(err error) time.Duration {
	var efe *evidenceFailureError
	if !errors.As(err, &efe) {
		return 0
	}
	var max time.Duration
	for _, f := range efe.failures {
		if f.Stale {
			continue
		}
		if f.RetryAfter > max {
			max = f.RetryAfter
		}
	}
	if max > 5*time.Minute {
		return 5 * time.Minute
	}
	if max < 0 {
		return 0
	}
	return max
}

func (e *evidenceFailureError) Error() string {
	return "evidence check failed: " + summarizeEvidenceFailures(e.failures)
}

func (e *evidenceFailureError) Is(target error) bool {
	if e.noEvidence {
		return target == ErrNoEvidenceCandidate
	}
	if e.unavailable {
		return target == ErrEvidenceCheckUnavailable
	}
	return target == ErrEvidenceUnverifiable
}

// EvidenceFailuresFromError extracts safe failure codes from a typed
// evidence error for persistence and logging.
func EvidenceFailuresFromError(err error) ([]EvidenceFailure, bool) {
	var efe *evidenceFailureError
	if errors.As(err, &efe) {
		return efe.failures, efe.unavailable
	}
	return nil, false
}

// SummarizeEvidenceFailures renders the bounded safe failure summary for
// persistence in run events and logs.
func SummarizeEvidenceFailures(failures []EvidenceFailure) string {
	return summarizeEvidenceFailures(failures)
}

func summarizeEvidenceFailures(failures []EvidenceFailure) string {
	n := len(failures)
	if n > 8 {
		n = 8
	}
	parts := make([]string, 0, n)
	for i := 0; i < n; i++ {
		f := failures[i]
		if f.Stale {
			parts = append(parts, fmt.Sprintf("c%d:stale/%s/%s", f.Candidate, f.Stage, f.Code))
			continue
		}
		parts = append(parts, fmt.Sprintf("c%d:%s/%s", f.Candidate, f.Stage, f.Code))
	}
	summary := strings.Join(parts, ",")
	if len(summary) > 500 {
		summary = summary[:500]
	}
	return summary
}

// classifyEvidenceErr maps a provider error to a safe enum code and whether
// it is transient (retryable provider unavailability). Raw error text is
// never propagated.
func classifyEvidenceErr(err error) (string, bool) {
	var ce *providers.ProviderCallError
	if errors.As(err, &ce) {
		switch ce.Code {
		case "box_outside_root":
			return "outside_root", false
		case "box_root_required":
			return "tenant_root_missing", false
		case "box_metadata_mismatch":
			return "metadata_mismatch", false
		case "box_extraction_failed":
			return "extraction_failed", false
		case "token_rejected", "token_replay_rejected":
			// A rejected/replayed service token is a definite
			// not-applied auth failure, never transient (mirrors
			// retryableProviderCode).
			return "provider_auth", false
		case "upstream_http_4xx":
			return "upstream_http_4xx", false
		}
		// Worker failure-class refinement (prompt19): precise classes
		// stay bounded-transient; validation failures above remain
		// permanent. Absent class (older worker) falls through to the
		// code mapping below unchanged.
		switch ce.FailureClass {
		case "malformed_response":
			return "malformed_response", true
		case "gateway_transport":
			return "gateway_transport", true
		case "transport_error":
			return "transport_error", true
		case "worker_internal":
			return "worker_internal", true
		}
		switch ce.Code {
		case "replay_unavailable":
			return "replay_unavailable", true
		case "timeout":
			return "timeout", true
		case "transport_error":
			return "transport_error", true
		case "upstream_http_429":
			return "upstream_http_429", true
		case "upstream_http_5xx", "internal_error":
			return "upstream_http_5xx", true
		case "upstream_http_4xx":
			return "upstream_http_4xx", false
		default:
			return "transport_error", true
		}
	}
	var he *providers.ProviderHTTPError
	if errors.As(err, &he) {
		switch {
		case he.Status == 429:
			return "upstream_http_429", true
		case he.Status >= 500:
			return "upstream_http_5xx", true
		case he.Status == 401 || he.Status == 403:
			return "provider_auth", true
		default:
			return "upstream_http_4xx", false
		}
	}
	var pa *providers.ProviderAuthError
	if errors.As(err, &pa) {
		return "provider_auth", true
	}
	switch {
	case errors.Is(err, providers.ErrBoxOutsideRoot):
		return "outside_root", false
	case errors.Is(err, providers.ErrBoxRootRequired):
		return "tenant_root_missing", false
	case errors.Is(err, providers.ErrBoxMetadataMismatch):
		return "metadata_mismatch", false
	case errors.Is(err, providers.ErrBoxExtractionFailed):
		return "extraction_failed", false
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		if ne.Timeout() {
			return "timeout", true
		}
		return "transport_error", true
	}
	return "transport_error", true
}

// SearchEvidence queries the Provider Worker, independently verifies every
// candidate's passage/page/section against the exact Box version and content
// hash, and creates server-issued evidence references only for verified sources.
// EvidenceLoad is the read-phase context for evidence search plus
// any already-persisted verified refs for the run (stage-skip reuse
// reads these as the durable evidence stage result).
type EvidenceLoad struct {
	Run          domain.AgentRun
	Tenant       domain.Tenant
	Invoice      domain.Invoice
	Docs         []domain.Document
	DocMap       map[string]domain.Document
	ExistingRefs []domain.EvidenceRef
}

// LoadEvidenceContext performs the short read phase (and the
// searching/running progress event). No provider calls happen here.
func (s *Service) LoadEvidenceContext(ctx context.Context, q store.DB, tenantID, runID string) (*EvidenceLoad, error) {
	run, err := store.GetRun(ctx, q, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return nil, ErrRunNotActive
	}
	tenant, err := store.GetTenant(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	inv, err := store.GetInvoice(ctx, q, tenantID, run.InvoiceID)
	if err != nil {
		return nil, err
	}
	docs, err := store.ListDocuments(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return nil, err
	}
	existing, err := store.ListEvidenceRefsForRun(ctx, q, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if err := store.AddRunEvent(ctx, q, tenantID, runID, domain.StepEvidenceSearching, "running", "searching registered evidence corpus"); err != nil {
		return nil, err
	}
	return &EvidenceLoad{
		Run: run, Tenant: tenant, Invoice: inv, Docs: docs,
		DocMap: store.DocumentMap(docs), ExistingRefs: existing,
	}, nil
}

// EvidenceOutcome carries a provider-phase result. Err reports the
// typed failure (recoverable/unavailable/no-evidence) when the
// outcome did not produce verified evidence.
type EvidenceOutcome struct {
	Verified        []domain.EvidenceRef
	Failures        []EvidenceFailure
	Candidates      int
	Reused          bool
	completedDetail string
	err             error
}

func (o *EvidenceOutcome) Err() error { return o.err }

// evidenceOutcomeErr applies the outcome algebra: stale discards are
// discovery artifacts, not failures; recovery requires at least one
// transient failure and no genuine permanent source failure.
func evidenceOutcomeErr(verified int, failures []EvidenceFailure) error {
	if verified > 0 {
		return nil
	}
	hasTransient, hasPermanent, allStale := false, false, len(failures) > 0
	for _, f := range failures {
		if f.Stale {
			continue
		}
		allStale = false
		if f.Transient {
			hasTransient = true
		} else {
			hasPermanent = true
		}
	}
	switch {
	case allStale:
		return newNoEvidenceFailureError(failures)
	case hasPermanent:
		return newEvidenceFailureError(false, failures)
	case hasTransient:
		return newRecoverableEvidenceFailureError(failures)
	default:
		return newEvidenceFailureError(false, failures)
	}
}

func evidenceCompletedDetail(verified int, failures []EvidenceFailure) string {
	detail := fmt.Sprintf("%d verified", verified)
	var stale []EvidenceFailure
	for _, f := range failures {
		if f.Stale {
			stale = append(stale, f)
		}
	}
	if len(stale) > 0 {
		detail = fmt.Sprintf("%d verified (%d stale discarded: %s)", verified, len(stale), summarizeEvidenceFailures(stale))
	}
	return detail
}

type evidenceProgress func(step, status, detail string)

func progressf(progress evidenceProgress, step, status, detail string) {
	if progress != nil {
		progress(step, status, detail)
	}
}

// boxPhase verifies candidates against Box (deduped per document
// version) with no database access. Returns passing candidate
// indexes, the built refs, and per-candidate failures.
func (s *Service) boxPhase(ctx context.Context, load *EvidenceLoad, candidates []providers.PineconeCandidate) ([]int, []domain.EvidenceRef, []EvidenceFailure) {
	boxCache := map[boxFetchKey]boxFetchResult{}
	fetch := func(ctx context.Context, tenant, tenantRootID string, doc domain.Document) (providers.BoxVerifyResponse, error) {
		key := boxFetchKey{fileID: doc.BoxFileID, versionID: doc.BoxVersionID, hash: doc.ContentHash}
		if r, ok := boxCache[key]; ok {
			return r.resp, r.err
		}
		resp, ferr := s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
			TenantID: tenant, TenantRootID: tenantRootID,
			BoxFileID: doc.BoxFileID, BoxVersionID: doc.BoxVersionID,
		})
		boxCache[key] = boxFetchResult{resp: resp, err: ferr}
		return resp, ferr
	}
	var passIdx []int
	var verified []domain.EvidenceRef
	var failures []EvidenceFailure
	for i, cand := range candidates {
		ref, failure, verr := s.verifyCandidateForRun(ctx, load.Tenant.ID, load.Tenant.BoxRootID, load.DocMap, cand, fetch)
		if verr != nil {
			// verifyCandidateForRun no longer returns store errors;
			// treat any residual error as a permanent validation
			// failure for this candidate (fail closed).
			failures = append(failures, EvidenceFailure{Stage: "box_validation", Code: "verify_error", Candidate: i + 1})
			continue
		}
		if failure != nil {
			failure.Candidate = i + 1
			failures = append(failures, *failure)
			continue
		}
		passIdx = append(passIdx, i)
		verified = append(verified, ref)
	}
	return passIdx, verified, failures
}

// RunEvidenceProviders performs the Pinecone query and Box
// verification phase with NO database access. Progress events are
// reported through the callback (callers persist them in short
// transactions). Results are returned unpersisted for
// PersistEvidenceOutcome.
func (s *Service) RunEvidenceProviders(ctx context.Context, load *EvidenceLoad, query string, progress evidenceProgress) *EvidenceOutcome {
	if strings.TrimSpace(query) == "" {
		query = "governing payment terms disputed invoice rate"
	}
	out := &EvidenceOutcome{}
	if s.Providers == nil {
		out.err = fmt.Errorf("%w: provider worker unavailable", ErrNoEvidenceCandidate)
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	res, err := s.Providers.PineconeQuery(ctx, providers.PineconeQueryRequest{
		TenantID: load.Tenant.ID, Query: query, TopK: 4,
	})
	if err != nil {
		code, transient := classifyEvidenceErr(err)
		failure := EvidenceFailure{
			Stage: "pinecone_query", Code: code, Candidate: 0, Transient: transient,
			RetryAfter: providers.RetryAfterFromErr(err),
		}
		out.Failures = []EvidenceFailure{failure}
		if transient {
			out.err = newRecoverableEvidenceFailureError(out.Failures)
		} else {
			out.err = newEvidenceFailureError(true, out.Failures)
		}
		return out
	}
	out.Candidates = len(res.Candidates)
	if len(res.Candidates) == 0 {
		out.err = ErrNoEvidenceCandidate
		return out
	}
	progressf(progress, domain.StepEvidenceSearching, "completed", fmt.Sprintf("%d candidates", len(res.Candidates)))
	progressf(progress, domain.StepEvidenceVerifying, "running", "verifying candidates against Box")
	_, verified, failures := s.boxPhase(ctx, load, res.Candidates)
	out.Verified = verified
	out.Failures = failures
	out.completedDetail = evidenceCompletedDetail(len(verified), failures)
	out.err = evidenceOutcomeErr(len(verified), failures)
	return out
}

// ReverifyEvidenceRefs re-verifies already-persisted refs against
// authoritative Box content (stage-skip reuse): no Pinecone query,
// no reinsertion on success. The returned Verified holds the
// ORIGINAL persisted refs that still verify.
func (s *Service) ReverifyEvidenceRefs(ctx context.Context, load *EvidenceLoad, progress evidenceProgress) *EvidenceOutcome {
	out := &EvidenceOutcome{Reused: true, Candidates: len(load.ExistingRefs)}
	if s.Providers == nil {
		out.err = fmt.Errorf("%w: provider worker unavailable", ErrNoEvidenceCandidate)
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	candidates := make([]providers.PineconeCandidate, 0, len(load.ExistingRefs))
	for _, ref := range load.ExistingRefs {
		candidates = append(candidates, providers.PineconeCandidate{
			DocumentID: ref.DocumentID, BoxFileID: ref.BoxFileID, BoxVersionID: ref.BoxVersionID,
			ContentHash: ref.ContentHash, Page: ref.Page, Section: ref.Section, Text: ref.Passage,
		})
	}
	progressf(progress, domain.StepEvidenceVerifying, "running", "re-verifying persisted evidence against Box")
	passIdx, _, failures := s.boxPhase(ctx, load, candidates)
	for _, i := range passIdx {
		out.Verified = append(out.Verified, load.ExistingRefs[i])
	}
	out.Failures = failures
	out.completedDetail = evidenceCompletedDetail(len(out.Verified), failures)
	out.err = evidenceOutcomeErr(len(out.Verified), failures)
	return out
}

// PersistEvidenceOutcome commits a successful outcome in a short
// write transaction: verified refs (unless reused) plus the
// verifying/completed event.
func (s *Service) PersistEvidenceOutcome(ctx context.Context, e store.DB, load *EvidenceLoad, outcome *EvidenceOutcome) error {
	if !outcome.Reused {
		for _, ref := range outcome.Verified {
			if err := store.InsertEvidenceRefForRun(ctx, e, ref, load.Run.ID); err != nil {
				return err
			}
		}
	}
	return store.AddRunEvent(ctx, e, load.Tenant.ID, load.Run.ID, domain.StepEvidenceVerifying, "completed", outcome.completedDetail)
}

// SearchEvidence is the compatibility single-handle wrapper: load,
// providers, persist over one caller transaction. Production host
// orchestration uses the split phases so provider calls never run
// inside a tenant transaction.
func (s *Service) SearchEvidence(ctx context.Context, db store.DB, tenantID, runID, query string) ([]domain.EvidenceRef, error) {
	load, err := s.LoadEvidenceContext(ctx, db, tenantID, runID)
	if err != nil {
		return nil, err
	}
	progress := func(step, status, detail string) {
		_ = store.AddRunEvent(ctx, db, tenantID, runID, step, status, detail)
	}
	outcome := s.RunEvidenceProviders(ctx, load, query, progress)
	if outcome.Err() != nil {
		return nil, outcome.Err()
	}
	if err := s.PersistEvidenceOutcome(ctx, db, load, outcome); err != nil {
		return nil, err
	}
	return outcome.Verified, nil
}

func (s *Service) verifyCandidate(ctx context.Context, db store.DB, tenantID, tenantRoot string, docs map[string]domain.Document, cand providers.PineconeCandidate) (domain.EvidenceRef, bool, error) {
	ref, failure, err := s.verifyCandidateForRun(ctx, tenantID, tenantRoot, docs, cand, func(ctx context.Context, tenant, root string, doc domain.Document) (providers.BoxVerifyResponse, error) {
		return s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
			TenantID: tenant, TenantRootID: root,
			BoxFileID: doc.BoxFileID, BoxVersionID: doc.BoxVersionID,
		})
	})
	if err != nil {
		return domain.EvidenceRef{}, false, err
	}
	return ref, failure == nil, nil
}

// boxFetchKey identifies one registered Box document version for the
// per-search fetch dedup cache; the hash is the registered content
// hash already validated against the candidate before fetching.
type boxFetchKey struct {
	fileID    string
	versionID string
	hash      string
}

type boxFetchResult struct {
	resp providers.BoxVerifyResponse
	err  error
}

type boxFetchFunc func(ctx context.Context, tenantID, tenantRootID string, doc domain.Document) (providers.BoxVerifyResponse, error)

// validateFetchedBox applies the shared post-fetch source checks
// (file/version identity, content hash, verified extraction) and
// returns the safe failure code, or "" when the fetched Box response
// satisfies the registered document.
func validateFetchedBox(doc domain.Document, box providers.BoxVerifyResponse) string {
	if box.FileID != doc.BoxFileID || box.VersionID != doc.BoxVersionID {
		return "version_mismatch"
	}
	if box.SHA256 != doc.ContentHash {
		return "hash_mismatch"
	}
	if !box.Verified || len(box.PageTexts) == 0 {
		return "box_validation_failed"
	}
	return ""
}

// ValidateFetchedBoxResponse exposes the shared post-fetch source
// checks to the deployment canary so it verifies exactly what
// evidence verification verifies.
func ValidateFetchedBoxResponse(doc domain.Document, box providers.BoxVerifyResponse) string {
	return validateFetchedBox(doc, box)
}

// verifyCandidateForRun returns a nil failure only for a verified
// candidate. Every rejection carries a safe stage/code classification;
// the caller assigns the candidate ordinal. The Box fetch is injected
// so SearchEvidence can deduplicate fetches per registered document
// within one invocation without weakening per-candidate validation.
func (s *Service) verifyCandidateForRun(ctx context.Context, tenantID, tenantRoot string, docs map[string]domain.Document, cand providers.PineconeCandidate, fetch boxFetchFunc) (domain.EvidenceRef, *EvidenceFailure, error) {
	fail := func(stage, code string, transient bool) (domain.EvidenceRef, *EvidenceFailure, error) {
		return domain.EvidenceRef{}, &EvidenceFailure{Stage: stage, Code: code, Transient: transient}, nil
	}
	// failStale discards a pre-fetch candidate whose metadata disagrees
	// with the registered document: a stale discovery artifact, not a
	// source-verification failure (prompt19 ruling 2). The candidate
	// is never fetched and never becomes evidence.
	failStale := func(stage, code string) (domain.EvidenceRef, *EvidenceFailure, error) {
		return domain.EvidenceRef{}, &EvidenceFailure{Stage: stage, Code: code, Stale: true}, nil
	}
	if tenantRoot == "" {
		return fail("box_validation", "tenant_root_missing", false)
	}
	doc, ok := docs[cand.DocumentID]
	if !ok || doc.TenantID != tenantID || !doc.Verified {
		return failStale("box_validation", "document_unregistered")
	}
	if cand.BoxFileID != doc.BoxFileID || cand.BoxVersionID != doc.BoxVersionID {
		return failStale("box_validation", "version_mismatch")
	}
	if cand.ContentHash == "" || cand.ContentHash != doc.ContentHash {
		return failStale("box_validation", "hash_mismatch")
	}
	if cand.Page < 1 || strings.TrimSpace(cand.Text) == "" || strings.TrimSpace(cand.Section) == "" {
		return fail("passage_validation", "missing_metadata", false)
	}
	box, berr := fetch(ctx, tenantID, tenantRoot, doc)
	if berr != nil {
		code, transient := classifyEvidenceErr(berr)
		return domain.EvidenceRef{}, &EvidenceFailure{
			Stage: "box_fetch", Code: code, Transient: transient,
			RetryAfter: providers.RetryAfterFromErr(berr),
		}, nil
	}
	if code := validateFetchedBox(doc, box); code != "" {
		return fail("box_validation", code, false)
	}
	if err := pdftext.VerifyPassage(box.PageTexts, cand.Page, cand.Section, cand.Text); err != nil {
		return fail("passage_validation", "passage_mismatch", false)
	}
	ref := domain.EvidenceRef{
		ID:           s.newID("ev_"),
		TenantID:     tenantID,
		DocumentID:   doc.ID,
		BoxFileID:    box.FileID,
		BoxVersionID: box.VersionID,
		ContentHash:  box.SHA256,
		Page:         cand.Page,
		Section:      cand.Section,
		Passage:      strings.TrimSpace(cand.Text),
		Verified:     true,
		Reason:       fmt.Sprintf("passage/page/section verified against Box %s@%s content hash", box.FileID, box.VersionID),
	}
	// Insertion is deferred to the persist phase (short write tx);
	// verification itself performs no database writes.
	return ref, nil, nil
}

// ResolveEvidenceForRun resolves server-issued evidence IDs for one run and
// re-verifies them against the exact registered Box source/version/hash and
// page/section. Caller-supplied passages or Verified flags are never accepted.
func (s *Service) ResolveEvidenceForRun(ctx context.Context, q store.Queryer, tenantID, runID string, ids []string) ([]domain.EvidenceRef, error) {
	if len(ids) == 0 {
		return nil, domain.ErrUnverifiedEvidence
	}
	run, err := store.GetRun(ctx, q, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return nil, ErrRunNotActive
	}
	tenant, err := store.GetTenant(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	inv, err := store.GetInvoice(ctx, q, tenantID, run.InvoiceID)
	if err != nil {
		return nil, err
	}
	docs, err := store.ListDocuments(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return nil, err
	}
	docMap := store.DocumentMap(docs)
	refs, err := store.GetEvidenceRefsForRun(ctx, q, tenantID, runID, ids)
	if err != nil {
		return nil, err
	}
	if len(refs) != len(ids) {
		return nil, fmt.Errorf("%w: unknown, foreign, or wrong-run evidence reference", domain.ErrUnverifiedEvidence)
	}
	byID := make(map[string]domain.EvidenceRef, len(refs))
	for _, ref := range refs {
		byID[ref.ID] = ref
	}
	out := make([]domain.EvidenceRef, 0, len(ids))
	for _, id := range ids {
		ref, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%w: missing evidence reference", domain.ErrUnverifiedEvidence)
		}
		doc, ok := docMap[ref.DocumentID]
		if !ok || doc.TenantID != tenantID || !doc.Verified || ref.TenantID != tenantID || !ref.Verified ||
			doc.BoxFileID != ref.BoxFileID || doc.BoxVersionID != ref.BoxVersionID ||
			doc.ContentHash == "" || doc.ContentHash != ref.ContentHash {
			return nil, fmt.Errorf("%w: evidence registry mismatch", domain.ErrUnverifiedEvidence)
		}
		if s.Providers == nil {
			return nil, ErrEvidenceUnverifiable
		}
		box, berr := s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
			TenantID: tenantID, TenantRootID: tenant.BoxRootID,
			BoxFileID: doc.BoxFileID, BoxVersionID: doc.BoxVersionID,
		})
		if berr != nil {
			code, transient := classifyEvidenceErr(berr)
			if transient {
				idx := 0
				for i, candidateID := range ids {
					if candidateID == id {
						idx = i + 1
						break
					}
				}
				return nil, newEvidenceFailureError(true, []EvidenceFailure{{
					Stage: "box_fetch", Code: code, Candidate: idx, Transient: true,
					RetryAfter: providers.RetryAfterFromErr(berr),
				}})
			}
			return nil, fmt.Errorf("%w: %s", ErrEvidenceUnverifiable, code)
		}
		if !box.Verified || box.FileID != doc.BoxFileID ||
			box.VersionID != doc.BoxVersionID || box.SHA256 != doc.ContentHash ||
			len(box.PageTexts) == 0 {
			return nil, ErrEvidenceUnverifiable
		}
		if err := pdftext.VerifyPassage(box.PageTexts, ref.Page, ref.Section, ref.Passage); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrEvidenceUnverifiable, err)
		}
		out = append(out, ref)
	}
	return out, nil
}

// ErrProposalRace marks a lost concurrent-insert race on the per-run
// proposal uniqueness constraint. The transaction is aborted; the
// caller retries and resolves via the recorded-proposal read-back.
var ErrProposalRace = errors.New("app: proposal persistence race")

// ProposalStageError tags a submission failure with the stage that
// produced it, for sanitized diagnostics (stage + SQLSTATE/constraint
// only — never payloads). errors.Is/As still reach the underlying
// typed errors.
type ProposalStageError struct {
	Stage string
	Err   error
}

func (e *ProposalStageError) Error() string {
	return "proposal stage=" + e.Stage + ": " + e.Err.Error()
}
func (e *ProposalStageError) Unwrap() error { return e.Err }

func wrapProposalStage(stage string, err error) error {
	if err == nil {
		return nil
	}
	return &ProposalStageError{Stage: stage, Err: err}
}

// ProposalStageOf extracts the recorded submission stage, if any.
func ProposalStageOf(err error) string {
	var se *ProposalStageError
	if errors.As(err, &se) {
		return se.Stage
	}
	return ""
}

func isProposalUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "chase_proposals_run_idx"
}

func evidenceIDSetEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, id := range a {
		set[id] = true
	}
	for _, id := range b {
		if !set[id] {
			return false
		}
	}
	return true
}

// canonicalProposalMatches reports whether an existing persisted
// proposal is the same logical submission as the incoming one.
func canonicalProposalMatches(existing domain.Proposal, subject, body, action string, baseRevision int64, invoiceID string, evidenceIDs []string) bool {
	if existing.Subject != subject || existing.Body != body || existing.Action != action ||
		existing.BaseRevision != baseRevision || existing.InvoiceID != invoiceID {
		return false
	}
	existingIDs := make([]string, 0, len(existing.EvidenceRefs))
	for _, ref := range existing.EvidenceRefs {
		existingIDs = append(existingIDs, ref.ID)
	}
	return evidenceIDSetEqual(existingIDs, evidenceIDs)
}

// CanonicalPreparedMatches reports whether a persisted proposal is
// the canonical same logical submission as a prepared one.
func CanonicalPreparedMatches(existing domain.Proposal, prep *PreparedProposal) bool {
	if prep == nil {
		return false
	}
	return canonicalProposalMatches(existing, prep.Proposal.Subject, prep.Proposal.Body,
		prep.Proposal.Action, prep.Proposal.BaseRevision, prep.Proposal.InvoiceID,
		evidenceIDsOf(prep.Proposal.EvidenceRefs))
}

// recordedProposalOutput builds the submit output for an already
// persisted proposal (read-after-ambiguous recovery).
func (s *Service) recordedProposalOutput(ctx context.Context, q store.Queryer, tenantID, runID string) (ProposalSubmitOutput, bool, error) {
	var zero ProposalSubmitOutput
	existing, err := store.GetProposalByRun(ctx, q, tenantID, runID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return zero, false, nil
		}
		return zero, false, err
	}
	approval, aerr := store.GetApprovalByProposal(ctx, q, tenantID, existing.ID)
	if aerr != nil {
		return zero, false, aerr
	}
	out := ProposalSubmitOutput{
		ProposalID: existing.ID, PayloadDigest: existing.Digest,
		ShortDigest: domain.ShortDigest(existing.Digest), AlreadyRecorded: true,
	}
	if approval != nil {
		out.ApprovalID = approval.ID
		out.ExecRef = approval.FlowExecRef
		if inv2, ierr := store.GetInvoice(ctx, q, tenantID, existing.InvoiceID); ierr == nil {
			if client2, cerr := store.GetClient(ctx, q, tenantID, inv2.ClientID); cerr == nil {
				payload := s.buildApprovalPayload(tenantID, approval.Owner, inv2, client2,
					existing.Action, existing.Subject, existing.Body, existing.ID,
					approval.InReplyTo, approval.References)
				out.SendInput = sendInputFromPayload(tenantID, inv2, existing.ID, approval.ID, payload, existing.Digest)
			}
		}
	}
	return out, true, nil
}

// RecordedProposalOutput exposes recordedProposalOutput to the host
// orchestrator for read-after-ambiguous recovery.
func (s *Service) RecordedProposalOutput(ctx context.Context, q store.Queryer, tenantID, runID string) (ProposalSubmitOutput, bool, error) {
	return s.recordedProposalOutput(ctx, q, tenantID, runID)
}

// PrepareProposal validates a submission and performs the external
// Box re-verification WITHOUT holding a write transaction (q is used
// for short reads only). If this run already has a persisted
// proposal, it returns PreparedProposal{ExistingID: ...} after a
// canonical-payload check; a conflicting payload fails closed.
func (s *Service) PrepareProposal(ctx context.Context, q store.Queryer, tenantID, runID string, p domain.AgentProposal) (*PreparedProposal, error) {
	existing, err := store.GetProposalByRun(ctx, q, tenantID, runID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, wrapProposalStage("existing_proposal", err)
	}
	if err == nil {
		ids := make([]string, 0, len(p.EvidenceRefs))
		for _, r := range p.EvidenceRefs {
			ids = append(ids, r.ID)
		}
		if !canonicalProposalMatches(existing, p.Subject, p.Body, p.Action, p.BaseRevision, p.InvoiceRef, ids) {
			return nil, wrapProposalStage("existing_proposal", fmt.Errorf("%w: existing proposal payload differs", domain.ErrInvalidProposal))
		}
		return &PreparedProposal{ExistingID: existing.ID}, nil
	}
	run, err := store.GetRun(ctx, q, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == domain.RunCompleted {
		return nil, ErrRunNotActive
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return nil, ErrRunNotActive
	}
	if err := store.AddRunEvent(ctx, q, tenantID, runID, domain.StepProposalDrafting, "running", "validating evidence-backed proposal"); err != nil {
		return nil, err
	}
	tenant, err := store.GetTenant(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	inv, err := store.GetInvoice(ctx, q, tenantID, run.InvoiceID)
	if err != nil {
		return nil, err
	}
	client, err := store.GetClient(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return nil, err
	}
	if p.RunRef != runID || p.InvoiceRef != inv.ID {
		return nil, domain.ErrInvalidProposal
	}
	docs, err := store.ListDocuments(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return nil, err
	}
	docMap := store.DocumentMap(docs)
	ids := make([]string, 0, len(p.EvidenceRefs))
	seenIDs := map[string]bool{}
	for _, supplied := range p.EvidenceRefs {
		if supplied.ID == "" || seenIDs[supplied.ID] {
			return nil, domain.ErrInvalidProposal
		}
		seenIDs[supplied.ID] = true
		ids = append(ids, supplied.ID)
	}
	serverRefs, err := s.ResolveEvidenceForRun(ctx, q, tenantID, runID, ids)
	if err != nil {
		return nil, wrapProposalStage("resolve_evidence", err)
	}
	if len(ids) == 0 || len(serverRefs) != len(ids) {
		return nil, wrapProposalStage("resolve_evidence", fmt.Errorf("%w: unknown or foreign evidence reference", domain.ErrUnverifiedEvidence))
	}
	byID := make(map[string]domain.EvidenceRef, len(serverRefs))
	for _, ref := range serverRefs {
		byID[ref.ID] = ref
	}
	p.EvidenceRefs = make([]domain.EvidenceRef, 0, len(ids))
	for _, id := range ids {
		p.EvidenceRefs = append(p.EvidenceRefs, byID[id])
	}
	facts, err := s.correspondenceFactsForCase(ctx, q, tenantID, inv.ClientID, inv.ID)
	if err != nil {
		return nil, wrapProposalStage("correspondence_facts", err)
	}
	p.DisputeFacts = facts
	if err := domain.ValidateProposal(p, tenantID, inv, docMap); err != nil {
		return nil, err
	}
	sows, err := store.ListGoverningSOWs(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return nil, wrapProposalStage("governing_sow", err)
	}
	sow, err := domain.ResolveGoverningSOW(tenantID, inv.ClientID, inv.DueDate, sows)
	if err != nil {
		return nil, wrapProposalStage("governing_sow", err)
	}
	sowDoc, ok := docMap[sow.DocumentID]
	if !ok || sowDoc.BoxFileID != sow.BoxFileID || sowDoc.BoxVersionID != sow.BoxVersionID || sowDoc.ContentHash == "" {
		return nil, wrapProposalStage("governing_sow", ErrEvidenceUnverifiable)
	}
	if s.Providers == nil {
		return nil, wrapProposalStage("box_verify", ErrEvidenceUnverifiable)
	}
	box, berr := s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
		TenantID: tenantID, TenantRootID: tenant.BoxRootID,
		BoxFileID: sowDoc.BoxFileID, BoxVersionID: sowDoc.BoxVersionID,
	})
	if berr != nil || !box.Verified || box.FileID != sowDoc.BoxFileID ||
		box.VersionID != sowDoc.BoxVersionID || box.SHA256 != sowDoc.ContentHash {
		return nil, wrapProposalStage("box_verify", ErrEvidenceUnverifiable)
	}
	proposalID := s.newID("prop_")
	inReplyTo, references := s.latestThreadingHeaders(ctx, q, tenantID, client.ID, inv.ID)
	payload := s.buildApprovalPayload(tenantID, tenant.OwnerEmail, inv, client,
		p.Action, p.Subject, p.Body, proposalID, inReplyTo, references)
	digest, err := domain.ComputeApprovalDigest(payload)
	if err != nil {
		return nil, err
	}
	now := s.now()
	return &PreparedProposal{
		Proposal: domain.Proposal{
			ID: proposalID, TenantID: tenantID, RunID: runID, InvoiceID: inv.ID,
			BaseRevision: p.BaseRevision, ClientEmail: client.ContactEmail,
			Subject: p.Subject, Body: p.Body, Action: p.Action,
			Facts: p.DisputeFacts, EvidenceRefs: p.EvidenceRefs,
			Explanation: p.Explanation, Limitations: p.Limitations,
			Digest: digest, Status: domain.ProposalPending, CreatedAt: now,
		},
		Payload: payload, OwnerEmail: tenant.OwnerEmail,
		InvoiceRevision: inv.Revision,
		SowDocumentID:   sow.DocumentID, SowBoxVersionID: sow.BoxVersionID, SowContentHash: sowDoc.ContentHash,
	}, nil
}

// PersistProposal commits a prepared proposal in one short write
// transaction, revalidating run state, invoice revision, and the SOW
// document version/hash first (TOCTOU fail-closed). A concurrent
// winner surfaces as ErrProposalRace (23505); the caller retries and
// resolves via the recorded-proposal read-back.
func (s *Service) PersistProposal(ctx context.Context, db store.DB, tenantID, runID string, prep *PreparedProposal) (ProposalSubmitOutput, error) {
	var zero ProposalSubmitOutput
	if prep == nil {
		return zero, wrapProposalStage("persist_proposal", domain.ErrInvalidProposal)
	}
	if prep.ExistingID != "" {
		out, found, err := s.recordedProposalOutput(ctx, db, tenantID, runID)
		if err != nil {
			return zero, wrapProposalStage("existing_proposal", err)
		}
		if !found {
			return zero, wrapProposalStage("existing_proposal", ErrRunNotActive)
		}
		return out, nil
	}
	run, err := store.GetRun(ctx, db, tenantID, runID)
	if err != nil {
		return zero, wrapProposalStage("revalidate", err)
	}
	if run.Status == domain.RunCompleted {
		existing, gerr := store.GetProposalByRun(ctx, db, tenantID, runID)
		if gerr != nil {
			if errors.Is(gerr, store.ErrNotFound) {
				return zero, wrapProposalStage("revalidate", ErrRunNotActive)
			}
			return zero, wrapProposalStage("revalidate", gerr)
		}
		if !canonicalProposalMatches(existing, prep.Proposal.Subject, prep.Proposal.Body, prep.Proposal.Action, prep.Proposal.BaseRevision, prep.Proposal.InvoiceID, evidenceIDsOf(prep.Proposal.EvidenceRefs)) {
			return zero, wrapProposalStage("existing_proposal", fmt.Errorf("%w: existing proposal payload differs", domain.ErrInvalidProposal))
		}
		out, _, rerr := s.recordedProposalOutput(ctx, db, tenantID, runID)
		if rerr != nil {
			return zero, wrapProposalStage("existing_proposal", rerr)
		}
		return out, nil
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return zero, wrapProposalStage("revalidate", ErrRunNotActive)
	}
	existing, err := store.GetProposalByRun(ctx, db, tenantID, runID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return zero, wrapProposalStage("revalidate", err)
	}
	if err == nil {
		if !canonicalProposalMatches(existing, prep.Proposal.Subject, prep.Proposal.Body, prep.Proposal.Action, prep.Proposal.BaseRevision, prep.Proposal.InvoiceID, evidenceIDsOf(prep.Proposal.EvidenceRefs)) {
			return zero, wrapProposalStage("existing_proposal", fmt.Errorf("%w: existing proposal payload differs", domain.ErrInvalidProposal))
		}
		out, _, rerr := s.recordedProposalOutput(ctx, db, tenantID, runID)
		if rerr != nil {
			return zero, wrapProposalStage("existing_proposal", rerr)
		}
		return out, nil
	}
	inv, err := store.GetInvoice(ctx, db, tenantID, run.InvoiceID)
	if err != nil {
		return zero, wrapProposalStage("revalidate", err)
	}
	if inv.Revision != prep.InvoiceRevision {
		return zero, wrapProposalStage("revalidate", fmt.Errorf("%w: invoice revision changed during preparation", domain.ErrInvalidProposal))
	}
	docs, err := store.ListDocuments(ctx, db, tenantID, inv.ClientID)
	if err != nil {
		return zero, wrapProposalStage("revalidate", err)
	}
	sowDoc, ok := store.DocumentMap(docs)[prep.SowDocumentID]
	if !ok || sowDoc.BoxVersionID != prep.SowBoxVersionID || sowDoc.ContentHash != prep.SowContentHash {
		return zero, wrapProposalStage("revalidate", ErrEvidenceUnverifiable)
	}
	proposal := prep.Proposal
	if err := store.InsertProposal(ctx, db, proposal); err != nil {
		if isProposalUniqueViolation(err) {
			return zero, wrapProposalStage("persist_proposal", ErrProposalRace)
		}
		return zero, wrapProposalStage("persist_proposal", err)
	}
	now := s.now()
	approval, err := domain.NewApproval(tenantID, prep.OwnerEmail, proposal.ID, prep.Payload, now)
	if err != nil {
		return zero, wrapProposalStage("persist_approval", err)
	}
	approval.ID = s.newID("appr_")
	if err := store.InsertApproval(ctx, db, approval); err != nil {
		return zero, wrapProposalStage("persist_approval", err)
	}
	n, err := store.SetRunStatus(ctx, db, tenantID, runID, domain.RunCompleted)
	if err != nil {
		return zero, wrapProposalStage("run_complete", err)
	}
	if n != 1 {
		return zero, wrapProposalStage("run_complete", ErrRunNotActive)
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepProposalDrafting, "completed", "proposal ready for exact-payload approval"); err != nil {
		return zero, wrapProposalStage("run_complete", err)
	}
	if err := store.AddAudit(ctx, db, tenantID, "chase-core", "proposal.created", proposal.ID, map[string]any{
		"approval_id": approval.ID, "payload_digest": proposal.Digest,
	}); err != nil {
		return zero, wrapProposalStage("audit", err)
	}
	return ProposalSubmitOutput{
		ProposalID: proposal.ID, ApprovalID: approval.ID,
		PayloadDigest: proposal.Digest, ShortDigest: domain.ShortDigest(proposal.Digest),
		SendInput: sendInputFromPayload(tenantID, inv, proposal.ID, approval.ID, prep.Payload, proposal.Digest),
	}, nil
}

func evidenceIDsOf(refs []domain.EvidenceRef) []string {
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.ID)
	}
	return ids
}

// SubmitProposal is the compatibility wrapper combining Prepare and
// Persist over caller-provided query/exec handles. Production host
// orchestration uses the split form so external verification never
// runs inside the persistence transaction.
func (s *Service) SubmitProposal(ctx context.Context, q store.Queryer, e store.Execer,
	tenantID, runID string, p domain.AgentProposal,
) (ProposalSubmitOutput, error) {
	prep, err := s.PrepareProposal(ctx, q, tenantID, runID, p)
	if err != nil {
		return ProposalSubmitOutput{}, err
	}
	if prep.ExistingID != "" {
		out, found, rerr := s.recordedProposalOutput(ctx, q, tenantID, runID)
		if rerr != nil {
			return ProposalSubmitOutput{}, rerr
		}
		if !found {
			return ProposalSubmitOutput{}, ErrRunNotActive
		}
		return out, nil
	}
	db, ok := e.(store.DB)
	if !ok {
		return ProposalSubmitOutput{}, fmt.Errorf("proposal persist requires combined DB handle")
	}
	return s.PersistProposal(ctx, db, tenantID, runID, prep)
}

// BindGmailThread records a trusted one-time Owner confirmation linking a
// stored Gmail thread to one tenant invoice. It is idempotent for the same
// case and refuses to silently move a thread already bound to another case.
func (s *Service) BindGmailThread(ctx context.Context, db store.DB, tenantID, principal, threadID, invoiceID string) (GmailBindThreadOutput, error) {
	var zero GmailBindThreadOutput
	threadID = strings.TrimSpace(threadID)
	invoiceID = strings.TrimSpace(invoiceID)
	if threadID == "" || invoiceID == "" {
		return zero, fmt.Errorf("thread_id and invoice_id are required")
	}
	inv, err := store.GetInvoice(ctx, db, tenantID, invoiceID)
	if err != nil {
		return zero, err
	}
	n, err := store.GmailThreadMessageCount(ctx, db, tenantID, threadID)
	if err != nil {
		return zero, err
	}
	if n == 0 {
		return zero, fmt.Errorf("%w: Gmail thread not found", store.ErrNotFound)
	}
	existing, err := store.GetGmailThreadBinding(ctx, db, tenantID, threadID)
	if err != nil {
		return zero, err
	}
	if existing != nil && (existing.ClientID != inv.ClientID || existing.InvoiceID != inv.ID) {
		return zero, fmt.Errorf("Gmail thread is already linked to another case")
	}
	now := s.now()
	b := store.GmailThreadBinding{
		TenantID: tenantID, ThreadID: threadID, ClientID: inv.ClientID, InvoiceID: inv.ID,
		BindingSource: "owner_confirmed", ConfirmedBy: principal, ConfirmedAt: &now,
	}
	if existing != nil && existing.BindingSource == "config" {
		b.BindingSource = existing.BindingSource
		b.ConfirmedBy = existing.ConfirmedBy
		b.ConfirmedAt = existing.ConfirmedAt
	}
	if err := store.BindGmailThread(ctx, db, b); err != nil {
		return zero, err
	}
	if err := store.AddAudit(ctx, db, tenantID, principal, "gmail.thread_bound", threadID,
		map[string]any{"client_id": inv.ClientID, "invoice_id": inv.ID}); err != nil {
		return zero, err
	}
	return GmailBindThreadOutput{ThreadID: threadID, InvoiceID: inv.ID, ClientID: inv.ClientID}, nil
}

// ApplyApprovalForWriter applies the exact-payload approval transition through
// the single hardened transaction implementation.
func (s *Service) ApplyApprovalForWriter(ctx context.Context, db store.DB, in GmailSendInput) error {
	_, err := applyApprovalTx(ctx, db, in)
	return err
}

// RecordEmailResult records a complete provider result and receipt through the
// single hardened transaction implementation.
func (s *Service) RecordEmailResult(ctx context.Context, db store.DB, in GmailSendInput, resp providers.EmailDeliveryResponse) error {
	_, err := recordEmailResultTx(ctx, db, in, resp)
	return err
}

func (s *Service) Escalate(ctx context.Context, db store.DB, tenantID, invoiceID, reason string) (domain.Invoice, error) {
	var zero domain.Invoice
	if strings.TrimSpace(reason) == "" {
		return zero, domain.ErrEscalationReasonRequired
	}
	inv, err := resolveInvoice(ctx, db, tenantID, invoiceID)
	if err != nil {
		return zero, err
	}
	n, err := store.PauseInvoice(ctx, db, tenantID, inv.ID, strings.TrimSpace(reason))
	if err != nil {
		return zero, err
	}
	if n != 1 {
		return zero, store.ErrNotFound
	}
	prop, perr := store.LatestProposalForInvoice(ctx, db, tenantID, inv.ID)
	if perr != nil {
		return zero, perr
	}
	if prop != nil {
		n, err := db.Exec(ctx, `UPDATE chase_proposals SET status = $1 WHERE tenant_id = $2 AND id = $3 AND status = $1`,
			domain.ProposalEscalated, tenantID, prop.ID)
		if err != nil || n != 1 {
			return zero, fmt.Errorf("escalation proposal update failed (rows=%d err=%v)", n, err)
		}
		appr, aerr := store.GetApprovalByProposal(ctx, db, tenantID, prop.ID)
		if aerr != nil {
			return zero, aerr
		}
		if appr != nil && appr.Status == domain.ApprovalPending {
			n, err := db.Exec(ctx, `UPDATE chase_approvals SET status = $1 WHERE tenant_id = $2 AND id = $3 AND status = 'pending'`,
				domain.ApprovalRejected, tenantID, appr.ID)
			if err != nil || n != 1 {
				return zero, fmt.Errorf("escalation approval update failed (rows=%d err=%v)", n, err)
			}
		}
	}
	if err := store.AddAudit(ctx, db, tenantID, "owner", "case.escalated", inv.ID, map[string]any{"reason": reason}); err != nil {
		return zero, err
	}
	return store.GetInvoice(ctx, db, tenantID, inv.ID)
}

func (s *Service) StripeCheckout(ctx context.Context, tenantID, clientEmail, plan string) (StripeCheckoutOutput, error) {
	if s.Providers == nil {
		return StripeCheckoutOutput{}, fmt.Errorf("provider worker unavailable")
	}
	out, err := s.Providers.StripeCheckout(ctx, providers.StripeCheckoutRequest{
		TenantID: tenantID, ClientEmail: clientEmail, Plan: plan,
	})
	if err != nil {
		return StripeCheckoutOutput{}, err
	}
	return StripeCheckoutOutput{SessionID: out.SessionID, URL: out.URL}, nil
}
