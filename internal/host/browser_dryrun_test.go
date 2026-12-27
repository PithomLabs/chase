package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func nodePlaywrightPath() string {
	if v := os.Getenv("PLAYWRIGHT_NODE_PATH"); v != "" {
		if st, err := os.Stat(filepath.Join(v, "playwright")); err == nil && st.IsDir() {
			return v
		}
	}
	home, _ := os.UserHomeDir()
	matches, _ := filepath.Glob(filepath.Join(home, ".npm", "_npx", "*", "node_modules"))
	for _, m := range matches {
		if st, err := os.Stat(filepath.Join(m, "playwright")); err == nil && st.IsDir() {
			return m
		}
	}
	return ""
}

func configureLocalBrowserOAuth(t *testing.T, gw *goldenWorld) {
	t.Helper()
	h := gw.host
	// Use localhost for the browser origin so cookies work consistently in
	// headless Chrome; the handler is the same real Core server.
	base := strings.Replace(gw.core.URL, "127.0.0.1", "localhost", 1)
	h.Cfg.OIDCRedirectURL = base + "/auth/google/callback"
	h.Cfg.GmailRedirectURL = base + "/gmail/callback"
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		redir := q.Get("redirect_uri")
		u, _ := url.Parse(redir)
		rq := u.Query()
		rq.Set("state", q.Get("state"))
		rq.Set("code", "browser-oauth-code")
		u.RawQuery = rq.Encode()
		http.Redirect(w, r, u.String(), http.StatusFound)
	}))
	t.Cleanup(authSrv.Close)
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/revoke" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"browser-id-token","access_token":"test-access-token","refresh_token":"browser-refresh-token","expires_in":3600}`))
	}))
	t.Cleanup(tokenSrv.Close)
	h.Cfg.GoogleAuthURL = authSrv.URL + "/auth"
	h.Cfg.GoogleTokenURL = tokenSrv.URL + "/token"
	h.Cfg.GoogleRevokeURL = tokenSrv.URL + "/revoke"
	h.OIDC = fakeOIDCVerifier{verify: func(_ context.Context, _, _ string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "browser-sub", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
}

func runBrowserDryRunScript(t *testing.T, coreURL, mode string) {
	t.Helper()
	node := nodePlaywrightPath()
	if node == "" {
		t.Skip("local Playwright package unavailable: real-Core browser dry run NOT RUN")
	}
	chrome := chromeBinaryForTest()
	if chrome == "" {
		t.Skip("local Chrome unavailable: real-Core browser dry run NOT RUN")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "browser-dryrun.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Env = append(os.Environ(),
		"NODE_PATH="+node, "CHROME_BIN="+chrome,
		"CHASE_DRYRUN_URL="+coreURL, "CHASE_DRYRUN_MODE="+mode,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser dry run (%s) failed: %v\n%s", mode, err, out)
	}
	if !strings.Contains(string(out), "BROWSER_DRYRUN_"+strings.ToUpper(mode)+": PASS") {
		t.Fatalf("browser dry run (%s) did not report PASS:\n%s", mode, out)
	}
}

func TestBrowserDryRunRealCoreFullLocalFlow(t *testing.T) {
	gw := newGoldenWorldWithConfig(t, func(c *Config) {
		c.GmailSendMode = "option-a"
	})
	configureLocalBrowserOAuth(t, gw)
	h := gw.host
	ctx := context.Background()
	now := time.Now().UTC()
	gw.gmailMu.Lock()
	gw.gmailRead = []providers.GmailMessage{
		{ID: "browser-bound-1", ThreadID: "browser-bound-thread", From: "billing@acme.test", To: h.Cfg.OwnerEmail,
			Subject: "Dispute about INV-001", Snippet: "We dispute the invoice", Body: "We dispute invoice INV-001.", ReceivedAt: now},
		{ID: "browser-stranger-1", ThreadID: "browser-stranger-thread", From: "stranger@example.test", To: h.Cfg.OwnerEmail,
			Subject: "Stranger question", Snippet: "General note", Body: "Could you share a document?", ReceivedAt: now.Add(time.Second)},
	}
	gw.gmailMu.Unlock()
	// Role 2a agent runs locally against real Core; no DB/provider creds.
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, TokenSource: func(context.Context) (string, error) {
		return gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	}})
	if err != nil {
		t.Fatal(err)
	}
	agentCtx, cancelAgent := context.WithCancel(ctx)
	defer cancelAgent()
	go func() { _ = ag.Run(agentCtx) }()
	base := strings.Replace(gw.core.URL, "127.0.0.1", "localhost", 1)
	runBrowserDryRunScript(t, base, "full")
	if gw.gmailHits.Load() != 1 {
		t.Fatalf("Gmail provider sends = %d, want 1", gw.gmailHits.Load())
	}
	gw.gmailMu.Lock()
	auth := append([]string(nil), gw.gmailSendAuth...)
	gw.gmailMu.Unlock()
	if len(auth) != 1 || auth[0] != "Bearer test-access-token" {
		t.Fatalf("Option A browser send auth = %q", auth)
	}
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		b, err := store.GetGmailThreadBinding(ctx, db, DemoTenantID, "browser-stranger-thread")
		if err != nil {
			return err
		}
		if b == nil || b.BindingSource != "owner_confirmed" || b.InvoiceID != DemoInvoiceID {
			t.Fatalf("browser thread binding = %+v", b)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var state domain.DashboardState
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var derr error
		state, derr = h.Service.Dashboard(ctx, db, DemoTenantID, DemoInvoiceID)
		return derr
	}); err != nil {
		t.Fatal(err)
	}
	if state.UIState != "completed" || state.Action == nil || state.Action.Status != domain.ActionApplied {
		t.Fatalf("browser dry run final state = %+v", state)
	}
}

func TestBrowserDryRunRealCoreBlockedState(t *testing.T) {
	gw := newGoldenWorld(t)
	configureLocalBrowserOAuth(t, gw)
	h := gw.host
	if err := store.InTenantTx(context.Background(), h.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(context.Background(), db, DemoTenantID, h.Cfg.OwnerEmail, "", "v1", "expired")
	}); err != nil {
		t.Fatal(err)
	}
	base := strings.Replace(gw.core.URL, "127.0.0.1", "localhost", 1)
	runBrowserDryRunScript(t, base, "blocked")
}
