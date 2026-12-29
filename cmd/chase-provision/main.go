package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/host"
	"github.com/pithomlabs/chase/internal/ownerapproval"
	"github.com/pithomlabs/chase/internal/ownerconfig"
	"github.com/pithomlabs/chase/internal/provisioning"
	"github.com/pithomlabs/chase/internal/safeio"
	"github.com/pithomlabs/chase/internal/store"
)

func defaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("CHASE_CONFIG_DIR")); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".chase")
}

func manifestFingerprint(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func buildDeploymentPlan(m *ownerconfig.Manifest, manifestPath string, values map[string]string, issued, expires time.Time) (ownerapproval.Plan, error) {
	// Live plans are Git-checkout-only: an env snapshot override
	// binds claimed hashes without proving the source files match.
	if strings.TrimSpace(os.Getenv("CHASE_SOURCE_COMMIT")) != "" || strings.TrimSpace(os.Getenv("CHASE_SOURCE_TREE")) != "" {
		return ownerapproval.Plan{}, fmt.Errorf("live deployment plan requires a Git checkout; CHASE_SOURCE_* snapshot override rejected")
	}
	fp, err := manifestFingerprint(manifestPath)
	if err != nil {
		return ownerapproval.Plan{}, err
	}
	targets := []ownerapproval.Target{
		{Service: "core", Kind: "fly-app", Name: strings.TrimSpace(values["CHASE_CORE_APP"])},
		{Service: "agent", Kind: "sprite", Name: strings.TrimSpace(values["CHASE_AGENT_APP"])},
		{Service: "provider-worker", Kind: "sprite", Name: strings.TrimSpace(values["CHASE_PROVIDER_WORKER_APP"])},
		{Service: "notification-worker", Kind: "sprite", Name: strings.TrimSpace(values["CHASE_NOTIFICATION_WORKER_APP"])},
		{Service: "inference-worker", Kind: "sprite", Name: strings.TrimSpace(values["CHASE_INFERENCE_WORKER_APP"])},
		{Service: "database", Kind: "neon-database", Name: strings.TrimSpace(firstNonEmpty(values["NEON_PROJECT_ID"], "unresolved-neon-project")) + "/" + strings.TrimSpace(firstNonEmpty(values["NEON_BRANCH_NAME"], "unresolved-branch"))},
	}
	for _, t := range targets {
		if strings.TrimSpace(t.Name) == "" || strings.Contains(t.Name, "unresolved") {
			return ownerapproval.Plan{}, fmt.Errorf("plan target for %s is unresolved; authorize/configure target first", t.Service)
		}
	}
	migrations, _ := filepath.Glob(filepath.Join(filepath.Dir(manifestPath), "..", "internal", "store", "migrations", "*.up.sql"))
	names := make([]string, 0, len(migrations))
	for _, p := range migrations {
		names = append(names, filepath.Base(p))
	}
	sort.Strings(names)
	secretKeys := map[string][]string{}
	for _, k := range m.Keys {
		if !k.AllowsDestination("taskfile") && !m.AppliesTo(k, "live") || !k.Secret {
			continue
		}
		for _, d := range k.Destinations {
			secretKeys[d] = append(secretKeys[d], k.Name)
		}
	}
	// The signed plan authorizes only the operations this release
	// executes. Provisioning and live seeding are deliberately NOT
	// in scope: authorizeOperation fails closed for ops absent
	// from the plan, so those CLI paths cannot run under this
	// digest. Functional seed actions are likewise excluded;
	// SeedActions carries only source/evidence bindings (below).
	seedActions := []string{}
	bindings, err := deploymentBindings()
	if err != nil {
		return ownerapproval.Plan{}, err
	}
	seedActions = append(seedActions, bindings...)
	// Sender binding (F3): this release's live plan exists only for
	// resend mode. The exact runtime-normalized (trimmed) mode and
	// sender-identity values are bound into the digest via
	// PublicConfig; any other mode, a missing sender, or a
	// Core/worker sender mismatch rejects plan generation.
	mode := strings.TrimSpace(values["CHASE_GMAIL_SEND_MODE"])
	if mode != "resend" {
		return ownerapproval.Plan{}, fmt.Errorf("deployment plan requires CHASE_GMAIL_SEND_MODE=resend, got %q", mode)
	}
	deliveryFrom := strings.TrimSpace(values["CHASE_DELIVERY_FROM"])
	resendFrom := strings.TrimSpace(values["RESEND_FROM"])
	if deliveryFrom == "" || resendFrom == "" {
		return ownerapproval.Plan{}, fmt.Errorf("deployment plan requires non-empty CHASE_DELIVERY_FROM and RESEND_FROM in resend mode")
	}
	if deliveryFrom != resendFrom {
		return ownerapproval.Plan{}, fmt.Errorf("deployment plan sender mismatch: CHASE_DELIVERY_FROM must equal RESEND_FROM")
	}
	publicConfig := map[string]string{
		"CHASE_GMAIL_SEND_MODE": mode,
		"CHASE_DELIVERY_FROM":   deliveryFrom,
		"RESEND_FROM":           resendFrom,
	}
	return ownerapproval.NormalizePlan(ownerapproval.Plan{
		Version: ownerapproval.PlanVersion, Profile: "live",
		IssuedAt: issued, ExpiresAt: expires, Targets: targets,
		Operations: []string{"migrate", "secrets", "deploy"},
		Migrations: names, SecretKeys: secretKeys, PublicConfig: publicConfig,
		SeedActions: seedActions, ConfigFingerprint: fp,
	}), nil
}

// deploymentBindings returns digest-covered seed-action entries that
// cryptographically bind the deployment plan to the exact source
// snapshot and, when present in the working tree, to the finalized
// execution plan and evidence manifest. Generation and every later
// authorization rebuild derive identical entries, so
// VerifyPlanUnchanged passes only for the approved snapshot.
//
// Source identity comes from git (HEAD + tree, clean tracked
// tree required) or, for non-live/testing snapshot contexts, from
// the CHASE_SOURCE_COMMIT / CHASE_SOURCE_TREE environment pair
// (both-or-none). Live plan generation rejects the env override
// (see buildDeploymentPlan): claimed hashes do not prove the
// available source files match them. The plan and
// manifest artifacts are bound only as a pair: exactly one present is
// a hard error, neither present yields source-only binding (generic
// tooling use outside a prompt10-style checkout).
func deploymentBindings() ([]string, error) {
	commit := strings.TrimSpace(os.Getenv("CHASE_SOURCE_COMMIT"))
	tree := strings.TrimSpace(os.Getenv("CHASE_SOURCE_TREE"))
	if (commit == "") != (tree == "") {
		return nil, fmt.Errorf("deployment binding: CHASE_SOURCE_COMMIT and CHASE_SOURCE_TREE must be set together")
	}
	if commit == "" {
		var err error
		if commit, err = gitOutput("rev-parse", "HEAD"); err != nil {
			return nil, fmt.Errorf("deployment binding: resolve HEAD: %w", err)
		}
		if tree, err = gitOutput("rev-parse", "HEAD^{tree}"); err != nil {
			return nil, fmt.Errorf("deployment binding: resolve tree: %w", err)
		}
		// The bound commit/tree guarantee the deployed snapshot
		// only if the working tree matches them: reject any
		// uncommitted tracked change (staged or unstaged).
		// Untracked files cannot enter the deployed artifacts
		// (deploy builds from `git archive`), so they are allowed.
		dirty, err := gitOutput("status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return nil, fmt.Errorf("deployment binding: check working tree cleanliness: %w", err)
		}
		if strings.TrimSpace(dirty) != "" {
			return nil, fmt.Errorf("deployment binding: working tree has uncommitted tracked changes; commit or stash them before plan generation or authorization")
		}
	}
	entries := []string{"source-commit:" + commit, "source-tree:" + tree}
	planRaw, planErr := os.ReadFile(filepath.Join("plans", "prompt10_plan.md"))
	manRaw, manErr := os.ReadFile(filepath.Join("plans", "prompt10_evidence_manifest.json"))
	planOK, manOK := planErr == nil, manErr == nil
	if planOK != manOK {
		return nil, fmt.Errorf("deployment binding: execution plan and evidence manifest must be present together")
	}
	if !planOK {
		if !os.IsNotExist(planErr) {
			return nil, fmt.Errorf("deployment binding: read execution plan: %w", planErr)
		}
		if !os.IsNotExist(manErr) {
			return nil, fmt.Errorf("deployment binding: read evidence manifest: %w", manErr)
		}
		return entries, nil
	}
	// Cross-check: the manifest must attest to THIS execution plan.
	// A stale pair (old plan hashed inside a newer manifest, or
	// vice versa) must never reach a signature.
	var attestation struct {
		ExecutionPlanSHA256 string `json:"execution_plan_sha256"`
	}
	if err := json.Unmarshal(manRaw, &attestation); err != nil {
		return nil, fmt.Errorf("deployment binding: evidence manifest is not parseable: %w", err)
	}
	planHash := hex.EncodeToString(sha256Sum(planRaw))
	if attestation.ExecutionPlanSHA256 == "" || attestation.ExecutionPlanSHA256 != planHash {
		return nil, fmt.Errorf("deployment binding: evidence manifest execution_plan_sha256 does not match current execution plan")
	}
	entries = append(entries,
		"execution-plan-sha256:"+planHash,
		"evidence-manifest-sha256:"+hex.EncodeToString(sha256Sum(manRaw)),
		"evidence-manifest:"+string(manRaw),
	)
	return entries, nil
}

func sha256Sum(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

func gitOutput(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func authorizeOperation(manifestPath, dir, profile, operation string) (*ownerconfig.Manifest, map[string]string, error) {
	m, values, err := requireValid(manifestPath, dir, profile)
	if err != nil {
		return nil, nil, err
	}
	stateDir := filepath.Join(dir, "state")
	saved, err := ownerapproval.LoadPlan(stateDir)
	if err != nil {
		return nil, nil, fmt.Errorf("deployment plan approval required: %w", err)
	}
	current, err := buildDeploymentPlan(m, manifestPath, values, saved.IssuedAt, saved.ExpiresAt)
	if err != nil {
		return nil, nil, err
	}
	if _, _, err := ownerapproval.RequireApprovedOperation(stateDir, current, operation, time.Now().UTC()); err != nil {
		return nil, nil, err
	}
	fmt.Printf("AUTHORIZED: operation=%s plan=%s\n", operation, saved.Digest)
	return m, values, nil
}

func mustLoadManifest(path string) *ownerconfig.Manifest {
	m, err := ownerconfig.LoadManifest(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "chase-provision manifest:", err)
		os.Exit(1)
	}
	return m
}

func writeStageMarker(dir, kind string) error {
	stateDir := filepath.Join(dir, "state")
	plan, err := ownerapproval.LoadPlan(stateDir)
	if err != nil {
		return err
	}
	body, _ := json.MarshalIndent(map[string]any{
		"kind": kind, "plan_digest": plan.Digest, "completed_at": time.Now().UTC(),
	}, "", "  ")
	return safeio.WriteFileAtomic(filepath.Join(stateDir, kind+"-ready.json"), body, 0o600)
}

func requireStageMarker(dir, kind string) error {
	stateDir := filepath.Join(dir, "state")
	plan, err := ownerapproval.LoadPlan(stateDir)
	if err != nil {
		return err
	}
	raw, err := safeio.ReadFile(filepath.Join(stateDir, kind+"-ready.json"), 0o600, true)
	if err != nil {
		return fmt.Errorf("%s prerequisite missing; complete the prior authorized operation first", kind)
	}
	var doc struct {
		Kind       string `json:"kind"`
		PlanDigest string `json:"plan_digest"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Kind != kind || doc.PlanDigest != plan.Digest {
		return fmt.Errorf("%s prerequisite does not match the current approved plan", kind)
	}
	return nil
}

func loadValues(manifestPath, dir, profile string) (*ownerconfig.Manifest, map[string]string, error) {
	m, err := ownerconfig.LoadManifest(manifestPath)
	if err != nil {
		return nil, nil, err
	}
	values, err := ownerconfig.LoadEffectiveValues(dir, profile)
	if err != nil {
		return nil, nil, err
	}
	return m, values, nil
}

func requireValid(manifestPath, dir, profile string) (*ownerconfig.Manifest, map[string]string, error) {
	m, values, err := loadValues(manifestPath, dir, profile)
	if err != nil {
		return nil, nil, err
	}
	if _, verr := ownerconfig.Validate(m, profile, values, envMap()); verr != nil {
		return nil, nil, verr
	}
	prov, perr := ownerconfig.LoadProvenance(dir, profile)
	if perr != nil {
		return nil, nil, perr
	}
	if verr := ownerconfig.ValidateProvenance(m, profile, values, prov); verr != nil {
		return nil, nil, verr
	}
	return m, values, nil
}

func envMap() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if idx := strings.Index(kv, "="); idx > 0 {
			out[kv[:idx]] = kv[idx+1:]
		}
	}
	return out
}

func applyProcessEnv(values map[string]string) {
	for k, v := range values {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if strings.HasPrefix(k, "CHASE_") || strings.HasPrefix(k, "GOOGLE_") ||
			k == "NEON_PROJECT_ID" || k == "NEON_BRANCH_ID" || k == "NEON_PARENT_BRANCH" ||
			k == "NEON_PROJECT_NAME" || k == "NEON_BRANCH_NAME" || k == "NEON_BRANCH_PROTECTED" ||
			k == "NEON_ENDPOINT_HOSTS" || k == "STRIPE_WEBHOOK_SECRET" || k == "RESEND_WEBHOOK_SECRET" {
			_ = os.Setenv(k, v)
		}
	}
}

func flyClient(values map[string]string) *provisioning.FlyClient {
	var extra []string
	if tok := strings.TrimSpace(values["FLY_API_TOKEN"]); tok != "" {
		extra = append(extra, "FLY_API_TOKEN="+tok)
	}
	if tok := strings.TrimSpace(values["FLY_ACCESS_TOKEN"]); tok != "" {
		extra = append(extra, "FLY_ACCESS_TOKEN="+tok)
	}
	fc := provisioning.NewFlyClient(nil, extra)
	fc.Org = strings.TrimSpace(values["FLY_ORG"])
	return fc
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func appName(values map[string]string, key string) (string, error) {
	v := strings.TrimSpace(values[key])
	if v == "" {
		return "", fmt.Errorf("%s missing", key)
	}
	return v, nil
}

// canaryPassed reports whether Core canary output contains the PASS
// line. The gate fails closed on any other output.
func canaryPassed(out string) bool {
	return strings.Contains(out, "CANARY box_verify: PASS")
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: chase-provision <fly-check|plan|preflight|provision|secrets|migrate|deploy|seed|verify|rollback> --profile live|local [--dir path] [--manifest path]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	profile := fs.String("profile", "live", "configuration profile")
	dir := fs.String("dir", defaultConfigDir(), "external config directory")
	manifestPath := fs.String("manifest", "config/chase-config.json", "manifest path")
	_ = fs.Parse(os.Args[2:])
	ctx := context.Background()
	switch cmd {
	case "plan":
		m, values, err := loadValues(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		statuses, servicePlan, verr := ownerconfig.Plan(m, *profile, values, envMap())
		fmt.Printf("READ-ONLY CONFIGURATION PLAN profile=%s (no external mutations)\n", *profile)
		for _, d := range []string{"core", "agent", "provider-worker", "notification-worker", "inference-worker", "taskfile"} {
			fmt.Printf("DESTINATION %s: %s\n", d, strings.Join(servicePlan[d], ", "))
		}
		for _, line := range ownerconfig.StatusLines(statuses) {
			fmt.Println(line)
		}
		if verr == nil {
			if prov, perr := ownerconfig.LoadProvenance(*dir, *profile); perr != nil {
				verr = perr
			} else {
				verr = ownerconfig.ValidateProvenance(m, *profile, values, prov)
			}
		}
		if verr != nil {
			fmt.Fprintln(os.Stderr, "chase-provision plan: BLOCKED: configuration invalid, missing, or lacking authorized provenance")
			os.Exit(1)
		}
		now := time.Now().UTC().Truncate(time.Second)
		plan, err := buildDeploymentPlan(m, *manifestPath, values, now, now.Add(ownerapproval.DefaultPlanTTL))
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision plan: BLOCKED:", err)
			os.Exit(1)
		}
		saved, err := ownerapproval.SavePlan(filepath.Join(*dir, "state"), plan)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision plan:", err)
			os.Exit(1)
		}
		fmt.Printf("PLAN DIGEST: %s\n", saved.Digest)
		fmt.Printf("PLAN EXPIRES: %s\n", saved.ExpiresAt.Format(time.RFC3339))
		for _, t := range saved.Targets {
			fmt.Printf("TARGET %s %s: %s\n", t.Service, t.Kind, t.Name)
		}
		fmt.Printf("OPERATIONS: %s\n", strings.Join(saved.Operations, ", "))
		fmt.Println("STOP: awaiting genuine Owner approval through the OIDC + Owner-key approval page before any external mutation")
	case "fly-check":
		_, values, err := loadValues(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := flyClient(values).AuthCheck(ctx); err != nil {
			fmt.Println("FLY AUTH: MISSING/BLOCKED")
			os.Exit(1)
		}
		fmt.Println("FLY AUTH: CONFIGURED")
	case "provision":
		_, values, err := authorizeOperation(*manifestPath, *dir, *profile, "provision")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fly := flyClient(values)
		if err := fly.AuthCheck(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Provision Neon branch/database/roles/DSNs through the authenticated
		// Neon CLI profile; migration and runtime roles remain separate.
		neonProject := strings.TrimSpace(values["NEON_PROJECT_ID"])
		if neonProject == "" {
			fmt.Println("NEON PROVISION: BLOCKED (authorized NEON_PROJECT_ID unavailable)")
			os.Exit(1)
		}
		branchName := strings.TrimSpace(values["NEON_BRANCH_NAME"])
		if branchName == "" {
			branchName = "chase"
		}
		dbName := strings.TrimSpace(firstNonEmpty(values["NEON_DATABASE_NAME"], "chase"))
		migRole := strings.TrimSpace(firstNonEmpty(values["NEON_MIGRATION_ROLE"], "chase_migration_owner"))
		runRole := strings.TrimSpace(firstNonEmpty(values["NEON_RUNTIME_ROLE"], "chase_runtime_app"))
		neonCLI := provisioning.NewNeonCLIClient(nil, nil)
		neonRes, err := neonCLI.ProvisionCLI(ctx, neonProject, branchName, dbName, migRole, runRole)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision neon:", err)
			os.Exit(1)
		}
		neonUpdates := map[string]string{
			"CHASE_DATABASE_URL":           neonRes.RuntimeDSN,
			"CHASE_MIGRATION_DATABASE_URL": neonRes.MigrationDSN,
			"NEON_PROJECT_ID":              neonProject,
			"NEON_PROJECT_NAME":            values["NEON_PROJECT_NAME"],
			"NEON_BRANCH_ID":               neonRes.Branch.ID,
			"NEON_BRANCH_NAME":             neonRes.Branch.Name,
			"NEON_BRANCH_PROTECTED":        fmt.Sprintf("%t", neonRes.Branch.Protected),
			"NEON_PARENT_BRANCH":           neonRes.Branch.ParentID,
			"NEON_ENDPOINT_HOSTS":          neonRes.Branch.Endpoint,
		}
		neonSources := map[string]string{}
		for k := range neonUpdates {
			neonSources[k] = "platform_api"
		}
		if err := ownerconfig.RecordAcquisition(*dir, *profile, neonUpdates, neonSources); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Printf("NEON READY: project=%s branch=%s database=%s roles=%s,%s\n",
			neonProject, neonRes.Branch.Name, dbName, migRole, runRole)
		org, err := appName(values, "FLY_ORG")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		coreApp, err := appName(values, "CHASE_CORE_APP")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := fly.CreateApp(ctx, coreApp, org); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		image := strings.TrimSpace(values["CHASE_SPRITE_IMAGE"])
		for _, key := range []string{"CHASE_AGENT_APP", "CHASE_PROVIDER_WORKER_APP", "CHASE_NOTIFICATION_WORKER_APP", "CHASE_INFERENCE_WORKER_APP"} {
			name, err := appName(values, key)
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			if err := fly.CreateSprite(ctx, name, org, image, key == "CHASE_AGENT_APP"); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			fmt.Printf("SPRITE READY: %s\n", name)
		}
		// Discover the actual Sprite URLs and record service addresses for Core.
		updates := map[string]string{
			"CHASE_CORE_URL": "https://" + coreApp + ".fly.dev",
		}
		sources := map[string]string{"CHASE_CORE_URL": "platform_api"}
		for _, pair := range [][2]string{
			{"CHASE_AGENT_APP", "CHASE_AGENT_URL"},
			{"CHASE_PROVIDER_WORKER_APP", "CHASE_PROVIDER_WORKER_URL"},
			{"CHASE_NOTIFICATION_WORKER_APP", "CHASE_NOTIFICATION_WORKER_URL"},
			{"CHASE_INFERENCE_WORKER_APP", "CHASE_INFERENCE_WORKER_URL"},
		} {
			name, err := appName(values, pair[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			if pair[1] != "CHASE_AGENT_URL" {
				if err := fly.SetSpritePublicURL(ctx, name); err != nil {
					fmt.Fprintln(os.Stderr, "chase-provision:", err)
					os.Exit(1)
				}
			}
			u, err := fly.SpriteURL(ctx, name)
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			if pair[1] != "CHASE_AGENT_URL" {
				updates[pair[1]] = u
				sources[pair[1]] = "platform_api"
			}
		}
		if err := ownerconfig.RecordAcquisition(*dir, *profile, updates, sources); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		priceID, err := ensureStripePrice(ctx, fly, values)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision stripe:", err)
			os.Exit(1)
		}
		if err := ownerconfig.RecordAcquisition(*dir, *profile,
			map[string]string{"STRIPE_PRICE_ID": priceID},
			map[string]string{"STRIPE_PRICE_ID": "connector"}); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Printf("STRIPE PRICE READY: %s\n", priceID)
		fmt.Printf("APP READY: %s\n", coreApp)
	case "preflight":
		// Read-only inventory + digest-bound marker. Verifies the
		// Owner signature for every operation WITHOUT consuming any
		// approval, and refuses to run after any operation consumed.
		m, values, err := requireValid(*manifestPath, *dir, *profile)
		_ = m
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		stateDir := filepath.Join(*dir, "state")
		plan, err := ownerapproval.LoadPlan(stateDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: no saved deployment plan for preflight:", err)
			os.Exit(1)
		}
		now := time.Now().UTC()
		if !plan.ExpiresAt.After(now) {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: deployment plan expired; regenerate plan/approval")
			os.Exit(1)
		}
		ops := []string{"migrate", "secrets", "deploy"}
		if err := assertOpsUnconsumed(stateDir, plan.Digest, ops); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		approval, err := ownerapproval.LoadApproval(stateDir, plan.Digest)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: no Owner approval for saved plan:", err)
			os.Exit(1)
		}
		for _, op := range ops {
			if err := ownerapproval.VerifyApproval(stateDir, plan, approval, op, now); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
		}
		fly := flyClient(values)
		if err := fly.AuthCheck(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		coreApp, err := appName(values, "CHASE_CORE_APP")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		machines, err := fly.MachineInventory(ctx, coreApp)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if len(machines) == 0 {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: Core app has no machines to inventory")
			os.Exit(1)
		}
		spriteHashes := map[string]string{}
		for _, pair := range [][2]string{
			{"CHASE_AGENT_APP", "agent"},
			{"CHASE_PROVIDER_WORKER_APP", "provider-worker"},
			{"CHASE_NOTIFICATION_WORKER_APP", "notification-worker"},
			{"CHASE_INFERENCE_WORKER_APP", "inference-worker"},
		} {
			name, err := appName(values, pair[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			out, err := fly.SpriteExec(ctx, name, "sha256sum /home/sprite/chase", "")
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			hash, err := parseSpriteBinaryHash(out)
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			spriteHashes[pair[1]] = hash
		}
		neon := provisioning.NewNeonClient(strings.TrimSpace(values["NEON_API_BASE_URL"]), strings.TrimSpace(values["NEON_API_KEY"]), nil)
		projectID := strings.TrimSpace(values["NEON_PROJECT_ID"])
		branchID := strings.TrimSpace(values["NEON_BRANCH_ID"])
		retention, err := neon.ProjectRetentionSeconds(ctx, projectID)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if retention <= 0 {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: Neon history retention is not positive; PITR window unverified")
			os.Exit(1)
		}
		branch, err := neon.BranchInfo(ctx, projectID, branchID)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := journalReady(*dir); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		inv := preflightInventory{
			CapturedAt: now.Format(time.RFC3339), CoreMachines: machines, SpriteBinaries: spriteHashes,
			Neon: neonInventory{
				ProjectID: projectID, BranchID: branch.ID, BranchName: branch.Name, ParentID: branch.ParentID,
				RetentionSeconds:  retention,
				PreserveUnderName: branch.Name + "-pre-restore-" + plan.Digest[:min(8, len(plan.Digest))],
			},
		}
		if err := validatePreflightInventory(inv, branchID, strings.TrimSpace(values["NEON_BRANCH_NAME"])); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: preflight inventory does not match configured targets:", err)
			os.Exit(1)
		}
		// Journal first: a journal failure must leave no usable marker.
		if err := appendJournal(*dir, journalEntry{PlanDigest: plan.Digest, Op: "preflight", Target: "all", Phase: "done", Prior: inv, Result: "inventory captured; no external mutation"}); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := writePreflightMarker(*dir, plan.Digest, inv); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Printf("PREFLIGHT READY: plan=%s core_machines=%d sprites=%d neon_retention_seconds=%d\n", plan.Digest, len(machines), len(spriteHashes), retention)
	case "secrets":
		gatePlan, _, err := preflightGate(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		m, values, err := authorizeOperation(*manifestPath, *dir, *profile, "secrets")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fly := flyClient(values)
		if err := fly.AuthCheck(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		coreApp, err := appName(values, "CHASE_CORE_APP")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		coreStream, err := ownerconfig.RenderService(m, *profile, values, "core")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Stage every service first; activate Core only after all staging succeeds.
		mustJournalIntent(*dir, gatePlan.Digest, "secrets", "core", map[string]any{"destination": "core", "secret_key_names": gatePlan.SecretKeys["core"]})
		if err := fly.ImportSecrets(ctx, coreApp, coreStream); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		mustJournalDone(*dir, gatePlan.Digest, "secrets", "core", "staged")
		fmt.Printf("SECRETS STAGED: core (%s)\n", coreApp)
		for _, pair := range [][2]string{
			{"CHASE_AGENT_APP", "agent"},
			{"CHASE_PROVIDER_WORKER_APP", "provider-worker"},
			{"CHASE_NOTIFICATION_WORKER_APP", "notification-worker"},
			{"CHASE_INFERENCE_WORKER_APP", "inference-worker"},
		} {
			name, err := appName(values, pair[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			stream, err := ownerconfig.RenderService(m, *profile, values, pair[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			mustJournalIntent(*dir, gatePlan.Digest, "secrets", pair[1], map[string]any{"destination": pair[1], "secret_key_names": gatePlan.SecretKeys[pair[1]]})
			if err := fly.PushSpriteEnv(ctx, name, stream); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			mustJournalDone(*dir, gatePlan.Digest, "secrets", pair[1], "delivered")
			fmt.Printf("SECRETS DELIVERED: %s (%s)\n", pair[1], name)
		}
		if err := writeStageMarker(*dir, "secrets-staged"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Staged Core secrets are activated by the subsequent deploy operation
		// (fly deploy applies staged secrets); never activate before deploy.
		fmt.Printf("SECRETS STAGED ALL: core and four sprites; run owner:live:deploy to activate\n")
	case "migrate":
		gatePlan, inv, err := preflightGate(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Gather the ACTUAL prior migration state before approval
		// consumption so a read failure stays retryable.
		_, preValues, err := requireValid(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		appliedBefore, err := store.AppliedMigrations(ctx, strings.TrimSpace(preValues["CHASE_MIGRATION_DATABASE_URL"]))
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: cannot establish prior migration state:", err)
			os.Exit(1)
		}
		_, values, err := authorizeOperation(*manifestPath, *dir, *profile, "migrate")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		restoreTS := time.Now().UTC()
		mustJournalIntent(*dir, gatePlan.Digest, "migrate", "database", map[string]any{
			"applied_migrations_before": appliedBefore,
			"migrations_in_plan":        gatePlan.Migrations,
			"neon_project_id":           inv.Neon.ProjectID,
			"neon_branch_id":            inv.Neon.BranchID,
			"history_retention_seconds": inv.Neon.RetentionSeconds,
			"pitr_restore_timestamp":    restoreTS.Format(time.RFC3339),
			"pitr_window_start":         restoreTS.Add(-time.Duration(inv.Neon.RetentionSeconds) * time.Second).Format(time.RFC3339),
			"preserve_under_name":       inv.Neon.PreserveUnderName,
		})
		applyProcessEnv(values)
		if err := host.MigrateOnly(ctx, host.LoadConfig()); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision migrate:", err)
			os.Exit(1)
		}
		mustJournalDone(*dir, gatePlan.Digest, "migrate", "database", "applied")
		if err := writeStageMarker(*dir, "migrations-ready"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Println("MIGRATIONS APPLIED")
	case "deploy":
		gatePlan, inv, err := preflightGate(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		_, values, err := authorizeOperation(*manifestPath, *dir, *profile, "deploy")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := requireStageMarker(*dir, "migrations-ready"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := requireStageMarker(*dir, "secrets-staged"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fly := flyClient(values)
		if err := fly.AuthCheck(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		coreApp, err := appName(values, "CHASE_CORE_APP")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Build exclusively from the digest-bound committed tree:
		// verify the checkout HEAD is the bound commit, extract
		// `git archive` of that commit, and build/deploy from the
		// extraction — never from the mutable working tree.
		savedPlan, err := ownerapproval.LoadPlan(filepath.Join(*dir, "state"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		boundCommit, err := boundSourceCommit(savedPlan.SeedActions)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		head, err := gitOutput("rev-parse", "HEAD")
		if err != nil || head != boundCommit {
			fmt.Fprintln(os.Stderr, "chase-provision: BLOCKED: checkout HEAD does not match digest-bound source commit")
			os.Exit(1)
		}
		archiveDir, archiveCleanup, err := extractArchive(ctx, boundCommit)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		defer archiveCleanup()
		fly.Dir = archiveDir
		binaries, cleanup, err := buildSpriteBinaries(ctx, archiveDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		defer cleanup()
		// Stage/upload worker binaries and register services before Core deploy.
		for _, b := range spriteBinaries() {
			name, err := appName(values, b.appKey)
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			mustJournalIntent(*dir, gatePlan.Digest, "deploy", b.service, map[string]any{"prior_binary_sha256": inv.SpriteBinaries[b.service], "source_commit": boundCommit})
			if err := fly.UploadFile(ctx, name, binaries[b.service], "/home/sprite/chase"); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			command := "sh -c 'set -a; . /home/sprite/.chase/service.env; exec /home/sprite/chase'"
			if err := fly.RegisterSpriteService(ctx, name, b.serviceName, command, b.port, b.alwaysOn); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			mustJournalDone(*dir, gatePlan.Digest, "deploy", b.service, "registered")
			fmt.Printf("SERVICE REGISTERED: %s\n", name)
		}
		mustJournalIntent(*dir, gatePlan.Digest, "deploy", "core", map[string]any{"prior_machines": inv.CoreMachines, "source_commit": boundCommit})
		if err := fly.DeployApp(ctx, coreApp, "deploy/fly/chase-core.toml"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		mustJournalDone(*dir, gatePlan.Digest, "deploy", "core", "deployed")
		if err := writeStageMarker(*dir, "deploy-ready"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Printf("DEPLOYED: %s\n", coreApp)
	case "seed":
		_, values, err := authorizeOperation(*manifestPath, *dir, *profile, "seed")
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		if err := requireStageMarker(*dir, "deploy-ready"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fly := flyClient(values)
		rootID, docs, records, err := seedBoxDocuments(ctx, fly, values)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		if err := ensurePineconeIndex(ctx, fly, values); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		tenant := strings.TrimSpace(values["CHASE_TENANT_ID"])
		if tenant == "" {
			fmt.Fprintln(os.Stderr, "chase-provision seed: CHASE_TENANT_ID missing/BLOCKED")
			os.Exit(1)
		}
		if err := upsertPineconeRecords(ctx, fly, values, tenant, records); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		if err := verifyPineconeQuery(ctx, fly, values, tenant); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		if err := ownerconfig.RecordAcquisition(*dir, *profile,
			map[string]string{"BOX_TENANT_ROOT_FOLDER_ID": rootID},
			map[string]string{"BOX_TENANT_ROOT_FOLDER_ID": "connector"}); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		values["BOX_TENANT_ROOT_FOLDER_ID"] = rootID
		applyProcessEnv(values)
		h, err := host.Build(ctx, host.LoadConfig())
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		defer h.Close()
		if err := h.SeedLive(ctx, host.LiveSeedInput{
			TenantID: tenant, OwnerEmail: values["CHASE_OWNER_EMAIL"], BoxRootID: rootID,
			PineconeNamespace: pineconeNamespace(values, tenant), Documents: docs,
		}); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		fmt.Printf("SEEDED: box_docs=%d pinecone_records=%d namespace=%s\n", len(docs), len(records), pineconeNamespace(values, tenant))
	case "verify":
		_, values, err := loadValues(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		targets := map[string]string{
			"core":                values["CHASE_CORE_URL"],
			"provider-worker":     values["CHASE_PROVIDER_WORKER_URL"],
			"notification-worker": values["CHASE_NOTIFICATION_WORKER_URL"],
			"inference-worker":    values["CHASE_INFERENCE_WORKER_URL"],
		}
		if *profile == "local" {
			targets["core"] = firstNonEmpty(values["CHASE_CORE_URL"], "http://127.0.0.1:8080")
		}
		client := &http.Client{Timeout: 8 * time.Second}
		keys := make([]string, 0, len(targets))
		for k := range targets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		failed := false
		for _, k := range keys {
			base := strings.TrimRight(strings.TrimSpace(targets[k]), "/")
			if base == "" {
				fmt.Printf("HEALTH %s: BLOCKED (service URL missing)\n", k)
				failed = true
				continue
			}
			resp, err := client.Get(base + "/healthz")
			if err != nil || resp.StatusCode != http.StatusOK {
				fmt.Printf("HEALTH %s: BLOCKED\n", k)
				failed = true
			} else {
				fmt.Printf("HEALTH %s: LIVE PASS\n", k)
			}
			if resp != nil {
				resp.Body.Close()
			}
		}
		_, verr := ownerconfig.Validate(mustLoadManifest(*manifestPath), *profile, values, envMap())
		if verr != nil {
			fmt.Printf("CONFIGURATION: BLOCKED (%v)\n", verr)
			failed = true
		}
		// Deployment canary (prompt19): prove the real Core -> Provider
		// Worker -> Fly Gateway -> Box path with a read-only synthetic
		// BoxVerify against the registered SOW document. Health
		// endpoints alone never pass this gate; failure is BLOCKED.
		if *profile == "live" {
			out, cerr := flyClient(values).MachineExec(ctx, values["CHASE_CORE_APP"], "/usr/local/bin/chase -canary")
			for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
				if strings.Contains(line, "CANARY") {
					fmt.Println(line)
				}
			}
			if cerr != nil || !canaryPassed(out) {
				fmt.Printf("CANARY box_verify: BLOCKED (Core->Provider Worker->Fly Gateway->Box path not proven)\n")
				failed = true
			} else {
				fmt.Printf("CANARY box_verify: LIVE PASS\n")
			}
		} else {
			fmt.Printf("CANARY box_verify: SKIPPED (local profile)\n")
		}
		if failed {
			os.Exit(1)
		}
	case "rollback":
		fmt.Println("ROLLBACK: BLOCKED: no automatic rollback is available; prior identities are recorded in state/deployment-journal.jsonl (write-ahead intents) and state/preflight-ready.json — restore previous Fly release / Sprite binaries / Neon PITR branch manually from those records")
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "chase-provision: unknown command", cmd)
		os.Exit(2)
	}
}
