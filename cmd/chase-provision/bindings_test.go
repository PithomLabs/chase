package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/ownerconfig"
)

// makeBindingRepo builds a temp git repo containing the prompt10 plan
// and evidence manifest artifacts, committed, and returns its dir and
// HEAD/tree SHAs.
func makeBindingRepo(t *testing.T) (dir, head, tree string) {
	t.Helper()
	dir = t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("config", "user.email", "test@example.test")
	run("config", "user.name", "Binding Test")
	if err := os.MkdirAll(filepath.Join(dir, "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_plan.md"), []byte("# final plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	planHash := hex.EncodeToString(sha256Sum([]byte("# final plan\n")))
	manifest := `{"execution_plan_sha256":"` + planHash + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_evidence_manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "fixture")
	return dir, run("rev-parse", "HEAD"), run("rev-parse", "HEAD^{tree}")
}

func TestDeploymentBindingsDeterministicInGitRepo(t *testing.T) {
	dir, head, tree := makeBindingRepo(t)
	t.Chdir(dir)
	first, err := deploymentBindings()
	if err != nil {
		t.Fatal(err)
	}
	second, err := deploymentBindings()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(first, "\n") != strings.Join(second, "\n") {
		t.Fatal("bindings not deterministic across calls")
	}
	joined := strings.Join(first, "\n")
	if !strings.Contains(joined, "source-commit:"+head) || !strings.Contains(joined, "source-tree:"+tree) {
		t.Fatalf("source entries missing: %v", first)
	}
	planRaw, _ := os.ReadFile(filepath.Join(dir, "plans", "prompt10_plan.md"))
	wantPlan := "execution-plan-sha256:" + hex.EncodeToString(sha256Sum(planRaw))
	if !strings.Contains(joined, wantPlan) {
		t.Fatalf("plan hash entry missing: %v", first)
	}
	manRaw, _ := os.ReadFile(filepath.Join(dir, "plans", "prompt10_evidence_manifest.json"))
	wantMan := "evidence-manifest-sha256:" + hex.EncodeToString(sha256Sum(manRaw))
	if !strings.Contains(joined, wantMan) || !strings.Contains(joined, "evidence-manifest:"+string(manRaw)) {
		t.Fatalf("manifest entries missing: %v", first)
	}
	_ = sha256.Size
}

func TestDeploymentBindingsEnvOverrideAndPartial(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("CHASE_SOURCE_COMMIT", "deadbeefcafe")
	// Partial env (commit without tree) must fail closed.
	if _, err := deploymentBindings(); err == nil {
		t.Fatal("partial env override accepted, want error")
	}
	t.Setenv("CHASE_SOURCE_TREE", "treebeef")
	entries, err := deploymentBindings()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0] != "source-commit:deadbeefcafe" || entries[1] != "source-tree:treebeef" {
		t.Fatalf("env override entries = %v, want source-only pair", entries)
	}
}

func TestDeploymentBindingsPartialArtifactsRejected(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("CHASE_SOURCE_COMMIT", "c0ffee")
	t.Setenv("CHASE_SOURCE_TREE", "tree01")
	if err := os.MkdirAll(filepath.Join(dir, "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_plan.md"), []byte("# plan only\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := deploymentBindings(); err == nil || !strings.Contains(err.Error(), "present together") {
		t.Fatalf("partial artifacts err = %v, want present-together error", err)
	}
}

// The authorization rebuild must reproduce the exact bound digest:
// building the plan twice with identical timestamps in the presence
// of the artifacts yields identical digests (VerifyPlanUnchanged).
func TestDeploymentPlanRebuildReproducesBoundDigest(t *testing.T) {
	manifestAbs, err := filepath.Abs(filepath.Join("..", "..", "config", "chase-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := ownerconfig.LoadManifest(manifestAbs)
	if err != nil {
		t.Fatal(err)
	}
	dir, head, _ := makeBindingRepo(t)
	t.Chdir(dir)
	values := map[string]string{
		"CHASE_CORE_APP":                "chase-core",
		"CHASE_AGENT_APP":               "chase-agent",
		"CHASE_PROVIDER_WORKER_APP":     "chase-provider",
		"CHASE_NOTIFICATION_WORKER_APP": "chase-notification",
		"CHASE_INFERENCE_WORKER_APP":    "chase-inference",
		"NEON_PROJECT_ID":               "proj-1",
		"NEON_BRANCH_NAME":              "main",
		"CHASE_TENANT_ID":               "tenant-acme-demo",
		"CHASE_GMAIL_SEND_MODE":         "disabled",
		"CHASE_DELIVERY_FROM":           "CHASE <onboarding@resend.dev>",
		"RESEND_FROM":                   "CHASE <onboarding@resend.dev>",
	}
	now := time.Now().UTC().Truncate(time.Second)
	p1, err := buildDeploymentPlan(m, manifestAbs, values, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	p2, err := buildDeploymentPlan(m, manifestAbs, values, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	d1, _ := p1.ComputeDigest()
	d2, _ := p2.ComputeDigest()
	if d1 != d2 {
		t.Fatalf("rebuild digest drift: %s != %s", d1, d2)
	}
	found := false
	for _, a := range p1.SeedActions {
		if a == "source-commit:"+head {
			found = true
		}
	}
	if !found {
		t.Fatalf("bound source-commit entry missing from segment actions: %v", p1.SeedActions)
	}
}

func TestDeploymentBindingsRejectStaleEvidencePair(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("CHASE_SOURCE_COMMIT", "c0ffee")
	t.Setenv("CHASE_SOURCE_TREE", "tree01")
	if err := os.MkdirAll(filepath.Join(dir, "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_plan.md"), []byte("# current plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Manifest attests to a DIFFERENT (stale) plan hash.
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_evidence_manifest.json"),
		[]byte(`{"execution_plan_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := deploymentBindings(); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("stale pair err = %v, want execution_plan_sha256 mismatch", err)
	}
	// Missing attestation field is likewise rejected.
	if err := os.WriteFile(filepath.Join(dir, "plans", "prompt10_evidence_manifest.json"),
		[]byte(`{"k":"v"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := deploymentBindings(); err == nil {
		t.Fatal("manifest without execution_plan_sha256 accepted, want error")
	}
}

func TestDeploymentBindingsRejectDirtyTrackedTree(t *testing.T) {
	dir, _, _ := makeBindingRepo(t)
	t.Chdir(dir)
	// Uncommitted modification to a tracked file must fail closed.
	p := filepath.Join(dir, "plans", "prompt10_plan.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(raw, []byte("dirty\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := deploymentBindings(); err == nil || !strings.Contains(err.Error(), "uncommitted tracked changes") {
		t.Fatalf("dirty tracked tree err = %v, want uncommitted-changes rejection", err)
	}
}

func TestExtractArchiveMatchesCommittedTree(t *testing.T) {
	dir, head, _ := makeBindingRepo(t)
	t.Chdir(dir)
	commit, err := boundSourceCommit([]string{"source-commit:" + head})
	if err != nil || commit != head {
		t.Fatalf("boundSourceCommit = %q, %v", commit, err)
	}
	if _, err := boundSourceCommit([]string{"evidence-manifest-sha256:x"}); err == nil {
		t.Fatal("missing source-commit entry accepted")
	}
	archiveDir, cleanup, err := extractArchive(context.Background(), head)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	raw, err := os.ReadFile(filepath.Join(archiveDir, "plans", "prompt10_plan.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "# final plan\n" {
		t.Fatalf("archived plan = %q, want committed content", raw)
	}
}
