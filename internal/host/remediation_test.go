package host

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

func (gw *goldenWorld) coreGet(t *testing.T, path, token string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, gw.core.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Cookie", webauth.CookieName+"="+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := make([]byte, 0)
	buf := make([]byte, 8192)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
		}
		if rerr != nil {
			break
		}
	}
	return resp.StatusCode, body
}

func (gw *goldenWorld) driveRole2AToApproval(t *testing.T) (string, domain.Approval) {
	t.Helper()
	h := gw.host
	ctx := context.Background()
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail, "ct", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
	var runOut app.RunRequestOutput
	if code := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-rem-first"}, &runOut); code != 200 {
		t.Fatalf("run-agent HTTP %d", code)
	}
	pollToken, err := gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: pollToken})
	if err != nil {
		t.Fatal(err)
	}
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil {
		t.Fatalf("agent poll = %+v, %v", assign, err)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err != nil {
		t.Fatalf("agent ExecuteRun: %v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		state := gw.dashboardHTTP(t, sess)
		if state.UIState == "needs_approval" && state.Approval != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("approval not prepared after 15s (state=%s)", state.UIState)
		}
		time.Sleep(50 * time.Millisecond)
	}
	var approval domain.Approval
	if err := h.Pool.QueryRow(ctx, `SELECT id, payload_digest, expires_at FROM chase_approvals WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 1`, DemoTenantID).Scan(&approval.ID, &approval.PayloadDigest, &approval.ExpiresAt); err != nil {
		t.Fatal(err)
	}
	approval.TenantID = DemoTenantID
	return sess, approval
}

func TestOwnerAPIRoutesRequireMembershipAndGrants(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	ownerSess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	outsiderSess, err := h.CreateSession(ctx, DemoTenantID, "outsider@evil.test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// Unknown principal has a session row but no membership: all Owner APIs deny.
	if code, _ := gw.coreGet(t, "/api/dashboard", outsiderSess); code != http.StatusForbidden {
		t.Fatalf("outsider dashboard status = %d, want 403", code)
	}
	if code := gw.corePost(t, "/api/run-agent", outsiderSess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-rem-outsider"}, nil); code != http.StatusForbidden {
		t.Fatalf("outsider run-agent status = %d, want 403", code)
	}
	if code, _ := gw.coreGet(t, "/api/dashboard", ownerSess); code != http.StatusOK {
		t.Fatalf("owner dashboard status = %d, want 200", code)
	}
	// Removing the API v3 grant denies even a valid Owner session.
	if err := h.Grants.Revoke(ctx, DemoTenantID, h.Cfg.OwnerEmail, "op:"+app.OpDashboardGet, app.PermDashboard); err != nil {
		t.Fatal(err)
	}
	if code, _ := gw.coreGet(t, "/api/dashboard", ownerSess); code != http.StatusForbidden {
		t.Fatalf("dashboard after grant revoke status = %d, want 403", code)
	}
	if err := h.Grants.Grant(ctx, DemoTenantID, h.Cfg.OwnerEmail, "op:"+app.OpDashboardGet, app.PermDashboard); err != nil {
		t.Fatal(err)
	}
	// Stripe Checkout is an API v3 Command with a grant and persists only SaaS mapping.
	if err := h.Grants.Revoke(ctx, DemoTenantID, h.Cfg.OwnerEmail, "op:"+app.OpStripeCheckout, app.PermStripeCheckout); err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/api/stripe/checkout", ownerSess, app.StripeCheckoutInput{Plan: "standard", CheckoutID: "co-1"}, nil); code != http.StatusForbidden {
		t.Fatalf("stripe without grant status = %d, want 403", code)
	}
	if err := h.Grants.Grant(ctx, DemoTenantID, h.Cfg.OwnerEmail, "op:"+app.OpStripeCheckout, app.PermStripeCheckout); err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/api/stripe/checkout", ownerSess, app.StripeCheckoutInput{Plan: "standard"}, nil); code != http.StatusBadRequest {
		t.Fatalf("stripe without nonce status = %d, want 400", code)
	}
	var stripeOut app.StripeCheckoutOutput
	if code := gw.corePost(t, "/api/stripe/checkout", ownerSess, app.StripeCheckoutInput{Plan: "standard", CheckoutID: "co-1"}, &stripeOut); code != http.StatusOK {
		t.Fatalf("stripe checkout status = %d", code)
	}
	if stripeOut.SessionID == "" || stripeOut.URL == "" {
		t.Fatalf("stripe checkout output = %+v", stripeOut)
	}
	var checkouts int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_stripe_checkouts WHERE tenant_id=$1 AND session_id=$2`, DemoTenantID, stripeOut.SessionID).Scan(&checkouts); err != nil {
		t.Fatal(err)
	}
	if checkouts != 1 {
		t.Fatalf("stripe checkout rows = %d, want 1", checkouts)
	}
	var payState string
	if err := h.Pool.QueryRow(ctx, `SELECT payment_state FROM chase_invoices WHERE id=$1`, DemoInvoiceID).Scan(&payState); err != nil {
		t.Fatal(err)
	}
	if payState != domain.PaymentUnpaid {
		t.Fatalf("Stripe checkout changed invoice payment_state to %q", payState)
	}
}

// P0 regression (D8, v0.1.0): approvals are prepared for Owner
// inspection only. There is no approve/send route, no external
// action is created, and the provider is never called.
func TestCustomerDeliveryUnavailablePreparedState(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	state := gw.dashboardHTTP(t, sess)
	if state.UIState != "needs_approval" || state.Approval == nil || state.Proposal == nil {
		t.Fatalf("prepared state = %+v", state.UIState)
	}
	if !strings.Contains(state.Proposal.Body, "Amount: 6000.00 USD") {
		t.Fatalf("prepared proposal body lost exact payload: %q", state.Proposal.Body)
	}
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code == http.StatusOK {
		t.Fatal("approve route unexpectedly succeeded; customer delivery must be unavailable")
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail hits = %d, want 0 (no send execution)", gw.gmailHits.Load())
	}
	var status string
	var actions int
	ctx := context.Background()
	if err := gw.host.Pool.QueryRow(ctx, `SELECT status FROM chase_approvals WHERE tenant_id=$1 AND id=$2`, DemoTenantID, approval.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := gw.host.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_external_actions WHERE tenant_id=$1 AND approval_id=$2`, DemoTenantID, approval.ID).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if status != domain.ApprovalPending || actions != 0 {
		t.Fatalf("approval status=%q actions=%d, want pending/0 (prepared only)", status, actions)
	}
}

// Legacy UNKNOWN outcomes (pre-removal actions) still block the UI:
// the case derivation must surface them instead of needs_approval.
func TestGmailUnknownOutcomePersistsAndBlocksUI(t *testing.T) {
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	seedLegacyAction(t, gw, approval.ID, domain.ActionUnknown, "eff-legacy-unknown", "", "")
	state := waitDashboardState(t, gw, sess, "blocked", domain.BlockedGmailOutcomeUnknown)
	if state.BlockedMessage != "Gmail send outcome UNKNOWN — do not retry automatically." {
		t.Fatalf("blocked message = %q", state.BlockedMessage)
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail hits = %d, want 0 (no send execution in v0.1.0)", gw.gmailHits.Load())
	}
}

func hPoolQuery(t *testing.T, gw *goldenWorld, sql string, arg any, dest any) error {
	t.Helper()
	return gw.host.Pool.QueryRow(context.Background(), sql, arg).Scan(dest)
}

func TestAgentContextRequiresConnectedGmail(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var runOut app.RunRequestOutput
	if code := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-rem-context"}, &runOut); code != 200 {
		t.Fatalf("run-agent HTTP %d", code)
	}
	pollToken, _ := gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	ag, _ := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: pollToken})
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil {
		t.Fatalf("poll = %+v, %v", assign, err)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("agent run proceeded without connected Gmail")
	}
	var state, code string
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		r, rerr := store.GetRun(ctx, db, DemoTenantID, runOut.RunID)
		state, code = r.Status, r.ErrorCode
		return rerr
	}); err != nil {
		t.Fatal(err)
	}
	if state != domain.RunFailed || code != domain.BlockedGmailExpired {
		t.Fatalf("run without Gmail = %s/%s, want failed/gmail_expired", state, code)
	}
	var proposals int
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_proposals WHERE invoice_id=$1`, DemoInvoiceID).Scan(&proposals)
	if proposals != 0 {
		t.Fatalf("proposals = %d, want 0", proposals)
	}
}

func TestStrictJSONDecodingRejectsEmptyAndTrailing(t *testing.T) {
	for _, body := range []string{"", "   ", `{"a":1} {"b":2}`, `{"a":1} trailing`} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var out map[string]any
		if err := decodeJSON(req, &out); err == nil {
			t.Errorf("decodeJSON accepted %q", body)
		}
	}
	var out map[string]any
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	if err := decodeJSON(req, &out); err != nil {
		t.Fatalf("valid JSON rejected: %v", err)
	}
}

func TestConcurrentAddRunEventUsesAtomicSequence(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.CreateAgentRun(ctx, db, DemoTenantID, DemoInvoiceID, "run-seq-race")
	}); err != nil {
		t.Fatal(err)
	}
	const n = 16
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			errs <- store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
				return store.AddRunEvent(ctx, db, DemoTenantID, "run-seq-race", domain.StepGmailRetrieving, "running", "event")
			})
		}()
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent AddRunEvent: %v", err)
		}
	}
	var count int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE tenant_id=$1 AND run_id='run-seq-race'`, DemoTenantID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != n {
		t.Fatalf("event rows = %d, want %d", count, n)
	}
}

func TestSeedDemoRefusesNonLocalDatabase(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.LocalDB = false
	if err := gw.host.SeedDemo(context.Background(), mustCorpusScenario()); err == nil {
		t.Fatal("SeedDemo accepted a non-local database")
	}
}

func TestFlowApplyHelperSingleUseAndIncompleteReceipt(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	tenantID := DemoTenantID
	owner := h.Cfg.OwnerEmail
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		if err := store.CreateAgentRun(ctx, db, tenantID, DemoInvoiceID, "run-apply-test"); err != nil {
			return err
		}
		if err := store.InsertProposal(ctx, db, domain.Proposal{
			ID: "prop-apply-test", TenantID: tenantID, RunID: "run-apply-test", InvoiceID: DemoInvoiceID,
			BaseRevision: 1, ClientEmail: "billing@acme.test", Subject: "Re: Invoice INV-001",
			Body: "Response body", Action: "respond_to_dispute", Digest: "digest", Status: domain.ProposalPending,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			return err
		}
		inv, err := store.GetInvoice(ctx, db, tenantID, DemoInvoiceID)
		if err != nil {
			return err
		}
		client, err := store.GetClient(ctx, db, tenantID, inv.ClientID)
		if err != nil {
			return err
		}
		binding := domain.DeliveryBinding{From: "chase@chase.local", Provider: "local", Mode: "local", ProviderVersion: "local:v1"}
		payload := domain.ApprovalPayloadFor(tenantID, owner, inv, client,
			"respond_to_dispute", "Re: Invoice INV-001", "Response body", binding,
			domain.MessageIDFor("prop-apply-test", binding.From), "", "")
		approval, err := domain.NewApproval(tenantID, owner, "prop-apply-test", payload, time.Now().UTC())
		if err != nil {
			return err
		}
		approval.ID = "appr-apply-test"
		return store.InsertApproval(ctx, db, approval)
	}); err != nil {
		t.Fatal(err)
	}
	in := app.GmailSendInput{
		TenantID: tenantID, InvoiceID: DemoInvoiceID, ProposalID: "prop-apply-test",
		ApprovalID: "appr-apply-test", ActionID: "act_apply_test",
		Recipient: "billing@acme.test", Subject: "Re: Invoice INV-001", Body: "Response body",
		From: "chase@chase.local", Provider: "local", Mode: "local", ProviderVersion: "local:v1",
		MessageID: domain.MessageIDFor("prop-apply-test", "chase@chase.local"),
	}
	var digest string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		a, err := store.GetApproval(ctx, db, tenantID, "appr-apply-test")
		if err != nil {
			return err
		}
		digest = a.PayloadDigest
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	in.PayloadDigest = digest
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return h.Service.ApplyApprovalForWriter(ctx, db, in)
	}); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return h.Service.ApplyApprovalForWriter(ctx, db, in)
	}); !errors.Is(err, domain.ErrApprovalConsumed) {
		t.Fatalf("second apply err = %v, want ErrApprovalConsumed", err)
	}
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return h.Service.RecordEmailResult(ctx, db, in, providers.EmailDeliveryResponse{
			Outcome: providers.EmailApplied, Provider: "local",
			ProviderMessageID: "gm-1", ProviderThreadID: "th-1", EffectID: "effect-1", MessageID: in.MessageID,
		})
	}); err != nil {
		t.Fatalf("record valid result: %v", err)
	}
	var actions int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_external_actions WHERE tenant_id=$1 AND approval_id='appr-apply-test'`, tenantID).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if actions != 1 {
		t.Fatalf("external actions = %d, want 1", actions)
	}
	// A malformed/incomplete receipt is refused before any success state.
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return h.Service.RecordEmailResult(ctx, db, in, providers.EmailDeliveryResponse{
			Outcome: providers.EmailApplied, ProviderMessageID: "",
		})
	}); err == nil {
		t.Fatal("incomplete Gmail receipt accepted")
	}
}

// P2 regression: a partially failed Gmail sync (one message fetched,
// one recorded failed and still failing on retry) must be flagged
// everywhere the correspondence is presented — never silently
// treated as complete — while the review still proceeds.
func TestGmailPartialSyncFlagsIncomplete(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.RecordGmailSyncFailure(ctx, db, DemoTenantID, "gm-missing-404", "http_404")
	}); err != nil {
		t.Fatal(err)
	}
	sess, _ := gw.driveRole2AToApproval(t)
	state := gw.dashboardHTTP(t, sess)
	if !state.CorrespondenceIncomplete {
		t.Fatal("dashboard did not flag correspondence_incomplete after partial sync failure")
	}
	if state.Proposal == nil || !strings.Contains(state.Proposal.Limitations, "incomplete") {
		t.Fatalf("proposal limitations = %q, want incompleteness disclosed", state.Proposal.Limitations)
	}
	// The failure stays recorded for retry (not cleared, not hidden).
	var failed int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_sync_failures WHERE tenant_id=$1 AND gmail_id='gm-missing-404'`, DemoTenantID).Scan(&failed); err != nil {
		t.Fatal(err)
	}
	if failed != 1 {
		t.Fatalf("unresolved sync failures = %d, want 1 (retry-eligible)", failed)
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail send hits = %d, want 0", gw.gmailHits.Load())
	}
}
