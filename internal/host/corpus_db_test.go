package host

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/store"
)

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
		return store.EnsureCorpusRun(ctx, db, tenant, hash, 1, seeds)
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
