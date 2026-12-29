package host

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"

	tdurable "github.com/PithomLabs/miniapp-studio/t1/durable"
)

// E4: a send whose provider reported applied but whose Flow receipt
// was lost finalizes through the receipt transaction on sweep —
// without any new provider call.
func TestSweepFinalizesLostReceiptWithoutProviderRecall(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	actionID := state.Action.ID
	hitsBefore := gw.gmailHits.Load()
	ctx := context.Background()
	// Simulate the lost receipt: action back to pending, receipt gone,
	// provider_applied attempt evidence intact and aged.
	if _, err := gw.host.Pool.Exec(ctx, `UPDATE chase_external_actions SET status='pending'
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `UPDATE chase_gmail_send_attempts SET updated_at=now()-interval '2 minutes'
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	n, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC().Add(-30*time.Second))
	if err != nil || n < 1 {
		t.Fatalf("sweep updated=%d err=%v, want >=1", n, err)
	}
	final := waitDashboardState(t, gw, sess, "completed", "")
	if final.Action == nil || final.Action.Status != domain.ActionApplied {
		t.Fatalf("after sweep action = %+v, want applied", final.Action)
	}
	if got := gw.gmailHits.Load(); got != hitsBefore {
		t.Fatalf("provider recalled during sweep: hits %d -> %d", hitsBefore, got)
	}
}

// E4 Step 0 shape: legacy Gmail action UNKNOWN with effect_id but no
// recorded provider IDs (sweep clobbered them). The read-only legacy
// reconciler searches rfc822msgid: and finalizes on found; the
// stuck workflow is fenced regardless (bogus exec ref still sweeps).
func TestSweepLegacyReconcileFinalizesStepZeroShape(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	actionID := state.Action.ID
	ctx := context.Background()
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_external_actions
SET status='unknown', provider='gmail', effect_id='eff-step0',
    provider_ref='', thread_id='', rfc822_message_id=''
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_gmail_send_attempts
SET outcome='unknown', effect_id='eff-step0', provider_message_id='', thread_id=''
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID); err != nil {
		t.Fatal(err)
	}
	// Keep the real flow_exec_ref: the completed workflow is terminal,
	// so the sweep's fence confirms (idempotent nil) and proceeds.
	var execRef string
	if err := gw.host.Pool.QueryRow(ctx, `SELECT flow_exec_ref FROM chase_approvals WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, approval.ID).Scan(&execRef); err != nil || execRef == "" {
		t.Fatalf("flow_exec_ref = %q err=%v, want the real workflow ref", execRef, err)
	}
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gm-step0", ThreadID: "th-step0",
		From: gw.host.Cfg.OwnerEmail, To: "billing@acme.test",
		Subject: "Re: Invoice INV-001", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	gw.host.legacyReconciler = &providers.LegacyGmailReconciler{
		Transport: providers.NewGmailTransport(gw.gmail.URL, gw.gmail.Client()),
	}
	hitsBefore := gw.gmailHits.Load()
	if _, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	final := waitDashboardState(t, gw, sess, "completed", "")
	if final.Action == nil || final.Action.Status != domain.ActionApplied ||
		final.Action.ProviderRef != "gm-step0" || final.Action.ThreadID != "th-step0" {
		t.Fatalf("reconciled action = %+v, want applied gm-step0/th-step0", final.Action)
	}
	if want := actionID + "@chase.local"; final.Action.RFC822MessageID != want {
		t.Fatalf("rfc822_message_id = %q, want legacy derived %q", final.Action.RFC822MessageID, want)
	}
	if got := gw.gmailHits.Load(); got != hitsBefore {
		t.Fatalf("provider send recalled during reconcile: hits %d -> %d", hitsBefore, got)
	}
	// The real workflow is terminal (completed; fence confirmed).
	var wfStatus string
	if err := gw.host.Pool.QueryRow(ctx, `
SELECT w.status FROM durable_workflows w
JOIN miniapp_exec_refs r ON r.tenant_id = w.tenant_id AND r.logical_key = w.id
WHERE r.exec_ref = $1 AND r.tenant_id = $2`, execRef, DemoTenantID).Scan(&wfStatus); err != nil {
		t.Fatalf("get workflow status: %v", err)
	}
	if !tdurable.Status(wfStatus).Terminal() {
		t.Fatalf("workflow status = %q, want terminal after sweep fence", wfStatus)
	}
	// A second sweep is a no-op for the finalized action.
	if _, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	again := waitDashboardState(t, gw, sess, "completed", "")
	if again.Action == nil || again.Action.Status != domain.ActionApplied {
		t.Fatalf("after second sweep action = %+v", again.Action)
	}
}

// Provider IDs recorded once must survive later upserts that carry
// empty values (the Step 0 clobber regression).
func TestGmailSendAttemptUpsertPreservesProviderIDs(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	tenantID := DemoTenantID
	// Reuse the golden action by driving to approval quickly via the
	// existing harness is unnecessary: insert against a real action
	// created through apply. Simpler: drive to completed, then upsert.
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	actionID := state.Action.ID
	if err := store.InTenantTx(ctx, gw.host.Pool, tenantID, func(db store.DB) error {
		return store.UpsertGmailSendAttempt(ctx, db, store.GmailSendAttempt{
			TenantID: tenantID, ActionID: actionID, EffectID: "eff-keep",
			Outcome: "unknown", Detail: "later sweep promotion",
		})
	}); err != nil {
		t.Fatal(err)
	}
	var attempt *store.GmailSendAttempt
	if err := store.InTenantReadTx(ctx, gw.host.Pool, tenantID, func(db store.DB) error {
		var err error
		attempt, err = store.GetGmailSendAttempt(ctx, db, tenantID, actionID)
		return err
	}); err != nil || attempt == nil {
		t.Fatalf("attempt = %+v err=%v", attempt, err)
	}
	if attempt.ProviderMessageID == "" {
		t.Fatal("provider_message_id clobbered by empty upsert")
	}
}

// C2: an unconfirmable fence (bogus exec ref) must abort recovery
// for that candidate — no Gmail search, no finalize — and surface
// an error to the sweep caller (River retry).
func TestSweepCancelFailureBlocksLegacyReconcile(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	actionID := state.Action.ID
	ctx := context.Background()
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_external_actions
SET status='unknown', provider='gmail', effect_id='eff-step0',
    provider_ref='', thread_id='', rfc822_message_id=''
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_gmail_send_attempts
SET outcome='unknown', effect_id='eff-step0', provider_message_id='', thread_id=''
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_approvals SET flow_exec_ref='wf-bogus-nonexistent'
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, approval.ID); err != nil {
		t.Fatal(err)
	}
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gm-step0", ThreadID: "th-step0",
		From: gw.host.Cfg.OwnerEmail, To: "billing@acme.test",
		Subject: "Re: Invoice INV-001", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	gw.host.legacyReconciler = &providers.LegacyGmailReconciler{
		Transport: providers.NewGmailTransport(gw.gmail.URL, gw.gmail.Client()),
	}
	hitsBefore := gw.gmailReconcileHits.Load()
	_, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC())
	if err == nil {
		t.Fatal("sweep succeeded despite unfenced bogus workflow ref, want error")
	}
	if got := gw.gmailReconcileHits.Load(); got != hitsBefore {
		t.Fatalf("gmail search ran despite failed fence: reconcile hits %d -> %d", hitsBefore, got)
	}
	var status string
	if err := gw.host.Pool.QueryRow(ctx, `SELECT status FROM chase_external_actions WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, actionID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != domain.ActionUnknown {
		t.Fatalf("action status = %q, want unknown preserved (no finalize on assumed fence)", status)
	}
}

// C2 on the finalize path: unfenced provider_applied must not finalize.
func TestSweepCancelFailureBlocksFinalize(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	actionID := state.Action.ID
	ctx := context.Background()
	if _, err := gw.host.Pool.Exec(ctx, `UPDATE chase_external_actions SET status='pending'
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `UPDATE chase_gmail_send_attempts SET updated_at=now()-interval '2 minutes'
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_approvals SET flow_exec_ref='wf-bogus-nonexistent'
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, approval.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC().Add(-30*time.Second)); err == nil {
		t.Fatal("sweep succeeded despite unfenced bogus workflow ref, want error")
	}
	var status string
	var receipts int
	if err := gw.host.Pool.QueryRow(ctx, `SELECT status FROM chase_external_actions WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, actionID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := gw.host.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || receipts != 0 {
		t.Fatalf("action=%q receipts=%d, want pending/0 (no finalize on assumed fence)", status, receipts)
	}
}
