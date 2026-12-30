package host

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
)

func waitDashboardState(t *testing.T, gw *goldenWorld, sess, wantState, wantReason string) domain.DashboardState {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		code, body := gw.coreGet(t, "/api/dashboard", sess)
		if code == http.StatusOK {
			var state domain.DashboardState
			if err := json.Unmarshal(body, &state); err != nil {
				t.Fatal(err)
			}
			if state.UIState == wantState && (wantReason == "" || state.BlockedReason == wantReason) {
				return state
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("dashboard did not reach %s/%s: HTTP %d %s", wantState, wantReason, code, body)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func waitActionStatus(t *testing.T, gw *goldenWorld, approvalID, want string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var status string
		err := gw.host.Pool.QueryRow(context.Background(),
			`SELECT status FROM chase_external_actions WHERE tenant_id=$1 AND approval_id=$2`,
			DemoTenantID, approvalID).Scan(&status)
		if err == nil && status == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("external action status = %q (err=%v), want %q", status, err, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// seedLegacyAction inserts a pre-removal legacy external action for
// the prepared approval (v0.1.0 has no customer-send execution; the
// sweep/reconcile paths under test operate on these historical rows).
func seedLegacyAction(t *testing.T, gw *goldenWorld, approvalID, status, effectID, providerRef, threadID string) string {
	t.Helper()
	actionID := "act_legacy_" + effectID
	if _, err := gw.host.Pool.Exec(context.Background(), `
INSERT INTO chase_external_actions (id, tenant_id, approval_id, effect_id, provider, status, provider_ref, thread_id, evidence)
VALUES ($1,$2,$3,$4,'gmail',$5,$6,$7,'')`,
		actionID, DemoTenantID, approvalID, effectID, status, providerRef, threadID); err != nil {
		t.Fatalf("seed legacy action: %v", err)
	}
	return actionID
}

func seedLegacyAttempt(t *testing.T, gw *goldenWorld, actionID, effectID, outcome, providerMessageID, threadID string, aged bool) {
	t.Helper()
	updatedAt := "now()"
	if aged {
		updatedAt = "now() - interval '2 minutes'"
	}
	if _, err := gw.host.Pool.Exec(context.Background(),
		`INSERT INTO chase_gmail_send_attempts (tenant_id, action_id, effect_id, outcome, provider_message_id, thread_id, detail, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,'legacy-seed',`+updatedAt+`)`,
		DemoTenantID, actionID, effectID, outcome, providerMessageID, threadID); err != nil {
		t.Fatalf("seed legacy attempt: %v", err)
	}
}
