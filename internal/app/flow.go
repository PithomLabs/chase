package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PithomLabs/miniapp-studio/flowtranslate"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

var gmailSendCap = sdk.CapabilityRef{ID: providers.CapabilityGmailSend}

func registerApprovalFlow(s *sdk.App) (sdk.Spec[GmailSendInput], sdk.AsyncOperationRef[GmailSendInput]) {
	spec := sdk.Spec[GmailSendInput]{
		Permission: PermGmailSend,
		LogicalKey: func(in GmailSendInput) string { return "gmail-send:" + in.InvoiceID },
		Uses:       []sdk.CapabilityRef{gmailSendCap},
		Version:    1,
	}
	ref := sdk.Flow[GmailSendInput, GmailSendOutput](s, OpGmailSendFlow, spec,
		sdk.WithSignals(ApprovalSignalName), chaseApprovalFlowHandler)
	return spec, ref
}

// ApprovalSignal declares the exact-payload human approval consumed by the
// durable Flow. The approval path uses Flow + TxApproval, never a Class A
// command.
var ApprovalSignal = sdk.Approval[GmailSendInput, ApprovalDecision, ApprovalView](
	ApprovalSignalName,
	sdk.RequirePermission(PermApprovalDecide),
	sdk.Expires(24*time.Hour),
	sdk.BindTo(BindApproval),
)

func BindApproval(r sdk.ApprovalReader, in GmailSendInput) (sdk.ApprovalSubject[ApprovalView], error) {
	ctx := context.Background()
	q := store.FromSDKRead(r.DB())
	approval, err := store.GetApproval(ctx, q, in.TenantID, in.ApprovalID)
	if err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	if approval == nil {
		return sdk.ApprovalSubject[ApprovalView]{}, store.ErrNotFound
	}
	proposal, err := store.GetProposal(ctx, q, in.TenantID, approval.ProposalID)
	if err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	inv, err := store.GetInvoice(ctx, q, in.TenantID, proposal.InvoiceID)
	if err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	client, err := store.GetClient(ctx, q, in.TenantID, inv.ClientID)
	if err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	payload := domain.ApprovalPayloadFor(in.TenantID, approval.Owner, inv, client,
		proposal.Action, proposal.Subject, proposal.Body)
	if err := domain.ValidateApprovalForSend(*approval, payload, r.Now()); err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	view := ApprovalView{
		ApprovalID: approval.ID, InvoiceID: inv.ID, InvoiceNumber: inv.Number,
		Recipient: payload.Recipient, Subject: payload.Subject, Body: payload.Body,
		PayloadDigest: approval.PayloadDigest, ExpiresAt: approval.ExpiresAt.Format(time.RFC3339),
	}
	return sdk.ApprovalSubject[ApprovalView]{
		ID: approval.ID, Revision: uint64(approval.InvoiceRevision), View: view,
		Lock: sdk.ApprovalSubjectRef{Table: "chase_approvals", Key: map[string]any{"id": approval.ID}},
	}, nil
}

// chaseApprovalFlowHandler is the durable approval/send lifecycle. It is kept
// in the flowtranslate straight-line subset: Wait -> TxApproval -> Effect -> Tx.
func chaseApprovalFlowHandler(ctx sdk.Run, in GmailSendInput) (GmailSendOutput, error) {
	sig, err := sdk.Wait(ctx, "await_approval", sdk.Signal[ApprovalDecision]{Name: "chase.send.approval"})
	if err != nil {
		return GmailSendOutput{}, err
	}
	_ = sig

	applied, err := sdk.TxApprovalAs(ctx, "apply_approval", "chase.send.approval", func(w sdk.Writer) (string, error) {
		if _, err := w.DB().Exec(w.Context(), `UPDATE chase_approvals
SET status = 'approved', consumed_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'pending'
  AND consumed_at IS NULL AND payload_digest = $3`,
			in.TenantID, in.ApprovalID, in.PayloadDigest); err != nil {
			return "", err
		}
		if _, err := w.DB().Exec(w.Context(), `UPDATE chase_proposals
SET status = 'approved' WHERE tenant_id = $1 AND id = $2`,
			in.TenantID, in.ProposalID); err != nil {
			return "", err
		}
		if _, err := w.DB().Exec(w.Context(), `INSERT INTO chase_external_actions
(id, tenant_id, approval_id, effect_id, provider, status)
VALUES ($1, $2, $3, '', 'gmail', 'pending') ON CONFLICT (id) DO NOTHING`,
			in.ActionID, in.TenantID, in.ApprovalID); err != nil {
			return "", err
		}
		return in.ActionID, nil
	})
	if err != nil {
		return GmailSendOutput{}, err
	}
	_ = applied

	sendReq := providers.GmailSendRequest{
		TenantID: in.TenantID, InvoiceID: in.InvoiceID, ApprovalID: in.ApprovalID,
		ProposalID: in.ProposalID, Recipient: in.Recipient, Subject: in.Subject,
		Body: in.Body, PayloadDigest: in.PayloadDigest, MessageID: in.MessageID,
	}
	resAny, err := sdk.Effect(ctx, "send_gmail", gmailSendCap, sendReq)
	if err != nil {
		return GmailSendOutput{}, err
	}
	rawResp, err := json.Marshal(resAny)
	if err != nil {
		return GmailSendOutput{}, err
	}
	var resp providers.GmailSendResponse
	if err := json.Unmarshal(rawResp, &resp); err != nil {
		return GmailSendOutput{}, err
	}

	out, err := sdk.TxAs(ctx, "record_send_result", func(w sdk.Writer) (GmailSendOutput, error) {
		if _, err := w.DB().Exec(w.Context(), `UPDATE chase_external_actions
SET status = 'applied', provider_ref = $1, thread_id = $2, effect_id = $3,
    evidence = 'gmail:applied', updated_at = now()
WHERE tenant_id = $4 AND id = $5`,
			resp.ProviderMessageID, resp.ThreadID, resp.EffectID, in.TenantID, in.ActionID); err != nil {
			return GmailSendOutput{}, err
		}
		if _, err := w.DB().Exec(w.Context(), `INSERT INTO chase_send_receipts
(id, tenant_id, effect_id, provider_message_id, thread_id)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
			"rcpt_"+in.ActionID, in.TenantID, resp.EffectID,
			resp.ProviderMessageID, resp.ThreadID); err != nil {
			return GmailSendOutput{}, err
		}
		return GmailSendOutput{
			Status: "applied", ProviderMessageID: resp.ProviderMessageID,
			ThreadID: resp.ThreadID, ActionID: in.ActionID, EffectID: resp.EffectID,
		}, nil
	})
	if err != nil {
		return GmailSendOutput{}, err
	}
	return out, nil
}

func chaseFlowManifest() flowtranslate.Manifest {
	sites := []flowtranslate.Site{
		{Name: "await_approval", Verb: "Wait", Signal: ApprovalSignalName},
		{Name: "apply_approval", Verb: "Tx", Approval: ApprovalSignalName},
		{Name: "send_gmail", Verb: "Effect", Cap: providers.CapabilityGmailSend},
		{Name: "record_send_result", Verb: "Tx"},
	}
	m := flowtranslate.Manifest{
		Flow: OpGmailSendFlow, Handler: "chaseApprovalFlowHandler",
		Sites: sites, Subset: flowtranslate.SubsetVersion,
	}
	m.Fingerprint = flowtranslate.FingerprintOf(m.Flow, m.Handler, m.Sites)
	return m
}

// GmailSendDeclaration is the provider-neutral declaration for approved Gmail sends.
func GmailSendDeclaration() sdk.CapabilityDeclaration {
	return sdk.CapabilityDeclaration{
		Name:         providers.CapabilityGmailSend,
		Kind:         sdk.CapabilityMutatingEffect,
		RequestType:  sdk.SchemaID("chase.providers.GmailSendRequest"),
		ResponseType: sdk.SchemaID("chase.providers.GmailSendResponse"),
		Limits: sdk.Limits{
			Scope:          "chase.gmail.send",
			MaxConcurrency: sdk.CountLimit{State: sdk.LimitFinite, Value: 1},
			Rate:           sdk.RateLimit{State: sdk.LimitFinite, Requests: 10, PerNanos: int64(time.Minute)},
		},
		Idempotency: sdk.ProviderIdempotency{
			Mode:      sdk.NoProviderIdempotency,
			Retention: sdk.IdempotencyRetention{Kind: sdk.RetentionNotApplicable},
		},
	}
}
