package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

type emptyInferenceOps struct{}

func (emptyInferenceOps) Infer(context.Context, providers.InferenceRequest) (providers.InferenceResponse, error) {
	return providers.InferenceResponse{Subject: "", Body: ""}, nil
}

func postRunFail(t *testing.T, gw *goldenWorld, token, code string) int {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"code": code})
	req, err := http.NewRequest(http.MethodPost, gw.core.URL+"/internal/agent/runs/fail", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := gw.core.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func runStatusCode(t *testing.T, gw *goldenWorld, runID string) (string, string) {
	t.Helper()
	var status, code string
	if err := gw.host.Pool.QueryRow(context.Background(), `SELECT status, error_code FROM chase_agent_runs WHERE id = $1`, runID).Scan(&status, &code); err != nil {
		t.Fatal(err)
	}
	return status, code
}

// Agent-reported permanents terminate the run deterministically via
// POST /internal/agent/runs/fail; unknown codes are rejected and a
// fail report against an already-terminal run conflicts (409).
func TestAgentRunFailEndpoint(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	ag := corrAgent(t, gw)

	claim := func(requestID string) (string, string) {
		runID := corrRequestRun(t, gw, requestID)
		assign, err := ag.Poll(ctx)
		if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
			t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
		}
		return runID, assign.Token
	}

	// Valid report: terminal blocked state persisted atomically.
	run1, tok1 := claim("req-fail-valid")
	if status := postRunFail(t, gw, tok1, "no_client_facts"); status != 200 {
		t.Fatalf("valid fail report HTTP %d, want 200", status)
	}
	if status, code := runStatusCode(t, gw, run1); status != domain.RunFailed || code != domain.BlockedClientCorrespondenceUnmatched {
		t.Fatalf("run1 = %s/%s, want failed/%s", status, code, domain.BlockedClientCorrespondenceUnmatched)
	}
	var blocked int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'correspondence.preflight' AND status = 'blocked'`, run1).Scan(&blocked); err != nil {
		t.Fatal(err)
	}
	if blocked != 1 {
		t.Fatalf("run1 blocked events = %d, want 1", blocked)
	}

	// Unknown code: rejected, run untouched.
	run2, tok2 := claim("req-fail-bogus")
	if status := postRunFail(t, gw, tok2, "bogus"); status != 400 {
		t.Fatalf("bogus fail report HTTP %d, want 400", status)
	}
	if status, _ := runStatusCode(t, gw, run2); status == domain.RunFailed {
		t.Fatal("bogus fail report terminated run2")
	}

	// Already-terminal run: guarded transition refuses with 409 and
	// leaves the durable state unchanged.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := store.FailRun(ctx, db, DemoTenantID, run2, domain.BlockedBoxUnverifiable)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	run3, tok3 := claim("req-fail-conflict")
	_ = run3
	_ = tok3
	// run2 is terminal; claim() above actually claimed run3. Report
	// against run3's token after terminating run3 out-of-band.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := store.FailRun(ctx, db, DemoTenantID, run3, domain.BlockedBoxUnverifiable)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if status := postRunFail(t, gw, tok3, "empty_draft"); status != 409 {
		t.Fatalf("fail report on terminal run HTTP %d, want 409", status)
	}
	if status, code := runStatusCode(t, gw, run3); status != domain.RunFailed || code != domain.BlockedBoxUnverifiable {
		t.Fatalf("run3 = %s/%s, want unchanged failed/%s", status, code, domain.BlockedBoxUnverifiable)
	}
}

// FailRunIfActive transitions exactly once from an active state.
func TestFailRunIfActiveGuard(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	runID := corrRequestRun(t, gw, "req-fail-guard")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		first, err := store.FailRunIfActive(ctx, db, DemoTenantID, runID, domain.BlockedAgentEmptyDraft)
		if err != nil {
			return err
		}
		if !first {
			return fmt.Errorf("first FailRunIfActive transitioned=false, want true")
		}
		second, err := store.FailRunIfActive(ctx, db, DemoTenantID, runID, domain.BlockedBoxUnverifiable)
		if err != nil {
			return err
		}
		if second {
			return fmt.Errorf("second FailRunIfActive transitioned=true, want false (guard)")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedAgentEmptyDraft {
		t.Fatalf("run = %s/%s, want failed/%s (first transition wins)", status, code, domain.BlockedAgentEmptyDraft)
	}
}

// An empty inference draft is terminated by Core itself
// (agent_empty_draft) and never reclaim-loops.
func TestAgentEmptyDraftIsTerminal(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)

	emptySrv := httptest.NewServer((&providers.InferenceServer{
		Tokens: gw.keys.coreVerifier, Replay: providers.AllowAllReplay{}, Inference: emptyInferenceOps{},
	}).Handler())
	defer emptySrv.Close()
	conn, err := fx.NewConn(&http.Client{Timeout: 10 * time.Second}, emptySrv.URL, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	tokenFor := func(ctx context.Context, tenant, operation string) (string, error) {
		return gw.host.Tokens.Sign(security.CoreTokenClaims{
			Audience: security.AudienceInference, Subject: security.ComponentInference, Tenant: tenant,
			Operations: []string{operation},
			ExpiresAt:  time.Now().Add(2 * time.Minute).Unix(),
		})
	}
	h.Service.Inference = providers.NewInferenceClient(conn, tokenFor)

	runID := corrRequestRun(t, gw, "req-fail-empty-draft")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with empty inference draft succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedAgentEmptyDraft {
		t.Fatalf("run = %s/%s, want failed/%s", status, code, domain.BlockedAgentEmptyDraft)
	}
	var blocked int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'proposal.drafting' AND status = 'blocked'`, runID).Scan(&blocked); err != nil {
		t.Fatal(err)
	}
	if blocked != 1 {
		t.Fatalf("empty-draft blocked events = %d, want 1", blocked)
	}
	again, err := ag.Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after empty-draft terminal = %+v, %v; want nil,nil (not reclaimable)", again, err)
	}
}
