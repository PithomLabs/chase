package host

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/PithomLabs/miniapp-studio/runtime/execb"

	"github.com/pithomlabs/chase/internal/app"
)

func TestSweepPeriodicJobRegisteredAfterCoreStart(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	if !h.startedRiver || !h.startedOpsRiver {
		t.Fatalf("Core River clients not started: river=%v ops=%v", h.startedRiver, h.startedOpsRiver)
	}
	// River rejects a duplicate periodic job ID; this proves the sweep was
	// registered on the ops client during Core startup without mutating it.
	_, err := h.OpsRiver.PeriodicJobs().AddSafely(execb.SweepPeriodicJob(river.PeriodicInterval(execb.SweepInterval)))
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("periodic sweep replacement err = %v, want already-registered refusal", err)
	}
}

func TestSweepWorkerWiredAndEnqueuesDueFlowWakeup(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	if h.OpsRiver == nil || h.Sweep == nil || h.River == nil {
		t.Fatal("Flow recovery topology not wired (OpsRiver/Sweep/River missing)")
	}
	_, approval := gw.driveRole2AToApproval(t)
	if approval.ID == "" {
		t.Fatal("approval did not park")
	}
	var before int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'durable-resume'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	// Make the parked approval's due time elapsed, as the 24h sweep would.
	if _, err := h.Pool.Exec(ctx, `UPDATE miniapp_wait_expiries SET due = now() - interval '1 second'
WHERE tenant_id = $1`, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	if err := h.Sweep.Work(ctx, &river.Job[execb.SweepArgs]{}); err != nil {
		t.Fatalf("sweep worker: %v", err)
	}
	var after int
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'durable-resume'`).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after > before {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sweep did not enqueue a durable-resume job (before=%d after=%d)", before, after)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestSweepJobRedrivesStuckWorkflowThroughRiverWorker(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	_, approval := gw.driveRole2AToApproval(t)
	if approval.ID == "" {
		t.Fatal("approval did not park")
	}
	var wfID string
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM durable_workflows
WHERE tenant_id=$1 AND kind=$2 AND status='waiting' ORDER BY created_at DESC LIMIT 1`,
		DemoTenantID, app.OpGmailSendFlow).Scan(&wfID); err != nil {
		t.Fatal(err)
	}
	stuckAt := time.Now().UTC().Add(-15 * time.Minute)
	if _, err := h.Pool.Exec(ctx, `UPDATE durable_workflows
SET status='running', updated_at=$3 WHERE tenant_id=$1 AND id=$2`, DemoTenantID, wfID, stuckAt); err != nil {
		t.Fatal(err)
	}
	// Enqueue a real sweep job on the ops queue; the running ops worker must
	// detect the stuck workflow and enqueue a fenced resume that the fenced
	// River worker consumes.
	if _, err := h.OpsRiver.Insert(ctx, execb.SweepArgs{}, &river.InsertOpts{Queue: execb.QueueSweep}); err != nil {
		t.Fatalf("enqueue sweep job: %v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	var resumeState string
	for {
		err := h.Pool.QueryRow(ctx, `SELECT state FROM river_job
WHERE kind='durable-resume' AND args->>'workflow_id'=$1 ORDER BY id DESC LIMIT 1`, wfID).Scan(&resumeState)
		if err == nil && resumeState == "completed" {
			break
		}
		var updated time.Time
		if uerr := h.Pool.QueryRow(ctx, `SELECT updated_at FROM durable_workflows WHERE tenant_id=$1 AND id=$2`,
			DemoTenantID, wfID).Scan(&updated); uerr != nil {
			t.Fatal(uerr)
		}
		if updated.After(stuckAt.Add(time.Minute)) && resumeState == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stuck workflow was not redriven (resume state=%q updated=%v)", resumeState, updated)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestEnqueueResumeFailureSurfacesError(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	_, approval := gw.driveRole2AToApproval(t)
	if approval.ID == "" {
		t.Fatal("approval did not park")
	}
	var wfID string
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM durable_workflows
WHERE tenant_id=$1 AND kind=$2 ORDER BY created_at DESC LIMIT 1`, DemoTenantID, app.OpGmailSendFlow).Scan(&wfID); err != nil {
		t.Fatal(err)
	}
	closedPool, err := dbenvPoolForTest(ctx, gw.dsn)
	if err != nil {
		t.Fatal(err)
	}
	closedPool.Close()
	badClient, err := river.NewClient(riverpgxv5.New(closedPool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Execb.EnqueueResumeFor(badClient)(ctx, DemoTenantID, wfID); err == nil {
		t.Fatal("resume enqueue failure was silently swallowed")
	}
}

func TestRestartPreservesPendingFlowAndApproval(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if approval.ID == "" {
		t.Fatal("approval did not park before restart")
	}
	gw.restartHost(t)
	h := gw.host
	ctx := context.Background()
	var status string
	if err := h.Pool.QueryRow(ctx, `SELECT status FROM durable_workflows
WHERE tenant_id=$1 AND kind=$2 ORDER BY created_at DESC LIMIT 1`,
		DemoTenantID, app.OpGmailSendFlow).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "waiting" {
		t.Fatalf("workflow status after restart = %q, want waiting", status)
	}
	var bindings int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_approval_bindings WHERE tenant_id=$1`, DemoTenantID).Scan(&bindings); err != nil {
		t.Fatal(err)
	}
	if bindings != 1 {
		t.Fatalf("approval bindings after restart = %d, want 1", bindings)
	}
	var out app.ApprovalDecisionOutput
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, &out); code != 200 || out.Status != "delivered" {
		t.Fatalf("approve after restart = %d %+v", code, out)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		state := gw.dashboardHTTP(t, sess)
		if state.UIState == "completed" && state.Action != nil && state.Action.ProviderRef != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pending Flow did not complete after restart: %+v", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail provider hits after restart flow = %d, want 1", gw.gmailHits.Load())
	}
}
