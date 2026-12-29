package host

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The deterministic composer runs after the read transaction
// commits and makes no external call, so drafting succeeds even
// with a single-connection pool (any connection held across an
// external call would starve the handler deterministically).
func TestDraftComposerRunsOutsideTx(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)

	poolCfg, err := pgxpool.ParseConfig(gw.dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolCfg.MaxConns = 1
	oneConnPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("ExecuteRun with 1-connection pool: %v (composer must not hold the read tx across external calls)", err)
	}
	if n := draftEventCount(t, gw, runID, "running"); n < 1 {
		t.Fatalf("drafting running events = %d, want >=1", n)
	}
	if n := draftEventCount(t, gw, runID, "completed"); n < 1 {
		t.Fatalf("drafting completed events = %d, want >=1 (draft-ready; proposal submit completes the step again)", n)
	}
}
