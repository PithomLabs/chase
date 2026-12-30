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

// demoProviderLatency pads local provider-double responses when > 0.
// Demo capture only: the genuine local workflow otherwise finishes in
// <1s, faster than the UI's 1s refresh, so no progress stage ever
// paints. Latency changes timing only, never outcomes; the capture
// INDEX discloses it. Zero in every other test.
var demoProviderLatency time.Duration

func demoLatency(next http.Handler) http.Handler {
	if demoProviderLatency <= 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(demoProviderLatency)
		next.ServeHTTP(w, r)
	})
}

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
	providerSrv := httptest.NewServer(demoLatency(providerServer.Handler()))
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
	inferSrv := httptest.NewServer(demoLatency(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gw.inferHits.Add(1)
		inferHandler.ServeHTTP(w, r)
	})))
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

func TestGoldenPathRole2AAgentApprovalPrepared(t *testing.T) {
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

	proposalID := execResult.Proposal.ProposalID
	var decisionOut app.ApprovalDecisionOutput

	// P0 (v0.1.0, D8): the proposal is prepared and persisted for
	// Owner inspection. No send flow exists, no provider is called,
	// and there is no approve/send route.
	deadline := time.Now().Add(15 * time.Second)
	var state domain.DashboardState
	for {
		state = gw.dashboardHTTP(t, sess)
		if state.UIState == "needs_approval" && state.Approval != nil && state.Proposal != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("dashboard did not reach needs_approval: %+v", state.UIState)
		}
		time.Sleep(50 * time.Millisecond)
	}
	approval := *state.Approval
	if state.Proposal.ID != proposalID {
		t.Fatalf("dashboard proposal %q, want %q", state.Proposal.ID, proposalID)
	}
	if approval.PayloadDigest != execResult.Proposal.PayloadDigest {
		t.Fatalf("approval digest %q != proposal digest %q", approval.PayloadDigest, execResult.Proposal.PayloadDigest)
	}
	if state.CorrespondenceIncomplete {
		t.Fatal("complete-sync golden path must not flag correspondence incomplete")
	}
	if !strings.Contains(state.Proposal.Body, "Amount: 6000.00 USD") ||
		!strings.Contains(state.Proposal.Body, "specific item(s) you dispute") {
		t.Fatalf("prepared proposal lost exact payload: %q", state.Proposal.Body)
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail provider hits = %d, want 0 (no send execution)", gw.gmailHits.Load())
	}
	var actions int
	if err := h.Pool.QueryRow(context.Background(), `SELECT count(*) FROM chase_external_actions WHERE tenant_id=$1 AND approval_id=$2`, DemoTenantID, approval.ID).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if actions != 0 {
		t.Fatalf("external actions = %d, want 0 (prepared only)", actions)
	}
	// The approve/send route was removed in v0.1.0 (D8): every
	// decision attempt is refused and still nothing is sent.
	for _, digest := range []string{approval.PayloadDigest, "different-payload-digest"} {
		status = gw.corePost(t, "/api/approve", sess, app.ApprovalDecisionInput{
			InvoiceID: DemoInvoiceID, ApprovalID: approval.ID, PayloadDigest: digest,
		}, &decisionOut)
		if status == http.StatusOK {
			t.Fatalf("POST /api/approve unexpectedly succeeded for digest %q", digest)
		}
	}
	if gw.gmailHits.Load() != 0 {
		t.Fatalf("Gmail provider hits after approve attempts = %d, want 0", gw.gmailHits.Load())
	}
	final := gw.dashboardHTTP(t, sess)
	if final.UIState != "needs_approval" {
		t.Fatalf("state after refused approve = %q, want needs_approval (prepared, unconsumed)", final.UIState)
	}

}
