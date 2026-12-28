package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

// seedSet builds n seeds with effect IDs eff-<prefix>-<seq>.
func seedSet(prefix string, seqs []int, thread string) []store.CorpusSendSeed {
	out := make([]store.CorpusSendSeed, 0, len(seqs))
	for _, seq := range seqs {
		out = append(out, store.CorpusSendSeed{
			Seq: seq, SenderRole: CorpusRoleClient, SenderEmail: "client@example.test",
			Recipient: "ask@pithomlabs.com", Subject: fmt.Sprintf("S%d", seq), ThreadGroup: thread,
			EffectID: fmt.Sprintf("eff-%s-%d", prefix, seq), MessageIDHeader: fmt.Sprintf("m-%s-%d@chase.local", prefix, seq),
		})
	}
	return out
}

// barrierRun releases n goroutines simultaneously; each runs fn on an
// independent pooled connection inside its own tenant transaction, so
// database guarantees (not application locks) decide the outcome.
func barrierRun(t *testing.T, n int, fn func(i int) error) []error {
	t.Helper()
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}(i)
	}
	close(start)
	wg.Wait()
	return errs
}

func corpusConcurrencySetup(t *testing.T, tenant string) (*pgxpool.Pool, context.Context) {
	t.Helper()
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("MigrateOnly: %v", err)
	}
	pool, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'Concurrency', 'ask@pithomlabs.com')`, tenant); err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenant, query string, args ...any) int {
	t.Helper()
	var n int
	err := store.InTenantReadTx(ctx, pool, tenant, func(db store.DB) error {
		return db.QueryRow(ctx, query, args...).Scan(&n)
	})
	if err != nil {
		t.Fatalf("count query: %v", err)
	}
	return n
}

// A: many concurrent identical deliveries converge on one registry
// row and one set of sends; every caller succeeds.
func TestCorpusConcurrencyIdenticalRunsConverge(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-a")
	tenant := "tenant-conc-a"
	identity := testIdentity("a")
	seeds := seedSet("a", []int{1, 2, 3}, "thread1")
	errs := barrierRun(t, 8, func(i int) error {
		return store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, identity, 1, seeds)
		})
	})
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v, want nil", i, err)
		}
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_scenario_revisions WHERE tenant_id=$1`, tenant); n != 1 {
		t.Fatalf("registry rows = %d, want 1", n)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id LIKE 'eff-a-%'`, tenant); n != 3 {
		t.Fatalf("send rows = %d, want 3", n)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_corpus_sends WHERE tenant_id=$1 AND manifest_hash=$2`, tenant, identity.ContentDigest); n != 3 {
		t.Fatalf("sends with winning digest = %d, want 3", n)
	}
}

// B: same revision raced with different digests — exactly one digest
// wins; losers get ErrScenarioRevisionConflict and write no sends.
func TestCorpusConcurrencyConflictingDigests(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-b")
	tenant := "tenant-conc-b"
	idents := []domain.ScenarioIdentity{testIdentity("a"), testIdentity("b")}
	errs := barrierRun(t, 2, func(i int) error {
		// Disjoint effect sets isolate the registry decision.
		seeds := seedSet(fmt.Sprintf("b%d", i), []int{1, 2}, "thread1")
		return store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, idents[i], 1, seeds)
		})
	})
	wins, conflicts := 0, 0
	loserDigest := ""
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, store.ErrScenarioRevisionConflict):
			conflicts++
			loserDigest = idents[i].ContentDigest
		default:
			t.Fatalf("caller %d unexpected err: %v", i, err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("wins=%d conflicts=%d, want 1/1 (errs=%v)", wins, conflicts, errs)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_scenario_revisions WHERE tenant_id=$1`, tenant); n != 1 {
		t.Fatalf("registry rows = %d, want 1", n)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_corpus_sends WHERE tenant_id=$1 AND manifest_hash=$2`, tenant, loserDigest); n != 0 {
		t.Fatalf("losing-digest sends = %d, want 0", n)
	}
}

// C: same identity and digest but contradictory generations for the
// same effects — one winner, the rest ErrCorpusDeliveryConflict.
func TestCorpusConcurrencyContradictoryGenerations(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-c")
	tenant := "tenant-conc-c"
	identity := testIdentity("a")
	seeds := seedSet("c", []int{1, 2}, "thread1")
	errs := barrierRun(t, 2, func(i int) error {
		return store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, identity, i+1, seeds)
		})
	})
	wins, conflicts := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, store.ErrCorpusDeliveryConflict):
			conflicts++
		default:
			t.Fatalf("caller %d unexpected err: %v", i, err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("wins=%d conflicts=%d, want 1/1 (errs=%v)", wins, conflicts, errs)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id LIKE 'eff-c-%'`, tenant); n != 2 {
		t.Fatalf("send rows = %d, want 2 (winner only)", n)
	}
}

// D: same identity/generation but contradictory seq for the same
// effect — one winner, the rest ErrCorpusDeliveryConflict.
func TestCorpusConcurrencyContradictorySeq(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-d")
	tenant := "tenant-conc-d"
	identity := testIdentity("a")
	errs := barrierRun(t, 2, func(i int) error {
		seed := store.CorpusSendSeed{
			Seq: i + 1, SenderRole: CorpusRoleClient, SenderEmail: "client@example.test",
			Recipient: "ask@pithomlabs.com", Subject: "S", ThreadGroup: "thread1",
			EffectID: "eff-d-1", MessageIDHeader: "m-d-1@chase.local",
		}
		return store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, identity, 1, []store.CorpusSendSeed{seed})
		})
	})
	wins, conflicts := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, store.ErrCorpusDeliveryConflict):
			conflicts++
		default:
			t.Fatalf("caller %d unexpected err: %v", i, err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("wins=%d conflicts=%d, want 1/1 (errs=%v)", wins, conflicts, errs)
	}
}

// E: same identity/generation/seq but contradictory thread group for
// the same effect — one winner, the rest ErrCorpusDeliveryConflict.
func TestCorpusConcurrencyContradictoryThread(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-e")
	tenant := "tenant-conc-e"
	identity := testIdentity("a")
	threads := []string{"thread1", "thread2"}
	errs := barrierRun(t, 2, func(i int) error {
		seed := store.CorpusSendSeed{
			Seq: 1, SenderRole: CorpusRoleClient, SenderEmail: "client@example.test",
			Recipient: "ask@pithomlabs.com", Subject: "S", ThreadGroup: threads[i],
			EffectID: "eff-e-1", MessageIDHeader: "m-e-1@chase.local",
		}
		return store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, identity, 1, []store.CorpusSendSeed{seed})
		})
	})
	wins, conflicts := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, store.ErrCorpusDeliveryConflict):
			conflicts++
		default:
			t.Fatalf("caller %d unexpected err: %v", i, err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("wins=%d conflicts=%d, want 1/1 (errs=%v)", wins, conflicts, errs)
	}
}

// F: incomplete identities are rejected before any write, and the
// both-or-none CHECK plus FK hold at the SQL layer: a partial
// identity insert fails, a both-NULL historical insert succeeds.
func TestCorpusIncompleteIdentityRejectedBeforeWrites(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-conc-f")
	tenant := "tenant-conc-f"
	seed := seedSet("f", []int{1}, "thread1")[0]
	badIdentities := []domain.ScenarioIdentity{
		{}, // everything missing
		{ScenarioID: "acme-invoice-dispute", Revision: 1, DigestAlgorithm: "sha256-corpus-v1", ContentDigest: ""},
		{ScenarioID: "", Revision: 1, DigestAlgorithm: "sha256-corpus-v1", ContentDigest: strings.Repeat("a", 64)},
		{ScenarioID: "acme-invoice-dispute", Revision: 0, DigestAlgorithm: "sha256-corpus-v1", ContentDigest: strings.Repeat("a", 64)},
		{ScenarioID: "acme-invoice-dispute", Revision: 1, DigestAlgorithm: "", ContentDigest: strings.Repeat("a", 64)},
		{ScenarioID: "acme-invoice-dispute", Revision: 1, DigestAlgorithm: "sha256-corpus-v1", ContentDigest: "abc"},
		{ScenarioID: "acme-invoice-dispute", Revision: 1, DigestAlgorithm: "sha256-corpus-v1", ContentDigest: strings.Repeat("A", 64)},
	}
	for i, bad := range badIdentities {
		err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
			return store.EnsureCorpusRun(ctx, db, tenant, bad, 1, []store.CorpusSendSeed{seed})
		})
		if err == nil {
			t.Fatalf("identity variant %d (%+v) accepted, want rejection", i, bad)
		}
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_scenario_revisions WHERE tenant_id=$1`, tenant); n != 0 {
		t.Fatalf("registry rows after rejections = %d, want 0", n)
	}
	if n := countRows(t, ctx, pool, tenant, `SELECT count(*) FROM chase_corpus_sends WHERE tenant_id=$1`, tenant); n != 0 {
		t.Fatalf("send rows after rejections = %d, want 0", n)
	}
	// SQL layer: partial identity violates the both-or-none CHECK.
	err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,NULL,1,1,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-partial-1','mp@chase.local','pending')`,
			tenant, strings.Repeat("a", 64), "acme-invoice-dispute")
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "chase_corpus_sends_identity_complete") {
		t.Fatalf("partial identity insert err = %v, want identity_complete CHECK violation", err)
	}
	// SQL layer: both-NULL historical row is accepted and FK-exempt.
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,NULL,NULL,1,1,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-historical-1','mh@chase.local','pending')`,
			tenant, strings.Repeat("a", 64))
		return err
	})
	if err != nil {
		t.Fatalf("both-NULL historical insert: %v", err)
	}
	// SQL layer: identity without registry row violates the FK.
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,1,7,1,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-noregistry-7','mn@chase.local','pending')`,
			tenant, strings.Repeat("a", 64), "acme-invoice-dispute")
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "chase_corpus_sends_scenario_fk") {
		t.Fatalf("unregistered identity insert err = %v, want scenario FK violation", err)
	}
}
