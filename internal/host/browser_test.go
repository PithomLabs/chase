package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
)

func chromeBinaryForTest() string {
	for _, candidate := range []string{"/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"} {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}

func dumpChromeDOM(t *testing.T, chrome, targetURL string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	profile := t.TempDir()
	cmd := exec.CommandContext(ctx, chrome,
		"--headless=new", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--user-data-dir="+profile, "--virtual-time-budget=3000", "--dump-dom", targetURL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("chrome --dump-dom failed: %v\n%s", err, out)
	}
	return string(out)
}

func TestBrowserSmokeSignInPermissionAndCaseStates(t *testing.T) {
	chrome := chromeBinaryForTest()
	if chrome == "" {
		t.Skip("no local Chrome/Chromium binary found: browser DOM smoke NOT RUN")
	}
	uiHost := &Host{}
	var mu sync.Mutex
	mode := "401"
	var dashboard domain.DashboardState
	setMode := func(m string, d domain.DashboardState) {
		mu.Lock()
		mode = m
		dashboard = d
		mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", uiHost.handleUI)
	mux.HandleFunc("GET /static/app.css", uiHost.handleCSS)
	mux.HandleFunc("GET /static/app.js", uiHost.handleJS)
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		currentMode := mode
		currentDashboard := dashboard
		mu.Unlock()
		switch currentMode {
		case "401":
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid session"})
		case "403":
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		default:
			writeJSON(w, http.StatusOK, currentDashboard)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dom := dumpChromeDOM(t, chrome, srv.URL+"/")
	if !strings.Contains(dom, "Welcome to CHASE") || !strings.Contains(dom, "Sign in with Google") {
		t.Fatalf("401 DOM missing sign-in state:\n%s", dom)
	}
	if strings.Contains(dom, "Loading case") {
		t.Fatalf("401 DOM stayed on loading placeholder:\n%s", dom)
	}

	setMode("403", dashboard)
	dom = dumpChromeDOM(t, chrome, srv.URL+"/")
	if !strings.Contains(dom, "Access needed") || !strings.Contains(dom, "not authorized") {
		t.Fatalf("403 DOM missing permission state:\n%s", dom)
	}

	setMode("200", domain.DashboardState{
		Tenant: domain.Tenant{ID: DemoTenantID, Name: "Acme Demo Tenant"},
		Client: domain.Client{ID: DemoClientID, Name: "Acme Studio", ContactEmail: "billing@acme.test"},
		Invoice: domain.Invoice{ID: DemoInvoiceID, Number: "INV-001", AmountMinor: 600000, Currency: "USD",
			DueDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), PaymentState: "unpaid", CollectionState: "disputed"},
		GmailConnection: domain.GmailConnection{Status: "disconnected"},
		UnboundThreads: []domain.UnboundGmailThread{{
			ThreadID: "thread-x", Subject: "<script>window.__pwned=1</script>", From: "stranger@example.test",
			Snippet: "Separate question", MessageCount: 1,
		}},
		UIState: "ready", CSRFToken: "csrf-test",
	})
	dom = dumpChromeDOM(t, chrome, srv.URL+"/")
	if !strings.Contains(dom, "Acme Studio") || !strings.Contains(dom, "INV-001") || !strings.Contains(dom, "Start review") {
		t.Fatalf("ready DOM missing case or action:\n%s", dom)
	}
	if !strings.Contains(dom, "Messages not linked to this case") || !strings.Contains(dom, "Link to INV-001") {
		t.Fatalf("ready DOM missing one-time thread confirmation UI:\n%s", dom)
	}
	if strings.Contains(dom, "<script>window.__pwned=1</script>") {
		t.Fatalf("untrusted correspondence HTML was not escaped:\n%s", dom)
	}
	if !strings.Contains(dom, "&lt;script&gt;window.__pwned=1&lt;/script&gt;") {
		t.Fatalf("escaped thread subject not rendered:\n%s", dom)
	}

	blockedBase := domain.DashboardState{
		Tenant:          domain.Tenant{ID: DemoTenantID, Name: "Acme Demo Tenant"},
		Client:          domain.Client{ID: DemoClientID, Name: "Acme Studio", ContactEmail: "billing@acme.test"},
		Invoice:         domain.Invoice{ID: DemoInvoiceID, Number: "INV-001", AmountMinor: 600000, Currency: "USD", DueDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), PaymentState: "unpaid", CollectionState: "disputed"},
		GmailConnection: domain.GmailConnection{Status: "connected"},
		UIState:         "blocked", CSRFToken: "csrf-test",
	}
	blocked := blockedBase
	blocked.BlockedReason = domain.BlockedBoxUnverifiable
	blocked.BlockedMessage = domain.BlockedMessage(domain.BlockedBoxUnverifiable)
	setMode("200", blocked)
	dom = dumpChromeDOM(t, chrome, srv.URL+"/")
	if !strings.Contains(dom, "Needs attention") || !strings.Contains(dom, "Box document unverifiable") {
		t.Fatalf("blocked DOM missing attention banner:\n%s", dom)
	}
	if !strings.Contains(dom, "Start review") {
		t.Fatalf("blocked DOM missing retry Start review button:\n%s", dom)
	}

	paused := blockedBase
	paused.Invoice.CollectionState = "paused"
	paused.BlockedReason = "paused"
	paused.BlockedMessage = "Case paused."
	setMode("200", paused)
	dom = dumpChromeDOM(t, chrome, srv.URL+"/")
	if strings.Contains(dom, "Start review") {
		t.Fatalf("paused DOM must not offer Start review:\n%s", dom)
	}

	unknown := blockedBase
	unknown.BlockedReason = domain.BlockedGmailOutcomeUnknown
	unknown.BlockedMessage = domain.BlockedMessage(domain.BlockedGmailOutcomeUnknown)
	setMode("200", unknown)
	dom = dumpChromeDOM(t, chrome, srv.URL+"/")
	if strings.Contains(dom, "Start review") {
		t.Fatalf("outcome-unknown DOM must not offer Start review:\n%s", dom)
	}
}
