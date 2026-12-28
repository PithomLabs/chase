package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
)

type stubInferenceOps struct {
	resp providers.InferenceResponse
	err  error
}

func (s *stubInferenceOps) Infer(context.Context, providers.InferenceRequest) (providers.InferenceResponse, error) {
	return s.resp, s.err
}

func swapInferenceToServer(t *testing.T, gw *goldenWorld, handler http.Handler) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	conn, err := fx.NewConn(&http.Client{Timeout: 10 * time.Second}, srv.URL, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	tokenFor := func(_ context.Context, tenant, operation string) (string, error) {
		return gw.host.Tokens.Sign(security.CoreTokenClaims{
			Audience: security.AudienceInference, Subject: security.ComponentInference, Tenant: tenant,
			Operations: []string{operation},
			ExpiresAt:  time.Now().Add(2 * time.Minute).Unix(),
		})
	}
	gw.host.Service.Inference = providers.NewInferenceClient(conn, tokenFor)
}

func swapInferenceOps(t *testing.T, gw *goldenWorld, ops providers.InferenceOps) {
	t.Helper()
	swapInferenceToServer(t, gw, (&providers.InferenceServer{
		Tokens: gw.keys.coreVerifier, Replay: providers.AllowAllReplay{}, Inference: ops,
	}).Handler())
}

func draftEventCount(t *testing.T, gw *goldenWorld, runID, status string) int {
	t.Helper()
	var n int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'proposal.drafting' AND status = $2`,
		runID, status).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func draftEventDetail(t *testing.T, gw *goldenWorld, runID, status string) string {
	t.Helper()
	var detail string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT detail FROM chase_agent_run_events WHERE run_id = $1 AND step = 'proposal.drafting' AND status = $2 ORDER BY seq DESC LIMIT 1`,
		runID, status).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	return detail
}

// Transient inference failure: a visible typed `failed` drafting event is
// recorded, the run is NOT terminally blocked, and it stays reclaimable.
func TestDraftTransientFailureVisibleAndRetryable(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	swapInferenceOps(t, gw, &stubInferenceOps{
		err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 503, Body: "SENTINEL-DETAIL"},
	})
	runID := corrRequestRun(t, gw, "req-draft-transient")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with transient inference failure succeeded")
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatalf("transient draft failure terminally failed the run (status=%s)", status)
	}
	if n := draftEventCount(t, gw, runID, "running"); n < 1 {
		t.Fatalf("drafting running events = %d, want >=1", n)
	}
	if n := draftEventCount(t, gw, runID, "blocked"); n != 0 {
		t.Fatalf("drafting blocked events = %d, want 0 for transient failure", n)
	}
	detail := draftEventDetail(t, gw, runID, "failed")
	if !strings.Contains(detail, "upstream_http_5xx") {
		t.Fatalf("transient detail = %q, want typed upstream_http_5xx", detail)
	}
	if strings.Contains(detail, "SENTINEL-DETAIL") {
		t.Fatalf("transient detail leaks provider body: %q", detail)
	}
	// Still reclaimable after lease expiry (same run redelivered).
	if _, err := h.Pool.Exec(ctx, `UPDATE chase_agent_runs SET lease_until = now() - interval '1 second' WHERE id = $1`, runID); err != nil {
		t.Fatal(err)
	}
	again, err := ag.Poll(ctx)
	if err != nil || again == nil || again.Run == nil || again.Run.ID != runID {
		t.Fatalf("reclaim poll = %+v, %v; want same run %s (transient stays retryable)", again, err, runID)
	}
}

// Permanent upstream 4xx: guarded terminal block with typed detail.
func TestDraftPermanent4xxTerminates(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	swapInferenceOps(t, gw, &stubInferenceOps{
		err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 400, Body: "SENTINEL-DETAIL"},
	})
	runID := corrRequestRun(t, gw, "req-draft-perm4xx")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with permanent 4xx succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedAgentInferenceFailed {
		t.Fatalf("run = %s/%s, want failed/%s", status, code, domain.BlockedAgentInferenceFailed)
	}
	if n := draftEventCount(t, gw, runID, "blocked"); n != 1 {
		t.Fatalf("drafting blocked events = %d, want 1", n)
	}
	detail := draftEventDetail(t, gw, runID, "blocked")
	if !strings.Contains(detail, "upstream_http_4xx") {
		t.Fatalf("blocked detail = %q, want typed upstream_http_4xx", detail)
	}
	if strings.Contains(detail, "SENTINEL-DETAIL") {
		t.Fatalf("blocked detail leaks provider body: %q", detail)
	}
	again, err := ag.Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after permanent draft failure = %+v, %v; want nil,nil", again, err)
	}
}

// Locally rejected response (worker returned HTTP 200 with an oversize
// body, bypassing worker-side validation): Core local validation must
// classify it permanent via ErrInferenceInvalidResponse.
func TestDraftLocalInvalidResponseTerminates(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	swapInferenceToServer(t, gw, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"subject": "Re: INV-001",
			"body":    strings.Repeat("x", providers.MaxInferenceBodyBytes+1),
		})
	}))
	runID := corrRequestRun(t, gw, "req-draft-localinvalid")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with locally invalid inference response succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedAgentInferenceFailed {
		t.Fatalf("run = %s/%s, want failed/%s", status, code, domain.BlockedAgentInferenceFailed)
	}
	detail := draftEventDetail(t, gw, runID, "blocked")
	if !strings.Contains(detail, "inference_invalid_response") {
		t.Fatalf("blocked detail = %q, want typed inference_invalid_response (local validation)", detail)
	}
}
