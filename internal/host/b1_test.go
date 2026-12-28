package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func waitDashboardState(t *testing.T, gw *goldenWorld, sess, wantState, wantReason string) domain.DashboardState {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		code, body := gw.coreGet(t, "/api/dashboard", sess)
		if code == http.StatusOK {
			var state domain.DashboardState
			if err := json.Unmarshal(body, &state); err != nil {
				t.Fatal(err)
			}
			if state.UIState == wantState && (wantReason == "" || state.BlockedReason == wantReason) {
				return state
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("dashboard did not reach %s/%s: HTTP %d %s", wantState, wantReason, code, body)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func waitActionStatus(t *testing.T, gw *goldenWorld, approvalID, want string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var status string
		err := gw.host.Pool.QueryRow(context.Background(),
			`SELECT status FROM chase_external_actions WHERE tenant_id=$1 AND approval_id=$2`,
			DemoTenantID, approvalID).Scan(&status)
		if err == nil && status == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("external action status = %q (err=%v), want %q", status, err, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestGmail4xxIsNotAppliedFailsWithoutUnknownOrAutomaticRetry(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.gmailSendStatus = http.StatusBadRequest
	gw.gmailSendBody = `{"error":"invalid request"}`
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	waitActionStatus(t, gw, approval.ID, domain.ActionFailed)
	state := waitDashboardState(t, gw, sess, "blocked", domain.BlockedGmailNotApplied)
	if !strings.Contains(state.BlockedMessage, "nothing was sent") {
		t.Fatalf("blocked message = %q", state.BlockedMessage)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail hits = %d, want 1", gw.gmailHits.Load())
	}
	time.Sleep(500 * time.Millisecond)
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail was automatically retried after 4xx: hits=%d", gw.gmailHits.Load())
	}
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_audit_records WHERE tenant_id=$1 AND action='gmail.not_applied'`,
		DemoTenantID).Scan(new(int)); err != nil {
		t.Fatal(err)
	}
	var audits int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_audit_records WHERE tenant_id=$1 AND action='gmail.not_applied'`,
		DemoTenantID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("not_applied audits = %d err=%v, want 1", audits, err)
	}
	var actionEffect, attemptOutcome string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT x.effect_id, a.outcome FROM chase_external_actions x
LEFT JOIN chase_gmail_send_attempts a ON a.tenant_id=x.tenant_id AND a.action_id=x.id
WHERE x.tenant_id=$1 AND x.approval_id=$2`, DemoTenantID, approval.ID).Scan(&actionEffect, &attemptOutcome); err != nil {
		t.Fatal(err)
	}
	if actionEffect == "" || attemptOutcome != "not_applied" {
		t.Fatalf("not_applied evidence = effect=%q attempt=%q", actionEffect, attemptOutcome)
	}
	var receipt struct {
		ProviderRef string
	}
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT COALESCE(provider_ref,'') FROM chase_external_actions WHERE tenant_id=$1 AND approval_id=$2`,
		DemoTenantID, approval.ID).Scan(&receipt.ProviderRef); err != nil {
		t.Fatal(err)
	}
	if receipt.ProviderRef != "" {
		t.Fatalf("not-applied action has provider_ref %q", receipt.ProviderRef)
	}
}

func TestGmailMissingThreadIDIsAmbiguousUnknown(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.gmailSendStatus = http.StatusOK
	gw.gmailSendBody = `{"id":"gmail-only-id"}`
	// Deterministic synchronization: the reconcile list call signals
	// its start, blocks on the gate, then signals completion. No
	// sleeps are used as proof; deadlines are failsafes only.
	gw.reconcileStarted = make(chan struct{}, 1)
	gw.reconcileGate = make(chan struct{})
	gw.reconcileDone = make(chan struct{}, 1)
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	waitActionStatus(t, gw, approval.ID, domain.ActionUnknown)
	waitDashboardState(t, gw, sess, "blocked", domain.BlockedGmailOutcomeUnknown)
	// Reconciliation must be attempted; wait for its deterministic
	// start signal rather than polling a hit counter over time.
	select {
	case <-gw.reconcileStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("ambiguous response never attempted reconciliation")
	}
	// At this deterministic point the send already happened exactly
	// once and reconciliation is in flight (blocked on the gate).
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail hits at reconcile start = %d, want 1", gw.gmailHits.Load())
	}
	close(gw.reconcileGate)
	select {
	case <-gw.reconcileDone:
	case <-time.After(10 * time.Second):
		t.Fatal("reconcile list response never completed")
	}
	// The fake's list response contains no matching message, so the
	// terminal state stays UNKNOWN and no resend occurs. Assert the
	// persisted state directly.
	waitActionStatus(t, gw, approval.ID, domain.ActionUnknown)
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail was resent after ambiguous response: hits=%d", gw.gmailHits.Load())
	}
}

func TestGmailUnknownReconcilesToAppliedWithCompleteReceipt(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.gmailSendStatus = http.StatusOK
	gw.gmailSendBody = `{"unexpected":"malformed success"}`
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gmail-sent-1", ThreadID: "gmail-thread-sent-1",
		From: "owner@acme-demo.test", To: "billing@acme.test",
		Subject: "Re: Invoice INV-001", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	if state.Action == nil || state.Action.Status != domain.ActionApplied ||
		state.Action.ProviderRef != "gmail-sent-1" || state.Action.ThreadID != "gmail-thread-sent-1" || state.Action.EffectID == "" {
		t.Fatalf("reconciled action = %+v", state.Action)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail send hits = %d, want 1 (no duplicate provider call)", gw.gmailHits.Load())
	}
	var receiptEffect, receiptThread, raw string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT effect_id, thread_id, raw_evidence::text FROM chase_send_receipts
WHERE tenant_id=$1 AND effect_id=$2`, DemoTenantID, state.Action.EffectID).
		Scan(&receiptEffect, &receiptThread, &raw); err != nil {
		t.Fatal(err)
	}
	if receiptEffect == "" || receiptThread != "gmail-thread-sent-1" ||
		!strings.Contains(raw, `"reconciled"`) || !strings.Contains(raw, "true") {
		t.Fatalf("reconcile receipt incomplete: effect=%q thread=%q raw=%s", receiptEffect, receiptThread, raw)
	}
	var audits int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_audit_records WHERE tenant_id=$1 AND action='gmail.sent' AND object=$2`,
		DemoTenantID, state.Action.ID).Scan(&audits); err != nil || audits < 1 {
		t.Fatalf("gmail.sent audits = %d err=%v", audits, err)
	}
	time.Sleep(400 * time.Millisecond)
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail retried after reconcile-applied: hits=%d", gw.gmailHits.Load())
	}
}

func TestOptionAGmailSendInjectsCoreOwnedAuthorizationHeader(t *testing.T) {
	gw := newGoldenWorldWithConfig(t, func(c *Config) {
		c.GmailSendMode = "option-a"
	})
	sess, approval := gw.driveRole2AToApproval(t)
	setupConnectedGmailForTest(t, gw)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	if state.Action == nil || state.Action.Status != domain.ActionApplied {
		t.Fatalf("option-a action = %+v", state.Action)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail send hits = %d, want 1", gw.gmailHits.Load())
	}
	gw.gmailMu.Lock()
	defer gw.gmailMu.Unlock()
	if len(gw.gmailSendAuth) != 1 || gw.gmailSendAuth[0] != "Bearer test-access-token" {
		t.Fatalf("Option A send Authorization header = %q, want Bearer test-access-token", gw.gmailSendAuth)
	}
}

func TestOptionAGmailTokenRefreshFailureIsNotApplied(t *testing.T) {
	gw := newGoldenWorldWithConfig(t, func(c *Config) {
		c.GmailSendMode = "option-a"
	})
	h := gw.host
	ctx := context.Background()
	sess, approval := gw.driveRole2AToApproval(t)
	// A failing token endpoint must prevent any provider send attempt.
	failToken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer failToken.Close()
	h.Cfg.GoogleTokenURL = failToken.URL
	enc, ver, err := h.Vault.Encrypt([]byte("bad-refresh-token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail,
			security.EncodeCiphertext(enc), ver, "connected")
	}); err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	waitActionStatus(t, gw, approval.ID, domain.ActionFailed)
	waitDashboardState(t, gw, sess, "blocked", domain.BlockedGmailNotApplied)
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail provider called after token refresh failure: hits=%d", gw.gmailHits.Load())
	}
}

func TestGmailRestartMidReconcileResumesWithoutBlindResend(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.gmailSendStatus = http.StatusOK
	gw.gmailSendBody = `{"unexpected":"malformed success"}`
	sess, approval := gw.driveRole2AToApproval(t)
	if code := gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: approval.PayloadDigest,
	}, nil); code != http.StatusOK {
		t.Fatalf("approve HTTP %d", code)
	}
	waitActionStatus(t, gw, approval.ID, domain.ActionUnknown)
	deadline := time.Now().Add(5 * time.Second)
	for gw.gmailReconcileHits.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("initial reconcile was not attempted before simulated crash")
		}
		time.Sleep(25 * time.Millisecond)
	}
	// The crash happens while UNKNOWN is persisted. On restart the provider
	// now has authoritative evidence; recovery must reconcile to applied
	// without issuing a second send.
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gmail-sent-1", ThreadID: "gmail-thread-sent-1",
		From: "owner@acme-demo.test", To: "billing@acme.test",
		Subject: "Re: Invoice INV-001", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()
	gw.restartHost(t)
	ctx := context.Background()
	if _, err := gw.host.Pool.Exec(ctx, `UPDATE river_job
SET state='available', scheduled_at=now() - interval '1 second'
WHERE kind IN ('miniapp.flow','durable-resume')
  AND state IN ('scheduled','available','retryable','pending','running')`); err != nil {
		t.Fatal(err)
	}
	state := waitDashboardState(t, gw, sess, "completed", "")
	if state.Action == nil || state.Action.Status != domain.ActionApplied || state.Action.ProviderRef != "gmail-sent-1" {
		t.Fatalf("post-restart action = %+v", state.Action)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("post-restart Gmail send hits = %d, want 1", gw.gmailHits.Load())
	}
}
