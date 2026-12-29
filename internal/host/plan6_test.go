package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/execa"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func setupConnectedGmailForTest(t *testing.T, gw *goldenWorld) {
	t.Helper()
	h := gw.host
	ctx := context.Background()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"test-access-token","expires_in":3600}`))
	}))
	t.Cleanup(tokenSrv.Close)
	h.Cfg.GoogleTokenURL = tokenSrv.URL
	enc, ver, err := h.Vault.Encrypt([]byte("test-refresh-token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail,
			security.EncodeCiphertext(enc), ver, "connected")
	}); err != nil {
		t.Fatal(err)
	}
}

func createClaimedRun(t *testing.T, gw *goldenWorld, runID string) {
	t.Helper()
	ctx := context.Background()
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		if err := store.CreateAgentRun(ctx, db, DemoTenantID, DemoInvoiceID, runID); err != nil {
			return err
		}
		claimed, err := store.ClaimQueuedRun(ctx, db, DemoTenantID, security.ComponentAgent, time.Minute)
		if err != nil {
			return err
		}
		if claimed.ID != runID {
			t.Fatalf("claimed run %q, want %q", claimed.ID, runID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func runTokenForTest(t *testing.T, gw *goldenWorld, runID string, ops ...string) string {
	t.Helper()
	tok, err := gw.host.Tokens.Sign(security.CoreTokenClaims{
		Tenant: DemoTenantID, Subject: security.ComponentAgent,
		Audience: security.AudienceAgentRun, RunID: runID, Operations: ops,
		ExpiresAt: time.Now().Add(2 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func postAgentEndpoint(t *testing.T, gw *goldenWorld, path, token string, body any) (int, []byte) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, gw.core.URL+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, out
}

func TestDashboardWithoutSessionReturnsUnauthorized(t *testing.T) {
	gw := newGoldenWorld(t)
	code, _ := gw.coreGet(t, "/api/dashboard", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated dashboard status = %d, want 401", code)
	}
}

func TestGmailDisconnectRequiresOwnerMembership(t *testing.T) {
	gw := newGoldenWorld(t)
	outsider, err := gw.host.CreateSession(context.Background(), DemoTenantID, "outsider@example.test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/gmail/disconnect", outsider, map[string]any{}, nil); code != http.StatusForbidden {
		t.Fatalf("outsider disconnect status = %d, want 403", code)
	}
	// A session whose membership was revoked must also be denied.
	revoked, err := gw.host.CreateSession(context.Background(), DemoTenantID, "revoked-owner@example.test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(context.Background(), gw.host.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(context.Background(), `INSERT INTO chase_memberships (tenant_id, principal, role)
VALUES ($1, $2, 'owner')`, DemoTenantID, "revoked-owner@example.test")
		if err != nil {
			return err
		}
		_, err = db.Exec(context.Background(), `DELETE FROM chase_memberships WHERE tenant_id=$1 AND principal=$2`,
			DemoTenantID, "revoked-owner@example.test")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/gmail/disconnect", revoked, map[string]any{}, nil); code != http.StatusForbidden {
		t.Fatalf("revoked-member disconnect status = %d, want 403", code)
	}
	owner, err := gw.host.CreateSession(context.Background(), DemoTenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/gmail/disconnect", owner, map[string]any{}, nil); code != http.StatusOK {
		t.Fatalf("owner disconnect status = %d, want 200", code)
	}
}

func TestGmailConnectScopesFollowSendMode(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	owner, err := h.CreateSession(context.Background(), DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h.Cfg.GmailSendMode = "disabled"
	_, _, loc := startOAuth(t, gw, "/gmail/connect", owner)
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("scope"); strings.Contains(got, "gmail.send") || !strings.Contains(got, "gmail.readonly") {
		t.Fatalf("disabled send mode Gmail scope = %q, want read-only", got)
	}
	h.Cfg.GmailSendMode = "local"
	_, _, loc = startOAuth(t, gw, "/gmail/connect", owner)
	u, err = url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("scope"); !strings.Contains(got, "gmail.send") {
		t.Fatalf("local mode Gmail scope = %q, want send scope (corpus fixture sender)", got)
	}
	// Resend mode: customer sends use EmailDelivery, but the corpus
	// fixture sender still needs the send scope for Owner accounts.
	h.Cfg.GmailSendMode = "resend"
	_, _, loc = startOAuth(t, gw, "/gmail/connect", owner)
	u, err = url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("scope"); !strings.Contains(got, "gmail.send") {
		t.Fatalf("resend mode Gmail scope = %q, want send scope for corpus fixture sender", got)
	}
}

func TestGmailSyncAssociatesCaseAndNonceFetchesNewMessages(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	setupConnectedGmailForTest(t, gw)
	now := time.Now().UTC()
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{
		{ID: "live-client-1", ThreadID: "live-thread-client", From: "billing@acme.test", To: h.Cfg.OwnerEmail,
			Subject: "Dispute about INV-001", Snippet: "We dispute the hours", Body: "We dispute invoice INV-001.", ReceivedAt: now},
		{ID: "live-distractor-1", ThreadID: "live-thread-distractor", From: "unrelated@example.test", To: h.Cfg.OwnerEmail,
			Subject: "New logo quote", Snippet: "A logo project quote", Body: "Please quote a new logo.", ReceivedAt: now},
	}
	gw.gmailMu.Unlock()
	if n, err := h.SyncGmail(ctx, DemoTenantID); err != nil || n != 2 {
		t.Fatalf("first SyncGmail = %d, %v", n, err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		msgs, err := store.ListGmailMessagesForCase(ctx, db, DemoTenantID, DemoClientID, DemoInvoiceID, 50)
		if err != nil {
			return err
		}
		foundLive, foundDistractor, foundSeedDistractor := false, false, false
		for _, m := range msgs {
			switch m.ID {
			case "live-client-1":
				foundLive = true
			case "live-distractor-1":
				foundDistractor = true
			case "msg-009": // canonical wire message (thread3)
				foundSeedDistractor = true
			}
		}
		if !foundLive || foundDistractor || foundSeedDistractor {
			t.Fatalf("case-scoped messages wrong: live=%v distractor=%v seed-wire=%v", foundLive, foundDistractor, foundSeedDistractor)
		}
		binding, err := store.GetGmailThreadBinding(ctx, db, DemoTenantID, "live-thread-client")
		if err != nil || binding == nil || binding.InvoiceID != DemoInvoiceID || binding.BindingSource != "config" {
			t.Fatalf("live thread binding = %+v, %v", binding, err)
		}
		unbound, err := store.ListUnboundGmailThreads(ctx, db, DemoTenantID, 50)
		if err != nil {
			return err
		}
		unboundSet := map[string]bool{}
		for _, u := range unbound {
			unboundSet[u.ThreadID] = true
		}
		if !unboundSet["live-thread-distractor"] || !unboundSet["thread3"] || !unboundSet["thread2"] {
			t.Fatalf("unbound threads = %+v, want distractor threads excluded", unbound)
		}
		if unboundSet["thread1"] || unboundSet["thread4"] || unboundSet["thread5"] {
			t.Fatalf("relevant seeded threads unexpectedly unbound: %+v", unbound)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The Role 2a context boundary returns case-scoped live messages only.
	createClaimedRun(t, gw, "run-live-context")
	tok := runTokenForTest(t, gw, "run-live-context", "agent.context.read")
	code, body := postAgentEndpoint(t, gw, "/internal/agent/context", tok, map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("agent context status = %d body=%s", code, body)
	}
	var caseCtx app.AgentContextOutput
	if err := json.Unmarshal(body, &caseCtx); err != nil {
		t.Fatal(err)
	}
	seenLive, seenDistractor := false, false
	for _, m := range caseCtx.Messages {
		if m.ID == "live-client-1" {
			seenLive = true
		}
		if m.ID == "live-distractor-1" || m.ID == "msg-009" {
			seenDistractor = true
		}
	}
	if !seenLive || seenDistractor {
		t.Fatalf("agent context messages wrong: live=%v distractor=%v msgs=%+v", seenLive, seenDistractor, caseCtx.Messages)
	}

	// New messages arrive; a fresh nonce fetches them, while replaying the same
	// nonce converges on the recorded command result without refetching.
	gw.gmailMu.Lock()
	gw.gmailRead = append(gw.gmailRead, providers.GmailMessage{
		ID: "live-client-2", ThreadID: "live-thread-client", From: "billing@acme.test", To: h.Cfg.OwnerEmail,
		Subject: "Re: Dispute about INV-001", Snippet: "Payment claim", Body: "We paid INV-001 already.", ReceivedAt: now.Add(time.Minute),
	})
	gw.gmailMu.Unlock()
	first, err := execa.InvokeCommand(ctx, h.Exec, h.Bundle.GmailSyncOp, DemoTenantID, h.Cfg.OwnerEmail, app.GmailSyncInput{SyncID: "sync-1"})
	if err != nil || first.Fetched != 3 {
		t.Fatalf("first command sync = %+v, %v", first, err)
	}
	var rows int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1 AND id='live-client-2' AND client_id=$2 AND invoice_id=$3`,
		DemoTenantID, DemoClientID, DemoInvoiceID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("live-client-2 bound rows = %d, want 1", rows)
	}
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "live-client-3", ThreadID: "live-thread-client", From: "billing@acme.test", To: h.Cfg.OwnerEmail,
		Subject: "Re: Dispute about INV-001", Snippet: "Newest", Body: "Another INV-001 message.", ReceivedAt: now.Add(2 * time.Minute),
	}}
	gw.gmailMu.Unlock()
	again, err := execa.InvokeCommand(ctx, h.Exec, h.Bundle.GmailSyncOp, DemoTenantID, h.Cfg.OwnerEmail, app.GmailSyncInput{SyncID: "sync-1"})
	if err != nil || again.Fetched != 3 {
		t.Fatalf("retry command sync = %+v, %v; want cached 3", again, err)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1 AND id='live-client-3'`, DemoTenantID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("same nonce refetched and stored live-client-3 (rows=%d)", rows)
	}
	second, err := execa.InvokeCommand(ctx, h.Exec, h.Bundle.GmailSyncOp, DemoTenantID, h.Cfg.OwnerEmail, app.GmailSyncInput{SyncID: "sync-2"})
	if err != nil || second.Fetched != 1 {
		t.Fatalf("second command sync = %+v, %v; want fetched 1", second, err)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1 AND id='live-client-3' AND client_id=$2 AND invoice_id=$3`,
		DemoTenantID, DemoClientID, DemoInvoiceID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("fresh nonce did not store new message (rows=%d)", rows)
	}
}

func TestGmailAmbiguousThreadOneTimeOwnerConfirmationPersistsAndReuses(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	setupConnectedGmailForTest(t, gw)
	now := time.Now().UTC()
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{
		{ID: "unmapped-msg-1", ThreadID: "unmapped-thread-1", From: "stranger@example.test", To: h.Cfg.OwnerEmail,
			Subject: "Question about documents", Snippet: "Could you share a document?", Body: "Could you share a document?", ReceivedAt: now},
	}
	gw.gmailMu.Unlock()
	if _, err := h.SyncGmail(ctx, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	owner, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var state domain.DashboardState
	if code, body := gw.coreGet(t, "/api/dashboard", owner); code != 200 {
		t.Fatalf("dashboard HTTP %d: %s", code, body)
	} else if err := json.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	foundUnbound := false
	for _, u := range state.UnboundThreads {
		if u.ThreadID == "unmapped-thread-1" {
			foundUnbound = true
		}
	}
	if !foundUnbound {
		t.Fatalf("unbound thread missing from dashboard: %+v", state.UnboundThreads)
	}
	for _, m := range state.DisputeMessages {
		if m.ID == "unmapped-msg-1" {
			t.Fatal("unbound thread leaked into case dashboard before Owner confirmation")
		}
	}
	outsider, err := h.CreateSession(ctx, DemoTenantID, "outsider@example.test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := gw.corePost(t, "/api/gmail/bind-thread", outsider,
		app.GmailBindThreadInput{ThreadID: "unmapped-thread-1", InvoiceID: DemoInvoiceID}, nil); code != http.StatusForbidden {
		t.Fatalf("outsider bind status = %d, want 403", code)
	}
	var bindOut app.GmailBindThreadOutput
	if code := gw.corePost(t, "/api/gmail/bind-thread", owner,
		app.GmailBindThreadInput{ThreadID: "unmapped-thread-1", InvoiceID: DemoInvoiceID}, &bindOut); code != http.StatusOK {
		t.Fatalf("owner bind status = %d", code)
	}
	if bindOut.ThreadID != "unmapped-thread-1" || bindOut.ClientID != DemoClientID || bindOut.InvoiceID != DemoInvoiceID {
		t.Fatalf("bind output = %+v", bindOut)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		b, err := store.GetGmailThreadBinding(ctx, db, DemoTenantID, "unmapped-thread-1")
		if err != nil {
			return err
		}
		if b == nil || b.BindingSource != "owner_confirmed" || b.ConfirmedBy != h.Cfg.OwnerEmail || b.ConfirmedAt == nil {
			t.Fatalf("binding = %+v", b)
		}
		msgs, err := store.ListGmailMessagesForCase(ctx, db, DemoTenantID, DemoClientID, DemoInvoiceID, 50)
		if err != nil {
			return err
		}
		found := false
		for _, m := range msgs {
			if m.ID == "unmapped-msg-1" {
				found = true
			}
		}
		if !found {
			t.Fatal("confirmed thread message not associated with the case")
		}
		var audits int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM chase_audit_records
WHERE tenant_id=$1 AND action='gmail.thread_bound' AND object='unmapped-thread-1'`, DemoTenantID).Scan(&audits); err != nil {
			return err
		}
		if audits != 1 {
			t.Fatalf("binding audits = %d, want 1", audits)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Re-syncing a new message in the confirmed thread reuses the binding
	// without asking the Owner again.
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{
		{ID: "unmapped-msg-2", ThreadID: "unmapped-thread-1", From: "stranger@example.test", To: h.Cfg.OwnerEmail,
			Subject: "Re: Question about documents", Snippet: "Second message", Body: "Second message in thread.", ReceivedAt: now.Add(time.Minute)},
	}
	gw.gmailMu.Unlock()
	if _, err := h.SyncGmail(ctx, DemoTenantID); err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		msgs, err := store.ListGmailMessagesForCase(ctx, db, DemoTenantID, DemoClientID, DemoInvoiceID, 50)
		if err != nil {
			return err
		}
		found := false
		for _, m := range msgs {
			if m.ID == "unmapped-msg-2" {
				found = true
			}
		}
		if !found {
			t.Fatal("new message in Owner-confirmed thread was not bound via persisted mapping")
		}
		b, err := store.GetGmailThreadBinding(ctx, db, DemoTenantID, "unmapped-thread-1")
		if err != nil {
			return err
		}
		if b == nil || b.BindingSource != "owner_confirmed" || b.ConfirmedBy != h.Cfg.OwnerEmail {
			t.Fatalf("persisted binding changed after resync: %+v", b)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentContextReturnsNoCorrespondenceInsteadOfEmptyOrTenantWideMail(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	setupConnectedGmailForTest(t, gw)
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if _, err := db.Exec(ctx, `INSERT INTO chase_clients (id,tenant_id,name,contact_email)
VALUES ('client-other','tenant-acme-demo','Other Client','ap@other.test')`); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `INSERT INTO chase_invoices
(id,tenant_id,client_id,number,amount_minor,currency,due_date,payment_state,collection_state,revision)
VALUES ('inv-other','tenant-acme-demo','client-other','OTHER-9',5000,'USD',now(),'unpaid','disputed',1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "other-thread-msg", ThreadID: "other-thread", From: "stranger@example.test", To: h.Cfg.OwnerEmail,
		Subject: "Unrelated quote", Snippet: "No invoice reference", Body: "Just a general note.", ReceivedAt: now,
	}}
	gw.gmailMu.Unlock()
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if err := store.CreateAgentRun(ctx, db, DemoTenantID, "inv-other", "run-no-corr"); err != nil {
			return err
		}
		_, err := store.ClaimQueuedRun(ctx, db, DemoTenantID, security.ComponentAgent, time.Minute)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tok := runTokenForTest(t, gw, "run-no-corr", "agent.context.read")
	code, body := postAgentEndpoint(t, gw, "/internal/agent/context", tok, map[string]any{})
	if code == http.StatusOK {
		t.Fatalf("empty case correspondence returned HTTP 200: %s", body)
	}
	var status, errCode string
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		run, err := store.GetRun(ctx, db, DemoTenantID, "run-no-corr")
		if err != nil {
			return err
		}
		status, errCode = run.Status, run.ErrorCode
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if status != domain.RunFailed || errCode != domain.BlockedGmailNoCorrespondence {
		t.Fatalf("run state = %s/%s, want failed/gmail_no_correspondence", status, errCode)
	}
}

func TestAgentDraftRejectsFabricatedAndCrossRunEvidenceWithoutInference(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	createClaimedRun(t, gw, "run-draft-test")
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.CreateAgentRun(ctx, db, DemoTenantID, DemoInvoiceID, "run-other")
	}); err != nil {
		t.Fatal(err)
	}
	sow := evidence.DemoDocuments()[0]
	page := sow.Pages[1]
	valid := domain.EvidenceRef{
		ID: "ev_valid_draft", TenantID: DemoTenantID, DocumentID: sow.ID,
		BoxFileID: sow.BoxFileID, BoxVersionID: sow.BoxVersionID, ContentHash: sow.ContentHash(),
		Page: 2, Section: "3. PAYMENT TERMS", Passage: page, Verified: true, Reason: "verified",
	}
	mutate := func(id string, fn func(*domain.EvidenceRef)) domain.EvidenceRef {
		r := valid
		r.ID = id
		fn(&r)
		return r
	}
	refs := []domain.EvidenceRef{
		valid,
		mutate("ev_fabricated", func(r *domain.EvidenceRef) { r.Passage = "Clause that does not exist in the document." }),
		mutate("ev_wrong_page", func(r *domain.EvidenceRef) { r.Page = 1 }),
		mutate("ev_wrong_section", func(r *domain.EvidenceRef) { r.Section = "99. Not a section" }),
		mutate("ev_wrong_hash", func(r *domain.EvidenceRef) { r.ContentHash = "deadbeef" }),
		mutate("ev_wrong_version", func(r *domain.EvidenceRef) { r.BoxVersionID = "box-ver-wrong" }),
	}
	otherRunRef := mutate("ev_other_run", func(r *domain.EvidenceRef) {})
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		for _, r := range refs {
			if err := store.InsertEvidenceRefForRun(ctx, db, r, "run-draft-test"); err != nil {
				return err
			}
		}
		return store.InsertEvidenceRefForRun(ctx, db, otherRunRef, "run-other")
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		ids  []string
	}{
		{"fabricated passage with valid metadata", []string{"ev_fabricated"}},
		{"wrong page", []string{"ev_wrong_page"}},
		{"wrong section", []string{"ev_wrong_section"}},
		{"wrong hash", []string{"ev_wrong_hash"}},
		{"wrong version", []string{"ev_wrong_version"}},
		{"unknown id", []string{"ev_missing"}},
		{"other run id", []string{"ev_other_run"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tok := runTokenForTest(t, gw, "run-draft-test", "agent.draft")
			code, body := postAgentEndpoint(t, gw, "/internal/agent/draft", tok,
				app.AgentDraftInput{Query: "payment terms", EvidenceIDs: tc.ids})
			if code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d body=%s, want 422", code, body)
			}
		})
	}
	if gw.inferHits.Load() != 0 {
		t.Fatalf("inference called for rejected evidence: hits=%d", gw.inferHits.Load())
	}
	tok := runTokenForTest(t, gw, "run-draft-test", "agent.draft")
	code, body := postAgentEndpoint(t, gw, "/internal/agent/draft", tok,
		app.AgentDraftInput{Query: "payment terms", EvidenceIDs: []string{valid.ID}})
	if code != http.StatusOK {
		t.Fatalf("valid draft status = %d body=%s", code, body)
	}
	// The valid draft is composed deterministically; inference is
	// never consulted on the draft path anymore.
	if gw.inferHits.Load() != 0 {
		t.Fatalf("inference hits = %d, want 0 (composer draft)", gw.inferHits.Load())
	}
	if !strings.Contains(string(body), "box-file-sow") || !strings.Contains(string(body), "disputed") {
		t.Fatalf("composed draft body = %s, want attributed disputed draft", body)
	}
	// Caller-supplied passage/verified fields are rejected outright.
	tok = runTokenForTest(t, gw, "run-draft-test", "agent.draft")
	code, _ = postAgentEndpoint(t, gw, "/internal/agent/draft", tok, map[string]any{
		"query": "x", "evidence_ids": []string{valid.ID},
		"evidence_refs": []map[string]any{{"passage": "fabricated", "verified": true}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("caller evidence field status = %d, want 400", code)
	}
}

func TestProposalUsesServerEvidenceAndRejectsSOWHashMismatch(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	createClaimedRun(t, gw, "run-prop-1")
	rate := evidence.DemoDocuments()[1]
	ratePage := strings.TrimSpace(rate.Pages[0])
	rateSection := "ACME STUDIO RATE CARD (SUPPORTING DOCUMENT)"
	rateRef := domain.EvidenceRef{
		ID: "ev_rate_prop", TenantID: DemoTenantID, DocumentID: rate.ID,
		BoxFileID: rate.BoxFileID, BoxVersionID: rate.BoxVersionID, ContentHash: rate.ContentHash(),
		Page: 1, Section: rateSection, Passage: ratePage, Verified: true, Reason: "verified",
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.InsertEvidenceRefForRun(ctx, db, rateRef, "run-prop-1")
	}); err != nil {
		t.Fatal(err)
	}
	forged := rateRef
	forged.TenantID = "evil-tenant"
	forged.BoxFileID = "evil-file"
	forged.BoxVersionID = "evil-version"
	forged.ContentHash = "evil-hash"
	forged.Page = 99
	forged.Section = "evil section"
	forged.Passage = "fabricated passage supplied by agent"
	forged.Verified = true
	proposal := domain.AgentProposal{
		BaseRevision: 1,
		DisputeFacts: []domain.DisputeFact{{Fact: "Client disputes hours", SourceMessage: "msg-001", SourceThread: "thread1"}},
		EvidenceRefs: []domain.EvidenceRef{forged},
		Subject:      "Re: Invoice INV-001", Body: "Grounded response body", Action: "respond_to_dispute",
	}
	tok := runTokenForTest(t, gw, "run-prop-1", "agent.proposal.submit")
	code, body := postAgentEndpoint(t, gw, "/internal/agent/proposal", tok, proposal)
	if code != http.StatusOK {
		t.Fatalf("proposal status = %d body=%s", code, body)
	}
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		p, err := store.GetProposalByRun(ctx, db, DemoTenantID, "run-prop-1")
		if err != nil {
			return err
		}
		if len(p.EvidenceRefs) != 1 {
			t.Fatalf("stored evidence refs = %d", len(p.EvidenceRefs))
		}
		got := p.EvidenceRefs[0]
		if got.ID != rateRef.ID || got.TenantID != DemoTenantID || got.BoxFileID != rate.BoxFileID ||
			got.BoxVersionID != rate.BoxVersionID || got.ContentHash != rate.ContentHash() ||
			got.Page != 1 || got.Section != rateSection || got.Passage != ratePage {
			t.Fatalf("agent-supplied evidence fields retained authority: %+v", got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// A second run proves its evidence but the governing SOW hash no longer
	// matches Box; proposal creation must fail closed before approval.
	createClaimedRun(t, gw, "run-prop-2")
	rateRef2 := rateRef
	rateRef2.ID = "ev_rate_prop_2"
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if err := store.InsertEvidenceRefForRun(ctx, db, rateRef2, "run-prop-2"); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `UPDATE chase_documents SET content_hash='deadbeef' WHERE tenant_id=$1 AND id=$2`,
			DemoTenantID, "doc-sow")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	proposal2 := proposal
	proposal2.EvidenceRefs = []domain.EvidenceRef{rateRef2}
	tok2 := runTokenForTest(t, gw, "run-prop-2", "agent.proposal.submit")
	code, body = postAgentEndpoint(t, gw, "/internal/agent/proposal", tok2, proposal2)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("SOW hash mismatch proposal status = %d body=%s, want 422", code, body)
	}
	var proposals int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_proposals WHERE tenant_id=$1 AND run_id='run-prop-2'`, DemoTenantID).Scan(&proposals); err != nil {
		t.Fatal(err)
	}
	if proposals != 0 {
		t.Fatalf("proposal persisted despite SOW mismatch: %d", proposals)
	}
	var status, errCode string
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		run, err := store.GetRun(ctx, db, DemoTenantID, "run-prop-2")
		if err != nil {
			return err
		}
		status, errCode = run.Status, run.ErrorCode
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if status != domain.RunFailed || errCode != domain.BlockedBoxUnverifiable {
		t.Fatalf("SOW mismatch run = %s/%s, want failed/box_unverifiable", status, errCode)
	}
}

func TestRuntimeRoleCheckFailsClosedForPrivilegedOrOwnerRuntime(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	if err := store.VerifyRuntimeRole(ctx, h.Pool, false); err == nil {
		t.Fatal("privileged test runtime role accepted in non-local mode")
	}
	if _, err := h.Pool.Exec(ctx, `DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_verify_runtime') THEN
  CREATE ROLE chase_verify_runtime LOGIN PASSWORD 'chase_verify_runtime_pw' NOSUPERUSER NOBYPASSRLS;
END IF; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `GRANT USAGE ON SCHEMA public TO chase_verify_runtime;
GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO chase_verify_runtime;
GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO chase_verify_runtime;`); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(h.Cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	appPool, err := pgxpool.New(ctx, func() string {
		cp := *u
		cp.User = url.UserPassword("chase_verify_runtime", "chase_verify_runtime_pw")
		return cp.String()
	}())
	if err != nil {
		t.Fatal(err)
	}
	defer appPool.Close()
	if err := store.VerifyRuntimeRole(ctx, appPool, false); err != nil {
		t.Fatalf("NOBYPASSRLS non-owner runtime role rejected: %v", err)
	}

	// A NOBYPASSRLS role that still owns a CHASE table must fail closed too.
	var oldOwner string
	if err := h.Pool.QueryRow(ctx, `SELECT tableowner FROM pg_tables WHERE schemaname=current_schema() AND tablename='chase_clients'`).Scan(&oldOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_verify_table_owner') THEN
  CREATE ROLE chase_verify_table_owner LOGIN PASSWORD 'chase_verify_owner_pw' NOSUPERUSER NOBYPASSRLS;
END IF; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `ALTER TABLE chase_clients OWNER TO chase_verify_table_owner`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = h.Pool.Exec(ctx, `ALTER TABLE chase_clients OWNER TO `+oldOwner)
	}()
	ownerPool, err := pgxpool.New(ctx, func() string {
		cp := *u
		cp.User = url.UserPassword("chase_verify_table_owner", "chase_verify_owner_pw")
		return cp.String()
	}())
	if err != nil {
		t.Fatal(err)
	}
	defer ownerPool.Close()
	if err := store.VerifyRuntimeRole(ctx, ownerPool, false); err == nil || !strings.Contains(err.Error(), "owns") {
		t.Fatalf("table-owning runtime role check err = %v, want owner refusal", err)
	}
}

func TestBuildRequiresSeparateMigrationAndRuntimeDSNsOutsideLocalMode(t *testing.T) {
	cfg := Config{
		DatabaseURL: "postgres://runtime:pw@example.test/chase", LocalDB: false,
		TenantID: DemoTenantID, OwnerEmail: "owner@acme-demo.test", CoreSigningKey: "not-reached",
	}
	if _, err := Build(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "CHASE_MIGRATION_DATABASE_URL") {
		t.Fatalf("missing migration DSN err = %v", err)
	}
	cfg.MigrationDatabaseURL = cfg.DatabaseURL
	if _, err := Build(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "separate") {
		t.Fatalf("identical migration/runtime DSN err = %v", err)
	}
}

func TestAgentRunTokensReplayProtectedAndOperationScoped(t *testing.T) {
	gw := newGoldenWorld(t)
	tok := runTokenForTest(t, gw, "run-replay-missing",
		"agent.context.read", "agent.evidence.search", "agent.draft", "agent.proposal.submit")
	cases := []struct {
		path string
		body any
	}{
		{"/internal/agent/context", map[string]any{}},
		{"/internal/agent/evidence/search", map[string]any{}},
		{"/internal/agent/draft", map[string]any{}},
		{"/internal/agent/proposal", map[string]any{}},
	}
	for _, tc := range cases {
		code, body := postAgentEndpoint(t, gw, tc.path, tok, tc.body)
		if code == http.StatusUnauthorized {
			t.Fatalf("%s first call unexpectedly unauthorized: %s", tc.path, body)
		}
		code, body = postAgentEndpoint(t, gw, tc.path, tok, tc.body)
		if code != http.StatusUnauthorized {
			t.Fatalf("%s replay status = %d body=%s, want 401", tc.path, code, body)
		}
	}
}

func TestWorkerTokenReplayIdempotentRetryAndMismatchRejected(t *testing.T) {
	gw := newGoldenWorld(t)
	tok, err := gw.host.Tokens.Sign(security.CoreTokenClaims{
		Tenant: DemoTenantID, Subject: security.ComponentProvider,
		Audience:   security.AudienceProviderWorker,
		Operations: []string{"box.verify", "pinecone.query", "stripe.checkout"},
		ExpiresAt:  time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	newWorker := func() *httptest.Server {
		srv := httptest.NewServer((&providers.ProviderServer{
			Tokens: gw.keys.coreVerifier,
			Replay: providers.NewHTTPReplayChecker(gw.core.URL, nil),
			Box:    gw.box, Pinecone: gw.pinecone, Stripe: providers.NewLocalStripeOps(),
		}).Handler())
		return srv
	}
	post := func(srv *httptest.Server, path string, body any) int {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(providers.ServiceHeader, tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	srv := newWorker()
	boxReq := providers.BoxVerifyRequest{TenantID: DemoTenantID, TenantRootID: "box-folder-acme",
		BoxFileID: "box-file-sow", BoxVersionID: "box-ver-sow-1"}
	if code := post(srv, "/v1/box/verify", boxReq); code != http.StatusOK {
		t.Fatalf("first box.verify status = %d", code)
	}
	// Exact retry of the same invocation (lost response) returns
	// the stored receipt: the guarded read executes again safely.
	if code := post(srv, "/v1/box/verify", boxReq); code != http.StatusOK {
		t.Fatalf("exact retry box.verify status = %d, want 200 (idempotent receipt)", code)
	}
	// Same token, different request body: a different invocation.
	otherBoxReq := boxReq
	otherBoxReq.BoxVersionID = "box-ver-rate-1"
	if code := post(srv, "/v1/box/verify", otherBoxReq); code != http.StatusUnauthorized {
		t.Fatalf("different-body box.verify status = %d, want 401 (invocation mismatch)", code)
	}
	// Same token, different operation: also a different invocation.
	queryReq := providers.PineconeQueryRequest{TenantID: DemoTenantID, Query: "governing payment terms", TopK: 2}
	if code := post(srv, "/v1/pinecone/query", queryReq); code != http.StatusUnauthorized {
		t.Fatalf("different-operation status = %d, want 401 (one token = one invocation)", code)
	}
	srv.Close()
	// Worker restart must not forget consumption receipts: replay
	// authority is durable in Core, not process memory.
	srv2 := newWorker()
	defer srv2.Close()
	if code := post(srv2, "/v1/box/verify", boxReq); code != http.StatusOK {
		t.Fatalf("post-restart exact retry status = %d, want 200 (durable receipt)", code)
	}
	// Mutating operations are strict single-use even for exact
	// retries: the receipt mechanism must never re-execute a side
	// effect. A dedicated Stripe token proves duplicate delivery
	// is rejected at the auth gate before the handler runs.
	stripeTok, err := gw.host.Tokens.Sign(security.CoreTokenClaims{
		Tenant: DemoTenantID, Subject: security.ComponentProvider,
		Audience:   security.AudienceProviderWorker,
		Operations: []string{"stripe.checkout"},
		ExpiresAt:  time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	postStripe := func(srv *httptest.Server) int {
		raw, _ := json.Marshal(providers.StripeCheckoutRequest{TenantID: DemoTenantID, ClientEmail: "owner@acme-demo.test", Plan: "standard"})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/stripe/checkout", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(providers.ServiceHeader, stripeTok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := postStripe(srv2); code != http.StatusOK {
		t.Fatalf("first stripe.checkout status = %d, want 200", code)
	}
	if code := postStripe(srv2); code != http.StatusUnauthorized {
		t.Fatalf("exact-retry stripe.checkout status = %d, want 401 (strict single-use; no duplicate side effect)", code)
	}
	if code := postStripe(srv2); code != http.StatusUnauthorized {
		t.Fatalf("second exact-retry stripe.checkout status = %d, want 401", code)
	}
}

func TestOwnerDocsDoNotInstructOwnerCLI(t *testing.T) {
	ownerDocs := []string{"../../docs/owner-setup-checklist.md", "../../docs/owner-action-checklist.md"}
	for _, path := range ownerDocs {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(raw))
		for _, forbidden := range []string{
			"owner-terminal", "owner runs task", "you run task", "run the following command",
			"```sh", "```bash", "`task ", "flyctl ", "psql ",
		} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s contains forbidden Owner-CLI instruction %q", path, forbidden)
			}
		}
	}
	for _, path := range []string{"../../docs/runbook.md", "../../docs/owner-setup-checklist.md", "../../docs/owner-action-checklist.md", "../../README.md"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(raw))
		for _, forbidden := range []string{"owner-terminal", "owner runs task", "you run task"} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s contains forbidden Owner-CLI claim %q", path, forbidden)
			}
		}
	}
}
