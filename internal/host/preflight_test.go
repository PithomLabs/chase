package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/ownerconfig"
)

func runPreflightScript(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "../../scripts/live-preflight.sh")
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"CHASE_CONFIG_DIR=" + dir,
		"GOFLAGS=-mod=mod",
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func preflightValues() map[string]string {
	return map[string]string{
		"CHASE_DATABASE_URL":            "postgres://runtime:LEAKMARKER_DSN@example.test/chase?sslmode=verify-full",
		"CHASE_MIGRATION_DATABASE_URL":  "postgres://owner:LEAKMARKER_MIGRATION@example.test/chase?sslmode=verify-full",
		"CHASE_DB_MODE":                 "neon",
		"CHASE_SKIP_STARTUP_MIGRATIONS": "true",
		"CHASE_CORE_SIGNING_KEY":        strings.Repeat("01", 32),
		"CHASE_CORE_SIGNING_KID":        "core-v1",
		"CHASE_CORE_PUBLIC_KEYS":        "core-v1:" + strings.Repeat("02", 32),
		"CHASE_AGENT_PRIVATE_KEY":       strings.Repeat("03", 32),
		"CHASE_AGENT_PUBLIC_KEY":        strings.Repeat("04", 32),
		"CHASE_CORE_URL":                "https://chase-core.example.test",
		"CHASE_TENANT_ID":               "tenant-acme-demo",
		"CHASE_OWNER_EMAIL":             "owner@acme-demo.test",
		"CHASE_CLIENT_SENDER_EMAILS":    "sender@example.test",
		"CHASE_HTTP_ADDR":               "0.0.0.0:8080",
		"CHASE_PROVIDER_WORKER_URL":     "https://chase-provider.example.test",
		"CHASE_NOTIFICATION_WORKER_URL": "https://chase-notify.example.test",
		"CHASE_INFERENCE_WORKER_URL":    "https://chase-infer.example.test",
		"CHASE_GMAIL_SEND_MODE":         "disabled",
		"GOOGLE_CLIENT_ID":              "client-id",
		"GOOGLE_CLIENT_SECRET":          "LEAKMARKER_GOOGLE",
		"CHASE_OIDC_REDIRECT_URL":       "https://chase-core.example.test/auth/google/callback",
		"CHASE_GMAIL_REDIRECT_URL":      "https://chase-core.example.test/gmail/callback",
		"CHASE_GMAIL_KEY":               strings.Repeat("05", 32),
		"CHASE_GMAIL_KEY_VERSION":       "v1",
		"CHASE_PROVIDER_MODE":           "live",
		"PINECONE_INDEX_HOST":           "http://sprite.internal/v1/gateway/pinecone/x/indexes/chase",
		"PINECONE_INDEX_NAME":           "chase",
		"STRIPE_API_BASE_URL":           "http://sprite.internal/v1/gateway/stripe/x",
		"STRIPE_PRICE_ID":               "price_1",
		"CHASE_NOTIFICATION_MODE":       "live",
		"RESEND_API_BASE_URL":           "http://sprite.internal/v1/gateway/resend/x",
		"RESEND_FROM":                   "CHASE <onboarding@resend.dev>",
		"CHASE_INFERENCE_MODE":          "live",
		"INFERENCE_BASE_URL":            "https://model.example.test",
		"INFERENCE_API_KEY":             "LEAKMARKER_MODEL",
		"INFERENCE_MODEL":               "test-model",
		"FLY_ORG":                       "org-one",
		"CHASE_CORE_APP":                "chase-core",
		"CHASE_AGENT_APP":               "chase-agent",
		"CHASE_PROVIDER_WORKER_APP":     "chase-provider-worker",
		"CHASE_NOTIFICATION_WORKER_APP": "chase-notification-worker",
		"CHASE_INFERENCE_WORKER_APP":    "chase-inference-worker",
		"BOX_API_BASE_URL":              "http://sprite.internal/v1/gateway/box/x/2.0",
		"BOX_UPLOAD_URL":                "http://sprite.internal/v1/gateway/box/x/upload/files/content",
	}
}

func writePreflightConfig(t *testing.T, values map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "chase")
	envValues := map[string]string{}
	for k, v := range values {
		envValues[k] = v
	}
	keyDir := filepath.Join(dir, "keys")
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for srcKey, file := range map[string]string{
		"CHASE_CORE_SIGNING_KEY":  "core.env",
		"CHASE_AGENT_PRIVATE_KEY": "agent.env",
	} {
		if v := envValues[srcKey]; v != "" {
			delete(envValues, srcKey)
			if err := os.WriteFile(filepath.Join(keyDir, file), []byte(srcKey+"="+strconv.Quote(v)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := ownerconfig.WriteEnvFile(filepath.Join(dir, "live.env"), envValues); err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for k := range values {
		sources[k] = "generated"
	}
	if err := ownerconfig.SaveProvenance(dir, "live", ownerconfig.ProvenanceRecord{
		Version: 1, Profile: "live", UpdatedAt: time.Now().UTC(), Sources: sources,
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLivePreflightVocabularyFormatAndNoSecretDisclosure(t *testing.T) {
	emptyDir := filepath.Join(t.TempDir(), "empty")
	if err := ownerconfig.WriteEnvFile(filepath.Join(emptyDir, "live.env"), map[string]string{}); err != nil {
		t.Fatal(err)
	}
	out, err := runPreflightScript(t, emptyDir)
	if err == nil {
		t.Fatalf("empty preflight unexpectedly succeeded:\n%s", out)
	}
	if !strings.Contains(out, "MISSING: CHASE_DATABASE_URL") || !strings.Contains(out, "MISSING: CHASE_CORE_SIGNING_KEY") {
		t.Fatalf("empty preflight output =\n%s", out)
	}
	if strings.Contains(strings.ToLower(out), "present:") {
		t.Fatalf("preflight used forbidden vocabulary:\n%s", out)
	}

	validDir := writePreflightConfig(t, preflightValues())
	validOut, err := runPreflightScript(t, validDir)
	if err != nil {
		t.Fatalf("valid preflight failed: %v\n%s", err, validOut)
	}
	if !strings.Contains(validOut, "CONFIGURED: CHASE_CORE_SIGNING_KEY") ||
		!strings.Contains(validOut, "CONFIGURED: CHASE_GMAIL_KEY") ||
		!strings.Contains(validOut, "CONFIGURED: CHASE_AGENT_PRIVATE_KEY") {
		t.Fatalf("valid preflight output =\n%s", validOut)
	}
	if strings.Contains(validOut, "LEAKMARKER") || strings.Contains(validOut, strings.Repeat("01", 32)) {
		t.Fatalf("preflight disclosed a value:\n%s", validOut)
	}

	bad := preflightValues()
	bad["CHASE_CORE_SIGNING_KEY"] = "NOT-A-VALID-KEY-LEAKMARKER"
	bad["CHASE_GMAIL_KEY"] = "short"
	badDir := writePreflightConfig(t, bad)
	badOut, err := runPreflightScript(t, badDir)
	if err == nil {
		t.Fatalf("malformed keys unexpectedly passed:\n%s", badOut)
	}
	if !strings.Contains(badOut, "INVALID: CHASE_CORE_SIGNING_KEY") || !strings.Contains(badOut, "INVALID: CHASE_GMAIL_KEY") {
		t.Fatalf("malformed key output =\n%s", badOut)
	}
	if strings.Contains(badOut, "NOT-A-VALID-KEY-LEAKMARKER") {
		t.Fatalf("preflight leaked malformed key value:\n%s", badOut)
	}

	// No setting line may carry anything other than the exact status label.
	for _, line := range strings.Split(strings.TrimSpace(validOut), "\n") {
		if line == "" || strings.HasPrefix(line, "LIVE ") {
			continue
		}
		if !strings.HasPrefix(line, "CONFIGURED: ") && !strings.HasPrefix(line, "MISSING: ") {
			t.Fatalf("unexpected preflight status line %q", line)
		}
	}
}
