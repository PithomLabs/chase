package host

import (
	"context"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/PithomLabs/miniapp-studio/runtime/execb"
)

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
