package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/execa"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

func TestHostBuildSeedAndDashboard(t *testing.T) {
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: PostgreSQL 18 host test NOT RUN")
	}
	resetAllSchemas(t, dsn)
	gmail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"gmail-msg-1","threadId":"gmail-thread-1"}`))
	}))
	defer gmail.Close()
	ctx := context.Background()
	keys := newChaseTestKeys(t)
	cfg := Config{
		DatabaseURL: dsn, LocalDB: true,
		TenantID: DemoTenantID, OwnerEmail: "owner@acme-demo.test", OwnerName: "Acme Owner",
		CoreSigningKey: keys.coreSigningKey, CoreSigningKID: "core-v1",
		AgentPublicKey: keys.agentPublicKey, OIDCVerifier: fakeOIDCVerifier{},
		GmailBaseURL:     gmail.URL,
		DBMaxConns:       8,
		AgentPollTimeout: time.Second,
		AgentLease:       time.Minute,
	}
	h, err := Build(ctx, cfg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer h.Close()
	if err := h.SeedDemo(ctx, mustCorpusScenario()); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}
	if _, err := h.CreateSession(ctx, DemoTenantID, cfg.OwnerEmail, time.Hour); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	var state domain.DashboardState
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var derr error
		state, derr = h.Service.Dashboard(ctx, db, DemoTenantID, DemoInvoiceID)
		return derr
	}); err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if state.UIState != "ready" || state.Invoice.Number != "INV-001" || state.Client.Name != "Acme Studio" {
		t.Fatalf("dashboard = %+v", state)
	}
	// Real API v3 Query through runtime/execa (grant + RLS + SDK context).
	qi := app.DashboardInput{InvoiceID: DemoInvoiceID}
	out, err := execa.InvokeQuery(ctx, h.Exec, h.Bundle.DashboardOp, DemoTenantID, cfg.OwnerEmail, qi)
	if err != nil {
		t.Fatalf("InvokeQuery: %v", err)
	}
	if out.UIState != "ready" || out.Invoice.ID != DemoInvoiceID {
		t.Fatalf("API v3 dashboard = %+v", out)
	}
}
