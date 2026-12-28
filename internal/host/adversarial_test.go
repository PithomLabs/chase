package host

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func signPollToken(t *testing.T, gw *goldenWorld, tenant string, at time.Time) string {
	t.Helper()
	tok, err := gw.keys.agentSigner.Sign(tenant, at)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestRole2ALongPollReconnectAndRedelivery(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, TokenSource: func(context.Context) (string, error) {
		return gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	}})
	if err != nil {
		t.Fatal(err)
	}

	// Explicit no-work poll: wait bounded window, return nil (no work).
	start := time.Now()
	got, err := ag.Poll(ctx)
	if err != nil || got != nil {
		t.Fatalf("idle Poll = %+v, %v; want nil,nil", got, err)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("idle poll elapsed = %v, want bounded long-poll", elapsed)
	}

	// Queue while the agent is between polls, then deliver.
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var runOut app.RunRequestOutput
	if code := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-adv-queue"}, &runOut); code != 200 {
		t.Fatalf("run-agent HTTP %d", code)
	}
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runOut.RunID {
		t.Fatalf("assigned poll = %+v, %v; want run %s", assign, err, runOut.RunID)
	}

	// A duplicate poll while the claim lease is live returns no work.
	if dup, err := ag.Poll(ctx); err != nil || dup != nil {
		t.Fatalf("duplicate live-claim poll = %+v, %v; want nil,nil", dup, err)
	}

	// Simulate a dropped delivery/response: the claim lease expires and the
	// SAME run ID is safely redelivered; no second run record is created.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(ctx, `UPDATE chase_agent_runs SET lease_until = now() - interval '1 second' WHERE id = $1`, runOut.RunID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	again, err := ag.Poll(ctx)
	if err != nil || again == nil || again.Run == nil || again.Run.ID != runOut.RunID {
		t.Fatalf("redelivered poll = %+v, %v; want same run %s", again, err, runOut.RunID)
	}
	var runs int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_runs WHERE invoice_id = $1`, DemoInvoiceID).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("run rows = %d, want exactly 1", runs)
	}

	// Expired and wrong-audience tokens are rejected before claim.
	expired := signPollToken(t, gw, DemoTenantID, time.Now().UTC().Add(-time.Hour))
	bad, _ := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: expired})
	if _, err := bad.Poll(ctx); err == nil {
		t.Fatal("expired poll token accepted")
	}
	wrongAudience, _ := gw.keys.coreIssuer.Sign(security.CoreTokenClaims{
		Tenant: DemoTenantID, Subject: security.ComponentAgent, Audience: security.AudienceAgentRun,
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	bad2, _ := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: wrongAudience})
	if _, err := bad2.Poll(ctx); err == nil {
		t.Fatal("wrong-audience poll token accepted")
	}
	// A component token is one-time (nonce replay guard).
	oneTime := signPollToken(t, gw, DemoTenantID, time.Now().UTC())
	agOne, _ := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: oneTime})
	if _, err := agOne.Poll(ctx); err != nil {
		t.Fatalf("first component-token poll failed: %v", err)
	}
	if _, err := agOne.Poll(ctx); err == nil {
		t.Fatal("replayed component token accepted")
	}
}

func TestTenantRLSIsolation(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	// Add a second tenant's row in the same database (fixture as owner).
	if err := store.InTenantTx(ctx, h.Pool, "tenant-beta", func(db store.DB) error {
		if _, err := db.Exec(ctx, `INSERT INTO chase_tenants (id,name,owner_email) VALUES ('tenant-beta','Beta','owner@beta.test') ON CONFLICT DO NOTHING`); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `INSERT INTO chase_clients (id,tenant_id,name,contact_email) VALUES ('client-beta','tenant-beta','Beta Client','ap@beta.test') ON CONFLICT DO NOTHING`); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `INSERT INTO chase_invoices (id,tenant_id,client_id,number,amount_minor,currency,due_date,payment_state,collection_state,revision)
VALUES ('inv-beta-1','tenant-beta','client-beta','B-001',10000,'USD',now(),'unpaid','disputed',1) ON CONFLICT DO NOTHING`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Create a non-superuser, NOBYPASSRLS test role.
	if _, err := h.Pool.Exec(ctx, `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_app_test') THEN CREATE ROLE chase_app_test LOGIN PASSWORD 'chase_app_test_pw' NOSUPERUSER NOBYPASSRLS; END IF; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `GRANT USAGE ON SCHEMA public TO chase_app_test; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO chase_app_test; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO chase_app_test;`); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(h.Cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("chase_app_test", "chase_app_test_pw")
	appPool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer appPool.Close()

	count := func(tenant string) int {
		t.Helper()
		tx, err := appPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if tenant != "" {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
				t.Fatal(err)
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM chase_invoices`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count(""); got != 0 {
		t.Fatalf("tenantless count = %d, want 0 (forced RLS)", got)
	}
	if got := count(DemoTenantID); got != 1 {
		t.Fatalf("tenant-acme count = %d, want 1", got)
	}
	if got := count("tenant-beta"); got != 1 {
		t.Fatalf("tenant-beta count = %d, want 1", got)
	}
	// Cross-tenant predicate is still empty under RLS.
	tx, _ := appPool.Begin(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	var cross int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM chase_invoices WHERE tenant_id = 'tenant-beta'`).Scan(&cross); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if cross != 0 {
		t.Fatalf("cross-tenant count = %d, want 0", cross)
	}
}

func TestDashboardBlockedReasons(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	read := func() domain.DashboardState {
		t.Helper()
		var st domain.DashboardState
		if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
			var err error
			st, err = h.Service.Dashboard(ctx, db, DemoTenantID, DemoInvoiceID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return st
	}
	// Gmail expired.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail, "ct", "v1", "expired")
	}); err != nil {
		t.Fatal(err)
	}
	st := read()
	if st.UIState != "blocked" || st.BlockedReason != domain.BlockedGmailExpired ||
		st.BlockedMessage != "Gmail authorization expired — reconnect the mailbox." {
		t.Fatalf("gmail expired state = %+v", st)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail, "ct", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
	// Run failure codes map to specific blocked reasons without generic errors.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.CreateAgentRun(ctx, db, DemoTenantID, DemoInvoiceID, "run-block")
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ code, msg string }{
		{domain.BlockedBoxUnverifiable, "Box document unverifiable"},
		{domain.BlockedPineconeNoCandidate, "No matching evidence found"},
		{domain.BlockedGoverningSOWAmbiguous, "Governing SOW ambiguous"},
		{domain.BlockedGoverningEvidenceMissing, "No governing agreement found"},
	} {
		if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
			_, err := db.Exec(ctx, `UPDATE chase_agent_runs SET status='failed', error_code=$1 WHERE id='run-block'`, tc.code)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		st = read()
		if st.BlockedReason != tc.code || !strings.Contains(st.BlockedMessage, tc.msg) {
			t.Fatalf("code %s -> %+v", tc.code, st)
		}
	}
	// Approval payload changed.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if _, err := db.Exec(ctx, `UPDATE chase_agent_runs SET status='completed', error_code='' WHERE id='run-block'`); err != nil {
			return err
		}
		if err := store.InsertProposal(ctx, db, domain.Proposal{
			ID: "prop-block", TenantID: DemoTenantID, RunID: "run-block", InvoiceID: DemoInvoiceID,
			BaseRevision: 1, ClientEmail: "billing@acme.test", Subject: "S", Body: "Changed body",
			Action: "respond_to_dispute", Digest: "x", Status: domain.ProposalPending, CreatedAt: time.Now().UTC(),
		}); err != nil {
			return err
		}
		return store.InsertApproval(ctx, db, domain.Approval{
			ID: "appr-block", TenantID: DemoTenantID, ProposalID: "prop-block", Owner: h.Cfg.OwnerEmail,
			Action: "respond_to_dispute", Recipient: "billing@acme.test", Subject: "S",
			BodyDigest: "old", PayloadDigest: "old-digest", InvoiceRevision: 1,
			Status: domain.ApprovalPending, ExpiresAt: time.Now().UTC().Add(time.Hour), CreatedAt: time.Now().UTC(),
		})
	}); err != nil {
		t.Fatal(err)
	}
	st = read()
	if st.BlockedReason != domain.BlockedApprovalPayloadChanged ||
		!strings.Contains(st.BlockedMessage, "Approved message changed") {
		t.Fatalf("payload changed state = %+v", st)
	}
	// Gmail UNKNOWN outcome.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if err := store.SetApprovalStatus(ctx, db, DemoTenantID, "appr-block", domain.ApprovalApproved); err != nil {
			return err
		}
		return store.InsertExternalAction(ctx, db, domain.ExternalAction{
			ID: "act-block", TenantID: DemoTenantID, ApprovalID: "appr-block",
			Provider: "gmail", Status: domain.ActionUnknown,
		})
	}); err != nil {
		t.Fatal(err)
	}
	st = read()
	if st.BlockedReason != domain.BlockedGmailOutcomeUnknown ||
		st.BlockedMessage != "Gmail send outcome UNKNOWN — do not retry automatically." {
		t.Fatalf("gmail unknown state = %+v", st)
	}
	// Escalation/pause.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := store.PauseInvoice(ctx, db, DemoTenantID, DemoInvoiceID, "Owner review requested")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	st = read()
	if st.BlockedReason != "paused" || st.BlockedMessage != "Case paused: Owner review requested" {
		t.Fatalf("paused state = %+v", st)
	}
}

func TestPaymentClaimAndMissingEvidenceFailClosed(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	// A correspondence payment claim never changes the invoice.
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.InsertGmailMessage(ctx, db, DemoTenantID, store.GmailMessageFull{
			GmailMessageRef: domain.GmailMessageRef{
				ID: "msg-paid-claim", ThreadID: "thread-paid", From: "billing@acme.test",
				To: h.Cfg.OwnerEmail, Subject: "We already paid INV-001",
				Snippet: "Payment sent in full.", ReceivedAt: time.Now().UTC(),
			},
			BodyText: "We already paid invoice INV-001 in full. Please stop collection.",
		})
	}); err != nil {
		t.Fatal(err)
	}
	var paymentState string
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		inv, err := store.GetInvoice(ctx, db, DemoTenantID, DemoInvoiceID)
		paymentState = inv.PaymentState
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if paymentState != domain.PaymentUnpaid {
		t.Fatalf("payment state after email claim = %q, want unpaid", paymentState)
	}

	// No evidence candidate: clear Pinecone and run Role 2a flow.
	gw.pinecone.Reset()
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail, "ct", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var runOut app.RunRequestOutput
	if code := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-adv-second"}, &runOut); code != 200 {
		t.Fatalf("run-agent HTTP %d", code)
	}
	pollToken := signPollToken(t, gw, DemoTenantID, time.Now().UTC())
	ag, _ := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: pollToken})
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil {
		t.Fatalf("poll = %+v, %v", assign, err)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("missing evidence did not fail closed")
	}
	var state string
	var code string
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		r, err := store.GetRun(ctx, db, DemoTenantID, runOut.RunID)
		state, code = r.Status, r.ErrorCode
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if state != domain.RunFailed || code != domain.BlockedPineconeNoCandidate {
		t.Fatalf("run after missing evidence = %s/%s, want failed/pinecone_no_candidate", state, code)
	}
	var proposals int
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_proposals WHERE invoice_id = $1`, DemoInvoiceID).Scan(&proposals)
	if proposals != 0 {
		t.Fatalf("proposals after missing evidence = %d, want 0", proposals)
	}
}

func TestStripeAndResendLocalDemos(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	out, err := h.Service.Providers.StripeCheckout(ctx, providers.StripeCheckoutRequest{
		TenantID: DemoTenantID, ClientEmail: "billing@acme.test", Plan: "demo",
	})
	if err != nil {
		t.Fatalf("StripeCheckout: %v", err)
	}
	if out.SessionID == "" || out.URL == "" {
		t.Fatalf("stripe output = %+v", out)
	}
	resp, err := h.Service.Notifications.SendApprovalNeeded(ctx, appNotificationRequest(DemoTenantID, h.Cfg.OwnerEmail, DemoInvoiceID))
	if err != nil {
		t.Fatalf("Resend notify: %v", err)
	}
	if resp.ProviderID == "" || len(gw.resend.Sent) != 1 {
		t.Fatalf("resend resp=%+v sent=%d", resp, len(gw.resend.Sent))
	}
}
