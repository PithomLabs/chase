package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/PithomLabs/miniapp-studio/t1/webauth"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/benchmark"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

type goldenWorld struct {
	scenario           *benchmark.Scenario
	host               *Host
	keys               *chaseTestKeys
	box                *providers.LocalBoxOps
	pinecone           *providers.LocalPineconeOps
	resend             *providers.LocalResendOps
	provider           *httptest.Server
	notify             *httptest.Server
	infer              *httptest.Server
	gmail              *httptest.Server
	core               *httptest.Server
	dsn                string
	cfg                Config
	gmailMu            sync.Mutex
	gmailSent          []string
	gmailRead          []providers.GmailMessage
	gmailAuth          []string
	gmailSendAuth      []string
	gmailHits          atomic.Int32
	gmailReconcileHits atomic.Int32
	inferHits          atomic.Int32
	gmailSendStatus    int
	gmailSendBody      string
	// Optional test-controlled reconcile synchronization (nil by
	// default): reconcileStarted fires when a reconcile list request
	// arrives, reconcileGate blocks its response until closed, and
	// reconcileDone fires just before the response is written. Lets
	// tests assert state at deterministic points without sleeps.
	reconcileStarted chan struct{}
	reconcileGate    chan struct{}
	reconcileDone    chan struct{}
}

func resetAllSchemas(t *testing.T, dsn string) {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") ||
		!strings.HasPrefix(u.Path, "/chasetest") {
		t.Fatalf("refusing schema reset against non-disposable database")
	}
	// This helper only runs against the explicitly supplied disposable test DB.
	pool, err := dbenvPoolForTest(context.Background(), dsn)
	if err != nil {
		t.Fatalf("test pool: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS app CASCADE;
DROP SCHEMA IF EXISTS studio CASCADE;
DROP SCHEMA IF EXISTS public CASCADE;
CREATE SCHEMA public;
GRANT USAGE ON SCHEMA public TO PUBLIC;`); err != nil {
		t.Fatalf("reset test schemas: %v", err)
	}
}

func newGoldenWorld(t *testing.T) *goldenWorld {
	t.Helper()
	return newGoldenWorldWithConfig(t, nil)
}

func newGoldenWorldWithConfig(t *testing.T, mutate func(*Config)) *goldenWorld {
	t.Helper()
	scenario, err := benchmark.LoadEmbedded(benchmark.ReferenceScenarioID)
	if err != nil {
		t.Fatal(err)
	}
	return newGoldenWorldWithScenario(t, scenario, mutate)
}

// newGoldenWorldForScenario builds a world seeded from an arbitrary
// embedded benchmark scenario (generality proof path).
func newGoldenWorldForScenario(t *testing.T, scenarioID string) *goldenWorld {
	t.Helper()
	scenario, err := benchmark.LoadEmbedded(scenarioID)
	if err != nil {
		t.Fatal(err)
	}
	return newGoldenWorldWithScenario(t, scenario, nil)
}

func newGoldenWorldWithScenario(t *testing.T, scenario *benchmark.Scenario, mutate func(*Config)) *goldenWorld {
	t.Helper()
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: PostgreSQL 18 golden path NOT RUN")
	}
	resetAllSchemas(t, dsn)
	ctx := context.Background()
	keys := newChaseTestKeys(t)

	box := providers.NewLocalBoxOps()
	pine := providers.NewLocalPineconeOps()
	var records []providers.VectorRecord
	for _, d := range evidence.DocumentsFromScenario(scenario) {
		box.PutFileInFolder(d.BoxFileID, d.BoxVersionID, d.BoxFolderID, d.Title, d.Text())
		records = append(records, evidence.DemoChunks(d)...)
	}
	resend := providers.NewLocalResendOps()
	gw := &goldenWorld{
		scenario: scenario, keys: keys, box: box, pinecone: pine, resend: resend, dsn: dsn,
	}
	providerServer := &providers.ProviderServer{
		Tokens: keys.coreVerifier, Replay: providers.AllowAllReplay{}, Box: box, Pinecone: pine, Stripe: providers.NewLocalStripeOps(),
	}
	providerSrv := httptest.NewServer(providerServer.Handler())
	t.Cleanup(providerSrv.Close)

	notifyCfg := &providers.NotificationServer{
		Tokens: keys.coreVerifier, Replay: providers.AllowAllReplay{}, Resend: resend, OwnerEmail: scenario.Recipient,
		ResendFrom: "CHASE <onboarding@resend.dev>", CustomerAdapterVersion: providers.ResendAdapterVersion,
	}
	notifySrv := httptest.NewServer(notifyCfg.Handler())
	t.Cleanup(notifySrv.Close)

	inferHandler := (&providers.InferenceServer{
		Tokens: keys.coreVerifier, Replay: providers.AllowAllReplay{}, Inference: providers.NewLocalInferenceOps(),
	}).Handler()
	inferSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gw.inferHits.Add(1)
		inferHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(inferSrv.Close)
	gw.provider, gw.notify, gw.infer = providerSrv, notifySrv, inferSrv

	gw.gmail = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/gmail/v1/users/me/messages/send" {
			raw, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
			var req struct {
				Raw string `json:"raw"`
			}
			_ = json.Unmarshal(raw, &req)
			gw.gmailMu.Lock()
			gw.gmailSent = append(gw.gmailSent, req.Raw)
			gw.gmailSendAuth = append(gw.gmailSendAuth, r.Header.Get("Authorization"))
			gw.gmailMu.Unlock()
			gw.gmailHits.Add(1)
			status := gw.gmailSendStatus
			if status == 0 {
				status = http.StatusOK
			}
			body := gw.gmailSendBody
			if body == "" {
				body = `{"id":"gmail-sent-1","threadId":"gmail-thread-sent-1"}`
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/gmail/v1/users/me/messages/") {
			id := strings.TrimPrefix(r.URL.Path, "/gmail/v1/users/me/messages/")
			gw.gmailMu.Lock()
			gw.gmailAuth = append(gw.gmailAuth, r.Header.Get("Authorization"))
			gw.gmailMu.Unlock()
			gw.gmailMu.Lock()
			var found *providers.GmailMessage
			for i := range gw.gmailRead {
				if gw.gmailRead[i].ID == id {
					m := gw.gmailRead[i]
					found = &m
					break
				}
			}
			gw.gmailMu.Unlock()
			if found == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": found.ID, "threadId": found.ThreadID, "snippet": found.Snippet,
				"internalDate": strconv.FormatInt(found.ReceivedAt.UnixMilli(), 10),
				"payload": map[string]any{
					"headers": []map[string]string{
						{"name": "From", "value": found.From},
						{"name": "To", "value": found.To},
						{"name": "Subject", "value": found.Subject},
					},
					"body": map[string]string{
						"data": base64.RawURLEncoding.EncodeToString([]byte(found.Body)),
					},
				},
			})
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/gmail/v1/users/me/messages") {
			if strings.HasPrefix(r.URL.Query().Get("q"), "rfc822msgid:") {
				gw.gmailReconcileHits.Add(1)
				if gw.reconcileStarted != nil {
					select {
					case gw.reconcileStarted <- struct{}{}:
					default:
					}
				}
				if gw.reconcileGate != nil {
					<-gw.reconcileGate
				}
				if gw.reconcileDone != nil {
					select {
					case gw.reconcileDone <- struct{}{}:
					default:
					}
				}
			}
			gw.gmailMu.Lock()
			gw.gmailAuth = append(gw.gmailAuth, r.Header.Get("Authorization"))
			q := r.URL.Query().Get("q")
			// rfc822msgid searches filter on recorded RFC822MessageID
			// evidence when entries carry it (rewritten-ID shapes);
			// entries without evidence keep the legacy return-all.
			anyEvidence := false
			for _, m := range gw.gmailRead {
				if m.RFC822MessageID != "" {
					anyEvidence = true
					break
				}
			}
			msgs := make([]map[string]string, 0, len(gw.gmailRead))
			for _, m := range gw.gmailRead {
				if anyEvidence && strings.HasPrefix(q, "rfc822msgid:") {
					want := strings.Trim(strings.TrimPrefix(q, "rfc822msgid:"), "<>")
					if !strings.EqualFold(strings.Trim(m.RFC822MessageID, "<>"), want) {
						continue
					}
				}
				msgs = append(msgs, map[string]string{"id": m.ID, "threadId": m.ThreadID})
			}
			gw.gmailMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"messages": msgs})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(gw.gmail.Close)

	ownerName := scenario.Case.ClientName + " Owner"
	if scenario.ID == benchmark.ReferenceScenarioID {
		ownerName = "Acme Owner"
	}
	cfg := Config{
		DatabaseURL: dsn, LocalDB: true,
		TenantID: scenario.Case.TenantID, OwnerEmail: scenario.Recipient, OwnerName: ownerName,
		ClientSenderEmails:    scenario.Case.ClientContact,
		CoreSigningKey:        keys.coreSigningKey,
		CoreSigningKID:        "core-v1",
		AgentPublicKey:        keys.agentPublicKey,
		OIDCVerifier:          fakeOIDCVerifier{},
		ProviderWorkerURL:     providerSrv.URL,
		NotificationWorkerURL: notifySrv.URL,
		InferenceWorkerURL:    inferSrv.URL,
		GmailBaseURL:          gw.gmail.URL,
		GmailSendMode:         "local",
		GmailKey:              strings.Repeat("11", 32),
		GmailKeyVersion:       "v1",
		GoogleClientID:        "test-google-client",
		GoogleClientSecret:    "test-google-secret",
		GoogleTokenURL:        "https://oauth2.googleapis.com/token",
		DBMaxConns:            8,
		AgentPollTimeout:      2 * time.Second,
		AgentLease:            time.Minute,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	gw.cfg = cfg
	h, err := Build(ctx, cfg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	t.Cleanup(h.Close)
	gw.host = h
	if err := h.SeedDemo(ctx, scenario); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}
	if _, err := h.Service.Providers.PineconeUpsert(ctx, providers.PineconeUpsertRequest{
		TenantID: scenario.Case.TenantID, Namespace: scenario.Case.TenantID, Records: records,
	}); err != nil {
		t.Fatalf("seed pinecone: %v", err)
	}
	if err := h.StartRiver(ctx); err != nil {
		t.Fatalf("StartRiver: %v", err)
	}
	gw.core = httptest.NewServer(h.HTTP.Handler())
	t.Cleanup(gw.core.Close)
	return gw
}

// restartHost simulates a Core process restart against the same durable
// PostgreSQL database and external provider doubles. It is used to prove Flow
// and reconciliation state survives restart.
func (gw *goldenWorld) restartHost(t *testing.T) {
	t.Helper()
	if gw.core != nil {
		gw.core.Close()
	}
	if gw.host != nil {
		gw.host.Close()
	}
	h, err := Build(context.Background(), gw.cfg)
	if err != nil {
		t.Fatalf("restart Build: %v", err)
	}
	t.Cleanup(h.Close)
	if err := h.StartRiver(context.Background()); err != nil {
		t.Fatalf("restart StartRiver: %v", err)
	}
	gw.host = h
	gw.core = httptest.NewServer(h.HTTP.Handler())
	t.Cleanup(gw.core.Close)
}

func dbenvPoolForTest(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pol, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		return nil, err
	}
	return dbenv.Pool(ctx, dsn, pol)
}

func (gw *goldenWorld) corePost(t *testing.T, path, token string, in any, out any) int {
	t.Helper()
	raw, _ := json.Marshal(in)
	req, err := http.NewRequest(http.MethodPost, gw.core.URL+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Cookie", webauth.CookieName+"="+token)
		if gw.host != nil && gw.host.Pool != nil {
			var csrf string
			if err := gw.host.Pool.QueryRow(context.Background(),
				`SELECT values->>'csrf' FROM chase_sessions WHERE token_hash = $1`,
				store.HashOAuthToken(token)).Scan(&csrf); err == nil && csrf != "" {
				req.Header.Set("X-Chase-CSRF", csrf)
			}
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if out != nil && len(body) > 0 {
		_ = json.Unmarshal(body, out)
	}
	return resp.StatusCode
}

func (gw *goldenWorld) dashboardHTTP(t *testing.T, token string) domain.DashboardState {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, gw.core.URL+"/api/dashboard", nil)
	req.Header.Set("Cookie", webauth.CookieName+"="+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("dashboard HTTP %d: %s", resp.StatusCode, raw)
	}
	var state domain.DashboardState
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestGoldenPathRole2AAgentApprovalGmailSend(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	sess, err := h.CreateSession(context.Background(), DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// Seed the Gmail connection row for the UI status.
	if err := store.InTenantTx(context.Background(), h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(context.Background(), db, DemoTenantID,
			h.Cfg.OwnerEmail, "local-test-ciphertext", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}

	var runOut app.RunRequestOutput
	status := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-golden-path"}, &runOut)
	if status != http.StatusOK || runOut.RunID == "" || runOut.Status != domain.RunQueued {
		t.Fatalf("POST /api/run-agent = %d %+v", status, runOut)
	}

	// Role 2a polls Core with its own component identity; no DB/provider access.
	pollToken, err := gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: pollToken})
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := ag.Poll(context.Background())
	if err != nil || assignment == nil || assignment.Run == nil {
		t.Fatalf("agent Poll = %+v, %v", assignment, err)
	}
	if assignment.Run.ID != runOut.RunID {
		t.Fatalf("claimed run %q, want %q", assignment.Run.ID, runOut.RunID)
	}
	execResult, err := ag.ExecuteRun(context.Background(), assignment)
	if err != nil {
		t.Fatalf("agent ExecuteRun: %v", err)
	}
	if !execResult.Proposal.Accepted || execResult.Proposal.ProposalID == "" ||
		execResult.Proposal.ApprovalID == "" || execResult.Proposal.PayloadDigest == "" {
		t.Fatalf("proposal result = %+v", execResult.Proposal)
	}

	// Wait for the Flow worker to create the durable workflow and park at Wait.
	var approval domain.Approval
	proposalID := execResult.Proposal.ProposalID
	deadline := time.Now().Add(15 * time.Second)
	for {
		var bindings int
		if err := h.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM miniapp_approval_bindings WHERE tenant_id = $1`, DemoTenantID).Scan(&bindings); err != nil {
			t.Fatal(err)
		}
		if bindings == 1 {
			break
		}
		if time.Now().After(deadline) {
			var jobState string
			_ = h.Pool.QueryRow(context.Background(), `SELECT state FROM river_job ORDER BY id DESC LIMIT 1`).Scan(&jobState)
			t.Fatalf("flow did not park at approval wait (approval bindings=%d, river state=%q)", bindings, jobState)
		}
		time.Sleep(50 * time.Millisecond)
	}
	state := gw.dashboardHTTP(t, sess)
	if state.UIState != "needs_approval" || state.Approval == nil || state.Proposal == nil {
		t.Fatalf("dashboard did not reach needs_approval: %+v", state)
	}
	approval = *state.Approval
	if state.Proposal.ID != proposalID {
		t.Fatalf("dashboard proposal %q, want %q", state.Proposal.ID, proposalID)
	}
	if approval.PayloadDigest != execResult.Proposal.PayloadDigest {
		t.Fatalf("approval digest %q != proposal digest %q", approval.PayloadDigest, execResult.Proposal.PayloadDigest)
	}
	if approval.FlowExecRef == "" {
		t.Fatal("approval flow exec ref not recorded")
	}

	// Approve through the API v3 Command; this delivers the signal to the
	// Flow, which consumes it via TxApproval and runs the Gmail Effect.
	var decisionOut app.ApprovalDecisionOutput
	status = gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID,
		PayloadDigest: approval.PayloadDigest,
	}, &decisionOut)
	if status != http.StatusOK || decisionOut.Status != "delivered" {
		t.Fatalf("POST /api/approve = %d %+v", status, decisionOut)
	}

	deadline = time.Now().Add(30 * time.Second)
	var final domain.DashboardState
	for {
		final = gw.dashboardHTTP(t, sess)
		if final.UIState == "completed" && final.Action != nil && final.Action.ProviderRef != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("golden path did not complete: %+v", final)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail provider hits = %d, want exactly 1", gw.gmailHits.Load())
	}
	gw.gmailMu.Lock()
	sentRaw := append([]string(nil), gw.gmailSent...)
	gw.gmailMu.Unlock()
	decoded, _ := base64.RawURLEncoding.DecodeString(sentRaw[0])
	mailText := string(decoded)
	if !strings.Contains(mailText, "To: billing@acme.test") ||
		!strings.Contains(mailText, "Subject: Re: Invoice INV-001") ||
		!strings.Contains(mailText, "Amount: 6000.00 USD") ||
		!strings.Contains(mailText, "specific item(s) you dispute") {
		t.Fatalf("sent Gmail message did not carry exact approved payload: %s", mailText)
	}
	if final.Action.Status != domain.ActionApplied ||
		final.Action.ProviderRef != "gmail-sent-1" ||
		final.Action.ThreadID != "gmail-thread-sent-1" {
		t.Fatalf("final action = %+v", final.Action)
	}

	// A second identical approval request may replay the recorded command
	// result, but it must never consume the approval or send again.
	status = gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID,
		PayloadDigest: approval.PayloadDigest,
	}, &decisionOut)
	if status == http.StatusOK && decisionOut.Status == "" {
		t.Fatalf("second approval returned an empty status: %+v", decisionOut)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail provider hits after duplicate approval = %d, want 1", gw.gmailHits.Load())
	}
	// A conflicting payload for an already-consumed approval must be
	// rejected rather than produce another send.
	status = gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
		InvoiceID: DemoInvoiceID, ApprovalID: approval.ID,
		PayloadDigest: "different-payload-digest",
	}, &decisionOut)
	if status == http.StatusOK {
		t.Fatalf("conflicting approval payload unexpectedly succeeded: %+v", decisionOut)
	}
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail provider hits after conflicting approval = %d, want 1", gw.gmailHits.Load())
	}
}
