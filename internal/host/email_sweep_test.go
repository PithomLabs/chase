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
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_approvals SET flow_exec_ref='wf-nonexistent-step0'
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
