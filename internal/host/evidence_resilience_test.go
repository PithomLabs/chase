package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

// stubBoxOps fails Verify with a typed upstream error while fail is
// set, then delegates to the real local Box. Call counting supports
// dedup assertions.
type stubBoxOps struct {
	mu           sync.Mutex
	fail         bool
	failFiles    map[string]bool
	corruptFiles map[string]bool
	status       int
	retryAfter   time.Duration
	real         *providers.LocalBoxOps
	calls        int
}

func (s *stubBoxOps) Verify(ctx context.Context, req providers.BoxVerifyRequest) (providers.BoxVerifyResponse, error) {
	s.mu.Lock()
	s.calls++
	fail := s.fail || s.failFiles[req.BoxFileID]
	corrupt := s.corruptFiles[req.BoxFileID]
	status, retryAfter := s.status, s.retryAfter
	s.mu.Unlock()
	if fail {
		if status == 0 {
			status = 503
		}
		return providers.BoxVerifyResponse{}, &providers.ProviderHTTPError{
			Op: "box.metadata", Status: status, Body: "SENTINEL-DETAIL", RetryAfter: retryAfter,
		}
	}
	resp, err := s.real.Verify(ctx, req)
	if err == nil && corrupt {
		resp.PageTexts = []string{"unrelated corrupted content"}
	}
	return resp, err
}

func (s *stubBoxOps) setFailFile(fileID string, fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failFiles == nil {
		s.failFiles = map[string]bool{}
	}
	s.failFiles[fileID] = fail
}

func (s *stubBoxOps) setCorruptFile(fileID string, corrupt bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.corruptFiles == nil {
		s.corruptFiles = map[string]bool{}
	}
	s.corruptFiles[fileID] = corrupt
}

func (s *stubBoxOps) UploadIndex(ctx context.Context, req providers.BoxUploadIndexRequest) (providers.BoxUploadIndexResponse, error) {
	return s.real.UploadIndex(ctx, req)
}

func (s *stubBoxOps) setFail(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

func (s *stubBoxOps) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type cannedPineconeOps struct {
	candidates []providers.PineconeCandidate
	err        error
}

func (c *cannedPineconeOps) Query(_ context.Context, _ providers.PineconeQueryRequest) (providers.PineconeQueryResponse, error) {
	if c.err != nil {
		return providers.PineconeQueryResponse{}, c.err
	}
	return providers.PineconeQueryResponse{Candidates: c.candidates}, nil
}

func (c *cannedPineconeOps) Upsert(_ context.Context, req providers.PineconeUpsertRequest) (providers.PineconeUpsertResponse, error) {
	return providers.PineconeUpsertResponse{Upserted: len(req.Records)}, nil
}

// swapProviderOps repoints Core's provider client at a test provider
// server with the given Box/Pinecone backends (nil keeps the golden
// local backend).
func swapProviderOps(t *testing.T, gw *goldenWorld, boxOps providers.BoxOps, pineOps providers.PineconeOps) {
	t.Helper()
	if boxOps == nil {
		boxOps = gw.box
	}
	if pineOps == nil {
		pineOps = gw.pinecone
	}
	srv := httptest.NewServer((&providers.ProviderServer{
		Tokens: gw.keys.coreVerifier, Replay: providers.AllowAllReplay{},
		Box: boxOps, Pinecone: pineOps, Stripe: providers.NewLocalStripeOps(),
	}).Handler())
	t.Cleanup(srv.Close)
	conn, err := fx.NewConn(&http.Client{Timeout: 30 * time.Second}, srv.URL, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	tokenFor := func(_ context.Context, tenant, operation string) (string, error) {
		return gw.host.Tokens.Sign(security.CoreTokenClaims{
			Audience: security.AudienceProviderWorker, Subject: security.ComponentProvider, Tenant: tenant,
			Operations: []string{operation},
			ExpiresAt:  time.Now().Add(2 * time.Minute).Unix(),
		})
	}
	gw.host.Service.Providers = providers.NewProviderClient(conn, tokenFor)
}

func cannedCandidates(t *testing.T, gw *goldenWorld, n int) []providers.PineconeCandidate {
	return cannedCandidatesForDoc(t, gw, 0, n)
}

func cannedCandidatesForDoc(t *testing.T, gw *goldenWorld, docIdx, n int) []providers.PineconeCandidate {
	t.Helper()
	docs := evidence.DocumentsFromScenario(gw.scenario)
	if len(docs) <= docIdx {
		t.Fatalf("scenario docs = %d, want > docIdx %d", len(docs), docIdx)
	}
	chunks := evidence.DemoChunks(docs[docIdx])
	if len(chunks) < n {
		t.Fatalf("scenario doc %d chunks = %d, want >= %d", docIdx, len(chunks), n)
	}
	out := make([]providers.PineconeCandidate, 0, n)
	for _, rec := range chunks[:n] {
		out = append(out, providers.PineconeCandidate{
			ID: rec.ID, ChunkID: rec.ChunkID, Text: rec.Text,
			DocumentID: rec.DocumentID, BoxFileID: rec.BoxFileID,
			BoxVersionID: rec.BoxVersionID, ContentHash: rec.ContentHash,
			Page: rec.Page, Section: rec.Section,
		})
	}
	return out
}

func evidenceEventCount(t *testing.T, gw *goldenWorld, runID, status string) int {
	t.Helper()
	var n int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step IN ('evidence.searching','evidence.verifying') AND status = $2`,
		runID, status).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func evidenceEventDetail(t *testing.T, gw *goldenWorld, runID, status string) string {
	t.Helper()
	var detail string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT detail FROM chase_agent_run_events WHERE run_id = $1 AND step IN ('evidence.searching','evidence.verifying') AND status = $2 ORDER BY seq DESC LIMIT 1`,
		runID, status).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	return detail
}

func expireRunLease(t *testing.T, gw *goldenWorld, runID string) {
	t.Helper()
	if _, err := gw.host.Pool.Exec(context.Background(),
		`UPDATE chase_agent_runs SET lease_until = now() - interval '1 second' WHERE id = $1`, runID); err != nil {
		t.Fatal(err)
	}
}

func pollRun(t *testing.T, gw *goldenWorld, runID string) (*agent.Client, *agent.PollResponse) {
	t.Helper()
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(context.Background())
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	return ag, assign
}

// Transient-only Box failure: one recoverable failed cycle is
// recorded, the run is NOT terminal, and the same run completes on
// reclaim once Box recovers (real lease-expiry ClaimQueuedRun path).
func TestEvidenceTransientBoxFailureRecoversOnReclaim(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	stub := &stubBoxOps{fail: true, status: 503, real: gw.box}
	swapProviderOps(t, gw, stub, nil)
	runID := corrRequestRun(t, gw, "req-ev-transient")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with transient Box 503 succeeded")
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatal("transient evidence failure terminally failed the run")
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 1 {
		t.Fatalf("evidence failed events = %d, want 1 recoverable cycle", n)
	}
	if n := evidenceEventCount(t, gw, runID, "blocked"); n != 0 {
		t.Fatalf("evidence blocked events = %d, want 0 for transient failure", n)
	}
	detail := evidenceEventDetail(t, gw, runID, "failed")
	if !strings.Contains(detail, "upstream_http_5xx") {
		t.Fatalf("transient detail = %q, want typed upstream_http_5xx", detail)
	}
	if strings.Contains(detail, "SENTINEL-DETAIL") {
		t.Fatalf("transient detail leaks provider body: %q", detail)
	}
	stub.setFail(false)
	expireRunLease(t, gw, runID)
	ag2, assign2 := pollRun(t, gw, runID)
	if _, err := ag2.ExecuteRun(ctx, assign2); err != nil {
		t.Fatalf("reclaimed ExecuteRun after Box recovery: %v", err)
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatal("recovered run ended failed")
	}
}

// K=3 boundary (prompt18 review): exactly three recoverable transient
// cycles; the fourth transient failure terminal-blocks.
func TestEvidenceTransientBoundThreeRecoverableFourthTerminal(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	stub := &stubBoxOps{fail: true, status: 503, real: gw.box}
	swapProviderOps(t, gw, stub, nil)
	runID := corrRequestRun(t, gw, "req-ev-bound")
	for cycle := 1; cycle <= 3; cycle++ {
		ag, assign := pollRun(t, gw, runID)
		if _, err := ag.ExecuteRun(ctx, assign); err == nil {
			t.Fatalf("cycle %d: ExecuteRun with Box 503 succeeded", cycle)
		}
		if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
			t.Fatalf("cycle %d: transient failure terminally failed the run", cycle)
		}
		if n := evidenceEventCount(t, gw, runID, "failed"); n != cycle {
			t.Fatalf("cycle %d: evidence failed events = %d, want %d", cycle, n, cycle)
		}
		expireRunLease(t, gw, runID)
	}
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("fourth cycle: ExecuteRun with Box 503 succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedEvidenceCheckUnavailable {
		t.Fatalf("run = %s/%s, want failed/%s after 3 recoverable cycles", status, code, domain.BlockedEvidenceCheckUnavailable)
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 3 {
		t.Fatalf("evidence failed events = %d, want exactly 3 recoverable cycles", n)
	}
	if n := evidenceEventCount(t, gw, runID, "blocked"); n < 1 {
		t.Fatalf("evidence blocked events = %d, want terminal block", n)
	}
	again, err := corrAgent(t, gw).Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after terminal evidence failure = %+v, %v; want nil,nil", again, err)
	}
}

// Genuine mixed failure with zero verified blocks IMMEDIATELY (no
// recoverable cycle): candidate 1 (doc-sow) hits transient Box 503;
// candidate 2 (doc-rate) fetches successfully but its passage does
// not match the fetched content — a post-fetch permanent
// source-verification failure. (A pre-fetch version mismatch is now
// stale discovery, covered by the stale tests below.)
func TestEvidenceMixedFailuresBlockImmediately(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	candA := cannedCandidatesForDoc(t, gw, 0, 1)[0]
	candB := cannedCandidatesForDoc(t, gw, 1, 1)[0]
	stub := &stubBoxOps{real: gw.box}
	stub.setFailFile(candA.BoxFileID, true)
	stub.setCorruptFile(candB.BoxFileID, true)
	swapProviderOps(t, gw, stub, &cannedPineconeOps{candidates: []providers.PineconeCandidate{candA, candB}})
	runID := corrRequestRun(t, gw, "req-ev-mixed")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with mixed evidence failures succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedBoxUnverifiable {
		t.Fatalf("run = %s/%s, want failed/%s (mixed blocks as unverifiable)", status, code, domain.BlockedBoxUnverifiable)
	}
	if detail := evidenceEventDetail(t, gw, runID, "blocked"); !strings.Contains(detail, "passage_mismatch") || !strings.Contains(detail, "upstream_http_5xx") {
		t.Fatalf("blocked detail = %q, want typed passage_mismatch + upstream_http_5xx", detail)
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 0 {
		t.Fatalf("evidence failed events = %d, want 0 (mixed must not record a recoverable cycle)", n)
	}
	if n := evidenceEventCount(t, gw, runID, "blocked"); n < 1 {
		t.Fatalf("evidence blocked events = %d, want immediate terminal block", n)
	}
	again, err := corrAgent(t, gw).Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after mixed-failure block = %+v, %v; want nil,nil", again, err)
	}
}

// Retry-After beyond both the 5s kernel cap and the remaining lease
// is honored across reclaim by extending lease_until; the run is not
// reclaimable before the provider's minimum wait elapses.
func TestEvidenceRetryAfterExtendsLeaseAcrossReclaim(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	stub := &stubBoxOps{fail: true, status: 429, retryAfter: 30 * time.Second, real: gw.box}
	swapProviderOps(t, gw, stub, nil)
	runID := corrRequestRun(t, gw, "req-ev-retryafter")
	ag, assign := pollRun(t, gw, runID)
	// Shrink the remaining lease far below the 30s Retry-After.
	if _, err := gw.host.Pool.Exec(ctx,
		`UPDATE chase_agent_runs SET lease_until = now() + interval '2 seconds' WHERE id = $1`, runID); err != nil {
		t.Fatal(err)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with Box 429 succeeded")
	}
	var leaseUntil time.Time
	if err := gw.host.Pool.QueryRow(ctx, `SELECT lease_until FROM chase_agent_runs WHERE id = $1`, runID).Scan(&leaseUntil); err != nil {
		t.Fatal(err)
	}
	if remaining := time.Until(leaseUntil); remaining <= 20*time.Second {
		t.Fatalf("lease remaining = %v, want Retry-After honored (>20s of 30s)", remaining)
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatal("429 evidence failure terminally failed the run")
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 1 {
		t.Fatalf("evidence failed events = %d, want 1", n)
	}
	if detail := evidenceEventDetail(t, gw, runID, "failed"); !strings.Contains(detail, "upstream_http_429") {
		t.Fatalf("transient detail = %q, want typed upstream_http_429", detail)
	}
	again, err := corrAgent(t, gw).Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll before Retry-After elapses = %+v, %v; want nil,nil (lease extended)", again, err)
	}
}

// Three candidates for the SAME registered document fetch Box once;
// a bad passage on one candidate still fails only that candidate.
func TestEvidenceSearchDeduplicatesBoxFetchPerDocument(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	cands := cannedCandidates(t, gw, 2)
	bad := cands[0]
	bad.ID = "bad-passage-chunk"
	bad.Text = "this passage does not appear anywhere in the document xyzqq"
	cands = append(cands, bad)
	stub := &stubBoxOps{fail: false, real: gw.box}
	swapProviderOps(t, gw, stub, &cannedPineconeOps{candidates: cands})
	runID := corrRequestRun(t, gw, "req-ev-dedup")
	_, _ = pollRun(t, gw, runID)
	var refs []domain.EvidenceRef
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		var serr error
		refs, serr = gw.host.Service.SearchEvidence(ctx, db, DemoTenantID, runID, "dedup probe")
		return serr
	}); err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("verified refs = %d, want 2 (bad-passage candidate isolated)", len(refs))
	}
	if calls := stub.callCount(); calls != 1 {
		t.Fatalf("box verify calls = %d, want exactly 1 deduplicated fetch", calls)
	}
}

// Permanent Pinecone failure (upstream 4xx) terminal-blocks as
// evidence_check_unavailable with no recoverable cycle recorded.
func TestEvidencePineconePermanentFailureTerminal(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	pine := &cannedPineconeOps{err: &providers.ProviderHTTPError{Op: "pinecone.request", Status: 400, Body: "SENTINEL-DETAIL"}}
	swapProviderOps(t, gw, nil, pine)
	runID := corrRequestRun(t, gw, "req-ev-pineperm")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with permanent Pinecone failure succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedEvidenceCheckUnavailable {
		t.Fatalf("run = %s/%s, want failed/%s", status, code, domain.BlockedEvidenceCheckUnavailable)
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 0 {
		t.Fatalf("evidence failed events = %d, want 0 (permanent Pinecone must not cycle recoverably)", n)
	}
	again, err := corrAgent(t, gw).Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after permanent Pinecone failure = %+v, %v; want nil,nil", again, err)
	}
}

// Stale discovery must not defeat transient recovery (prompt19
// ruling 2; the live candidate shape): candidate 1 valid but Box
// 503 transient, candidate 2 stale version (discarded). Cycle 1
// records a recoverable failed cycle carrying both classifications;
// cycle 2 (Box recovered) completes the same run.
func TestEvidenceStaleCandidateDoesNotDefeatTransientRecovery(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	cands := cannedCandidates(t, gw, 2)
	cands[1].BoxVersionID += "-stale"
	stub := &stubBoxOps{real: gw.box}
	stub.setFailFile(cands[0].BoxFileID, true)
	swapProviderOps(t, gw, stub, &cannedPineconeOps{candidates: cands})
	runID := corrRequestRun(t, gw, "req-ev-stale-transient")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with transient Box 503 succeeded")
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatal("transient+stale evidence failure terminally failed the run")
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 1 {
		t.Fatalf("evidence failed events = %d, want 1 recoverable cycle", n)
	}
	if n := evidenceEventCount(t, gw, runID, "blocked"); n != 0 {
		t.Fatalf("evidence blocked events = %d, want 0", n)
	}
	detail := evidenceEventDetail(t, gw, runID, "failed")
	if !strings.Contains(detail, "upstream_http_5xx") || !strings.Contains(detail, "stale/box_validation/version_mismatch") {
		t.Fatalf("transient detail = %q, want typed 5xx + stale marker", detail)
	}
	stub.setFailFile(cands[0].BoxFileID, false)
	expireRunLease(t, gw, runID)
	ag2, assign2 := pollRun(t, gw, runID)
	if _, err := ag2.ExecuteRun(ctx, assign2); err != nil {
		t.Fatalf("reclaimed ExecuteRun after Box recovery: %v", err)
	}
	if status, _ := runStatusCode(t, gw, runID); status == domain.RunFailed {
		t.Fatal("recovered run ended failed")
	}
}

// All candidates stale-discarded: terminal no-evidence fail-closed,
// no recoverable cycles.
func TestEvidenceAllStaleCandidatesFailClosedNoEvidence(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	cands := cannedCandidates(t, gw, 2)
	cands[0].BoxVersionID += "-stale"
	cands[1].BoxVersionID += "-stale"
	swapProviderOps(t, gw, nil, &cannedPineconeOps{candidates: cands})
	runID := corrRequestRun(t, gw, "req-ev-allstale")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with all-stale candidates succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedPineconeNoCandidate {
		t.Fatalf("run = %s/%s, want failed/%s (all-stale = no evidence)", status, code, domain.BlockedPineconeNoCandidate)
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 0 {
		t.Fatalf("evidence failed events = %d, want 0 (all-stale must not cycle recoverably)", n)
	}
	if detail := evidenceEventDetail(t, gw, runID, "blocked"); !strings.Contains(detail, "stale/box_validation/version_mismatch") {
		t.Fatalf("blocked detail = %q, want stale diagnostic", detail)
	}
}

// Pinecone succeeds with zero candidates and zero failures: terminal
// no-evidence, never a recoverable provider-outage cycle
// (prompt19 approval clarification 2).
func TestEvidenceZeroCandidatesTerminalNoEvidence(t *testing.T) {
	gw := newGoldenWorld(t)
	gw.host.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	swapProviderOps(t, gw, nil, &cannedPineconeOps{candidates: nil})
	runID := corrRequestRun(t, gw, "req-ev-zerocand")
	ag, assign := pollRun(t, gw, runID)
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with zero candidates succeeded")
	}
	if status, code := runStatusCode(t, gw, runID); status != domain.RunFailed || code != domain.BlockedPineconeNoCandidate {
		t.Fatalf("run = %s/%s, want failed/%s (zero candidates = no evidence)", status, code, domain.BlockedPineconeNoCandidate)
	}
	if n := evidenceEventCount(t, gw, runID, "failed"); n != 0 {
		t.Fatalf("evidence failed events = %d, want 0", n)
	}
	again, err := corrAgent(t, gw).Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after zero-candidate block = %+v, %v; want nil,nil", again, err)
	}
}

// Successful search with a stale discard: refs exclude the stale
// candidate, the stale doc is never fetched, and the completed
// event carries the discard diagnostic.
func TestEvidenceSuccessRecordsStaleDiagnostic(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	cands := cannedCandidates(t, gw, 2)
	cands[1].BoxVersionID += "-stale"
	stub := &stubBoxOps{real: gw.box}
	swapProviderOps(t, gw, stub, &cannedPineconeOps{candidates: cands})
	runID := corrRequestRun(t, gw, "req-ev-stale-success")
	_, _ = pollRun(t, gw, runID)
	var refs []domain.EvidenceRef
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		var serr error
		refs, serr = gw.host.Service.SearchEvidence(ctx, db, DemoTenantID, runID, "stale probe")
		return serr
	}); err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 {
		t.Fatalf("verified refs = %d, want 1 (stale candidate excluded)", len(refs))
	}
	if calls := stub.callCount(); calls != 1 {
		t.Fatalf("box verify calls = %d, want 1 (stale candidate never fetched)", calls)
	}
	detail := evidenceEventDetail(t, gw, runID, "completed")
	if !strings.Contains(detail, "stale discarded") || !strings.Contains(detail, "c2:stale/box_validation/version_mismatch") {
		t.Fatalf("completed detail = %q, want stale discard diagnostic", detail)
	}
}
