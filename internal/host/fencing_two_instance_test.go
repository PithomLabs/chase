package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PithomLabs/miniapp-studio/kernel/idempotency"
	"github.com/PithomLabs/miniapp-studio/kernel/pgstore"
	t1river "github.com/PithomLabs/miniapp-studio/t1/river"
	"github.com/riverqueue/river/rivertype"
)

// TestFencingTwoInstanceLeaseLoss is the prompt10 C-2 concrete proof:
// two independent Core instances (separate pools, separate fencing
// middleware, same database) execute the same fenced job. Instance A
// claims the 5s effect lease and pauses inside its work; the lease
// expires and instance B adopts the job and completes it. When A
// resumes, its already-guarded effect must not fire a second time and
// its stale Complete must be rejected — the decided outcome stands.
//
// The external effect is simulated the way Chase workers guard real
// effects (K6 key inside worker logic): the inner function claims a
// separate effect key and only "calls the provider" when it wins
// that claim. Lease expiry is forced by updating lease_until into
// the past (the same statement Adopt evaluates), so the test is
// channel-synchronized, never sleep-synchronized.
func TestFencingTwoInstanceLeaseLoss(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()

	// Instance B: independent pool + independent claims store handle —
	// the same construction Host.Build uses per process.
	poolB, err := pgxpool.New(ctx, gw.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer poolB.Close()
	ksB, err := pgstore.OpenWithPool(ctx, poolB)
	if err != nil {
		t.Fatal(err)
	}
	claimsA := gw.host.KS.Idempotency()
	claimsB := ksB.Idempotency()

	mwA, err := t1river.NewFencingMiddleware(t1river.FencingConfig{
		Auth: chaseTenantAuth{pool: gw.host.Pool}, Claims: claimsA, LeaseTTL: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	mwB, err := t1river.NewFencingMiddleware(t1river.FencingConfig{
		Auth: chaseTenantAuth{pool: poolB}, Claims: claimsB, LeaseTTL: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	job := &rivertype.JobRow{
		ID:          424242,
		Kind:        "chase.test.fence",
		EncodedArgs: []byte(`{"tenant_id":"` + DemoTenantID + `"}`),
	}
	effectKey := idempotency.Key{Tenant: DemoTenantID, Namespace: "test/effect", Key: "effect-1"}

	var providerCalls atomic.Int32
	effect := func(claims idempotency.Store) func(context.Context) error {
		return func(ctx context.Context) error {
			held, _, err := claims.Claim(ctx, effectKey, time.Minute)
			if err != nil {
				return err
			}
			if held {
				providerCalls.Add(1)
			}
			return nil
		}
	}

	// Instance A: claim, enter inner work, pause (simulating a stall
	// that outlives the 5s lease).
	enteredA := make(chan struct{}, 1)
	releaseA := make(chan struct{})
	errA := make(chan error, 1)
	go func() {
		errA <- mwA.Work(ctx, job, func(innerCtx context.Context) error {
			enteredA <- struct{}{}
			<-releaseA
			return effect(claimsA)(innerCtx)
		})
	}()
	select {
	case <-enteredA:
	case <-time.After(10 * time.Second):
		t.Fatal("instance A never entered work")
	}

	// A's lease expires while A is paused (database-side now(), the
	// same evaluation Adopt uses).
	if _, err := gw.host.Pool.Exec(ctx, `
UPDATE kernel_idempotency SET lease_until = now() - interval '1 second'
WHERE tenant = $1 AND namespace = 'river/chase.test.fence' AND key = '424242'`,
		DemoTenantID); err != nil {
		t.Fatal(err)
	}

	// Instance B: same job row — adopts the expired claim, runs the
	// guarded effect exactly once, completes.
	if err := mwB.Work(ctx, job, effect(claimsB)); err != nil {
		t.Fatalf("instance B work: %v", err)
	}
	if got := providerCalls.Load(); got != 1 {
		t.Fatalf("provider calls after B = %d, want 1", got)
	}

	// A resumes: its effect claim loses (B already claimed the effect
	// key), and its stale Complete must be rejected because B already
	// decided the job.
	close(releaseA)
	select {
	case err := <-errA:
		if err == nil {
			t.Fatal("instance A stale completion accepted, want fencing rejection")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("instance A never resumed")
	}
	if got := providerCalls.Load(); got != 1 {
		t.Fatalf("duplicate external effect: provider calls = %d, want exactly 1", got)
	}

	// The decided outcome is B's: completed, generation bumped by Adopt.
	out, err := claimsB.Lookup(ctx, idempotency.Key{
		Tenant: DemoTenantID, Namespace: "river/chase.test.fence", Key: "424242",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Completed {
		t.Fatalf("job claim not completed: %+v", out)
	}
	if out.Generation < 2 {
		t.Fatalf("generation = %d, want >= 2 (claim + adopt)", out.Generation)
	}
	t.Logf("two-instance fencing PASS provider_calls=1 generation=%d", out.Generation)
}
