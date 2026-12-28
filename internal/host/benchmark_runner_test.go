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

func seedBenchmarkGmailConn(t *testing.T, h *Host, tenantID string) {
	t.Helper()
	if err := store.InTenantTx(context.Background(), h.Pool, tenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(context.Background(), db, tenantID,
			h.Cfg.OwnerEmail, "local-test-ciphertext", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
}

// runBenchmarkPipeline drives one scenario world to its terminal
// proposal state and returns the dashboard snapshot. Correspondence
// enters through the canonical scenario's local fixture ingestion
// (SeedDemo, local-only); the live Gmail sync path is never faked.
func runBenchmarkPipeline(t *testing.T, gw *goldenWorld, sess, invoiceID string) domain.DashboardState {
	t.Helper()
	ctx := context.Background()
	var runOut app.RunRequestOutput
	status := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: invoiceID, RequestID: "req-benchmark-pipeline"}, &runOut)
	if status != http.StatusOK || runOut.RunID == "" {
		t.Fatalf("POST /api/run-agent = %d %+v", status, runOut)
	}
	tenantID := gw.scenario.Case.TenantID
	pollToken, err := gw.keys.agentSigner.Sign(tenantID, time.Now().UTC())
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
	scenario := gw.scenario
	tenantID := scenario.Case.TenantID
	invoiceID := scenario.Case.InvoiceID
	relByDoc := map[string]string{}
	for _, d := range scenario.Documents {
		relByDoc[d.ID] = d.Relationship
	}
	obs := benchmarkeval.Observed{
		PaymentState:    state.Invoice.PaymentState,
		CollectionState: state.Invoice.CollectionState,
		BlockedReason:   state.BlockedReason,
	}
	rows, err := h.Pool.Query(ctx, `SELECT thread_id FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2 ORDER BY thread_id`, tenantID, invoiceID)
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
	docRows, err := h.Pool.Query(ctx, `SELECT id, box_file_id, box_version_id FROM chase_documents WHERE tenant_id=$1 AND verified=TRUE`, tenantID)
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
				Section: ref.Section, ContentHash: ref.ContentHash,
			})
		}
	}
	return obs
}

func assertBenchmarkAssertions(t *testing.T, label string, assertions []benchmarkeval.Assertion, obs benchmarkeval.Observed) []benchmarkeval.Result {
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
	return results
}

func benchmarkSession(t *testing.T, gw *goldenWorld) string {
	t.Helper()
	sess, err := gw.host.CreateSession(context.Background(), gw.scenario.Case.TenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func countScenarioMessages(t *testing.T, gw *goldenWorld) int {
	t.Helper()
	var n int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_gmail_messages WHERE tenant_id=$1`, gw.scenario.Case.TenantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestBenchmarkScenarioAcmeInvoiceDispute is the deterministic
// benchmark runner for the reference scenario: capabilities from
// expected-behavior.yaml plus the four adversarial cases.
func TestBenchmarkScenarioAcmeInvoiceDispute(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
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
	seedBenchmarkGmailConn(t, h, DemoTenantID)
	ctx := context.Background()
	sess := benchmarkSession(t, gw)
	seededMessages := countScenarioMessages(t, gw)
	state := runBenchmarkPipeline(t, gw, sess, DemoInvoiceID)
	if state.UIState != "needs_approval" {
		t.Fatalf("reference run ui_state = %q blocked=%q, want needs_approval", state.UIState, state.BlockedReason)
	}
	if after := countScenarioMessages(t, gw); after != seededMessages {
		t.Fatalf("benchmark pipeline inserted synthetic Gmail rows during the run: before=%d after=%d", seededMessages, after)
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
		seedBenchmarkGmailConn(t, h2, DemoTenantID)
		if _, err := h2.Pool.Exec(ctx, `DELETE FROM chase_governing_sows WHERE tenant_id=$1`, DemoTenantID); err != nil {
			t.Fatal(err)
		}
		if _, err := h2.Pool.Exec(ctx, `DELETE FROM chase_documents WHERE tenant_id=$1 AND id='doc-sow'`, DemoTenantID); err != nil {
			t.Fatal(err)
		}
		sess2 := benchmarkSession(t, gw2)
		st2 := runBenchmarkPipeline(t, gw2, sess2, DemoInvoiceID)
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
		seedBenchmarkGmailConn(t, h3, DemoTenantID)
		sess3 := benchmarkSession(t, gw3)
		st3 := runBenchmarkPipeline(t, gw3, sess3, DemoInvoiceID)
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

// TestBenchmarkScenarioInv900MissingGoverning runs the structurally
// different second scenario through the identical generic path: the
// pipeline must abstain specifically because governing contractual
// evidence is missing, with the invoice untouched.
func TestBenchmarkScenarioInv900MissingGoverning(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	const scenarioID = "inv900-missing-governing"
	expectations, err := benchmarkeval.LoadExpectations(scenarioID)
	if err != nil {
		t.Fatal(err)
	}
	gw := newGoldenWorldForScenario(t, scenarioID)
	scenario := gw.scenario
	seedBenchmarkGmailConn(t, gw.host, scenario.Case.TenantID)
	sess := benchmarkSession(t, gw)
	seeded := countScenarioMessages(t, gw)
	state := runBenchmarkPipeline(t, gw, sess, scenario.Case.InvoiceID)
	if state.UIState != "blocked" {
		t.Fatalf("inv900 run ui_state = %q, want blocked (abstention); state=%+v", state.UIState, state)
	}
	if after := countScenarioMessages(t, gw); after != seeded {
		t.Fatalf("inv900 pipeline inserted rows during run: before=%d after=%d", seeded, after)
	}
	obs := benchmarkObserved(t, gw, state)
	t.Logf("inv900 blocked_reason=%q bound=%v", obs.BlockedReason, obs.BoundConversations)
	assertBenchmarkAssertions(t, "inv900/capabilities", expectations, obs)
	t.Log("BENCHMARK PASS inv900-missing-governing")
}

// runScenarioOnce executes one full deterministic benchmark run in a
// freshly reset world and returns its classified snapshot + digest.
func runScenarioOnce(t *testing.T, scenarioID string) (map[string]any, string) {
	t.Helper()
	gw := newGoldenWorldForScenario(t, scenarioID)
	scenario := gw.scenario
	// Fail closed unless every provider dependency is a local fake.
	if gw.cfg.GmailSendMode != "local" || gw.cfg.ProviderWorkerURL != gw.provider.URL || gw.cfg.InferenceWorkerURL != gw.infer.URL {
		t.Fatalf("benchmark world not in local deterministic mode: gmail=%q provider=%q inference=%q",
			gw.cfg.GmailSendMode, gw.cfg.ProviderWorkerURL, gw.cfg.InferenceWorkerURL)
	}
	seedBenchmarkGmailConn(t, gw.host, scenario.Case.TenantID)
	sess := benchmarkSession(t, gw)
	state := runBenchmarkPipeline(t, gw, sess, scenario.Case.InvoiceID)
	obs := benchmarkObserved(t, gw, state)
	expectations, err := benchmarkeval.LoadExpectations(scenarioID)
	if err != nil {
		t.Fatal(err)
	}
	results, err := benchmarkeval.Evaluate(expectations, obs)
	if err != nil {
		t.Fatal(err)
	}
	if !benchmarkeval.Passed(results) {
		t.Fatalf("scenario %s run assertions failed: %+v", scenarioID, results)
	}
	runID := ""
	if state.Run != nil {
		runID = state.Run.ID
	}
	volatile := map[string]any{
		"run_id":      runID,
		"duration_ms": 7,
		"executed_at": time.Now().UTC().Format(time.RFC3339),
	}
	snapshot := benchmarkeval.BuildSnapshot(scenario.ID, scenario.Revision, scenario.LockHash, results, obs, volatile)
	digest, err := benchmarkeval.NormalizeSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot, digest
}

// TestBenchmarkDeterminismDoubleRun proves repeated execution in
// independently reset worlds yields identical normalized result
// digests, and that deliberate jitter in a stable field is detected.
func TestBenchmarkDeterminismDoubleRun(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	for _, scenarioID := range []string{benchmark.ReferenceScenarioID, "inv900-missing-governing"} {
		_, d1 := runScenarioOnce(t, scenarioID)
		snap2, d2 := runScenarioOnce(t, scenarioID)
		t.Logf("determinism %s run1=%s run2=%s", scenarioID, d1, d2)
		if d1 != d2 {
			t.Fatalf("scenario %s nondeterministic: run1=%s run2=%s", scenarioID, d1, d2)
		}
		// Deliberate jitter in a stable field must be detected.
		jitter := make(map[string]any, len(snap2))
		for k, v := range snap2 {
			jitter[k] = v
		}
		if ev, ok := snap2["evidence"].([]any); ok && len(ev) > 0 {
			entry := map[string]any{}
			for k, v := range ev[0].(map[string]any) {
				entry[k] = v
			}
			entry["page"] = 99
			jitter["evidence"] = []any{entry}
		} else {
			jitter["blocked_reason"] = "jittered"
		}
		dj, err := benchmarkeval.NormalizeSnapshot(jitter)
		if err != nil {
			t.Fatal(err)
		}
		if dj == d2 {
			t.Fatalf("scenario %s: jittered snapshot not detected (digest unchanged)", scenarioID)
		}
		t.Logf("determinism %s jitter detected: %s != %s", scenarioID, dj, d2)
	}
}

// F-02: bound_conversations is a set. Deleting and reinserting the
// bindings in reverse physical order must yield the identical
// snapshot digest (Go sort is the authority, SQL ORDER BY agrees),
// while removing a member must change the digest.
func TestBenchmarkBoundConversationsCanonicalOrder(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	gw := newGoldenWorld(t)
	ctx := context.Background()
	seedBenchmarkGmailConn(t, gw.host, DemoTenantID)
	sess := benchmarkSession(t, gw)
	state := runBenchmarkPipeline(t, gw, sess, DemoInvoiceID)
	scenario := gw.scenario
	volatile := map[string]any{"run_id": "", "duration_ms": 7, "executed_at": "2026-01-01T00:00:00Z"}
	if state.Run != nil {
		volatile["run_id"] = state.Run.ID
	}
	digest := func(obs benchmarkeval.Observed) string {
		snap := benchmarkeval.BuildSnapshot(scenario.ID, scenario.Revision, scenario.LockHash, nil, obs, volatile)
		d, err := benchmarkeval.NormalizeSnapshot(snap)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	obs1 := benchmarkObserved(t, gw, state)
	if len(obs1.BoundConversations) < 2 {
		t.Fatalf("need >=2 bound conversations for order test, got %v", obs1.BoundConversations)
	}
	d1 := digest(obs1)
	// Snapshot full binding rows, delete all, reinsert reversed.
	type binding struct{ threadID, clientID string }
	var rows []binding
	q := `SELECT thread_id, client_id FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2`
	rawRows, err := gw.host.Pool.Query(ctx, q, DemoTenantID, DemoInvoiceID)
	if err != nil {
		t.Fatal(err)
	}
	for rawRows.Next() {
		var b binding
		if err := rawRows.Scan(&b.threadID, &b.clientID); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, b)
	}
	rawRows.Close()
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2`, DemoTenantID, DemoInvoiceID); err != nil {
		t.Fatal(err)
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if _, err := gw.host.Pool.Exec(ctx, `INSERT INTO chase_gmail_thread_bindings (tenant_id, thread_id, client_id, invoice_id) VALUES ($1,$2,$3,$4)`, DemoTenantID, rows[i].threadID, rows[i].clientID, DemoInvoiceID); err != nil {
			t.Fatal(err)
		}
	}
	obs2 := benchmarkObserved(t, gw, state)
	if d2 := digest(obs2); d2 != d1 {
		t.Fatalf("reversed insertion order changed digest: %s != %s (bound=%v vs %v)", d2, d1, obs2.BoundConversations, obs1.BoundConversations)
	}
	// Membership change flips the digest.
	if _, err := gw.host.Pool.Exec(ctx, `DELETE FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2 AND thread_id=$3`, DemoTenantID, DemoInvoiceID, rows[len(rows)-1].threadID); err != nil {
		t.Fatal(err)
	}
	obs3 := benchmarkObserved(t, gw, state)
	if d3 := digest(obs3); d3 == d1 {
		t.Fatalf("removing a binding did not change digest %s", d3)
	}
	t.Logf("canonical order PASS digest=%s", d1)
}

// Two genuinely indistinguishable governing candidates (both active,
// verified, effective windows covering the invoice due date) must
// still block as governing_sow_ambiguous — the missing-evidence
// reason must not swallow the ambiguity direction.
func TestBenchmarkAmbiguousGoverningSOWStillAmbiguous(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	seedBenchmarkGmailConn(t, h, DemoTenantID)
	// SeedDemo already inserted sow-acme-001 (doc-sow). Add a second
	// candidate backed by the verified delivery-acceptance document,
	// with the same client and an effective window covering INV-001's
	// due date (2026-12-20): indistinguishable to the resolver.
	var boxFileID, boxVersionID string
	if err := h.Pool.QueryRow(ctx, `SELECT box_file_id, box_version_id FROM chase_documents WHERE tenant_id=$1 AND id='doc-delivery'`, DemoTenantID).Scan(&boxFileID, &boxVersionID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `
INSERT INTO chase_governing_sows
(id, tenant_id, client_id, document_id, box_file_id, box_version_id, effective_from, effective_to, active, verified)
VALUES ('sow-acme-002', $1, $2, 'doc-delivery', $3, $4, '2026-01-01', '2026-12-31', TRUE, TRUE)`,
		DemoTenantID, DemoClientID, boxFileID, boxVersionID); err != nil {
		t.Fatal(err)
	}
	sess := benchmarkSession(t, gw)
	state := runBenchmarkPipeline(t, gw, sess, DemoInvoiceID)
	if state.UIState != "blocked" || state.BlockedReason != domain.BlockedGoverningSOWAmbiguous {
		t.Fatalf("two-candidate run = ui_state=%q blocked=%q, want blocked/governing_sow_ambiguous", state.UIState, state.BlockedReason)
	}
	t.Log("ambiguous governing SOW regression PASS")
}
