package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

// testIdentity builds a valid typed scenario identity with a
// repeated-hex digest for store conflict tests.
func testIdentity(hexDigit string) domain.ScenarioIdentity {
	return domain.ScenarioIdentity{
		ScenarioID: "acme-invoice-dispute", Revision: 1,
		DigestAlgorithm: "sha256-corpus-v1", ContentDigest: strings.Repeat(hexDigit, 64),
	}
}

// Sender connections are role-scoped rows beside the receiver mailbox,
// and corpus delivery rows persist per generation with effect-keyed
// outcome transitions. Exercised against a fresh migrated database
// (linux live-like topology: distinct runtime role pool is not required
// here; the maintainer pool drives the store APIs under tenant tx).
func TestCorpusStoreSenderConnectionsAndRun(t *testing.T) {
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("MigrateOnly: %v", err)
	}
	pool, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := "tenant-corpus-test"
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'Corpus Test', 'ask@pithomlabs.com')`, tenant); err != nil {
		t.Fatal(err)
	}
	hash := CorpusManifestHash()
	senderByRole := map[string]string{
		CorpusRoleClient:     "client@example.test",
		CorpusRoleDistractor: "logo@example.test",
		CorpusRoleAP:         "ap@example.test",
	}
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		if err := store.UpsertGmailConnection(ctx, db, tenant, "ask@pithomlabs.com", "ct-receiver", "v1", "connected"); err != nil {
			return err
		}
		for role, email := range senderByRole {
			if err := store.UpsertGmailConnectionByRole(ctx, db, tenant, role, "ask@pithomlabs.com", email, "sub-"+role, "ct-"+role, "v1"); err != nil {
				return err
			}
		}
		// Re-upserting a sender updates in place (token rotation), not a second row.
		if err := store.UpsertGmailConnectionByRole(ctx, db, tenant, CorpusRoleClient, "ask@pithomlabs.com", senderByRole[CorpusRoleClient], "sub-client", "ct-client-2", "v1"); err != nil {
			return err
		}
		seeds := make([]store.CorpusSendSeed, 0, 14)
		for _, m := range CorpusManifest() {
			seq := m.Seq
			seeds = append(seeds, store.CorpusSendSeed{
				Seq: seq, SenderRole: m.SenderRole, SenderEmail: senderByRole[m.SenderRole],
				Recipient: "ask@pithomlabs.com", Subject: m.Subject, ThreadGroup: m.ThreadGroup,
				EffectID:        fmt.Sprintf("corpus-%s-g1-%d", hash[:12], seq),
				MessageIDHeader: fmt.Sprintf("chase-corpus-%s-g1-%d@chase.local", hash[:12], seq),
			})
		}
		return store.EnsureCorpusRun(ctx, db, tenant, CorpusScenarioIdentity(), 1, seeds)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = store.InTenantReadTx(ctx, pool, tenant, func(db store.DB) error {
		recv, err := store.GetGmailConnection(ctx, db, tenant)
		if err != nil {
			return err
		}
		if recv.MailboxRole != "receiver" {
			t.Fatalf("receiver role = %q", recv.MailboxRole)
		}
		for role, email := range senderByRole {
			got, err := store.GetGmailConnectionByRole(ctx, db, tenant, role)
			if err != nil {
				return err
			}
			if got.MailboxEmail != email || got.GoogleSub != "sub-"+role || got.Status != "connected" {
				t.Fatalf("sender %s = %+v, want email=%s sub=sub-%s connected", role, got, email, role)
			}
		}
		client, err := store.GetGmailConnectionByRole(ctx, db, tenant, CorpusRoleClient)
		if err != nil {
			return err
		}
		if client.TokenVersion < 2 {
			t.Fatalf("client token_version = %d after re-upsert, want >=2", client.TokenVersion)
		}
		gen, ok, err := store.LatestCorpusGeneration(ctx, db, tenant, hash)
		if err != nil || !ok || gen != 1 {
			t.Fatalf("latest generation = %d ok=%v err=%v", gen, ok, err)
		}
		rows, err := store.ListCorpusSends(ctx, db, tenant, hash, 1)
		if err != nil {
			return err
		}
		if len(rows) != 14 || rows[0].Seq != 1 || rows[13].Seq != 14 || rows[0].Status != "pending" {
			t.Fatalf("corpus rows = %+v", rows)
		}
		// F-05: persisted rows carry exactly the typed identity.
		ident := CorpusScenarioIdentity()
		if rows[0].ScenarioID == nil || *rows[0].ScenarioID != ident.ScenarioID ||
			rows[0].ScenarioRevision == nil || *rows[0].ScenarioRevision != ident.Revision ||
			rows[0].ManifestHash != ident.ContentDigest {
			t.Fatalf("persisted identity mismatch: %+v vs %+v", rows[0], ident)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		effect := fmt.Sprintf("corpus-%s-g1-%d", hash[:12], 3)
		return store.MarkCorpusSendByEffect(ctx, db, tenant, effect, "applied", "gm-3", "th-1", "")
	})
	if err != nil {
		t.Fatal(err)
	}
	err = store.InTenantReadTx(ctx, pool, tenant, func(db store.DB) error {
		rows, err := store.ListCorpusSends(ctx, db, tenant, hash, 1)
		if err != nil {
			return err
		}
		if rows[2].Status != "applied" || rows[2].ProviderMessageID != "gm-3" || rows[2].ProviderThreadID != "th-1" || rows[2].AttemptCount != 1 {
			t.Fatalf("row3 = %+v", rows[2])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Same (scenario_id, revision) with a different digest must fail
// closed and never rewrite the recorded row.
func TestCorpusRunRevisionConflict(t *testing.T) {
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("MigrateOnly: %v", err)
	}
	pool, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := "tenant-corpus-conflict"
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'Conflict', 'ask@pithomlabs.com')`, tenant); err != nil {
		t.Fatal(err)
	}
	seed := store.CorpusSendSeed{
		Seq: 1, SenderRole: CorpusRoleClient, SenderEmail: "client@example.test",
		Recipient: "ask@pithomlabs.com", Subject: "S", ThreadGroup: "thread1",
		EffectID: "eff-conflict-1", MessageIDHeader: "m1@chase.local",
	}
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(ctx, db, tenant, testIdentity("a"), 1, []store.CorpusSendSeed{seed})
	})
	if err != nil {
		t.Fatal(err)
	}
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(ctx, db, tenant, testIdentity("b"), 1, []store.CorpusSendSeed{seed})
	})
	if !errors.Is(err, store.ErrScenarioRevisionConflict) {
		t.Fatalf("conflicting digest err = %v, want ErrScenarioRevisionConflict", err)
	}
	// Incomplete identity is rejected for new records.
	incomplete := testIdentity("a")
	incomplete.ContentDigest = ""
	err = store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(ctx, db, tenant, incomplete, 1, []store.CorpusSendSeed{seed})
	})
	if err == nil {
		t.Fatal("incomplete scenario identity must be rejected")
	}
}

// Historical rows with unknown (NULL) scenario identity stay unknown
// and byte-untouched when new identity-carrying runs are ensured;
// RLS tenant isolation remains in force after migration 000006.
func TestCorpusHistoricalNullIdentityAndRLS(t *testing.T) {
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("MigrateOnly: %v", err)
	}
	pool, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := "tenant-corpus-hist"
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'Hist', 'ask@pithomlabs.com')`, tenant); err != nil {
		t.Fatal(err)
	}
	// Simulate a pre-000006 historical row: digest recorded, identity NULL.
	if _, err := pool.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,'digest-legacy',1,1,'client','client@example.test','ask@pithomlabs.com','S','thread1','eff-legacy-1','m-legacy@chase.local','applied')`, tenant); err != nil {
		t.Fatal(err)
	}
	seed := store.CorpusSendSeed{
		Seq: 2, SenderRole: CorpusRoleClient, SenderEmail: "client@example.test",
		Recipient: "ask@pithomlabs.com", Subject: "S2", ThreadGroup: "thread1",
		EffectID: "eff-new-2", MessageIDHeader: "m2@chase.local",
	}
	if err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(ctx, db, tenant, testIdentity("c"), 1, []store.CorpusSendSeed{seed})
	}); err != nil {
		t.Fatal(err)
	}
	var legacyHash string
	var legacyID, legacyRev *string
	var legacyRevInt *int
	if err := pool.QueryRow(ctx, `SELECT manifest_hash, scenario_id::text, scenario_revision::text FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id='eff-legacy-1'`, tenant).Scan(&legacyHash, &legacyID, &legacyRev); err != nil {
		t.Fatal(err)
	}
	_ = legacyRevInt
	if legacyHash != "digest-legacy" || legacyID != nil || legacyRev != nil {
		t.Fatalf("historical row mutated: hash=%q id=%v rev=%v", legacyHash, legacyID, legacyRev)
	}
	var newID string
	var newRev int
	if err := pool.QueryRow(ctx, `SELECT scenario_id, scenario_revision FROM chase_corpus_sends WHERE tenant_id=$1 AND effect_id='eff-new-2'`, tenant).Scan(&newID, &newRev); err != nil {
		t.Fatal(err)
	}
	if newID != "acme-invoice-dispute" || newRev != 1 {
		t.Fatalf("new row identity = %q/%d", newID, newRev)
	}
	// RLS policy still present and tenant-scoped.
	var policyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_policies WHERE tablename='chase_corpus_sends' AND policyname='chase_corpus_sends_tenant_isolation'`).Scan(&policyCount); err != nil {
		t.Fatal(err)
	}
	if policyCount != 1 {
		t.Fatalf("RLS policy count = %d, want 1", policyCount)
	}
}
