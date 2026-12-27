package host

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func runPreflightScript(t *testing.T, env []string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "../../scripts/live-preflight.sh")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func preflightEnv(withValues bool) []string {
	env := []string{"PATH=" + os.Getenv("PATH")}
	if !withValues {
		return env
	}
	values := map[string]string{
		"CHASE_DATABASE_URL":            "postgres://runtime:LEAKMARKER_DSN@example.test/chase",
		"CHASE_MIGRATION_DATABASE_URL":  "postgres://owner:LEAKMARKER_MIGRATION@example.test/chase",
		"CHASE_DB_MODE":                 "neon",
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
		"BOX_ACCESS_TOKEN":              "LEAKMARKER_BOX",
		"CHASE_PROVIDER_MODE":           "live",
		"PINECONE_API_KEY":              "LEAKMARKER_PINECONE",
		"PINECONE_INDEX_HOST":           "index.example.test",
		"STRIPE_SECRET_KEY":             "LEAKMARKER_STRIPE",
		"STRIPE_PRICE_ID":               "price_1",
		"STRIPE_WEBHOOK_SECRET":         "LEAKMARKER_STRIPE_WEBHOOK",
		"CHASE_NOTIFICATION_MODE":       "live",
		"RESEND_API_KEY":                "LEAKMARKER_RESEND",
		"RESEND_WEBHOOK_SECRET":         "LEAKMARKER_RESEND_WEBHOOK",
		"CHASE_INFERENCE_MODE":          "live",
		"INFERENCE_BASE_URL":            "https://model.example.test",
		"INFERENCE_API_KEY":             "LEAKMARKER_MODEL",
		"INFERENCE_MODEL":               "test-model",
	}
	for k, v := range values {
		env = append(env, k+"="+v)
	}
	return env
}

func TestLivePreflightVocabularyFormatAndNoSecretDisclosure(t *testing.T) {
	out, err := runPreflightScript(t, preflightEnv(false))
	if err == nil {
		t.Fatalf("empty preflight unexpectedly succeeded:\n%s", out)
	}
	if !strings.Contains(out, "MISSING: CHASE_DATABASE_URL") || !strings.Contains(out, "MISSING: CHASE_CORE_SIGNING_KEY") {
		t.Fatalf("empty preflight output =\n%s", out)
	}
	if strings.Contains(strings.ToLower(out), "present:") {
		t.Fatalf("preflight used forbidden vocabulary:\n%s", out)
	}

	validOut, err := runPreflightScript(t, preflightEnv(true))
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

	badEnv := preflightEnv(true)
	for i, kv := range badEnv {
		if strings.HasPrefix(kv, "CHASE_CORE_SIGNING_KEY=") {
			badEnv[i] = "CHASE_CORE_SIGNING_KEY=NOT-A-VALID-KEY-LEAKMARKER"
		}
		if strings.HasPrefix(kv, "CHASE_GMAIL_KEY=") {
			badEnv[i] = "CHASE_GMAIL_KEY=short"
		}
	}
	badOut, err := runPreflightScript(t, badEnv)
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
		if !strings.HasPrefix(line, "CONFIGURED: ") {
			t.Fatalf("unexpected preflight status line %q", line)
		}
	}
}
