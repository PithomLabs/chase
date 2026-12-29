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

// The sendable draft is composed deterministically (composer-v1);
// inference failures of any class must not block it. These tests
// pin that superseding behavior: transient 503, permanent 4xx,
// and token-limit stub failures all still produce a persisted,
// reviewable proposal via ExecuteRun.
func TestDraftSucceedsDespiteInferenceErrors(t *testing.T) {
	cases := []struct {
		name string
		ops  *stubInferenceOps
	}{
		{"transient503", &stubInferenceOps{err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 503, Body: "SENTINEL-DETAIL"}}},
		{"permanent400", &stubInferenceOps{err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 400, Body: "SENTINEL-DETAIL"}}},
		{"tokenLimit", &stubInferenceOps{err: providers.ErrInferenceTokenLimit}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gw := newGoldenWorld(t)
			ctx := context.Background()
			corrSeedReceiver(t, gw)
			swapInferenceOps(t, gw, tc.ops)
			runID := corrRequestRun(t, gw, "req-draft-despite-"+tc.name)
			ag := corrAgent(t, gw)
			assign, err := ag.Poll(ctx)
			if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
				t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
			}
			if _, err := ag.ExecuteRun(ctx, assign); err != nil {
				t.Fatalf("ExecuteRun = %v, want success despite inference failure", err)
			}
			if n := draftEventCount(t, gw, runID, "completed"); n < 1 {
				t.Fatalf("drafting completed events = %d, want >=1", n)
			}
			if n := draftEventCount(t, gw, runID, "blocked"); n != 0 {
				t.Fatalf("drafting blocked events = %d, want 0 (inference failure must not block composer draft)", n)
			}
			var proposals int
			if err := gw.host.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_proposals WHERE run_id = $1`, runID).Scan(&proposals); err != nil {
				t.Fatal(err)
			}
			if proposals != 1 {
				t.Fatalf("persisted proposals = %d, want 1 composer draft", proposals)
			}
		})
	}
}

// A worker returning HTTP 200 with an oversize/invalid body is
// likewise ignored: the composer draft does not consume it.
func TestDraftIgnoresInvalidInferenceResponse(t *testing.T) {
	gw := newGoldenWorld(t)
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
	if _, err := ag.ExecuteRun(ctx, assign); err != nil {
		t.Fatalf("ExecuteRun = %v, want success (invalid inference response ignored)", err)
	}
	var subject, body string
	if err := gw.host.Pool.QueryRow(ctx, `SELECT subject, body FROM chase_proposals WHERE run_id = $1`, runID).Scan(&subject, &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "INV-001") || len(body) == 0 || len(body) > 6144 {
		t.Fatalf("composed proposal subject=%q bodylen=%d, want valid INV-001 draft within composer budget", subject, len(body))
	}
}

// Architect repeatability gate: 50 seeded draft attempts through
// the full agent ExecuteRun path, each in a fresh golden world
// (proposal flow state is per-invoice in one world; subtests give
// per-iteration cleanup), with rotating inference stub failures
// injected (the composer must ignore all of them), must produce
// 50/50 persisted, reviewable, byte-identical drafts.
func TestDraftComposerRepeatability50(t *testing.T) {
	modes := []providers.InferenceOps{
		&stubInferenceOps{err: providers.ErrInferenceTokenLimit},
		&stubInferenceOps{err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 503, Body: "x"}},
		&stubInferenceOps{err: &providers.ProviderHTTPError{Op: "inference.chat", Status: 400, Body: "x"}},
		&stubInferenceOps{resp: providers.InferenceResponse{Subject: "LLM SHOULD NOT LEAK", Body: "model words"}},
	}
	var firstSubject, firstBody string
	var maxLatency time.Duration
	var totalLatency time.Duration
	for i := 0; i < 50; i++ {
		i := i
		t.Run("iter", func(t *testing.T) {
			gw := newGoldenWorld(t)
			ctx := context.Background()
			corrSeedReceiver(t, gw)
			swapInferenceOps(t, gw, modes[i%len(modes)])
			runID := corrRequestRun(t, gw, "req-composer-repeat")
			ag := corrAgent(t, gw)
			assign, err := ag.Poll(ctx)
			if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
				t.Fatalf("iter %d: poll = %+v, %v; want run %s", i, assign, err, runID)
			}
			start := time.Now()
			if _, err := ag.ExecuteRun(ctx, assign); err != nil {
				t.Fatalf("iter %d: ExecuteRun = %v, want success (composer draft must persist)", i, err)
			}
			latency := time.Since(start)
			totalLatency += latency
			if latency > maxLatency {
				maxLatency = latency
			}
			var subject, body string
			if err := gw.host.Pool.QueryRow(ctx, `SELECT subject, body FROM chase_proposals WHERE run_id = $1`, runID).Scan(&subject, &body); err != nil {
				t.Fatalf("iter %d: proposal read: %v", i, err)
			}
			if subject == "" || body == "" || len(body) > 6144 {
				t.Fatalf("iter %d: invalid persisted draft subject=%q bodylen=%d", i, subject, len(body))
			}
			if strings.Contains(body, "model words") || strings.Contains(subject, "LLM SHOULD NOT LEAK") {
				t.Fatalf("iter %d: model-generated wording leaked into draft", i)
			}
			if i == 0 {
				firstSubject, firstBody = subject, body
			} else if subject != firstSubject || body != firstBody {
				t.Fatalf("iter %d: draft drifted from deterministic baseline\nsubject: %q vs %q\nbody-first-bytes: %.80q vs %.80q", i, subject, firstSubject, body, firstBody)
			}
		})
	}
	if t.Failed() {
		t.Fatalf("repeatability gate failed (see subtests)")
	}
	t.Logf("repeatability: 50/50 persisted drafts byte-identical; avg latency %v max latency %v", totalLatency/50, maxLatency)
}
