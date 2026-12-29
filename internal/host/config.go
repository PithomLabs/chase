// Package host composes the CHASE Core: PostgreSQL, Miniapp Studio API v3
// runtime, HTTP UI, provider workers, and Role 2a dispatch.
package host

import (
	"os"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/dbenv"

	"github.com/pithomlabs/chase/internal/security"
)

type Config struct {
	DatabaseURL           string
	MigrationDatabaseURL  string
	LocalDB               bool
	SkipStartupMigrations bool
	TenantID              string
	OwnerEmail            string
	OwnerName             string
	HTTPAddr              string
	ProviderWorkerURL     string
	NotificationWorkerURL string
	InferenceWorkerURL    string
	GmailBaseURL          string
	GmailSendMode         string
	// DeliveryFrom is the configured sender identity bound into
	// approvals in resend mode (must equal the Notification Worker's
	// RESEND_FROM; the worker op enforces equality).
	DeliveryFrom          string
	CoreSigningKey        string
	CoreSigningKID        string
	CorePublicKeys        string
	AgentPublicKey        string
	ProviderPublicKey     string
	NotificationPublicKey string
	InferencePublicKey    string
	OwnerGoogleSub        string
	ClientSenderEmails    string
	OIDCVerifier          security.OIDCVerifier
	GoogleClientID        string
	GoogleClientSecret    string
	GoogleIssuer          string
	GoogleAuthURL         string
	GoogleTokenURL        string
	GoogleTokenInfoURL    string
	GoogleRevokeURL       string
	OIDCRedirectURL       string
	GmailRedirectURL      string
	GmailKey              string
	GmailKeyVersion       string
	StripeWebhookSecret   string
	ResendWebhookSecret   string
	DBMaxConns            int32
	AgentPollTimeout      time.Duration
	AgentLease            time.Duration
	FlowClaimTTL          time.Duration

	// endpointPolicyForTest allows same-package tests to exercise the
	// non-local Host.Build startup role check against the disposable local
	// PostgreSQL policy without weakening production endpoint policy.
	endpointPolicyForTest *dbenv.EndpointPolicy
}

func LoadConfig() Config {
	cfg := Config{
		DatabaseURL:           os.Getenv("CHASE_DATABASE_URL"),
		MigrationDatabaseURL:  os.Getenv("CHASE_MIGRATION_DATABASE_URL"),
		LocalDB:               strings.EqualFold(os.Getenv("CHASE_DB_MODE"), "local"),
		SkipStartupMigrations: strings.EqualFold(strings.TrimSpace(os.Getenv("CHASE_SKIP_STARTUP_MIGRATIONS")), "true") || strings.TrimSpace(os.Getenv("CHASE_SKIP_STARTUP_MIGRATIONS")) == "1",
		TenantID:              getenv("CHASE_TENANT_ID", "tenant-acme-demo"),
		OwnerEmail:            getenv("CHASE_OWNER_EMAIL", "owner@acme-demo.test"),
		OwnerName:             getenv("CHASE_OWNER_NAME", "Acme Owner"),
		HTTPAddr:              getenv("CHASE_HTTP_ADDR", "127.0.0.1:8080"),
		ProviderWorkerURL:     os.Getenv("CHASE_PROVIDER_WORKER_URL"),
		NotificationWorkerURL: os.Getenv("CHASE_NOTIFICATION_WORKER_URL"),
		InferenceWorkerURL:    os.Getenv("CHASE_INFERENCE_WORKER_URL"),
		GmailBaseURL:          getenv("CHASE_GMAIL_BASE_URL", "https://gmail.googleapis.com"),
		GmailSendMode:         getenv("CHASE_GMAIL_SEND_MODE", "disabled"),
		DeliveryFrom:          os.Getenv("CHASE_DELIVERY_FROM"),
		CoreSigningKey:        os.Getenv("CHASE_CORE_SIGNING_KEY"),
		CoreSigningKID:        getenv("CHASE_CORE_SIGNING_KID", "core-v1"),
		CorePublicKeys:        os.Getenv("CHASE_CORE_PUBLIC_KEYS"),
		AgentPublicKey:        os.Getenv("CHASE_AGENT_PUBLIC_KEY"),
		ProviderPublicKey:     os.Getenv("CHASE_PROVIDER_PUBLIC_KEY"),
		NotificationPublicKey: os.Getenv("CHASE_NOTIFICATION_PUBLIC_KEY"),
		InferencePublicKey:    os.Getenv("CHASE_INFERENCE_PUBLIC_KEY"),
		OwnerGoogleSub:        os.Getenv("CHASE_OWNER_GOOGLE_SUB"),
		ClientSenderEmails:    getenv("CHASE_CLIENT_SENDER_EMAILS", os.Getenv("CHASE_CORPUS_CLIENT_SENDER")),
		GoogleClientID:        os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:    os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleIssuer:          getenv("GOOGLE_ISSUER", "https://accounts.google.com"),
		GoogleAuthURL:         getenv("GOOGLE_AUTH_URL", "https://accounts.google.com/o/oauth2/v2/auth"),
		GoogleTokenURL:        getenv("GOOGLE_TOKEN_URL", "https://oauth2.googleapis.com/token"),
		GoogleTokenInfoURL:    getenv("GOOGLE_TOKENINFO_URL", "https://oauth2.googleapis.com/tokeninfo"),
		GoogleRevokeURL:       getenv("GOOGLE_REVOKE_URL", "https://oauth2.googleapis.com/revoke"),
		OIDCRedirectURL:       getenv("CHASE_OIDC_REDIRECT_URL", "http://127.0.0.1:8080/auth/google/callback"),
		GmailRedirectURL:      getenv("CHASE_GMAIL_REDIRECT_URL", "http://127.0.0.1:8080/gmail/callback"),
		GmailKey:              os.Getenv("CHASE_GMAIL_KEY"),
		GmailKeyVersion:       getenv("CHASE_GMAIL_KEY_VERSION", "v1"),
		StripeWebhookSecret:   os.Getenv("STRIPE_WEBHOOK_SECRET"),
		ResendWebhookSecret:   os.Getenv("RESEND_WEBHOOK_SECRET"),
		DBMaxConns:            8,
		AgentPollTimeout:      30 * time.Second,
		AgentLease:            2 * time.Minute,
		FlowClaimTTL:          5 * time.Second,
	}
	return cfg
}

func getenv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
