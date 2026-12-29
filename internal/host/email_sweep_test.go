package host

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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

// C2 RLS regression: miniapp_exec_refs is FORCE-RLS tenant-scoped.
// Under a production-equivalent NOBYPASSRLS role (pool AND durable
// Flow store/runtime bound to the role; the runtime's audit sink
// remains the golden host's keystore — best-effort audit only, not
// part of the safety-critical path), the sweep must resolve the
// exec ref inside a tenant-armed transaction, fence a RUNNING
// workflow via CAS, and finalize — while a bare pool query proves
// the row would be invisible without tenant context.
func TestSweepExecRefResolutionUnderRLSRole(t *testing.T) {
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
	superPool := gw.host.Pool

	// Production-equivalent role: LOGIN, NOSUPERUSER, NOBYPASSRLS.
	if _, err := superPool.Exec(ctx, `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_sweep_rls_test') THEN CREATE ROLE chase_sweep_rls_test LOGIN PASSWORD 'chase_sweep_rls_test_pw' NOSUPERUSER NOBYPASSRLS; END IF; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := superPool.Exec(ctx, `GRANT USAGE ON SCHEMA public TO chase_sweep_rls_test;
GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO chase_sweep_rls_test;
GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO chase_sweep_rls_test`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = superPool.Exec(context.Background(), `REVOKE ALL ON ALL TABLES IN SCHEMA public FROM chase_sweep_rls_test;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM chase_sweep_rls_test;
DROP ROLE IF EXISTS chase_sweep_rls_test`)
	})
	u, err := url.Parse(gw.host.Cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("chase_sweep_rls_test", "chase_sweep_rls_test_pw")
	rolePool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rolePool.Close()

	// Manufacture a RUNNING workflow on the role-backed store (the
	// production Step 0 shape: stuck, non-terminal). Create()
	// initializes StatusPending; the Pending->Running CAS below
	// (role-backed store, tenant-armed tx) makes the fixture
	// genuinely RUNNING before the sweep fences it.
	roleStore, err := tdurable.NewPGStore(rolePool)
	if err != nil {
		t.Fatal(err)
	}
	roleRT, err := tdurable.NewRuntime(tdurable.Config{
		Store: roleStore, Claims: gw.host.KS.Idempotency(), Audit: gw.host.KS.Sink(),
		Receipts: gw.host.KS.Receipts(), ClaimTTL: 5 * time.Second,
		EnqueueResume: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	def, err := tdurable.Define("chase.sweep.rls.test", "1", 3, tdurable.Step{
		Name: "noop",
		Run:  func(tdurable.StepCtx) (tdurable.StepOut, error) { return tdurable.StepOut{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := roleRT.Register(def); err != nil {
		t.Fatal(err)
	}
	const wfID = "wf-rls-test-1"
	const testExecRef = "v1:rls-sweep-test-ref"
	if err := roleRT.Create(ctx, DemoTenantID, "chase.sweep.rls.test", wfID, []byte(`{}`)); err != nil {
		t.Fatalf("create role-runtime workflow: %v", err)
	}
	created, err := roleStore.GetWorkflow(ctx, DemoTenantID, wfID)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != tdurable.StatusPending {
		t.Fatalf("created workflow status = %v, want pending before CAS", created.Status)
	}
	if err := roleStore.CompareAndSwapStatus(ctx, DemoTenantID, wfID, created.Fence,
		[]tdurable.Status{tdurable.StatusPending}, tdurable.StatusRunning); err != nil {
		t.Fatalf("CAS pending->running under restricted role: %v", err)
	}
	runningWf, err := roleStore.GetWorkflow(ctx, DemoTenantID, wfID)
	if err != nil {
		t.Fatal(err)
	}
	if runningWf.Status != tdurable.StatusRunning {
		t.Fatalf("workflow status before sweep = %v, want RUNNING (evidence, not comment)", runningWf.Status)
	}
	if _, err := superPool.Exec(ctx, `INSERT INTO miniapp_exec_refs (exec_ref, tenant_id, operation, logical_key)
VALUES ($1,$2,'chase.gmail.send',$3) ON CONFLICT (exec_ref) DO NOTHING`,
		testExecRef, DemoTenantID, wfID); err != nil {
		t.Fatal(err)
	}

	// Negative control: without tenant context the FORCE-RLS row is
	// invisible to the restricted role (the pre-fix defect).
	var scratch string
	err = rolePool.QueryRow(ctx, `SELECT logical_key FROM miniapp_exec_refs
WHERE exec_ref = $1 AND tenant_id = $2`, testExecRef, DemoTenantID).Scan(&scratch)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("negative control: bare role query err=%v scratch=%q, want ErrNoRows (RLS must bite)", err, scratch)
	}

	// Step 0 shape on the golden action, pointed at the manufactured refs.
	if _, err := superPool.Exec(ctx, `
UPDATE chase_external_actions
SET status='unknown', provider='gmail', effect_id='eff-step0',
    provider_ref='', thread_id='', rfc822_message_id=''
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := superPool.Exec(ctx, `
UPDATE chase_gmail_send_attempts
SET outcome='unknown', effect_id='eff-step0', provider_message_id='', thread_id=''
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := superPool.Exec(ctx, `DELETE FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := superPool.Exec(ctx,
		`UPDATE chase_approvals SET flow_exec_ref=$3 WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, approval.ID, testExecRef); err != nil {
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

	// Rebind pool AND flow runtime/store to the restricted role: the
	// complete fencing path runs production-equivalent.
	origPool, origRT, origSt := gw.host.Pool, gw.host.FlowRT, gw.host.FlowSt
	gw.host.Pool, gw.host.FlowRT, gw.host.FlowSt = rolePool, roleRT, roleStore
	defer func() { gw.host.Pool, gw.host.FlowRT, gw.host.FlowSt = origPool, origRT, origSt }()

	if _, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("sweep under NOBYPASSRLS role failed: %v (exec-ref resolution must be tenant-armed)", err)
	}
	var status, providerRef string
	if err := superPool.QueryRow(ctx, `SELECT status, provider_ref FROM chase_external_actions WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, actionID).Scan(&status, &providerRef); err != nil {
		t.Fatal(err)
	}
	if status != domain.ActionApplied || providerRef != "gm-step0" {
		t.Fatalf("action after RLS sweep = %s/%q, want applied/gm-step0", status, providerRef)
	}
	wf, err := roleStore.GetWorkflow(ctx, DemoTenantID, wfID)
	if err != nil {
		t.Fatal(err)
	}
	if wf.Status != tdurable.StatusCanceled {
		t.Fatalf("role-runtime workflow status = %v, want canceled (RUNNING->CANCELED CAS fence under restricted role)", wf.Status)
	}
}

// Gmail rewrites caller-supplied Message-IDs on send, so a legacy
// UNKNOWN whose wire Message-ID was act_<proposal>@chase.local is
// invisible to rfc822msgid search. The sweep must fall back to
// sent-mail evidence (recipient + subject + exact body) and
// finalize only the unique verified match.
func TestSweepLegacyReconcileViaSentSearchFallback(t *testing.T) {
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
SET status='unknown', provider='gmail', effect_id='eff-fallback',
    provider_ref='', thread_id='', rfc822_message_id=''
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE chase_gmail_send_attempts
SET outcome='unknown', effect_id='eff-fallback', provider_message_id='', thread_id=''
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, actionID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_send_receipts WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, "rcpt_"+actionID); err != nil {
		t.Fatal(err)
	}
	// Recorded proposal subject/body are the fallback evidence.
	var subject, body string
	if err := gw.host.Pool.QueryRow(ctx, `SELECT subject, body FROM chase_proposals
WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 1`, DemoTenantID).Scan(&subject, &body); err != nil {
		t.Fatal(err)
	}
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gm-fallback", ThreadID: "th-fallback",
		From: gw.host.Cfg.OwnerEmail, To: "billing@acme.test",
		Subject: subject, Body: body,
		// Gmail-rewritten Message-ID: rfc822msgid search for the
		// caller-supplied act_...@chase.local must miss.
		RFC822MessageID: "CAKrewritten123@mail.gmail.com",
		ReceivedAt:      time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	gw.host.legacyReconciler = &providers.LegacyGmailReconciler{
		Transport: providers.NewGmailTransport(gw.gmail.URL, gw.gmail.Client()),
	}
	if _, err := gw.host.SweepStaleGmailAttempts(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	final := waitDashboardState(t, gw, sess, "completed", "")
	if final.Action == nil || final.Action.Status != domain.ActionApplied ||
		final.Action.ProviderRef != "gm-fallback" || final.Action.ThreadID != "th-fallback" {
		t.Fatalf("fallback-reconciled action = %+v, want applied gm-fallback/th-fallback", final.Action)
	}
}
