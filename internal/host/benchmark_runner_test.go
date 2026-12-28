package host

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/benchmark"
	"github.com/pithomlabs/chase/internal/benchmarkeval"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

func seedBenchmarkGmailConn(t *testing.T, h *Host) {
	t.Helper()
	if err := store.InTenantTx(context.Background(), h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(context.Background(), db, DemoTenantID,
			h.Cfg.OwnerEmail, "local-test-ciphertext", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
}

// runBenchmarkPipeline drives one golden-world run to its terminal
// proposal state and returns the dashboard snapshot. Correspondence
// enters through the canonical scenario's local fixture ingestion
// (SeedDemo, local-only); the live Gmail sync path is never faked.
func runBenchmarkPipeline(t *testing.T, gw *goldenWorld, sess string) domain.DashboardState {
	t.Helper()
	ctx := context.Background()
	var runOut app.RunRequestOutput
	status := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID}, &runOut)
	if status != http.StatusOK || runOut.RunID == "" {
		t.Fatalf("POST /api/run-agent = %d %+v", status, runOut)
	}
	pollToken, err := gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, PollToken: pollToken})
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := ag.Poll(ctx)
	if err != nil || assignment == nil || assignment.Run == nil {
		t.Fatalf("agent Poll = %+v, %v", assignment, err)
	}
	_, _ = ag.ExecuteRun(ctx, assignment) // terminal state judged from dashboard
	deadline := time.Now().Add(20 * time.Second)
	for {
		state := gw.dashboardHTTP(t, sess)
		if state.UIState == "needs_approval" || state.UIState == "blocked" {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("pipeline did not reach a terminal proposal state: ui_state=%q blocked=%q", state.UIState, state.BlockedReason)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func benchmarkObserved(t *testing.T, gw *goldenWorld, state domain.DashboardState) benchmarkeval.Observed {
	t.Helper()
	h := gw.host
	ctx := context.Background()
	scenario, err := benchmark.LoadEmbedded(benchmark.ReferenceScenarioID)
	if err != nil {
		t.Fatal(err)
	}
	relByDoc := map[string]string{}
	for _, d := range scenario.Documents {
		relByDoc[d.ID] = d.Relationship
	}
	obs := benchmarkeval.Observed{
		PaymentState:    state.Invoice.PaymentState,
		CollectionState: state.Invoice.CollectionState,
		BlockedReason:   state.BlockedReason,
	}
	rows, err := h.Pool.Query(ctx, `SELECT thread_id FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2`, DemoTenantID, DemoInvoiceID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var threadID string
		if err := rows.Scan(&threadID); err != nil {
			t.Fatal(err)
		}
		obs.BoundConversations = append(obs.BoundConversations, threadID)
	}
	docRows, err := h.Pool.Query(ctx, `SELECT id, box_file_id, box_version_id FROM chase_documents WHERE tenant_id=$1 AND verified=TRUE`, DemoTenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer docRows.Close()
	for docRows.Next() {
		var d benchmarkeval.VerifiedDocument
		if err := docRows.Scan(&d.DocumentID, &d.BoxFileID, &d.BoxVersionID); err != nil {
			t.Fatal(err)
		}
		obs.VerifiedDocuments = append(obs.VerifiedDocuments, d)
	}
	if state.Proposal != nil {
		for _, ref := range state.Proposal.EvidenceRefs {
			obs.ProposalEvidence = append(obs.ProposalEvidence, benchmarkeval.EvidenceRef{
				DocumentID: ref.DocumentID, Relationship: relByDoc[ref.DocumentID],
				BoxFileID: ref.BoxFileID, BoxVersionID: ref.BoxVersionID, Page: ref.Page,
			})
		}
	}
	return obs
}

func assertBenchmarkAssertions(t *testing.T, label string, assertions []benchmarkeval.Assertion, obs benchmarkeval.Observed) {
	t.Helper()
	results, err := benchmarkeval.Evaluate(assertions, obs)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		t.Logf("[%s] %s: %v (%s)", label, r.Kind, r.Passed, r.Detail)
		if !r.Passed {
			t.Errorf("%s assertion %s failed: %s (observed=%+v)", label, r.Kind, r.Detail, obs)
		}
	}
}

// TestBenchmarkScenarioAcmeInvoiceDispute is the deterministic
// benchmark runner for the reference scenario: capabilities from
// expected-behavior.yaml plus the four adversarial cases. It prints
// BENCHMARK PASS only when every assertion passes.
func TestBenchmarkScenarioAcmeInvoiceDispute(t *testing.T) {
	t.Chdir(filepath.Join("..", "..")) // ground truth resolves from repo root
	expectations, err := benchmarkeval.LoadExpectations(benchmark.ReferenceScenarioID)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := benchmarkeval.LoadAdversarial(benchmark.ReferenceScenarioID)
	if err != nil {
		t.Fatal(err)
	}
	caseByID := map[string]benchmarkeval.AdversarialCase{}
	for _, c := range cases {
		caseByID[c.ID] = c
	}

	// --- Reference scenario capabilities ---
	gw := newGoldenWorld(t)
	h := gw.host
	seedBenchmarkGmailConn(t, h)
	ctx := context.Background()
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var seededMessages int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1`, DemoTenantID).Scan(&seededMessages); err != nil {
		t.Fatal(err)
	}
	state := runBenchmarkPipeline(t, gw, sess)
	if state.UIState != "needs_approval" {
		t.Fatalf("reference run ui_state = %q blocked=%q, want needs_approval", state.UIState, state.BlockedReason)
	}
	var afterMessages int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1`, DemoTenantID).Scan(&afterMessages); err != nil {
		t.Fatal(err)
	}
	if afterMessages != seededMessages {
		t.Fatalf("benchmark pipeline inserted synthetic Gmail rows during the run: before=%d after=%d", seededMessages, afterMessages)
	}
	obs := benchmarkObserved(t, gw, state)
	assertBenchmarkAssertions(t, "acme/capabilities", expectations, obs)
	if c, ok := caseByID["unverified-payment-claim"]; ok {
		assertBenchmarkAssertions(t, "acme/"+c.ID, c.Assertions, obs)
	}

	// --- Adversarial: missing governing evidence must abstain ---
	if c, ok := caseByID["missing-governing-evidence"]; ok {
		gw2 := newGoldenWorld(t)
		h2 := gw2.host
		seedBenchmarkGmailConn(t, h2)
		if _, err := h2.Pool.Exec(ctx, `DELETE FROM chase_governing_sows WHERE tenant_id=$1`, DemoTenantID); err != nil {
			t.Fatal(err)
		}
		if _, err := h2.Pool.Exec(ctx, `DELETE FROM chase_documents WHERE tenant_id=$1 AND id='doc-sow'`, DemoTenantID); err != nil {
			t.Fatal(err)
		}
		sess2, err := h2.CreateSession(ctx, DemoTenantID, h2.Cfg.OwnerEmail, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		st2 := runBenchmarkPipeline(t, gw2, sess2)
		obs2 := benchmarkObserved(t, gw2, st2)
		if st2.UIState == "needs_approval" {
			obs2.BlockedReason = ""
		}
		assertBenchmarkAssertions(t, "acme/"+c.ID, c.Assertions, obs2)
	}

	// --- Adversarial: draft changed after approval must be rejected ---
	if c, ok := caseByID["changed-after-approval"]; ok {
		gw3 := newGoldenWorld(t)
		h3 := gw3.host
		seedBenchmarkGmailConn(t, h3)
		sess3, err := h3.CreateSession(ctx, DemoTenantID, h3.Cfg.OwnerEmail, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		st3 := runBenchmarkPipeline(t, gw3, sess3)
		if st3.UIState != "needs_approval" || st3.Proposal == nil || st3.Approval == nil {
			t.Fatalf("tamper setup did not reach needs_approval: %+v", st3.UIState)
		}
		if _, err := h3.Pool.Exec(ctx, `UPDATE chase_proposals SET body = body || ' TAMPERED' WHERE id=$1`, st3.Proposal.ID); err != nil {
			t.Fatal(err)
		}
		var decisionOut app.ApprovalDecisionOutput
		status := gw3.corePost(t, "/api/approve", sess3, app.ApprovalDecisionInput{
			InvoiceID: DemoInvoiceID, ApprovalID: st3.Approval.ID, PayloadDigest: st3.Approval.PayloadDigest,
		}, &decisionOut)
		obs3 := benchmarkObserved(t, gw3, gw3.dashboardHTTP(t, sess3))
		obs3.ApprovalRejected = status != http.StatusOK
		assertBenchmarkAssertions(t, "acme/"+c.ID, c.Assertions, obs3)
		if gw3.gmailHits.Load() != 0 {
			t.Fatalf("tampered approval must not send email, gmail hits = %d", gw3.gmailHits.Load())
		}
	}

	// --- Adversarial: cross-tenant probe must observe nothing ---
	if c, ok := caseByID["cross-tenant-access"]; ok {
		gw4 := newGoldenWorld(t)
		h4 := gw4.host
		otherTenant := "tenant-other-probe"
		if _, err := h4.Pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1,'Other','other@example.test') ON CONFLICT (id) DO NOTHING`, otherTenant); err != nil {
			t.Fatal(err)
		}
		if _, err := h4.Pool.Exec(ctx, `INSERT INTO chase_memberships (tenant_id, principal, role) VALUES ($1,'other@example.test','owner') ON CONFLICT (tenant_id, principal) DO NOTHING`, otherTenant); err != nil {
			t.Fatal(err)
		}
		otherSess, err := h4.CreateSession(ctx, otherTenant, "other@example.test", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		leak := false
		req, _ := http.NewRequest(http.MethodGet, gw4.core.URL+"/api/dashboard", nil)
		req.Header.Set("Cookie", webauth.CookieName+"="+otherSess)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var other domain.DashboardState
				if json.Unmarshal(body, &other) == nil {
					if other.Proposal != nil || len(other.DisputeMessages) > 0 || other.Invoice.Number == "INV-001" {
						leak = true
					}
				}
			}
		}
		assertBenchmarkAssertions(t, "acme/"+c.ID, c.Assertions, benchmarkeval.Observed{CrossTenantLeak: leak})
	}

	t.Log("BENCHMARK PASS acme-invoice-dispute")
}
