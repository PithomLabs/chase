package host

// Prompt18 Phase 2 spike (test-only, no production wiring): prove a
// durable evidence workflow on Studio t1/durable — checkpointed steps
// discover -> verify-sources -> validate-passages -> persist-refs,
// a timer park on transient provider failure, and resume to
// completion on a FRESH Runtime instance (restart), in both the
// MemoryStore and the PGStore. Findings feed the Phase 2 design note
// appended to plans/prompt18_plan.md.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	tdurable "github.com/PithomLabs/miniapp-studio/t1/durable"
)

type evidenceSpikeState struct {
	mu               sync.Mutex
	verifyCalls      int
	persistCalls     int
	validateSawPrior bool
}

func spikeEvidenceDefinition(t *testing.T, st *evidenceSpikeState) tdurable.Definition {
	t.Helper()
	def, err := tdurable.Define("evidence-search-spike", "v1", 5,
		tdurable.Step{Name: "discover", Run: func(sc tdurable.StepCtx) (tdurable.StepOut, error) {
			return tdurable.StepOut{Result: []byte(`{"candidates":2}`)}, nil
		}},
		tdurable.Step{Name: "verify-sources", Run: func(sc tdurable.StepCtx) (tdurable.StepOut, error) {
			st.mu.Lock()
			st.verifyCalls++
			calls := st.verifyCalls
			st.mu.Unlock()
			if calls == 1 {
				// Simulate transient Box outage: park on a timer
				// instead of failing the workflow.
				return tdurable.StepOut{Park: &tdurable.Park{TimerAt: time.Now().Add(50 * time.Millisecond)}}, nil
			}
			return tdurable.StepOut{Result: []byte(`{"verified":2}`)}, nil
		}},
		tdurable.Step{Name: "validate-passages", Run: func(sc tdurable.StepCtx) (tdurable.StepOut, error) {
			if len(sc.Prior["discover"]) > 0 && len(sc.Prior["verify-sources"]) > 0 {
				st.mu.Lock()
				st.validateSawPrior = true
				st.mu.Unlock()
			}
			return tdurable.StepOut{Result: []byte(`{"passages":2}`)}, nil
		}},
		tdurable.Step{Name: "persist-refs", Run: func(sc tdurable.StepCtx) (tdurable.StepOut, error) {
			st.mu.Lock()
			st.persistCalls++
			st.mu.Unlock()
			return tdurable.StepOut{Result: []byte(`{"refs":2}`)}, nil
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return def
}

func spikeRuntime(t *testing.T, gw *goldenWorld, store tdurable.Store, def tdurable.Definition) *tdurable.Runtime {
	t.Helper()
	rt, err := tdurable.NewRuntime(tdurable.Config{
		Store: store, Claims: gw.host.KS.Idempotency(), Audit: gw.host.KS.Sink(),
		Receipts: gw.host.KS.Receipts(), ClaimTTL: 5 * time.Second,
		EnqueueResume: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Register(def); err != nil {
		t.Fatal(err)
	}
	return rt
}

func driveSpikeToPark(t *testing.T, rt *tdurable.Runtime, store tdurable.Store, id string) {
	t.Helper()
	ctx := context.Background()
	if err := rt.Create(ctx, DemoTenantID, "evidence-search-spike", id, []byte(`{"query":"spike"}`)); err != nil {
		t.Fatal(err)
	}
	if err := rt.Resume(ctx, DemoTenantID, id); err != nil {
		t.Fatalf("first Resume (expect park): %v", err)
	}
	w, err := store.GetWorkflow(ctx, DemoTenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	if w.Status != tdurable.StatusWaiting || w.WaitTimer == nil {
		t.Fatalf("workflow after first Resume = status %s timer %v, want waiting with timer", w.Status, w.WaitTimer)
	}
}

func finishSpike(t *testing.T, rt *tdurable.Runtime, store tdurable.Store, id string, st *evidenceSpikeState) {
	t.Helper()
	ctx := context.Background()
	due, err := rt.DueWakeups(ctx, time.Now().Add(time.Second), 10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range due {
		if w.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("workflow %s not in DueWakeups", id)
	}
	// The parked turn's claim stays in flight until ClaimTTL expiry;
	// production redelivery absorbs this via BusyError backoff.
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := rt.Resume(ctx, DemoTenantID, id)
		if err == nil {
			break
		}
		var busy *tdurable.BusyError
		if !errors.As(err, &busy) {
			t.Fatalf("resuming Resume: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("resuming Resume still busy after 10s: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	w, err := store.GetWorkflow(ctx, DemoTenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	if w.Status != tdurable.StatusCompleted {
		t.Fatalf("workflow status = %s, want completed", w.Status)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.validateSawPrior {
		t.Fatal("validate-passages did not observe prior step results via StepCtx.Prior")
	}
	if st.persistCalls != 1 {
		t.Fatalf("persist-refs calls = %d, want exactly 1", st.persistCalls)
	}
	if st.verifyCalls != 2 {
		t.Fatalf("verify-sources calls = %d, want 2 (park then proceed)", st.verifyCalls)
	}
}

func TestEvidenceDurableSpikeMemoryStoreParkResume(t *testing.T) {
	gw := newGoldenWorld(t)
	st := &evidenceSpikeState{}
	def := spikeEvidenceDefinition(t, st)
	store := tdurable.NewMemoryStore()
	rt := spikeRuntime(t, gw, store, def)
	id := "wf-spike-memory-1"
	driveSpikeToPark(t, rt, store, id)
	// Fresh Runtime over the same store (restart simulation).
	rt2 := spikeRuntime(t, gw, store, def)
	finishSpike(t, rt2, store, id, st)
}

func TestEvidenceDurableSpikePGStoreParkResumeAcrossRestart(t *testing.T) {
	gw := newGoldenWorld(t)
	st := &evidenceSpikeState{}
	def := spikeEvidenceDefinition(t, st)
	store1, err := tdurable.NewPGStore(gw.host.Pool)
	if err != nil {
		t.Fatal(err)
	}
	rt1 := spikeRuntime(t, gw, store1, def)
	id := "wf-spike-pg-1"
	driveSpikeToPark(t, rt1, store1, id)
	// Discard the runtime entirely; a new store+runtime over the same
	// pool resumes from the durable checkpoint.
	store2, err := tdurable.NewPGStore(gw.host.Pool)
	if err != nil {
		t.Fatal(err)
	}
	rt2 := spikeRuntime(t, gw, store2, def)
	if _, err := store2.GetWorkflow(context.Background(), "other-tenant", id); err == nil {
		t.Fatal("cross-tenant GetWorkflow succeeded, want tenant-scoped miss")
	}
	finishSpike(t, rt2, store2, id, st)
}
