package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/PithomLabs/miniapp-studio/flowtranslate"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

var gmailSendCap = sdk.CapabilityRef{ID: providers.CapabilityEmailDelivery}

func registerApprovalFlow(s *sdk.App) (sdk.Spec[GmailSendInput], sdk.AsyncOperationRef[GmailSendInput]) {
	spec := sdk.Spec[GmailSendInput]{
		Permission: PermGmailSend,
		LogicalKey: func(in GmailSendInput) string { return "gmail-send:" + in.InvoiceID },
		Uses:       []sdk.CapabilityRef{gmailSendCap},
		Version:    2,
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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
	payload := payloadFromSendInput(in, approval.Owner, proposal.Action, inv, client)
	if err := domain.ValidateApprovalForSend(*approval, payload, r.Now()); err != nil {
		return sdk.ApprovalSubject[ApprovalView]{}, err
	}
	view := ApprovalView{
		ApprovalID: approval.ID, InvoiceID: inv.ID, InvoiceNumber: inv.Number,
		Recipient: payload.Recipient, Subject: payload.Subject, Body: payload.Body,
		PayloadDigest: approval.PayloadDigest, ExpiresAt: approval.ExpiresAt.Format(time.RFC3339),
		From: payload.From, Provider: payload.Provider, Mode: payload.Mode,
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
		return applyApprovalTx(w.Context(), store.FromSDKWrite(w.DB()), in)
	})
	if err != nil {
		return GmailSendOutput{}, err
	}
	if applied != in.ActionID {
		return GmailSendOutput{}, fmt.Errorf("applied action mismatch: %q != %q", applied, in.ActionID)
	}

	sendReq := providers.EmailDeliveryRequest{
		TenantID: in.TenantID, Owner: in.Owner, ProposalID: in.ProposalID,
		ApprovalID: in.ApprovalID, ActionID: in.ActionID, Action: in.Action,
		InvoiceID: in.InvoiceID, InvoiceNumber: in.InvoiceNumber,
		InvoiceRevision: in.InvoiceRevision,
		From:            in.From, Provider: in.Provider, Mode: in.Mode,
		ProviderVersion: in.ProviderVersion,
		To:              in.Recipient, Cc: in.Cc, Bcc: in.Bcc,
		Subject: in.Subject, TextBody: in.Body, HtmlBody: in.HtmlBody,
		MessageID: in.MessageID, InReplyTo: in.InReplyTo, References: in.References,
		PayloadDigest:  in.PayloadDigest,
		IdempotencyKey: providers.IdempotencyKeyFor(in.ActionID, in.PayloadDigest),
	}
	resAny, err := sdk.Effect(ctx, "send_email", gmailSendCap, sendReq)
	if err != nil {
		return GmailSendOutput{}, err
	}
	rawResp, err := json.Marshal(resAny)
	if err != nil {
		return GmailSendOutput{}, err
	}
	var resp providers.EmailDeliveryResponse
	if err := json.Unmarshal(rawResp, &resp); err != nil {
		return GmailSendOutput{}, err
	}

	out, err := sdk.TxAs(ctx, "record_send_result", func(w sdk.Writer) (GmailSendOutput, error) {
		return recordEmailResultTx(w.Context(), store.FromSDKWrite(w.DB()), in, resp)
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
		{Name: "send_email", Verb: "Effect", Cap: providers.CapabilityEmailDelivery},
		{Name: "record_send_result", Verb: "Tx"},
	}
	m := flowtranslate.Manifest{
		Flow: OpGmailSendFlow, Handler: "chaseApprovalFlowHandler",
		Sites: sites, Subset: flowtranslate.SubsetVersion,
	}
	m.Fingerprint = flowtranslate.FingerprintOf(m.Flow, m.Handler, m.Sites)
	return m
}

// EmailDeliveryDeclaration is the provider-neutral declaration for
// approved email sends. Idempotency truth comes from the selected
// adapter: Resend honors the effect-derived key for 24 hours;
// other (future) adapters declare their own window here.
func EmailDeliveryDeclaration(mode string) sdk.CapabilityDeclaration {
	idem := sdk.ProviderIdempotency{
		Mode:      sdk.NoProviderIdempotency,
		Retention: sdk.IdempotencyRetention{Kind: sdk.RetentionNotApplicable},
	}
	if mode == "resend" {
		idem = sdk.ProviderIdempotency{
			Mode:  sdk.ProviderHonorsEffectID,
			Scope: "chase.emaildelivery.resend",
			Retention: sdk.IdempotencyRetention{
				Kind:   sdk.RetentionFinite,
				Window: int64(24 * time.Hour),
			},
		}
	}
	return sdk.CapabilityDeclaration{
		Name:         providers.CapabilityEmailDelivery,
		Kind:         sdk.CapabilityMutatingEffect,
		RequestType:  sdk.SchemaID("chase.providers.EmailDeliveryRequest"),
		ResponseType: sdk.SchemaID("chase.providers.EmailDeliveryResponse"),
		Limits: sdk.Limits{
			Scope:          "chase.email.send",
			MaxConcurrency: sdk.CountLimit{State: sdk.LimitFinite, Value: 1},
			Rate:           sdk.RateLimit{State: sdk.LimitFinite, Requests: 10, PerNanos: int64(time.Minute)},
		},
		Idempotency: idem,
	}
}
