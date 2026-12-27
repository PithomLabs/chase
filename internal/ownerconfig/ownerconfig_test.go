package ownerconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManifest(t *testing.T) *Manifest {
	t.Helper()
	m, err := LoadManifest(filepath.Join("..", "..", "config", "chase-config.json"))
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	return m
}

func TestManifestAndDotenvValidationSafety(t *testing.T) {
	_ = testManifest(t)
	values, err := ParseDotenv(`
# comment
CHASE_DB_MODE=local
CHASE_TENANT_ID="tenant-acme-demo" # inline
CHASE_GMAIL_KEY='deadbeef'
`)
	if err != nil || values["CHASE_TENANT_ID"] != "tenant-acme-demo" || values["CHASE_GMAIL_KEY"] != "deadbeef" {
		t.Fatalf("ParseDotenv = %+v, %v", values, err)
	}
	if _, err := ParseDotenv("A=1\nA=2\n"); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate key not rejected: %v", err)
	}
	if _, err := ParseDotenv("not a line"); err == nil {
		t.Fatal("malformed line accepted")
	}
	if _, err := ParseDotenv("lower=1"); err == nil {
		t.Fatal("invalid key name accepted")
	}
}

func TestInitLocalGeneratesProtectedExternalConfigAndKeys(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	path, statuses, err := Init(m, dir, "local", map[string]string{})
	if err != nil {
		t.Fatalf("Init local: %v", err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("config file mode = %v err=%v", st, err)
	}
	dirStat, err := os.Stat(dir)
	if err != nil || dirStat.Mode().Perm() != 0o700 {
		t.Fatalf("config dir mode = %v err=%v", dirStat, err)
	}
	values, err := LoadEffectiveValues(dir, "local")
	if err != nil {
		t.Fatal(err)
	}
	if values["CHASE_DB_MODE"] != "local" || values["CHASE_GMAIL_KEY"] == "" {
		t.Fatalf("local defaults missing: keys=%v", keys(values))
	}
	if strings.Contains(readFile(t, path), "CHASE_CORE_SIGNING_KEY=") {
		t.Fatal("generated Core private key was written into general env file")
	}
	// Core signing key is merged from private key files and validates.
	if values["CHASE_CORE_SIGNING_KEY"] == "" || values["CHASE_CORE_PUBLIC_KEYS"] == "" || values["CHASE_AGENT_PRIVATE_KEY"] == "" {
		t.Fatalf("generated key files not merged: keys=%v", keys(values))
	}
	if _, err := Validate(m, "local", values, map[string]string{}); err != nil {
		t.Fatalf("local config invalid: %v", err)
	}
	_ = statuses
}

func TestInitPopulatesFromAuthorizedEnvironmentAndReportsMissingWithoutValues(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	inherited := map[string]string{
		"CHASE_TENANT_ID":              "tenant-live",
		"CHASE_OWNER_EMAIL":            "owner@example.test",
		"CHASE_DATABASE_URL":           "postgres://runtime:secret-value-1@db.example.test/chase?sslmode=verify-full",
		"CHASE_MIGRATION_DATABASE_URL": "postgres://owner:secret-value-2@db.example.test/chase?sslmode=verify-full",
	}
	_, statuses, err := Init(m, dir, "live", inherited)
	if err != nil {
		t.Fatalf("Init live: %v", err)
	}
	out := strings.Join(StatusLines(statuses), "\n")
	if !strings.Contains(out, "CONFIGURED: CHASE_DATABASE_URL") || !strings.Contains(out, "MISSING: BOX_ACCESS_TOKEN") {
		t.Fatalf("statuses:\n%s", out)
	}
	if strings.Contains(out, "secret-value-1") || strings.Contains(out, "secret-value-2") {
		t.Fatalf("init status leaked values:\n%s", out)
	}
	values, err := LoadEffectiveValues(dir, "live")
	if err != nil {
		t.Fatal(err)
	}
	if values["CHASE_TENANT_ID"] != "tenant-live" {
		t.Fatalf("authorized env not populated")
	}
	// Inherited conflict is rejected without disclosing values.
	conflict := map[string]string{"CHASE_TENANT_ID": "other-tenant"}
	_, verr := Validate(m, "live", values, conflict)
	if verr == nil || !strings.Contains(verr.Error(), "CHASE_TENANT_ID") || strings.Contains(verr.Error(), "tenant-live") {
		t.Fatalf("conflict err = %v", verr)
	}
	if strings.Contains(verr.Error(), "other-tenant") {
		t.Fatalf("conflict error leaked inherited value: %v", verr)
	}
}

func TestServiceRenderingIsPartitionedByManifestDestinations(t *testing.T) {
	m := testManifest(t)
	values := map[string]string{
		"CHASE_DATABASE_URL":      "postgres://runtime:dbsecret@example.test/chase?sslmode=verify-full",
		"CHASE_CORE_SIGNING_KEY":  "coresigning-secret",
		"CHASE_AGENT_PRIVATE_KEY": "agent-secret",
		"BOX_ACCESS_TOKEN":        "box-secret",
		"RESEND_API_KEY":          "resend-secret",
		"INFERENCE_API_KEY":       "model-secret",
		"CHASE_CORE_URL":          "https://core.example.test",
		"CHASE_CORE_PUBLIC_KEYS":  "core-v1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"FLY_API_TOKEN":           "fly-secret",
	}
	core, err := RenderService(m, "live", values, "core")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(core, "CHASE_DATABASE_URL=") || strings.Contains(core, "BOX_ACCESS_TOKEN=") ||
		strings.Contains(core, "RESEND_API_KEY=") || strings.Contains(core, "INFERENCE_API_KEY=") ||
		strings.Contains(core, "FLY_API_TOKEN=") {
		t.Fatalf("core render partition wrong:\n%s", redact(core))
	}
	provider, err := RenderService(m, "live", values, "provider-worker")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(provider, "BOX_ACCESS_TOKEN=") || strings.Contains(provider, "RESEND_API_KEY=") ||
		strings.Contains(provider, "CHASE_DATABASE_URL=") || strings.Contains(provider, "FLY_API_TOKEN=") {
		t.Fatalf("provider render partition wrong:\n%s", redact(provider))
	}
	agent, err := RenderService(m, "live", values, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(agent, "CHASE_CORE_URL=") || strings.Contains(agent, "BOX_ACCESS_TOKEN=") ||
		strings.Contains(agent, "CHASE_DATABASE_URL=") {
		t.Fatalf("agent render partition wrong:\n%s", redact(agent))
	}
	if _, err := RenderService(m, "live", values, "unknown"); err == nil {
		t.Fatal("unknown service accepted")
	}
}

func TestValidateRejectsBadPermissionsFormatsAndUnknownKeys(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "live.env")
	if err := os.WriteFile(path, []byte("CHASE_TENANT_ID=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEffectiveValues(dir, "live"); err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("permissive file not rejected: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	values, err := LoadEffectiveValues(dir, "live")
	if err != nil {
		t.Fatal(err)
	}
	values["CHASE_GMAIL_KEY"] = "short-bad-key"
	values["UNKNOWN_SECRET_KEY"] = "should-not-print-value"
	_, verr := Validate(m, "live", values, map[string]string{})
	if verr == nil || !strings.Contains(verr.Error(), "CHASE_GMAIL_KEY") || !strings.Contains(verr.Error(), "UNKNOWN_SECRET_KEY") {
		t.Fatalf("invalid/unknown keys not rejected: %v", verr)
	}
	if strings.Contains(verr.Error(), "should-not-print-value") || strings.Contains(verr.Error(), "short-bad-key") {
		t.Fatalf("validation error leaked value: %v", verr)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func redact(s string) string {
	// Test helper: hide values after '=' to keep assertion failures value-free.
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, l := range lines {
		if idx := strings.Index(l, "="); idx >= 0 {
			lines[i] = l[:idx] + "=<redacted>"
		}
	}
	return strings.Join(lines, "\n")
}
