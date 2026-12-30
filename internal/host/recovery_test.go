package host

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/PithomLabs/miniapp-studio/runtime/execb"
	tdurable "github.com/PithomLabs/miniapp-studio/t1/durable"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
)

// fabricateWaitingWorkflow registers a noop test flow definition on
// the host runtime and creates a workflow row in the requested
// state. Used by sweep tests now that the send flow (the previous
// waiting-workflow subject) was removed in v0.1.0 (D8).
func fabricateTestWorkflow(t *testing.T, gw *goldenWorld, wfID, target string) {
	t.Helper()
	h := gw.host
	ctx := context.Background()
	def, err := tdurable.Define("chase.sweep.redrive.test", "1", 3, tdurable.Step{
		Name: "noop",
		Run:  func(tdurable.StepCtx) (tdurable.StepOut, error) { return tdurable.StepOut{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.FlowRT.Register(def); err != nil {
		t.Fatal(err)
	}
	if err := h.FlowRT.Create(ctx, DemoTenantID, "chase.sweep.redrive.test", wfID, []byte(`{}`)); err != nil {
		t.Fatalf("create test workflow: %v", err)
	}
	wf, err := h.FlowSt.GetWorkflow(ctx, DemoTenantID, wfID)
	if err != nil {
		t.Fatal(err)
	}
	next := tdurable.StatusRunning
	if target == "waiting" {
		next = tdurable.StatusWaiting
	}
	if err := h.FlowSt.CompareAndSwapStatus(ctx, DemoTenantID, wfID, wf.Fence,
		[]tdurable.Status{tdurable.StatusPending}, next); err != nil {
		// Some runtimes require pending->running->waiting.
		if target == "waiting" {
			if err2 := h.FlowSt.CompareAndSwapStatus(ctx, DemoTenantID, wfID, wf.Fence,
				[]tdurable.Status{tdurable.StatusPending}, tdurable.StatusRunning); err2 != nil {
				t.Fatalf("CAS to running: %v", err2)
			}
			wf2, err2 := h.FlowSt.GetWorkflow(ctx, DemoTenantID, wfID)
			if err2 != nil {
				t.Fatal(err2)
			}
			if err2 := h.FlowSt.CompareAndSwapStatus(ctx, DemoTenantID, wfID, wf2.Fence,
				[]tdurable.Status{tdurable.StatusRunning}, tdurable.StatusWaiting); err2 != nil {
				t.Fatalf("CAS to waiting: %v", err2)
			}
			return
		}
		t.Fatalf("CAS to %s: %v", target, err)
	}
}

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
	fabricateTestWorkflow(t, gw, "wf-sweep-wakeup-test", "waiting")
	var before int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'durable-resume'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	// Arm a due wait expiry for the fabricated waiting workflow, as
	// the 24h sweep would find it.
	if _, err := h.Pool.Exec(ctx, `INSERT INTO miniapp_wait_expiries (tenant_id, operation, flow_key, signal, due)
VALUES ($1, 'chase.sweep.redrive.test', 'wf-sweep-wakeup-test', 'test.wait', now() - interval '1 second')`, DemoTenantID); err != nil {
		t.Fatalf("arm wait expiry: %v", err)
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
	// The previous subject (parked send-flow workflow) was removed
	// with the customer-send flow in v0.1.0 (D8). Fabricate an
	// equivalent stuck RUNNING workflow of a registered test kind.
	fabricateTestWorkflow(t, gw, "wf-sweep-redrive-test", "running")
	stuckAt := time.Now().UTC().Add(-15 * time.Minute)
	if _, err := h.Pool.Exec(ctx, `UPDATE durable_workflows
SET updated_at=$3 WHERE tenant_id=$1 AND id=$2`, DemoTenantID, "wf-sweep-redrive-test", stuckAt); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OpsRiver.Insert(ctx, execb.SweepArgs{}, &river.InsertOpts{Queue: execb.QueueSweep}); err != nil {
		t.Fatalf("enqueue sweep job: %v", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	var resumeState string
	for {
		err := h.Pool.QueryRow(ctx, `SELECT state FROM river_job
WHERE kind='durable-resume' AND args->>'workflow_id'=$1 ORDER BY id DESC LIMIT 1`, "wf-sweep-redrive-test").Scan(&resumeState)
		if err == nil && resumeState == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stuck workflow was not redriven (resume state=%q)", resumeState)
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
	fabricateTestWorkflow(t, gw, "wf-resume-failure-test", "running")
	wfID := "wf-resume-failure-test"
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

func TestRestartPreservesPendingApproval(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if approval.ID == "" {
		t.Fatal("approval did not prepare before restart")
	}
	gw.restartHost(t)
	h := gw.host
	ctx := context.Background()
	var status string
	if err := h.Pool.QueryRow(ctx, `SELECT status FROM chase_approvals WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, approval.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != domain.ApprovalPending {
		t.Fatalf("approval status after restart = %q, want %q", status, domain.ApprovalPending)
	}
	state := gw.dashboardHTTP(t, sess)
	if state.UIState != "needs_approval" {
		t.Fatalf("dashboard after restart = %q, want needs_approval (prepared, unconsumed)", state.UIState)
	}
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code == http.StatusOK {
		t.Fatal("approve route unexpectedly succeeded after restart")
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail hits = %d, want 0", gw.gmailHits.Load())
	}
}
