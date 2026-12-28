package host

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
)

// poolProbeInferenceOps proves the draft transaction boundary: while
// inference runs, it must be able to acquire the pool's only connection.
// With a 1-connection pool this is impossible if the handler still holds
// its read transaction open across the inference call.
type poolProbeInferenceOps struct {
	pool     *pgxpool.Pool
	acquired chan bool
}

func (o *poolProbeInferenceOps) Infer(ctx context.Context, _ providers.InferenceRequest) (providers.InferenceResponse, error) {
	actx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := o.pool.Acquire(actx)
	acquired := err == nil
	if acquired {
		conn.Release()
	}
	select {
	case o.acquired <- acquired:
	default:
	}
	if !acquired {
		return providers.InferenceResponse{}, fmt.Errorf("poolprobe: no connection available during inference (tx held open)")
	}
	return providers.InferenceResponse{
		Subject: "Re: INV-001",
		Body:    "Verified evidence supports the governing terms for this invoice dispute.",
	}, nil
}

func TestDraftInferenceRunsOutsideTx(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)

	// Single-connection pool: any connection held across the inference
	// call starves the probe deterministically.
	poolCfg, err := pgxpool.ParseConfig(gw.dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolCfg.MaxConns = 1
	oneConnPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatal(err)
	}
	probe := &poolProbeInferenceOps{pool: oneConnPool, acquired: make(chan bool, 1)}
	inferSrv := httptest.NewServer((&providers.InferenceServer{
		Tokens: gw.keys.coreVerifier, Replay: providers.AllowAllReplay{}, Inference: probe,
	}).Handler())
	defer inferSrv.Close()
	conn, err := fx.NewConn(&http.Client{Timeout: 10 * time.Second}, inferSrv.URL, 2<<20)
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
	h.Service.Inference = providers.NewInferenceClient(conn, tokenFor)

	oldPool := h.Pool
	h.Pool = oneConnPool
	defer func() {
		h.Pool = oldPool
		oneConnPool.Close()
	}()

	runID := corrRequestRun(t, gw, "req-draft-tx-boundary")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err != nil {
		t.Fatalf("ExecuteRun with 1-connection pool: %v (inference must run outside the read tx)", err)
	}
	if n := draftEventCount(t, gw, runID, "running"); n < 1 {
		t.Fatalf("drafting running events = %d, want >=1", n)
	}
	if n := draftEventCount(t, gw, runID, "completed"); n < 1 {
		t.Fatalf("drafting completed events = %d, want >=1 (draft-ready; proposal submit completes the step again)", n)
	}
	select {
	case acquired := <-probe.acquired:
		if !acquired {
			t.Fatal("inference probe could not acquire the sole connection during the call")
		}
	default:
		t.Fatal("inference probe never ran")
	}
}
