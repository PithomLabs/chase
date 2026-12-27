// Package host composes the CHASE Core: PostgreSQL, Miniapp Studio API v3
// runtime, HTTP UI, provider workers, and Role 2a dispatch.
package host

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL           string
	LocalDB               bool
	TenantID              string
	OwnerEmail            string
	OwnerName             string
	HTTPAddr              string
	ProviderWorkerURL     string
	NotificationWorkerURL string
	InferenceWorkerURL    string
	GmailBaseURL          string
	ServiceTokenSecret    string
	GoogleClientID        string
	GoogleClientSecret    string
	GoogleAuthURL         string
	GoogleTokenURL        string
	GoogleTokenInfoURL    string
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
}

func LoadConfig() Config {
	cfg := Config{
		DatabaseURL:           os.Getenv("CHASE_DATABASE_URL"),
		LocalDB:               strings.EqualFold(os.Getenv("CHASE_DB_MODE"), "local"),
		TenantID:              getenv("CHASE_TENANT_ID", "tenant-acme-demo"),
		OwnerEmail:            getenv("CHASE_OWNER_EMAIL", "owner@acme-demo.test"),
		OwnerName:             getenv("CHASE_OWNER_NAME", "Acme Owner"),
		HTTPAddr:              getenv("CHASE_HTTP_ADDR", "127.0.0.1:8080"),
		ProviderWorkerURL:     os.Getenv("CHASE_PROVIDER_WORKER_URL"),
		NotificationWorkerURL: os.Getenv("CHASE_NOTIFICATION_WORKER_URL"),
		InferenceWorkerURL:    os.Getenv("CHASE_INFERENCE_WORKER_URL"),
		GmailBaseURL:          getenv("CHASE_GMAIL_BASE_URL", "https://gmail.googleapis.com"),
		ServiceTokenSecret:    os.Getenv("CHASE_SERVICE_TOKEN_SECRET"),
		GoogleClientID:        os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:    os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleAuthURL:         getenv("GOOGLE_AUTH_URL", "https://accounts.google.com/o/oauth2/v2/auth"),
		GoogleTokenURL:        getenv("GOOGLE_TOKEN_URL", "https://oauth2.googleapis.com/token"),
		GoogleTokenInfoURL:    getenv("GOOGLE_TOKENINFO_URL", "https://oauth2.googleapis.com/tokeninfo"),
		OIDCRedirectURL:       getenv("CHASE_OIDC_REDIRECT_URL", "http://127.0.0.1:8080/auth/google/callback"),
		GmailRedirectURL:      getenv("CHASE_GMAIL_REDIRECT_URL", "http://127.0.0.1:8080/gmail/callback"),
		GmailKey:              os.Getenv("CHASE_GMAIL_KEY"),
		GmailKeyVersion:       getenv("CHASE_GMAIL_KEY_VERSION", "v1"),
		StripeWebhookSecret:   os.Getenv("STRIPE_WEBHOOK_SECRET"),
		ResendWebhookSecret:   os.Getenv("RESEND_WEBHOOK_SECRET"),
		DBMaxConns:            8,
		AgentPollTimeout:      30 * time.Second,
		AgentLease:            time.Minute,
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
