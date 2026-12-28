package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pithomlabs/chase/internal/store"
)

// Migration 000007 down/up against populated data: down drops the FK,
// CHECK, and registry table without touching recorded identity
// values on chase_corpus_sends; up restores enforcement. (Operator
// note encoded here: re-applying up requires identity-bearing sends
// to have registry rows, so the test removes its synthetic identity
// send before re-up, exactly as a real rollback would.)
func TestMigration000007DownUpPopulated(t *testing.T) {
	pool, ctx := corpusConcurrencySetup(t, "tenant-mig7")
	tenant := "tenant-mig7"
	identity := testIdentity("a")
	// Populated at v7: registry row + identity-bearing send.
	err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		if _, err := db.Exec(ctx, `INSERT INTO chase_scenario_revisions (tenant_id, scenario_id, scenario_revision, content_digest, digest_algorithm) VALUES ($1,$2,$3,$4,$5)`,
			tenant, identity.ScenarioID, identity.Revision, identity.ContentDigest, identity.DigestAlgorithm); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,$4,1,1,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-mig7-1','mm@chase.local','pending')`,
			tenant, identity.ContentDigest, identity.ScenarioID, identity.Revision)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	readSQL := func(name string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "store", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if _, err := pool.Exec(ctx, readSQL("000007_scenario_registry.down.sql")); err != nil {
		t.Fatalf("down: %v", err)
	}
	var tableExists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('chase_scenario_revisions') IS NOT NULL`).Scan(&tableExists); err != nil {
		t.Fatal(err)
	}
	if tableExists {
		t.Fatal("registry table still exists after down")
	}
	// Recorded identity values survive the downgrade untouched.
	var gotManifest string
	var gotScenario *string
	var gotRevision *int
	err = store.InTenantReadTx(ctx, pool, tenant, func(db store.DB) error {
		return db.QueryRow(ctx, `SELECT manifest_hash, scenario_id, scenario_revision FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id='eff-mig7-1'`, tenant).
			Scan(&gotManifest, &gotScenario, &gotRevision)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotManifest != identity.ContentDigest || gotScenario == nil || *gotScenario != identity.ScenarioID || gotRevision == nil || *gotRevision != identity.Revision {
		t.Fatalf("identity after down = digest=%s scenario=%v rev=%v, want recorded values preserved", gotManifest, gotScenario, gotRevision)
	}
	// Remove the synthetic identity send (its registry row is gone),
	// leave a historical both-NULL row, then re-apply up.
	if _, err := pool.Exec(ctx, `DELETE FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id='eff-mig7-1'`, tenant); err != nil {
		t.Fatal(err)
	}
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,NULL,NULL,1,2,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-mig7-hist','mh@chase.local','pending')`,
			tenant, identity.ContentDigest)
		return err
	})
	if err != nil {
		t.Fatalf("historical insert after down: %v", err)
	}
	if _, err := pool.Exec(ctx, readSQL("000007_scenario_registry.up.sql")); err != nil {
		t.Fatalf("re-up: %v", err)
	}
	// Enforcement restored: partial identity violates the CHECK.
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,NULL,1,9,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-mig7-partial','mp@chase.local','pending')`,
			tenant, identity.ContentDigest, identity.ScenarioID)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "chase_corpus_sends_identity_complete") {
		t.Fatalf("partial insert after re-up err = %v, want identity_complete violation", err)
	}
	// And a fresh identity delivery registers + inserts cleanly.
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(ctx, db, tenant, identity, 1, seedSet("mig7up", []int{1}, "thread1"))
	})
	if err != nil {
		t.Fatalf("EnsureCorpusRun after re-up: %v", err)
	}
	var _ = context.Background
}
