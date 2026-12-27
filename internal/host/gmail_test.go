package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func TestGmailSyncUsesCoreVaultAndOAuthToken(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{{
		ID: "gm-read-1", ThreadID: "th-read-1",
		From: "billing@acme.test", To: h.Cfg.OwnerEmail,
		Subject: "Disputed invoice INV-001", Snippet: "Please explain the hours",
		Body: "We dispute the hours on INV-001.", ReceivedAt: time.Now().UTC(),
	}}
	gw.gmailMu.Unlock()

	var refreshSeen string
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		refreshSeen = r.Form.Get("refresh_token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"fake-access-token","expires_in":3600}`))
	}))
	defer tokenSrv.Close()
	h.Cfg.GoogleTokenURL = tokenSrv.URL

	enc, ver, err := h.Vault.Encrypt([]byte("local-refresh-token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, h.Cfg.OwnerEmail,
			security.EncodeCiphertext(enc), ver, "connected")
	}); err != nil {
		t.Fatal(err)
	}
	n, err := h.SyncGmail(ctx, DemoTenantID)
	if err != nil {
		t.Fatalf("SyncGmail: %v", err)
	}
	if n != 1 || refreshSeen != "local-refresh-token" {
		t.Fatalf("fetched=%d refreshSeen=%q", n, refreshSeen)
	}
	var body, auth string
	if err := h.Pool.QueryRow(ctx, `SELECT body_text FROM chase_gmail_messages WHERE tenant_id=$1 AND id='gm-read-1'`, DemoTenantID).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "dispute the hours") {
		t.Fatalf("stored body = %q", body)
	}
	gw.gmailMu.Lock()
	if len(gw.gmailAuth) < 2 || gw.gmailAuth[0] != "Bearer fake-access-token" {
		auth = strings.Join(gw.gmailAuth, ",")
	}
	gw.gmailMu.Unlock()
	if auth != "" {
		t.Fatalf("Gmail read auth headers = %q", auth)
	}
}
