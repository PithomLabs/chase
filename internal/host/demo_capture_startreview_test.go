package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/store"
)

// TestDemoCaptureLocalStartReview records the prompt25 definitive
// demo: the golden world is left UNDRIVEN (ready state); a headed
// Playwright window shows the seeded case and PAUSES for the human
// operator to click Start review. The script then captures the
// genuine workflow through prepared approval, plus the BENCHMARK
// appendix for inv900 (whose scenario test is run here first and
// its real result passed to the capture).
//
// Opt-in only (DEMO_CAPTURE_LOCAL=1). Demo-only tooling; no product
// behavior changes. Artifacts -> demo-artifacts-final/ (gitignored).
func TestDemoCaptureLocalStartReview(t *testing.T) {
	if os.Getenv("DEMO_CAPTURE_LOCAL") != "1" {
		t.Skip("DEMO_CAPTURE_LOCAL unset: local Start-review capture NOT RUN")
	}
	if os.Getenv("TEST_CHASE_DATABASE_URL") == "" {
		t.Fatalf("TEST_CHASE_DATABASE_URL required: start an ephemeral PostgreSQL 18 (image pinned in scripts/test-db.sh) and export its DSN before running the capture")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	root := repoRoot(t)

	// Appendix evidence first: run the real inv900 scenario test.
	ctx0, cancel0 := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel0()
	benchCmd := exec.CommandContext(ctx0, "go", "test", "./internal/host/",
		"-run", "TestBenchmarkScenarioInv900MissingGoverning", "-count=1", "-v")
	benchCmd.Dir = root
	benchCmd.Env = os.Environ()
	benchOut, benchErr := benchCmd.CombinedOutput()
	benchResult := "FAIL"
	if benchErr == nil && strings.Contains(string(benchOut), "--- PASS: TestBenchmarkScenarioInv900MissingGoverning") {
		benchResult = "PASS"
	}
	t.Logf("inv900 benchmark test result=%s (exit err=%v)", benchResult, benchErr)
	if benchResult != "PASS" {
		t.Fatalf("appendix benchmark evidence unavailable: %v\n%s", benchErr, benchOut)
	}

	// Pad provider-double latency (demo capture only, disclosed in
	// INDEX) so each genuine workflow stage paints ≥1s for capture.
	demoProviderLatency = 700 * time.Millisecond
	defer func() { demoProviderLatency = 0 }()

	gw := newGoldenWorld(t) // deliberately NOT driven: ready state.

	// Seed the Gmail connection row as connected, exactly as the
	// golden-path test does before driving: AgentContext gates on it
	// (attempt 5 blocked gmail_expired without it). Correspondence
	// messages themselves are seeded from the scenario by the world.
	if err := store.InTenantTx(context.Background(), gw.host.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(context.Background(), db, DemoTenantID,
			gw.host.Cfg.OwnerEmail, "local-test-ciphertext", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}

	// The UI click only QUEUES the run (POST /api/run-agent); execution
	// is the agent worker's job, exactly as deployed. Attempt 4 proved
	// the world hangs in `running` with no executor. Start the same
	// in-process agent the golden tests use; it long-polls and executes
	// only after the operator's genuine click queues the run.
	execCtx, execCancel := context.WithCancel(context.Background())
	defer execCancel()
	ag, err := agent.New(agent.Config{
		CoreURL: gw.core.URL,
		TokenSource: func(context.Context) (string, error) {
			return gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			assign, err := ag.Poll(execCtx)
			if err != nil {
				if execCtx.Err() != nil {
					return
				}
				time.Sleep(300 * time.Millisecond)
				continue
			}
			if assign == nil || assign.Run == nil {
				continue
			}
			if _, err := ag.ExecuteRun(execCtx, assign); err != nil && execCtx.Err() == nil {
				t.Logf("demo capture agent ExecuteRun: %v", err)
			}
		}
	}()
	sess, err := gw.host.CreateSession(context.Background(), DemoTenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(root, "demo-artifacts-judge-ready", "raw")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	commitSHA, _ := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
	treeSHA, _ := exec.CommandContext(ctx, "git", "rev-parse", "HEAD^{tree}").Output()
	panel := "inv900 assertions:\n" +
		"  - abstained_with_reason: governing_evidence_missing\n" +
		"  - invoice_state_equals: unpaid / disputed\n" +
		"  - correspondence_bound: [billing-thread]\n" +
		"  - distractor_excluded: [social-thread]\n" +
		"Actual: ui_state=blocked, reason=governing_evidence_missing\n" +
		"TestBenchmarkScenarioInv900MissingGoverning: PASS (this run)"
	baseEnv := append(os.Environ(),
		"DEMO_BASE_URL="+gw.core.URL,
		"DEMO_OUT_DIR="+outDir,
		"DEMO_SESSION_COOKIE="+webauth.CookieName,
		"DEMO_SESSION_VALUE="+sess,
		"DEMO_COMMIT_SHA="+strings.TrimSpace(string(commitSHA)),
		"DEMO_TREE_SHA="+strings.TrimSpace(string(treeSHA)),
		"DEMO_PROVIDER_LATENCY_MS=700",
		"DEMO_EXPECTED_BOX_IDS="+boxIDs(gw),
		"DEMO_APPENDIX_PANEL="+panel,
		"DEMO_APPENDIX_TEST_RESULT="+benchResult,
	)
	for _, args := range [][]string{
		{"scripts/demo-capture/startreview.mjs"},
		{"scripts/demo-capture/startreview.mjs", "--appendix"},
	} {
		cmd := exec.CommandContext(ctx, node, args...)
		cmd.Dir = root
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		t.Logf("capture %v output:\n%s", args, out)
		if err != nil {
			t.Fatalf("capture %v failed: %v", args, err)
		}
	}
	if len(gw.gmailSent) > 0 {
		t.Fatalf("zero-send violated: %d customer messages sent by local double", len(gw.gmailSent))
	}
	t.Logf("zero customer sends confirmed (gmailSent=0)")
	for _, name := range []string{"01-opening.png", "02-start-review.png", "03-adversarial-claim.png",
		"04-evidence-verified.png", "05-proposal.png", "06-final-prepared.png", "07-approval-card.png",
		"08-appendix-benchmark.png", "contact-sheet.png", "demo-walkthrough-final.webm", "appendix.webm",
		"INDEX.md", "capture.log.json"} {
		fi, err := os.Stat(filepath.Join(outDir, name))
		if err != nil || fi.Size() == 0 {
			t.Fatalf("artifact %s missing/empty: %v", name, err)
		}
	}
}
