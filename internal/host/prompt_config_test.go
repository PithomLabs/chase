package host

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/dbenv"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

func TestGmailMatchCaseThreadStrictCandidateBinding(t *testing.T) {
	candidates := []store.CaseCandidate{
		{ClientID: "c1", ClientName: "Acme Studio", ContactEmail: "billing@acme.test", InvoiceID: "i1", InvoiceNumber: "INV-001"},
		{ClientID: "c2", ClientName: "Beta LLC", ContactEmail: "ap@beta.test", InvoiceID: "i2", InvoiceNumber: "INV-002"},
	}
	msg := func(from, subject, body string) []providers.GmailMessage {
		return []providers.GmailMessage{{ID: "m1", ThreadID: "t1", From: from, Subject: subject, Body: body}}
	}
	t.Run("distractor from trusted contact stays unbound", func(t *testing.T) {
		h := &Host{}
		if _, ok := h.matchCaseThread(msg("billing@acme.test", "New logo project", "Separate logo work unrelated to invoice INV-001."), candidates); ok {
			t.Fatal("distractor thread was auto-bound")
		}
	})
	t.Run("distractor from configured sender stays unbound", func(t *testing.T) {
		h := &Host{Cfg: Config{ClientSenderEmails: "billing@acme.test"}}
		if _, ok := h.matchCaseThread(msg("billing@acme.test", "New logo project quote", "Please quote a logo; unrelated to invoice INV-001."), candidates); ok {
			t.Fatal("trusted-sender distractor was auto-bound")
		}
	})
	t.Run("two candidates sharing sender resolves unique invoice", func(t *testing.T) {
		h := &Host{Cfg: Config{ClientSenderEmails: "shared@example.test"}}
		got, ok := h.matchCaseThread(msg("shared@example.test", "Question about INV-002", "Can you confirm the balance?"), []store.CaseCandidate{
			candidates[0], {ClientID: "c2", ClientName: "Beta LLC", ContactEmail: "shared@example.test", InvoiceID: "i2", InvoiceNumber: "INV-002"},
		})
		if !ok || got.ClientID != "c2" {
			t.Fatalf("shared sender match = %+v ok=%v, want c2", got, ok)
		}
	})
	t.Run("two candidates same sender no signal is ambiguous", func(t *testing.T) {
		h := &Host{Cfg: Config{ClientSenderEmails: "shared@example.test"}}
		if _, ok := h.matchCaseThread(msg("shared@example.test", "Hello", "Checking in on the invoice."), []store.CaseCandidate{
			{ClientID: "c1", ClientName: "Acme Studio", ContactEmail: "shared@example.test", InvoiceID: "i1", InvoiceNumber: "INV-001"},
			{ClientID: "c2", ClientName: "Beta LLC", ContactEmail: "shared@example.test", InvoiceID: "i2", InvoiceNumber: "INV-002"},
		}); ok {
			t.Fatal("ambiguous shared-sender thread auto-bound")
		}
	})
	t.Run("empty sender list does not bind unknown sender", func(t *testing.T) {
		h := &Host{}
		if _, ok := h.matchCaseThread(msg("unknown@example.test", "INV-001", "Question about INV-001"), candidates); ok {
			t.Fatal("unknown sender auto-bound")
		}
	})
	t.Run("trusted sender with positive case signal binds", func(t *testing.T) {
		h := &Host{Cfg: Config{ClientSenderEmails: "client@example.test"}}
		got, ok := h.matchCaseThread(msg("client@example.test", "Re: Delivery accepted", "Acme accepted the delivery; reviewing the invoice hours."), candidates)
		if !ok || got.ClientID != "c1" {
			t.Fatalf("positive trusted thread = %+v ok=%v", got, ok)
		}
	})
}

func TestGmailSyncAndStripeHTTPRequireConvergentNonces(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	setupConnectedGmailForTest(t, gw)
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "nonce-msg-1", ThreadID: "nonce-thread-1", From: "billing@acme.test",
		To: h.Cfg.OwnerEmail, Subject: "Invoice INV-001", Body: "Question about INV-001", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	owner, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/api/gmail/sync", owner, map[string]any{}, nil); code != http.StatusBadRequest {
		t.Fatalf("sync without nonce status = %d, want 400", code)
	}
	for i := 0; i < 2; i++ {
		if code := gw.corePost(t, "/api/gmail/sync", owner, app.GmailSyncInput{SyncID: "http-sync-1"}, nil); code != http.StatusOK {
			t.Fatalf("sync retry %d status = %d", i, code)
		}
	}
	var syncRows int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_command_results WHERE logical_key='gmail-sync:http-sync-1'`).Scan(&syncRows); err != nil {
		t.Fatal(err)
	}
	if syncRows != 1 {
		t.Fatalf("same sync nonce rows = %d, want 1", syncRows)
	}
	if code := gw.corePost(t, "/api/gmail/sync", owner, app.GmailSyncInput{SyncID: "http-sync-2"}, nil); code != http.StatusOK {
		t.Fatalf("fresh sync nonce status = %d", code)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_command_results WHERE logical_key LIKE 'gmail-sync:%'`).Scan(&syncRows); err != nil {
		t.Fatal(err)
	}
	if syncRows != 2 {
		t.Fatalf("fresh sync nonce rows = %d, want 2", syncRows)
	}
	if code := gw.corePost(t, "/api/stripe/checkout", owner, app.StripeCheckoutInput{Plan: "standard"}, nil); code != http.StatusBadRequest {
		t.Fatalf("stripe without nonce status = %d, want 400", code)
	}
	for i := 0; i < 2; i++ {
		if code := gw.corePost(t, "/api/stripe/checkout", owner, app.StripeCheckoutInput{Plan: "standard", CheckoutID: "http-co-1"}, nil); code != http.StatusOK {
			t.Fatalf("checkout retry %d status = %d", i, code)
		}
	}
	var checkoutRows int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_command_results WHERE logical_key='chase-saas-subscription:http-co-1'`).Scan(&checkoutRows); err != nil {
		t.Fatal(err)
	}
	if checkoutRows != 1 {
		t.Fatalf("same checkout nonce rows = %d, want 1", checkoutRows)
	}
}

func TestGmailSweepFinalizesProviderAppliedAttempt(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	_, approval := gw.driveRole2AToApproval(t)
	// Create a pending action through the single hardened approval helper.
	var proposal domain.Proposal
	var inv domain.Invoice
	var client domain.Client
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		fullApproval, err := store.GetApproval(ctx, db, DemoTenantID, approval.ID)
		if err != nil {
			return err
		}
		proposal, err = store.GetProposal(ctx, db, DemoTenantID, fullApproval.ProposalID)
		if err != nil {
			return err
		}
		inv, err = store.GetInvoice(ctx, db, DemoTenantID, proposal.InvoiceID)
		if err != nil {
			return err
		}
		client, err = store.GetClient(ctx, db, DemoTenantID, inv.ClientID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	in := app.GmailSendInput{
		TenantID: DemoTenantID, InvoiceID: inv.ID, ProposalID: proposal.ID,
		ApprovalID: approval.ID, ActionID: "act_" + proposal.ID,
		Recipient: client.ContactEmail, Subject: proposal.Subject, Body: proposal.Body,
		PayloadDigest: approval.PayloadDigest, MessageID: domain.MessageIDFor(proposal.ID, "chase@chase.local"),
		Owner: approval.Owner, InvoiceNumber: inv.Number, InvoiceRevision: inv.Revision,
		Action: proposal.Action,
		From:   "chase@chase.local", Provider: "local", Mode: "local", ProviderVersion: "local:v1",
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return h.Service.ApplyApprovalForWriter(ctx, db, in)
	}); err != nil {
		t.Fatalf("apply helper: %v", err)
	}
	if err := h.recordDeliveryProviderApplied(ctx, providers.EmailDeliveryRequest{
		TenantID: DemoTenantID, InvoiceID: inv.ID, ProposalID: proposal.ID, ApprovalID: approval.ID,
		To: client.ContactEmail, Subject: proposal.Subject, TextBody: proposal.Body,
		MessageID: in.MessageID,
	}, providers.EmailDeliveryResponse{
		Outcome: providers.EmailApplied, Provider: "local",
		ProviderMessageID: "gm-stale", ProviderThreadID: "th-stale",
		MessageID: in.MessageID,
	}, "eff-stale-1"); err != nil {
		t.Fatalf("record provider-applied attempt: %v", err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(ctx, `UPDATE chase_gmail_send_attempts SET updated_at=now()-interval '2 minutes'
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, in.ActionID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	n, err := h.SweepStaleGmailAttempts(ctx, time.Now().UTC().Add(-30*time.Second))
	if err != nil || n != 1 {
		t.Fatalf("sweep updated=%d err=%v, want 1", n, err)
	}
	var status, effectID string
	if err := h.Pool.QueryRow(ctx, `SELECT status, effect_id FROM chase_external_actions WHERE tenant_id=$1 AND id=$2`,
		DemoTenantID, in.ActionID).Scan(&status, &effectID); err != nil {
		t.Fatal(err)
	}
	// E4: a provider-reported success finalizes to APPLIED through
	// the receipt transaction (not promoted to UNKNOWN), preserving
	// the recorded effect identity and provider evidence.
	if status != domain.ActionApplied || effectID != "eff-stale-1" {
		t.Fatalf("sweep action = %s/%q, want applied/eff-stale-1", status, effectID)
	}
	var audits int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_audit_records
WHERE tenant_id=$1 AND action='gmail.sent' AND object=$2`, DemoTenantID, in.ActionID).Scan(&audits); err != nil || audits < 1 {
		t.Fatalf("sweep audit count = %d err=%v", audits, err)
	}
	var attemptProviderID string
	if err := h.Pool.QueryRow(ctx, `SELECT provider_message_id FROM chase_gmail_send_attempts
WHERE tenant_id=$1 AND action_id=$2`, DemoTenantID, in.ActionID).Scan(&attemptProviderID); err != nil || attemptProviderID != "gm-stale" {
		t.Fatalf("attempt provider id = %q err=%v, want gm-stale preserved", attemptProviderID, err)
	}
}

func TestHostBuildRejectsUnsafeRuntimeRoles(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_build_bypass') THEN
  CREATE ROLE chase_build_bypass LOGIN PASSWORD 'chase_build_bypass_pw' NOSUPERUSER BYPASSRLS;
END IF;
IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_build_owner') THEN
  CREATE ROLE chase_build_owner LOGIN PASSWORD 'chase_build_owner_pw' NOSUPERUSER NOBYPASSRLS;
END IF; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `GRANT USAGE ON SCHEMA public TO chase_build_bypass;
GRANT USAGE ON SCHEMA public TO chase_build_owner;`); err != nil {
		t.Fatal(err)
	}
	makeCfg := func(runtimeUser, runtimePass string) Config {
		u, err := url.Parse(gw.cfg.DatabaseURL)
		if err != nil {
			t.Fatal(err)
		}
		if runtimeUser != "" {
			u.User = url.UserPassword(runtimeUser, runtimePass)
		}
		cfg := gw.cfg
		cfg.LocalDB = false
		cfg.DatabaseURL = u.String()
		cfg.MigrationDatabaseURL = gw.cfg.DatabaseURL + "&application_name=chase_migration_test"
		cfg.endpointPolicyForTest = &policy
		return cfg
	}
	// Current owner/superuser runtime role is rejected.
	if _, err := Build(ctx, makeCfg("", "")); err == nil || !strings.Contains(err.Error(), "privileged") {
		t.Fatalf("Build accepted privileged runtime role: %v", err)
	}
	// BYPASSRLS role is rejected.
	if _, err := Build(ctx, makeCfg("chase_build_bypass", "chase_build_bypass_pw")); err == nil || !strings.Contains(err.Error(), "privileged") {
		t.Fatalf("Build accepted BYPASSRLS runtime role: %v", err)
	}
	// NOBYPASSRLS role owning a CHASE table is rejected.
	var oldOwner string
	if err := h.Pool.QueryRow(ctx, `SELECT tableowner FROM pg_tables WHERE schemaname=current_schema() AND tablename='chase_clients'`).Scan(&oldOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `ALTER TABLE chase_clients OWNER TO chase_build_owner`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = h.Pool.Exec(ctx, `ALTER TABLE chase_clients OWNER TO `+oldOwner)
	}()
	if _, err := Build(ctx, makeCfg("chase_build_owner", "chase_build_owner_pw")); err == nil || !strings.Contains(err.Error(), "owns") {
		t.Fatalf("Build accepted table-owning runtime role: %v", err)
	}
}

// Regression (prompt8 matcher fix): ordinary negation/contrast
// language in relevant dispute correspondence must not suppress
// binding, while explicit invoice-exclusion language still excludes.
func TestMatchCaseThreadNegationRegressions(t *testing.T) {
	h := &Host{}
	threadMsg := func(from, subject, body string) []providers.GmailMessage {
		return []providers.GmailMessage{{ID: "m1", ThreadID: "t1", From: from, Subject: subject, Body: body}}
	}
	candidates := []store.CaseCandidate{
		{ClientID: "c1", ClientName: "Acme Studio", ContactEmail: "billing@acme.test", InvoiceID: "i1", InvoiceNumber: "INV-001"},
	}
	binds := []struct{ name, subject, body string }{
		{"contrast language", "Re: Question about invoice INV-001", "We are still checking whether all of it was senior design rather than support design."},
		{"ordinary negation", "Re: Question about invoice INV-001", "We do not want to pay the invoice until we reconcile the difference."},
		{"canonical thread1 shape", "Re: Question about invoice INV-001", "Our design lead thought delivery was closer to 30 hours, not 40. We do not want to pay until we reconcile."},
	}
	for _, tc := range binds {
		if _, ok := h.matchCaseThread(threadMsg("billing@acme.test", tc.subject, tc.body), candidates); !ok {
			t.Errorf("%s: relevant thread failed to bind", tc.name)
		}
	}
	excludes := []struct{ name, subject, body string }{
		{"explicit unrelated", "Wire confirmation", "Our accounting team sent a wire for PO-2025-44. Please do not confuse that wire with invoice INV-001."},
		{"explicit unrelated marker", "New logo project quote", "The logo work is unrelated to invoice INV-001; please keep it on a separate thread."},
	}
	for _, tc := range excludes {
		if _, ok := h.matchCaseThread(threadMsg("billing@acme.test", tc.subject, tc.body), candidates); ok {
			t.Errorf("%s: explicitly excluded thread bound to the case", tc.name)
		}
	}
}

func TestDefaultAgentLeaseTwoMinutes(t *testing.T) {
	if got := LoadConfig().AgentLease; got != 2*time.Minute {
		t.Fatalf("default AgentLease = %v, want 2m (prompt16 hierarchy top)", got)
	}
}
