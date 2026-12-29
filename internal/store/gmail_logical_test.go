package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/dbenv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pithomlabs/chase/internal/domain"
)

func TestGmailLogicalThreadingAndSyncFailures(t *testing.T) {
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: gmail logical NOT RUN")
	}
	ctx := context.Background()
	maint, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()
	var suffixBytes [4]byte
	if _, err := rand.Read(suffixBytes[:]); err != nil {
		t.Fatal(err)
	}
	dbName := "chase_glogic_" + hex.EncodeToString(suffixBytes[:])
	t.Cleanup(func() {
		_, _ = maint.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
	})
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatal(err)
	}
	freshDSN := testDBDSN(t, dsn, dbName)
	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, freshDSN, policy); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const tenant = "tenant-glogic"
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'G', 'o@example.test')`, tenant); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	err = InTenantTx(ctx, pool, tenant, func(db DB) error {
		// Authoritative corpus delivery records (latest generation pairs).
		for _, row := range []struct {
			seq      int
			provider string
			pthread  string
			effect   string
		}{
			{11, "gm-11", "th-11", "eff-11"},
			{12, "gm-12", "th-12", "eff-12"},
		} {
			if _, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends (tenant_id, manifest_hash, generation, seq, sender_role, thread_group, effect_id, status, provider_message_id, provider_thread_id)
VALUES ($1,'mh',1,$2,'client','thread4',$3,'applied',$4,$5)`,
				tenant, row.seq, row.effect, row.provider, row.pthread); err != nil {
				return err
			}
		}
		// Bound sibling (msg-11 position) + unbound logical sibling (msg-12).
		if err := InsertGmailMessage(ctx, db, tenant, GmailMessageFull{
			GmailMessageRef: gmailRefForTest("gm-11", "th-11", "thread4", 11, now),
			BodyText:        "eleven", ClientID: "client-acme", InvoiceID: "inv-acme-001",
		}); err != nil {
			return err
		}
		if err := InsertGmailMessage(ctx, db, tenant, GmailMessageFull{
			GmailMessageRef: gmailRefForTest("gm-12", "th-12", "thread4", 12, now.Add(time.Minute)),
			BodyText:        "twelve",
		}); err != nil {
			return err
		}
		// Corpus lookup resolves logical identity authoritatively.
		group, seq, found := CorpusLogicalForGmailMessage(ctx, db, tenant, "gm-12")
		if !found || group != "thread4" || seq != 12 {
			return fmt.Errorf("corpus logical = %q/%d/%v, want thread4/12/true", group, seq, found)
		}
		if _, _, found := CorpusLogicalForGmailMessage(ctx, db, tenant, "gm-unknown"); found {
			return fmt.Errorf("unknown provider id must not resolve a logical thread")
		}
		// Sync failure record / retry list / clear.
		if err := RecordGmailSyncFailure(ctx, db, tenant, "gm-x", "http_500"); err != nil {
			return err
		}
		if err := RecordGmailSyncFailure(ctx, db, tenant, "gm-x", "timeout"); err != nil {
			return err
		}
		ids, err := ListGmailSyncFailureIDs(ctx, db, tenant, 10)
		if err != nil {
			return err
		}
		if len(ids) != 1 || ids[0] != "gm-x" {
			return fmt.Errorf("failure ids = %v, want [gm-x]", ids)
		}
		var attempts int
		var class string
		if err := db.QueryRow(ctx, `SELECT attempts, error_class FROM chase_gmail_sync_failures WHERE tenant_id=$1 AND gmail_id='gm-x'`, tenant).Scan(&attempts, &class); err != nil {
			return err
		}
		if attempts != 2 || class != "timeout" {
			return fmt.Errorf("failure row attempts=%d class=%q, want 2/timeout", attempts, class)
		}
		if err := ClearGmailSyncFailure(ctx, db, tenant, "gm-x"); err != nil {
			return err
		}
		// Case listing includes the unbound logical sibling.
		msgs, err := ListGmailMessagesForCase(ctx, db, tenant, "client-acme", "inv-acme-001", 10)
		if err != nil {
			return err
		}
		if len(msgs) != 2 {
			return fmt.Errorf("case messages = %d, want 2 (bound + logical sibling)", len(msgs))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func gmailRefForTest(id, threadID, logical string, seq int, at time.Time) domain.GmailMessageRef {
	return domain.GmailMessageRef{
		ID: id, ThreadID: threadID, From: "billing@acme.test", To: "ask@pithomlabs.com",
		Subject: "Re: Delivery accepted", Snippet: "s", LogicalThreadID: logical,
		CorpusSeq: seq, ReceivedAt: at,
	}
}
