package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/host"
	"github.com/pithomlabs/chase/internal/ownerconfig"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/provisioning"
)

func defaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("CHASE_CONFIG_DIR")); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".chase")
}

func requireApproval() error {
	if strings.TrimSpace(os.Getenv("CHASE_OWNER_AUTHORIZATION")) != "approved" {
		return fmt.Errorf("owner authorization required before external mutation: review owner:live:plan, obtain explicit Owner approval, then rerun with CHASE_OWNER_AUTHORIZATION=approved")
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

func flyClient(values map[string]string) *provisioning.FlyClient {
	var extra []string
	if tok := strings.TrimSpace(values["FLY_API_TOKEN"]); tok != "" {
		extra = append(extra, "FLY_API_TOKEN="+tok)
	}
	if tok := strings.TrimSpace(values["FLY_ACCESS_TOKEN"]); tok != "" {
		extra = append(extra, "FLY_ACCESS_TOKEN="+tok)
	}
	return provisioning.NewFlyClient(nil, extra)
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

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: chase-provision <fly-check|plan|provision|secrets|migrate|deploy|seed|verify|rollback> --profile live|local [--dir path] [--manifest path]")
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
		statuses, plan, _ := ownerconfig.Plan(m, *profile, values, envMap())
		fmt.Printf("READ-ONLY LIVE PLAN profile=%s (no external mutations)\n", *profile)
		for _, d := range []string{"core", "agent", "provider-worker", "notification-worker", "inference-worker", "taskfile"} {
			fmt.Printf("DESTINATION %s: %s\n", d, strings.Join(plan[d], ", "))
		}
		for _, line := range ownerconfig.StatusLines(statuses) {
			fmt.Println(line)
		}
		for _, appKey := range []string{"CHASE_CORE_APP", "CHASE_AGENT_APP", "CHASE_PROVIDER_WORKER_APP", "CHASE_NOTIFICATION_WORKER_APP", "CHASE_INFERENCE_WORKER_APP"} {
			if v := strings.TrimSpace(values[appKey]); v != "" {
				fmt.Printf("TARGET %s: %s\n", appKey, v)
			}
		}
		fmt.Println("STOP: awaiting explicit Owner authorization before any external mutation")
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
		if err := requireApproval(); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		_, values, err := loadValues(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fly := flyClient(values)
		if err := fly.AuthCheck(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		// Provision Neon roles/DSNs from authorized platform API context first.
		neonKey := strings.TrimSpace(values["NEON_API_KEY"])
		neonProject := strings.TrimSpace(values["NEON_PROJECT_ID"])
		neonBranch := strings.TrimSpace(values["NEON_BRANCH_ID"])
		if neonKey == "" || neonProject == "" || neonBranch == "" {
			fmt.Println("NEON PROVISION: BLOCKED (authorized NEON_API_KEY/NEON_PROJECT_ID/NEON_BRANCH_ID unavailable)")
			os.Exit(1)
		}
		neon := provisioning.NewNeonClient(values["NEON_API_BASE_URL"], neonKey, nil)
		runtimeDSN, migrationDSN, err := neon.EnsureRoles(ctx, neonProject, neonBranch,
			strings.TrimSpace(firstNonEmpty(values["NEON_DATABASE_NAME"], "chase")),
			strings.TrimSpace(firstNonEmpty(values["NEON_MIGRATION_ROLE"], "chase_migration_owner")),
			strings.TrimSpace(firstNonEmpty(values["NEON_RUNTIME_ROLE"], "chase_runtime_app")))
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision neon:", err)
			os.Exit(1)
		}
		envValues, err := ownerconfig.LoadEnvFile(filepath.Join(*dir, *profile+".env"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		envValues["CHASE_DATABASE_URL"] = runtimeDSN
		envValues["CHASE_MIGRATION_DATABASE_URL"] = migrationDSN
		if err := ownerconfig.WriteEnvFile(filepath.Join(*dir, *profile+".env"), envValues); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		fmt.Println("NEON ROLES READY: chase_migration_owner, chase_runtime_app")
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
		fmt.Printf("APP READY: %s\n", coreApp)
	case "secrets":
		if err := requireApproval(); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		m, values, err := requireValid(*manifestPath, *dir, *profile)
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
		if err := fly.ImportSecrets(ctx, coreApp, coreStream); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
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
			if err := fly.PushSpriteEnv(ctx, name, stream); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			fmt.Printf("SECRETS DELIVERED: %s (%s)\n", pair[1], name)
		}
	case "migrate":
		if err := requireApproval(); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		_, values, err := requireValid(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		for k, v := range values {
			if strings.HasPrefix(k, "NEON_") || strings.HasPrefix(k, "CHASE_") || strings.HasPrefix(k, "GOOGLE_") {
				_ = os.Setenv(k, v)
			}
		}
		if err := host.MigrateOnly(ctx, host.LoadConfig()); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision migrate:", err)
			os.Exit(1)
		}
		fmt.Println("MIGRATIONS APPLIED")
	case "deploy":
		if err := requireApproval(); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		_, values, err := requireValid(*manifestPath, *dir, *profile)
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
		if err := fly.DeployApp(ctx, coreApp, "deploy/fly/chase-core.toml"); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		services := []struct {
			appKey, command string
			port            int
		}{
			{"CHASE_AGENT_APP", "sh -c 'set -a; . /home/sprite/.chase/service.env; exec /usr/local/bin/chase'", 0},
			{"CHASE_PROVIDER_WORKER_APP", "sh -c 'set -a; . /home/sprite/.chase/service.env; exec /usr/local/bin/chase'", 8091},
			{"CHASE_NOTIFICATION_WORKER_APP", "sh -c 'set -a; . /home/sprite/.chase/service.env; exec /usr/local/bin/chase'", 8092},
			{"CHASE_INFERENCE_WORKER_APP", "sh -c 'set -a; . /home/sprite/.chase/service.env; exec /usr/local/bin/chase'", 8093},
		}
		for _, s := range services {
			name, err := appName(values, s.appKey)
			if err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			if err := fly.RegisterSpriteService(ctx, name, "http", s.command, s.port, s.appKey == "CHASE_AGENT_APP"); err != nil {
				fmt.Fprintln(os.Stderr, "chase-provision:", err)
				os.Exit(1)
			}
			fmt.Printf("SERVICE REGISTERED: %s\n", name)
		}
		fmt.Printf("DEPLOYED: %s\n", coreApp)
	case "seed":
		if err := requireApproval(); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		_, values, err := requireValid(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		box, err := providers.NewLiveBoxOps(values["BOX_ACCESS_TOKEN"], values["BOX_API_BASE_URL"], values["BOX_UPLOAD_URL"])
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		pine, err := providers.NewLivePineconeOps(values["PINECONE_API_KEY"], values["PINECONE_INDEX_HOST"])
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		root := strings.TrimSpace(values["BOX_TENANT_ROOT_FOLDER_ID"])
		if root == "" {
			fmt.Fprintln(os.Stderr, "chase-provision seed: BOX_TENANT_ROOT_FOLDER_ID missing/BLOCKED")
			os.Exit(1)
		}
		tenant := strings.TrimSpace(values["CHASE_TENANT_ID"])
		var records []providers.VectorRecord
		for _, d := range evidence.DemoDocuments() {
			got, verr := box.Verify(ctx, providers.BoxVerifyRequest{
				TenantID: tenant, TenantRootID: root, BoxFileID: d.BoxFileID, BoxVersionID: d.BoxVersionID,
			})
			if verr != nil || !got.Verified {
				fmt.Fprintln(os.Stderr, "chase-provision seed: BLOCKED: Box source document missing or unverifiable:", d.ID)
				os.Exit(1)
			}
			for _, rec := range evidence.DemoChunks(d) {
				rec.BoxFileID = got.FileID
				rec.BoxVersionID = got.VersionID
				rec.ContentHash = got.SHA256
				records = append(records, rec)
			}
		}
		if _, err := pine.Upsert(ctx, providers.PineconeUpsertRequest{
			TenantID: tenant, Namespace: tenant, Records: records,
		}); err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision seed:", err)
			os.Exit(1)
		}
		fmt.Printf("SEEDED: pinecone records=%d namespace=%s\n", len(records), tenant)
	case "verify":
		_, values, err := loadValues(*manifestPath, *dir, *profile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "chase-provision:", err)
			os.Exit(1)
		}
		targets := map[string]string{
			"core": values["CHASE_CORE_URL"], "core-local": "http://127.0.0.1:8080",
		}
		client := &http.Client{Timeout: 5 * time.Second}
		keys := make([]string, 0, len(targets))
		for k := range targets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		failed := false
		for _, k := range keys {
			base := strings.TrimRight(strings.TrimSpace(targets[k]), "/")
			if base == "" {
				continue
			}
			resp, err := client.Get(base + "/healthz")
			if err != nil || resp.StatusCode != http.StatusOK {
				fmt.Printf("HEALTH %s: BLOCKED\n", k)
				failed = true
			} else {
				fmt.Printf("HEALTH %s: OK\n", k)
			}
			if resp != nil {
				resp.Body.Close()
			}
		}
		if failed {
			os.Exit(1)
		}
	case "rollback":
		fmt.Println("ROLLBACK: BLOCKED: no automatic rollback snapshot is available; restore previous Fly release and external config from authorized platform history")
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "chase-provision: unknown command", cmd)
		os.Exit(2)
	}
}
