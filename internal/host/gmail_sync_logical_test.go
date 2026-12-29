package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

type fakeSyncReader struct {
	gets     map[string]providers.GmailMessage
	getErrs  map[string]error
	listed   []providers.GmailMessage
	failures []providers.GmailFetchFailure
}

func (f *fakeSyncReader) Get(_ context.Context, id string) (providers.GmailMessage, error) {
	if err := f.getErrs[id]; err != nil {
		return providers.GmailMessage{}, err
	}
	m, ok := f.gets[id]
	if !ok {
		return providers.GmailMessage{}, errors.New("not found")
	}
	return m, nil
}

func (f *fakeSyncReader) ListRecentDetailed(context.Context, string, int) ([]providers.GmailMessage, []providers.GmailFetchFailure, error) {
	return f.listed, f.failures, nil
}

// Two corpus messages delivered as separate provider threads share
// one logical corpus thread. Sync must group them logically (the
// Acme-bearing first message binds the case for both) while
// preserving provider thread IDs, and a failed fetch must stay
// retry-eligible instead of being lost.
func TestSyncGmailLogicalGroupingAndFailureRetry(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	var client domain.Client
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var gerr error
		client, gerr = store.GetClient(ctx, db, DemoTenantID, DemoClientID)
		return gerr
	}); err != nil {
		t.Fatal(err)
	}
	seedCorpusSend := func(seq int, providerID, providerThread, effect string) {
		err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
			_, err := db.Exec(ctx, `
INSERT INTO chase_corpus_sends (tenant_id, manifest_hash, generation, seq, sender_role, thread_group, effect_id, status, provider_message_id, provider_thread_id)
VALUES ($1,'mh-sync',1,$2,'client','thread4',$3,'applied',$4,$5)
ON CONFLICT (tenant_id, effect_id) DO NOTHING`,
				DemoTenantID, seq, effect, providerID, providerThread)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seedCorpusSend(11, "gm-11", "th-11", "eff-sync-11")
	seedCorpusSend(12, "gm-12", "th-12", "eff-sync-12")

	msg11 := providers.GmailMessage{
		ID: "gm-11", ThreadID: "th-11", From: client.ContactEmail, To: DemoOwnerEmailForSync(t, gw),
		Subject: "Re: Delivery accepted",
		Body:    "Confirming that Acme accepted the December design delivery on December 16. We are still reviewing the invoice hours before payment.",
	}
	msg12 := providers.GmailMessage{
		ID: "gm-12", ThreadID: "th-12", From: client.ContactEmail, To: DemoOwnerEmailForSync(t, gw),
		Subject: "Re: Delivery accepted",
		Body:    "The acceptance covers the December delivery; it does not by itself resolve our question about the 30-hour versus 40-hour allocation.",
	}

	// Sync 1: gm-11 fetch fails (recorded), gm-12 lists alone and
	// stays unbound (no Acme signal on its own).
	r1 := &fakeSyncReader{
		gets:     map[string]providers.GmailMessage{"gm-12": msg12},
		getErrs:  map[string]error{"gm-11": &providers.ProviderHTTPError{Op: "gmail.get", Status: 500}},
		listed:   []providers.GmailMessage{msg12},
		failures: []providers.GmailFetchFailure{{ID: "gm-11", Class: "http_500"}},
	}
	if _, err := h.syncGmailWithReader(ctx, r1, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	assertGmailRow := func(id, wantClient, wantLogical string) {
		var c, inv, logical, threadID string
		err := h.Pool.QueryRow(ctx, `SELECT COALESCE(client_id,''), COALESCE(invoice_id,''), logical_thread_id, thread_id FROM chase_gmail_messages WHERE tenant_id=$1 AND id=$2`, DemoTenantID, id).Scan(&c, &inv, &logical, &threadID)
		if err != nil {
			t.Fatalf("%s row: %v", id, err)
		}
		if c != wantClient || logical != wantLogical || threadID == "" {
			t.Fatalf("%s client=%q logical=%q thread=%q, want client=%q logical=%q", id, c, logical, threadID, wantClient, wantLogical)
		}
	}
	assertGmailRow("gm-12", "", "thread4")
	var failureCount int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_sync_failures WHERE tenant_id=$1 AND gmail_id='gm-11'`, DemoTenantID).Scan(&failureCount); err != nil {
		t.Fatal(err)
	}
	if failureCount != 1 {
		t.Fatalf("sync failures for gm-11 = %d, want 1 recorded (retry-eligible)", failureCount)
	}

	// Sync 2: retry phase fetches gm-11 successfully; listing empty.
	// Logical grouping now binds BOTH messages to the case.
	r2 := &fakeSyncReader{gets: map[string]providers.GmailMessage{"gm-11": msg11}}
	if _, err := h.syncGmailWithReader(ctx, r2, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	assertGmailRow("gm-11", DemoClientID, "thread4")
	var inv11 string
	if err := h.Pool.QueryRow(ctx, `SELECT invoice_id FROM chase_gmail_messages WHERE tenant_id=$1 AND id='gm-11'`, DemoTenantID).Scan(&inv11); err != nil {
		t.Fatal(err)
	}
	if inv11 != DemoInvoiceID {
		t.Fatalf("gm-11 invoice = %q, want %s", inv11, DemoInvoiceID)
	}
	// gm-12 becomes case-visible through the logical sibling clause
	// (its own row was inserted unbound in sync 1).
	var caseCount int
	if err := h.Pool.QueryRow(ctx, `
SELECT count(*) FROM chase_gmail_messages
WHERE tenant_id=$1 AND (
  (client_id=$2 AND (invoice_id=$3 OR invoice_id=''))
  OR (logical_thread_id <> '' AND EXISTS (
    SELECT 1 FROM chase_gmail_messages b
    WHERE b.tenant_id=$1 AND b.client_id=$2 AND b.invoice_id=$3
      AND b.logical_thread_id = chase_gmail_messages.logical_thread_id)))`,
		DemoTenantID, DemoClientID, DemoInvoiceID).Scan(&caseCount); err != nil {
		t.Fatal(err)
	}
	// Baseline golden rows excluded: assert specifically our two IDs via the store API instead.
	var msgs []store.GmailMessageFull
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var lerr error
		msgs, lerr = store.ListGmailMessagesForCase(ctx, db, DemoTenantID, DemoClientID, DemoInvoiceID, 50)
		return lerr
	}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range msgs {
		seen[m.ID] = true
	}
	if !seen["gm-11"] || !seen["gm-12"] {
		t.Fatalf("case messages missing logical pair (gm-11=%v gm-12=%v, total %d)", seen["gm-11"], seen["gm-12"], len(msgs))
	}
	// Failure record cleared after successful retry.
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_sync_failures WHERE tenant_id=$1 AND gmail_id='gm-11'`, DemoTenantID).Scan(&failureCount); err != nil {
		t.Fatal(err)
	}
	if failureCount != 0 {
		t.Fatalf("sync failures after retry = %d, want 0 (cleared)", failureCount)
	}
	_ = caseCount
	_ = time.Now
}

func DemoOwnerEmailForSync(t *testing.T, gw *goldenWorld) string {
	t.Helper()
	var email string
	ctx := context.Background()
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		tenant, gerr := store.GetTenant(ctx, db, DemoTenantID)
		if gerr != nil {
			return gerr
		}
		email = tenant.OwnerEmail
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return email
}
