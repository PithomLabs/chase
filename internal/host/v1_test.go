package host

import (
	"context"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
)

// V1: an Applied send locks the case in completed only until a newer
// run exists. A newer run supersedes the completed derivation
// (queued/running → running, failed → blocked with the run's code),
// while an unknown-outcome action keeps its blocked precedence.
func TestDashboardNewerRunSupersedesApplied(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	seedLegacyAction(t, gw, approval.ID, domain.ActionApplied, "eff-v1-applied", "gmail-sent-1", "gmail-thread-sent-1")
	// Legacy completion also consumed the approval itself.
	if _, err := gw.host.Pool.Exec(context.Background(), `UPDATE chase_approvals SET status='applied', consumed_at=now()
WHERE tenant_id=$1 AND id=$2`, DemoTenantID, approval.ID); err != nil {
		t.Fatal(err)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	if state.Action == nil {
		t.Fatal("completed state without action")
	}
	appliedAt := state.Action.UpdatedAt
	ctx := context.Background()
	newerCreated := appliedAt.Add(2 * time.Minute)
	if _, err := gw.host.Pool.Exec(ctx, `
		INSERT INTO chase_agent_runs (id, tenant_id, invoice_id, status, created_at, updated_at, revision)
		VALUES ('run_v1_newer', $1, $2, 'queued', $3, $3, 1)`,
		DemoTenantID, DemoInvoiceID, newerCreated); err != nil {
		t.Fatal(err)
	}
	// Newer queued run: no longer completed.
	waitDashboardState(t, gw, sess, "running", "")
	// Newer run failed: blocked surfaces the run's error code.
	if _, err := gw.host.Pool.Exec(ctx, `
		UPDATE chase_agent_runs SET status='failed', error_code='evidence_unverifiable'
		WHERE id='run_v1_newer'`); err != nil {
		t.Fatal(err)
	}
	waitDashboardState(t, gw, sess, "blocked", "evidence_unverifiable")
	// Unknown action keeps precedence over any newer run state.
	if _, err := gw.host.Pool.Exec(ctx, `
		UPDATE chase_external_actions SET status=$1 WHERE tenant_id=$2 AND approval_id=$3`,
		domain.ActionUnknown, DemoTenantID, approval.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.host.Pool.Exec(ctx, `
		INSERT INTO chase_agent_runs (id, tenant_id, invoice_id, status, created_at, updated_at, revision)
		VALUES ('run_v1_newest', $1, $2, 'queued', $3, $3, 1)`,
		DemoTenantID, DemoInvoiceID, newerCreated.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	waitDashboardState(t, gw, sess, "blocked", domain.BlockedGmailOutcomeUnknown)
}
