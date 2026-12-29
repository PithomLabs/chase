package ownerconfig

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct{ outputs map[string]string }

func (f fakeRunner) Run(_ context.Context, name string, args []string, _ string) (string, error) {
	key := name + " " + strings.Join(args, " ")
	if out, ok := f.outputs[key]; ok {
		return out, nil
	}
	return "", os.ErrNotExist
}

type fakeStore map[string]string

func (f fakeStore) Get(_ context.Context, key string) (string, bool, error) {
	v, ok := f[key]
	return v, ok, nil
}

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
	res, err := Initialize(context.Background(), m, dir, "local", InitOptions{})
	if err != nil {
		t.Fatalf("Initialize local: %v", err)
	}
	path, statuses := res.Path, res.Statuses
	rawEnv := readFile(t, path)
	if strings.Contains(rawEnv, "CHASE_CORE_SIGNING_KEY=") || strings.Contains(rawEnv, "CHASE_AGENT_PRIVATE_KEY=") {
		t.Fatal("generated private keys were written into the general env file")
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

func TestInitPopulatesFromAuthorizedSourcesAndRejectsAmbientEnv(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	t.Setenv("GOOGLE_CLIENT_SECRET", "ambient-secret-must-be-ignored")
	runner := fakeRunner{outputs: map[string]string{
		"fly auth whoami":                       "owner@example.test\n",
		"fly orgs list --json":                  `{"org-one":"Org One"}`,
		"fly sprites list --org org-one --json": `{"sprites":[{"name":"chase","organization":"org-one"}]}`,
		"fly sprites connectors list -s chase --org org-one --json": `{"connections":[
			{"provider":"box","gateway_base_url":"http://sprite.internal/v1/gateway/box/abc"},
			{"provider":"pinecone","gateway_base_url":"http://sprite.internal/v1/gateway/pinecone/def"},
			{"provider":"stripe","gateway_base_url":"http://sprite.internal/v1/gateway/stripe/ghi"},
			{"provider":"resend","gateway_base_url":"http://sprite.internal/v1/gateway/resend/jkl"},
			{"provider":"openai","gateway_base_url":"http://sprite.internal/v1/gateway/openai/mno"}
		]}`,
		"neon me --output json":                                `{"email":"owner@example.test"}`,
		"neon projects list --output json":                     `{"projects":[{"id":"proj-1","name":"chase"}]}`,
		"neon projects get proj-1 --output json":               `{"id":"proj-1","name":"chase","pg_version":18,"proxy_host":"ep.example.test"}`,
		"neon branches list --project-id proj-1 --output json": `[{"id":"br-1","name":"chase","primary":true,"pg_version":18}]`,
	}}
	store := fakeStore{
		"CHASE_DATABASE_URL":           "postgres://runtime:secret-value-1@db.example.test/chase?sslmode=verify-full",
		"CHASE_MIGRATION_DATABASE_URL": "postgres://owner:secret-value-2@db.example.test/chase?sslmode=verify-full",
		"CHASE_OWNER_EMAIL":            "owner@example.test",
		"BOX_ACCESS_TOKEN":             "protected-box-secret",
	}
	res, err := Initialize(context.Background(), m, dir, "live", InitOptions{Runner: runner, ProtectedStore: store})
	if err != nil {
		t.Fatalf("Initialize live: %v", err)
	}
	out := strings.Join(StatusLines(res.Statuses), "\n")
	if !strings.Contains(out, "CONFIGURED: CHASE_DATABASE_URL") || !strings.Contains(out, "MISSING: GOOGLE_CLIENT_SECRET") {
		t.Fatalf("statuses:\n%s", out)
	}
	if strings.Contains(out, "secret-value-1") || strings.Contains(out, "protected-box-secret") || strings.Contains(out, "ambient-secret") {
		t.Fatalf("status leaked values:\n%s", out)
	}
	values, err := LoadEffectiveValues(dir, "live")
	if err != nil {
		t.Fatal(err)
	}
	if values["GOOGLE_CLIENT_SECRET"] != "" {
		t.Fatal("ambient environment secret was copied into live config")
	}
	if values["FLY_ORG"] != "org-one" || values["NEON_PROJECT_ID"] != "proj-1" || values["NEON_BRANCH_ID"] != "br-1" ||
		values["NEON_ENDPOINT_HOSTS"] != "ep.example.test" || values["PINECONE_INDEX_HOST"] != "http://sprite.internal/v1/gateway/pinecone/def/indexes/chase" ||
		values["BOX_API_BASE_URL"] != "http://sprite.internal/v1/gateway/box/abc/2.0" ||
		values["INFERENCE_BASE_URL"] != "http://sprite.internal/v1/gateway/openai/mno/v1" || values["INFERENCE_MODEL"] != "gpt-4o-mini" {
		t.Fatalf("platform discovery values missing")
	}
	if res.Provenance.Sources["BOX_ACCESS_TOKEN"] != "protected_store" ||
		res.Provenance.Sources["CHASE_DATABASE_URL"] != "platform_api" ||
		res.Provenance.Sources["FLY_ORG"] != "platform_api" {
		t.Fatalf("provenance sources wrong: %+v", res.Provenance.Sources)
	}
	if _, blocked := res.Provenance.Blocked["GOOGLE_CLIENT_SECRET"]; !blocked {
		t.Fatal("missing OAuth secret not reported BLOCKED")
	}
	if err := ValidateProvenance(m, "live", values, res.Provenance); err != nil {
		t.Fatalf("valid provenance rejected: %v", err)
	}
	// Forged/missing provenance rejected.
	bad := res.Provenance
	delete(bad.Sources, "BOX_ACCESS_TOKEN")
	if err := ValidateProvenance(m, "live", values, bad); err == nil || !strings.Contains(err.Error(), "BOX_ACCESS_TOKEN") {
		t.Fatalf("missing provenance not rejected: %v", err)
	}
	// Inherited environment conflict is still detected without disclosing values.
	conflict := map[string]string{"CHASE_TENANT_ID": "other-tenant"}
	_, verr := Validate(m, "live", values, conflict)
	if verr == nil || !strings.Contains(verr.Error(), "CHASE_TENANT_ID") || strings.Contains(verr.Error(), "other-tenant") {
		t.Fatalf("conflict err = %v", verr)
	}
}

func TestProtectedFilesRejectSymlinks(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	if _, err := Initialize(context.Background(), m, dir, "local", InitOptions{}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("CHASE_TENANT_ID=other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "local.env")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "local.env")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEffectiveValues(dir, "local"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink env accepted: %v", err)
	}
}

func TestServiceRenderingIsPartitionedByManifestDestinations(t *testing.T) {
	m := testManifest(t)
	values := map[string]string{
		"CHASE_DATABASE_URL":            "postgres://runtime:dbsecret@example.test/chase?sslmode=verify-full",
		"CHASE_MIGRATION_DATABASE_URL":  "postgres://owner:migsecret@example.test/chase?sslmode=verify-full",
		"CHASE_SKIP_STARTUP_MIGRATIONS": "true",
		"CHASE_CORE_SIGNING_KEY":        "coresigning-secret",
		"CHASE_AGENT_PRIVATE_KEY":       "agent-secret",
		"BOX_ACCESS_TOKEN":              "box-secret",
		"RESEND_API_KEY":                "resend-secret",
		"INFERENCE_API_KEY":             "model-secret",
		"CHASE_CORE_URL":                "https://core.example.test",
		"CHASE_CORE_PUBLIC_KEYS":        "core-v1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"FLY_API_TOKEN":                 "fly-secret",
	}
	core, err := RenderService(m, "live", values, "core")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(core, "CHASE_DATABASE_URL=") || strings.Contains(core, "CHASE_MIGRATION_DATABASE_URL=") ||
		strings.Contains(core, "BOX_ACCESS_TOKEN=") ||
		strings.Contains(core, "RESEND_API_KEY=") || strings.Contains(core, "INFERENCE_API_KEY=") ||
		strings.Contains(core, "FLY_API_TOKEN=") {
		t.Fatalf("core render partition wrong:\n%s", redact(core))
	}
	if !strings.Contains(core, "CHASE_SKIP_STARTUP_MIGRATIONS=true") {
		t.Fatalf("core render missing external migration activation flag:\n%s", redact(core))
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

func TestGeneralEnvFileRejectsGeneratedPrivateKeys(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chase")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "live.env"),
		[]byte("CHASE_CORE_SIGNING_KEY=not-allowed-here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEffectiveValues(dir, "live"); err == nil || !strings.Contains(err.Error(), "protected keys directory") {
		t.Fatalf("private key in general env accepted: %v", err)
	}
}

func TestAdoptProtectedValuesRecordsProvenanceWithoutDisclosure(t *testing.T) {
	m := testManifest(t)
	dir := filepath.Join(t.TempDir(), "chase")
	values := map[string]string{
		"GOOGLE_CLIENT_ID":           "client-id",
		"GOOGLE_CLIENT_SECRET":       "owner-secret-LEAKMARKER",
		"CHASE_CLIENT_SENDER_EMAILS": "owner@example.test",
		"CHASE_OWNER_EMAIL":          "ask@example.test",
		"CHASE_GMAIL_SEND_MODE":      "resend",
		"INFERENCE_MODEL":            "muse-ember-1.1",
		"INFERENCE_BASE_URL":         "https://inference.example.test/v1",
		"INFERENCE_API_KEY":          "inference-secret-LEAKMARKER",
		"RESEND_FROM":                "CHASE <ask@example.test>",
	}
	if err := WriteEnvFile(filepath.Join(dir, "live.env"), values); err != nil {
		t.Fatal(err)
	}
	if err := SaveProvenance(dir, "live", ProvenanceRecord{
		Version: 1, Profile: "live", UpdatedAt: time.Now().UTC(),
		Sources: map[string]string{"CHASE_GMAIL_SEND_MODE": "generated"},
	}); err != nil {
		t.Fatal(err)
	}
	adopted, err := AdoptProtectedValues(m, dir, "live", []string{
		"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "CHASE_CLIENT_SENDER_EMAILS",
		"CHASE_OWNER_EMAIL", "CHASE_GMAIL_SEND_MODE", "INFERENCE_MODEL",
		"INFERENCE_BASE_URL", "INFERENCE_API_KEY", "RESEND_FROM",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(adopted) != 9 {
		t.Fatalf("adopted = %v", adopted)
	}
	prov, err := LoadProvenance(dir, "live")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range adopted {
		if prov.Sources[k] != "protected_store" {
			t.Fatalf("source %s = %q", k, prov.Sources[k])
		}
	}
	if err := ValidateProvenance(m, "live", values, prov); err != nil {
		t.Fatalf("adopted provenance invalid: %v", err)
	}
	badDir := filepath.Join(t.TempDir(), "chase")
	if err := WriteEnvFile(filepath.Join(badDir, "live.env"), map[string]string{
		"CHASE_GMAIL_KEY": "short-LEAKMARKER",
	}); err != nil {
		t.Fatal(err)
	}
	if err := SaveProvenance(badDir, "live", ProvenanceRecord{Version: 1, Profile: "live", Sources: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := AdoptProtectedValues(m, badDir, "live", []string{"CHASE_GMAIL_KEY"}); err == nil || strings.Contains(err.Error(), "LEAKMARKER") {
		t.Fatalf("invalid protected value result = %v", err)
	}
}

func TestValidateLiveResendSenderRules(t *testing.T) {
	m := testManifest(t)
	base := func() map[string]string {
		return map[string]string{
			"CHASE_GMAIL_SEND_MODE": "resend",
			"CHASE_DELIVERY_FROM":   "CHASE <onboarding@resend.dev>",
			"RESEND_FROM":           "CHASE <onboarding@resend.dev>",
		}
	}
	// Equal sender identities in live resend mode: no sender errors.
	if _, err := Validate(m, "live", base(), nil); err != nil && strings.Contains(err.Error(), "CHASE_DELIVERY_FROM") {
		t.Fatalf("equal senders rejected: %v", err)
	}
	// Missing delivery-from in live resend mode is an error.
	v := base()
	delete(v, "CHASE_DELIVERY_FROM")
	if _, err := Validate(m, "live", v, nil); err == nil || !strings.Contains(err.Error(), "CHASE_DELIVERY_FROM") {
		t.Fatalf("missing CHASE_DELIVERY_FROM err = %v, want sender error", err)
	}
	// Mismatched sender identities are an error.
	v = base()
	v["RESEND_FROM"] = "CHASE <other@resend.dev>"
	if _, err := Validate(m, "live", v, nil); err == nil || !strings.Contains(err.Error(), "RESEND_FROM") {
		t.Fatalf("mismatched senders err = %v, want sender error", err)
	}
	// Non-resend modes are unaffected by the sender rule.
	v = base()
	v["CHASE_GMAIL_SEND_MODE"] = "disabled"
	delete(v, "CHASE_DELIVERY_FROM")
	v["RESEND_FROM"] = "CHASE <other@resend.dev>"
	if _, err := Validate(m, "live", v, nil); err != nil && strings.Contains(err.Error(), "CHASE_DELIVERY_FROM") {
		t.Fatalf("disabled mode wrongly sender-gated: %v", err)
	}
}
