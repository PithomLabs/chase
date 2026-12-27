package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

var (
	ErrNoEvidenceCandidate  = errors.New("app: no pinecone candidate")
	ErrEvidenceUnverifiable = errors.New("app: box evidence unverifiable")
	ErrInvalidDecision      = errors.New("app: invalid approval decision")
	ErrRunNotActive         = errors.New("app: agent run not active")
)

type Service struct {
	Providers     *providers.ProviderClient
	Notifications *providers.NotificationClient
	Inference     *providers.InferenceClient
	Gmail         providers.GmailReader
	Clock         func() time.Time
	NewID         func(prefix string) string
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
	msgs, err := store.ListGmailMessages(ctx, q, tenantID, 25)
	if err != nil {
		return out, err
	}
	for _, m := range msgs {
		out.DisputeMessages = append(out.DisputeMessages, m.GmailMessageRef)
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
		out.UIState = "completed"
		return out, nil
	}
	if action != nil && action.Status == domain.ActionUnknown {
		out.UIState = "blocked"
		out.BlockedReason = domain.BlockedGmailOutcomeUnknown
		out.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailOutcomeUnknown)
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
		payload := domain.ApprovalPayloadFor(tenantID, out.Approval.Owner, inv, client,
			proposal.Action, proposal.Subject, proposal.Body)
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
	msgs, err := store.ListGmailMessages(ctx, db, tenantID, 25)
	if err != nil {
		return out, err
	}
	if len(msgs) == 0 && s.Gmail != nil {
		live, gerr := s.Gmail.ListRecent(ctx, "", 25)
		if gerr != nil {
			store.FailRun(ctx, db, tenantID, runID, domain.BlockedGmailExpired)
			return out, fmt.Errorf("gmail correspondence unavailable: %w", gerr)
		}
		msgs = make([]store.GmailMessageFull, 0, len(live))
		for _, m := range live {
			msgs = append(msgs, store.GmailMessageFull{GmailMessageRef: domain.GmailMessageRef{
				ID: m.ID, ThreadID: m.ThreadID, From: m.From, To: m.To,
				Subject: m.Subject, Snippet: m.Snippet, ReceivedAt: m.ReceivedAt,
			}, BodyText: m.Body})
		}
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
	return out, nil
}

// SearchEvidence performs the real provider query through the Provider Worker,
// verifies each candidate against Box, and fails closed when nothing is usable.
func (s *Service) SearchEvidence(ctx context.Context, db store.DB, tenantID, runID, query string) ([]domain.EvidenceRef, error) {
	if strings.TrimSpace(query) == "" {
		query = "governing payment terms disputed invoice rate"
	}
	run, err := store.GetRun(ctx, db, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return nil, ErrRunNotActive
	}
	tenant, err := store.GetTenant(ctx, db, tenantID)
	if err != nil {
		return nil, err
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceSearching, "running", "searching registered evidence corpus"); err != nil {
		return nil, err
	}
	if s.Providers == nil {
		store.FailRun(ctx, db, tenantID, runID, domain.BlockedPineconeNoCandidate)
		return nil, fmt.Errorf("%w: provider worker unavailable", ErrNoEvidenceCandidate)
	}
	ns := tenant.PineconeNS
	if ns == "" {
		ns = tenantID
	}
	res, err := s.Providers.PineconeQuery(ctx, providers.PineconeQueryRequest{
		TenantID: tenantID, Namespace: ns, Query: query, TopK: 4,
	})
	if err != nil {
		store.FailRun(ctx, db, tenantID, runID, domain.BlockedPineconeNoCandidate)
		store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceSearching, "blocked", err.Error())
		return nil, fmt.Errorf("%w: %v", ErrNoEvidenceCandidate, err)
	}
	if len(res.Candidates) == 0 {
		store.FailRun(ctx, db, tenantID, runID, domain.BlockedPineconeNoCandidate)
		store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceSearching, "blocked", "no candidates")
		return nil, ErrNoEvidenceCandidate
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceSearching, "completed", fmt.Sprintf("%d candidates", len(res.Candidates))); err != nil {
		return nil, err
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceVerifying, "running", "verifying candidates against Box"); err != nil {
		return nil, err
	}
	var verified []domain.EvidenceRef
	for i, cand := range res.Candidates {
		box, berr := s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
			TenantID: tenantID, BoxFileID: cand.BoxFileID, BoxVersionID: cand.BoxVersionID,
		})
		if berr != nil || !box.Verified || box.FileID != cand.BoxFileID || box.VersionID != cand.BoxVersionID {
			continue
		}
		if cand.ContentHash != "" && box.SHA256 != cand.ContentHash {
			continue
		}
		verified = append(verified, domain.EvidenceRef{
			ID:           fmt.Sprintf("ev_%s_%d", runID, i+1),
			TenantID:     tenantID,
			DocumentID:   cand.DocumentID,
			BoxFileID:    cand.BoxFileID,
			BoxVersionID: cand.BoxVersionID,
			ContentHash:  box.SHA256,
			Page:         cand.Page,
			Section:      cand.Section,
			Passage:      cand.Text,
			Verified:     true,
			Reason:       "Pinecone candidate verified against Box file/version content",
		})
	}
	if len(verified) == 0 {
		store.FailRun(ctx, db, tenantID, runID, domain.BlockedBoxUnverifiable)
		store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceVerifying, "blocked", "no Box-verifiable evidence")
		return nil, ErrEvidenceUnverifiable
	}
	if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepEvidenceVerifying, "completed", fmt.Sprintf("%d verified", len(verified))); err != nil {
		return nil, err
	}
	return verified, nil
}

func (s *Service) SubmitProposal(ctx context.Context, q store.Queryer, e store.Execer,
	tenantID, runID string, p domain.AgentProposal,
) (ProposalSubmitOutput, error) {
	var zero ProposalSubmitOutput
	run, err := store.GetRun(ctx, q, tenantID, runID)
	if err != nil {
		return zero, err
	}
	if run.Status == domain.RunCompleted {
		if existing, gerr := store.GetProposalByRun(ctx, q, tenantID, runID); gerr == nil {
			approval, aerr := store.GetApprovalByProposal(ctx, q, tenantID, existing.ID)
			if aerr != nil {
				return zero, aerr
			}
			out := ProposalSubmitOutput{
				ProposalID: existing.ID, PayloadDigest: existing.Digest,
				ShortDigest: domain.ShortDigest(existing.Digest), AlreadyRecorded: true,
			}
			if approval != nil {
				out.ApprovalID = approval.ID
				out.ExecRef = approval.FlowExecRef
				out.SendInput = GmailSendInput{
					TenantID: tenantID, InvoiceID: existing.InvoiceID,
					ProposalID: existing.ID, ApprovalID: approval.ID,
					ActionID: "act_" + existing.ID, Recipient: existing.ClientEmail,
					Subject: existing.Subject, Body: existing.Body,
					PayloadDigest: existing.Digest, MessageID: "act_" + existing.ID + "@chase.local",
				}
			}
			return out, nil
		}
		return zero, ErrRunNotActive
	}
	if run.Status != domain.RunClaimed && run.Status != domain.RunRunning {
		return zero, ErrRunNotActive
	}
	if err := store.AddRunEvent(ctx, q, tenantID, runID, domain.StepProposalDrafting, "running", "validating evidence-backed proposal"); err != nil {
		return zero, err
	}
	tenant, err := store.GetTenant(ctx, q, tenantID)
	if err != nil {
		return zero, err
	}
	inv, err := store.GetInvoice(ctx, q, tenantID, run.InvoiceID)
	if err != nil {
		return zero, err
	}
	client, err := store.GetClient(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return zero, err
	}
	if p.RunRef != runID || p.InvoiceRef != inv.ID {
		return zero, domain.ErrInvalidProposal
	}
	docs, err := store.ListDocuments(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return zero, err
	}
	if err := domain.ValidateProposal(p, tenantID, inv, store.DocumentMap(docs)); err != nil {
		return zero, err
	}
	sows, err := store.ListGoverningSOWs(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return zero, err
	}
	sow, err := domain.ResolveGoverningSOW(tenantID, inv.ClientID, inv.DueDate, sows)
	if err != nil {
		code := domain.BlockedGoverningSOWAmbiguous
		if errors.Is(err, domain.ErrUnverifiedEvidence) {
			code = domain.BlockedBoxUnverifiable
		}
		_, _ = store.FailRun(ctx, e, tenantID, runID, code)
		return zero, err
	}
	if s.Providers != nil {
		box, berr := s.Providers.BoxVerify(ctx, providers.BoxVerifyRequest{
			TenantID: tenantID, BoxFileID: sow.BoxFileID, BoxVersionID: sow.BoxVersionID,
		})
		if berr != nil || !box.Verified {
			_, _ = store.FailRun(ctx, e, tenantID, runID, domain.BlockedBoxUnverifiable)
			return zero, ErrEvidenceUnverifiable
		}
	}
	payload := domain.ApprovalPayloadFor(tenantID, tenant.OwnerEmail, inv, client,
		p.Action, p.Subject, p.Body)
	digest, err := domain.ComputeApprovalDigest(payload)
	if err != nil {
		return zero, err
	}
	now := s.now()
	proposalID := s.newID("prop_")
	proposal := domain.Proposal{
		ID: proposalID, TenantID: tenantID, RunID: runID, InvoiceID: inv.ID,
		BaseRevision: p.BaseRevision, ClientEmail: client.ContactEmail,
		Subject: p.Subject, Body: p.Body, Action: p.Action,
		Facts: p.DisputeFacts, EvidenceRefs: p.EvidenceRefs,
		Explanation: p.Explanation, Limitations: p.Limitations,
		Digest: digest, Status: domain.ProposalPending, CreatedAt: now,
	}
	if err := store.InsertProposal(ctx, e, proposal); err != nil {
		return zero, err
	}
	approval, err := domain.NewApproval(tenantID, tenant.OwnerEmail, proposalID, payload, now)
	if err != nil {
		return zero, err
	}
	approval.ID = s.newID("appr_")
	if err := store.InsertApproval(ctx, e, approval); err != nil {
		return zero, err
	}
	if _, err := store.SetRunStatus(ctx, e, tenantID, runID, domain.RunCompleted); err != nil {
		return zero, err
	}
	if err := store.AddRunEvent(ctx, q, tenantID, runID, domain.StepProposalDrafting, "completed", "proposal ready for exact-payload approval"); err != nil {
		return zero, err
	}
	if err := store.AddAudit(ctx, e, tenantID, "chase-core", "proposal.created", proposalID, map[string]any{
		"approval_id": approval.ID, "payload_digest": digest,
	}); err != nil {
		return zero, err
	}
	actionID := "act_" + proposalID
	return ProposalSubmitOutput{
		ProposalID: proposalID, ApprovalID: approval.ID,
		PayloadDigest: digest, ShortDigest: domain.ShortDigest(digest),
		SendInput: GmailSendInput{
			TenantID: tenantID, InvoiceID: inv.ID, ProposalID: proposalID,
			ApprovalID: approval.ID, ActionID: actionID,
			Recipient: client.ContactEmail, Subject: p.Subject, Body: p.Body,
			PayloadDigest: digest, MessageID: actionID + "@chase.local",
		},
	}, nil
}

// ApplyApprovalForWriter resolves the bound proposal/approval and applies the
// exact-payload checks inside the approval transaction.
func (s *Service) ApplyApprovalForWriter(ctx context.Context, db store.DB, in GmailSendInput) error {
	approval, err := store.GetApproval(ctx, db, in.TenantID, in.ApprovalID)
	if err != nil {
		return err
	}
	if approval == nil {
		return store.ErrNotFound
	}
	if in.PayloadDigest != approval.PayloadDigest {
		return domain.ErrApprovalPayloadChanged
	}
	var proposal domain.Proposal
	var facts, ev []byte
	if err := db.QueryRow(ctx, `SELECT `+proposalColsSQL+` FROM chase_proposals WHERE tenant_id=$1 AND id=$2`,
		in.TenantID, approval.ProposalID).Scan(
		&proposal.ID, &proposal.TenantID, &proposal.RunID, &proposal.InvoiceID,
		&proposal.BaseRevision, &proposal.ClientEmail, &proposal.Subject, &proposal.Body,
		&proposal.Action, &facts, &ev, &proposal.Explanation,
		&proposal.Limitations, &proposal.Digest, &proposal.Status, &proposal.CreatedAt); err != nil {
		return err
	}
	inv, err := store.GetInvoice(ctx, db, in.TenantID, in.InvoiceID)
	if err != nil {
		return err
	}
	client, err := store.GetClient(ctx, db, in.TenantID, inv.ClientID)
	if err != nil {
		return err
	}
	payload := domain.ApprovalPayloadFor(in.TenantID, approval.Owner, inv, client,
		proposal.Action, proposal.Subject, proposal.Body)
	if err := domain.ValidateApprovalForSend(*approval, payload, s.now()); err != nil {
		return err
	}
	if payload.Recipient != in.Recipient || payload.Subject != in.Subject || payload.Body != in.Body {
		return domain.ErrApprovalPayloadChanged
	}
	n, err := store.ConsumeApproval(ctx, db, in.TenantID, in.ApprovalID)
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrApprovalConsumed
	}
	if err := store.SetProposalStatus(ctx, db, in.TenantID, proposal.ID, domain.ProposalApproved); err != nil {
		return err
	}
	if err := store.InsertExternalAction(ctx, db, domain.ExternalAction{
		ID: in.ActionID, TenantID: in.TenantID, ApprovalID: in.ApprovalID,
		Provider: "gmail", Status: domain.ActionPending,
	}); err != nil {
		return err
	}
	return store.AddAudit(ctx, db, in.TenantID, approval.Owner, "approval.applied", in.ApprovalID, map[string]any{
		"proposal_id": proposal.ID, "payload_digest": approval.PayloadDigest,
	})
}

const proposalColsSQL = `id, tenant_id, run_id, invoice_id, base_revision, client_email,
subject, body, action, facts_json, evidence_json, explanation, limitations, digest, status, created_at`

// RecordGmailResult records an actual provider result and receipt.
func (s *Service) RecordGmailResult(ctx context.Context, db store.DB, in GmailSendInput, resp providers.GmailSendResponse) error {
	if err := store.UpdateExternalAction(ctx, db, in.TenantID, in.ActionID,
		domain.ActionApplied, resp.ProviderMessageID, resp.ThreadID, "gmail:applied"); err != nil {
		return err
	}
	raw, _ := json.Marshal(resp)
	if err := store.InsertSendReceipt(ctx, db, "rcpt_"+in.ActionID, in.TenantID,
		resp.EffectID, resp.ProviderMessageID, resp.ThreadID, raw); err != nil {
		return err
	}
	return store.AddAudit(ctx, db, in.TenantID, "chase-core", "gmail.sent", in.ActionID, map[string]any{
		"provider_message_id": resp.ProviderMessageID, "thread_id": resp.ThreadID,
	})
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
	if prop, err := store.LatestProposalForInvoice(ctx, db, tenantID, inv.ID); err == nil && prop != nil {
		_ = store.SetProposalStatus(ctx, db, tenantID, prop.ID, domain.ProposalEscalated)
		if appr, aerr := store.GetApprovalByProposal(ctx, db, tenantID, prop.ID); aerr == nil && appr != nil && appr.Status == domain.ApprovalPending {
			_ = store.SetApprovalStatus(ctx, db, tenantID, appr.ID, domain.ApprovalRejected)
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
