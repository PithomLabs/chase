package host

import (
	"context"
	"strings"

	"github.com/pithomlabs/chase/internal/evidence"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"
)

// TestDemoCaptureLocalBuild drives the REAL final-candidate Host
// (golden world: local PG18 + fake providers) to the prepared
// approval state, then runs the Playwright capture against the
// in-process test server. Artifacts land in demo-artifacts-local/
// and are labeled LOCAL BUILD (not deployed) by the capture index.
//
// Opt-in only (DEMO_CAPTURE_LOCAL=1): normal suites must not depend
// on a local Node/Playwright installation. The session cookie is
// test-generated, passed via child-process env only, and never
// written to artifacts or logs.
func TestDemoCaptureLocalBuild(t *testing.T) {
	if os.Getenv("DEMO_CAPTURE_LOCAL") != "1" {
		t.Skip("DEMO_CAPTURE_LOCAL unset: local demo capture NOT RUN")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	gw := newGoldenWorld(t)
	sess, approval := gw.driveRole2AToApproval(t)
	if len(approval.PayloadDigest) < 8 {
		t.Fatalf("approval digest too short: %q", approval.PayloadDigest)
	}
	root := repoRoot(t)
	outDir := filepath.Join(root, "demo-artifacts-local")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "scripts/demo-capture/capture.mjs")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"DEMO_LOCAL=1",
		"DEMO_BASE_URL="+gw.core.URL,
		"DEMO_OUT_DIR="+outDir,
		"DEMO_SESSION_COOKIE="+webauth.CookieName,
		"DEMO_SESSION_VALUE="+sess,
		"DEMO_APPROVAL_ID="+approval.ID,
		"DEMO_EXPECTED_DIGEST8="+approval.PayloadDigest[:8],
		"DEMO_APPROVAL_EXPIRES="+approval.ExpiresAt.Format(time.RFC3339),
		"CAPTURE_HEADLESS=1",
		"DEMO_EXPECTED_BOX_IDS="+boxIDs(gw),
	)
	out, err := cmd.CombinedOutput()
	t.Logf("capture output:\n%s", out)
	if err != nil {
		t.Fatalf("local capture script failed: %v", err)
	}
	for _, name := range []string{"01-landing.png", "02-case-needs-approval.png",
		"02b-supplemental-video-frame.png", "03-approval-card.png",
		"04-final-stop-unsent.png", "contact-sheet.png", "demo-walkthrough.webm", "INDEX.md"} {
		fi, err := os.Stat(filepath.Join(outDir, name))
		if err != nil || fi.Size() == 0 {
			t.Fatalf("artifact %s missing/empty: %v", name, err)
		}
	}
}

func boxIDs(gw *goldenWorld) string {
	var ids []string
	for _, d := range evidence.DocumentsFromScenario(gw.scenario) {
		ids = append(ids, d.BoxFileID+"@"+d.BoxVersionID)
	}
	return strings.Join(ids, ",")
}

func repoRoot(t *testing.T) string {
	t.Helper()
	// Test binary runs with cwd = package dir (internal/host).
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "scripts/demo-capture/capture.mjs")); err != nil {
		t.Fatalf("repo root sanity check: %v", err)
	}
	return root
}
