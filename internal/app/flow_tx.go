package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// applyApprovalTx is the one implementation of the approval-applying business
// transaction. It re-reads and re-validates the exact payload, consumes the
// single-use approval, marks the proposal approved, creates the pending
// external action, and audits the change.
func applyApprovalTx(ctx context.Context, db store.DB, in GmailSendInput) (string, error) {
	approval, err := store.GetApproval(ctx, db, in.TenantID, in.ApprovalID)
	if err != nil {
		return "", err
	}
	if approval == nil {
		return "", store.ErrNotFound
	}
	proposal, err := store.GetProposal(ctx, db, in.TenantID, approval.ProposalID)
	if err != nil {
		return "", err
	}
	inv, err := store.GetInvoice(ctx, db, in.TenantID, proposal.InvoiceID)
	if err != nil {
		return "", err
	}
	client, err := store.GetClient(ctx, db, in.TenantID, inv.ClientID)
	if err != nil {
		return "", err
	}
	payload := payloadFromSendInput(in, approval.Owner, proposal.Action, inv, client)
	if err := domain.ValidateApprovalForSend(*approval, payload, time.Now().UTC()); err != nil {
		return "", err
	}
	if payload.Recipient != in.Recipient || payload.Subject != in.Subject || payload.Body != in.Body {
		return "", domain.ErrApprovalPayloadChanged
	}
	rows, err := db.Exec(ctx, `UPDATE chase_approvals
SET status = 'approved', consumed_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'pending'
  AND consumed_at IS NULL AND payload_digest = $3`,
		in.TenantID, in.ApprovalID, approval.PayloadDigest)
	if err != nil {
		return "", err
	}
	if rows != 1 {
		return "", domain.ErrApprovalConsumed
	}
	rows, err = db.Exec(ctx, `UPDATE chase_proposals
SET status = 'approved'
WHERE tenant_id = $1 AND id = $2 AND status = 'pending'`,
		in.TenantID, proposal.ID)
	if err != nil {
		return "", err
	}
	if rows != 1 {
		return "", fmt.Errorf("proposal state transition refused (approved row already changed)")
	}
	rows, err = db.Exec(ctx, `INSERT INTO chase_external_actions
(id, tenant_id, approval_id, effect_id, provider, status, rfc822_message_id)
VALUES ($1, $2, $3, '', $4, 'pending', $5)
ON CONFLICT (id) DO NOTHING`, in.ActionID, in.TenantID, in.ApprovalID, in.Provider, in.MessageID)
	if err != nil {
		return "", err
	}
	if rows == 0 {
		var existingApproval string
		if err := db.QueryRow(ctx, `SELECT approval_id FROM chase_external_actions
WHERE tenant_id = $1 AND id = $2`, in.TenantID, in.ActionID).Scan(&existingApproval); err != nil {
			if err == pgx.ErrNoRows {
				return "", fmt.Errorf("external action insert conflicted with no visible row")
			}
			return "", err
		}
		if existingApproval != in.ApprovalID {
			return "", fmt.Errorf("external action id belongs to another approval")
		}
	}
	if err := store.AddAudit(ctx, db, in.TenantID, approval.Owner, "approval.applied", in.ApprovalID,
		map[string]any{"proposal_id": proposal.ID, "payload_digest": approval.PayloadDigest}); err != nil {
		return "", err
	}
	return in.ActionID, nil
}

// recordEmailResultTx validates the complete provider result and persists the
// applied receipt. Provider-aware gate: provider message ID + effect ID +
// the approved RFC Message-ID are required; the provider-native thread ID
// is optional metadata (legacy Gmail only) and never conflated with the
// RFC Message-ID.
func recordEmailResultTx(ctx context.Context, db store.DB, in GmailSendInput, resp providers.EmailDeliveryResponse) (GmailSendOutput, error) {
	if resp.Outcome != providers.EmailApplied || resp.ProviderMessageID == "" || resp.EffectID == "" || in.MessageID == "" {
		return GmailSendOutput{}, fmt.Errorf("incomplete email success result (provider_message_id/effect_id/message_id required)")
	}
	messageID := resp.MessageID
	if messageID == "" {
		messageID = in.MessageID
	}
	rows, err := db.Exec(ctx, `UPDATE chase_external_actions
SET status = 'applied', provider_ref = $1, thread_id = $2, effect_id = $3,
    rfc822_message_id = $7, evidence = 'email:applied', updated_at = now()
WHERE tenant_id = $4 AND id = $5
  AND (status IN ('pending','applied') OR (status = 'unknown' AND $6::boolean))`,
		resp.ProviderMessageID, resp.ProviderThreadID, resp.EffectID, in.TenantID, in.ActionID, resp.Reconciled, messageID)
	if err != nil {
		return GmailSendOutput{}, err
	}
	if rows != 1 {
		return GmailSendOutput{}, fmt.Errorf("external action not found or not pending for receipt")
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return GmailSendOutput{}, err
	}
	rows, err = db.Exec(ctx, `INSERT INTO chase_send_receipts
(id, tenant_id, effect_id, provider_message_id, thread_id, raw_evidence)
VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (id) DO NOTHING`,
		"rcpt_"+in.ActionID, in.TenantID, resp.EffectID,
		resp.ProviderMessageID, resp.ProviderThreadID, raw)
	if err != nil {
		return GmailSendOutput{}, err
	}
	if rows == 0 {
		var pid, tid, eid string
		if err := db.QueryRow(ctx, `SELECT provider_message_id, thread_id, effect_id
FROM chase_send_receipts WHERE tenant_id = $1 AND id = $2`, in.TenantID, "rcpt_"+in.ActionID).Scan(&pid, &tid, &eid); err != nil {
			return GmailSendOutput{}, fmt.Errorf("existing send receipt unreadable: %w", err)
		}
		if pid != resp.ProviderMessageID || tid != resp.ProviderThreadID || eid != resp.EffectID {
			return GmailSendOutput{}, fmt.Errorf("existing send receipt conflicts with provider result")
		}
	}
	if err := store.AddAudit(ctx, db, in.TenantID, "chase-core", "gmail.sent", in.ActionID,
		map[string]any{"provider": resp.Provider, "provider_message_id": resp.ProviderMessageID, "message_id": messageID}); err != nil {
		return GmailSendOutput{}, err
	}
	return GmailSendOutput{
		Status: "applied", ProviderMessageID: resp.ProviderMessageID,
		ThreadID: resp.ProviderThreadID, MessageID: messageID, Provider: resp.Provider,
		ActionID: in.ActionID, EffectID: resp.EffectID,
	}, nil
}
