package host

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedUIHasFourStatesAndSixBlockedReasons(t *testing.T) {
	all := string(uiHTML) + string(uiCSS) + string(uiJS)
	for _, state := range []string{`'ready'`, `'running'`, `'needs_approval'`, `'completed'`} {
		if !strings.Contains(all, state) {
			t.Errorf("UI missing state %s", state)
		}
	}
	for _, msg := range []string{
		"Gmail authorization expired — reconnect the mailbox.",
		"Box document unverifiable — source/version cross-check failed.",
		"No matching evidence found — Owner review required.",
		"Governing SOW ambiguous — no response can be authorized.",
		"Approved message changed — previous approval is invalid.",
		"Gmail send outcome UNKNOWN — do not retry automatically.",
		"Supporting document check could not complete — try again.",
	} {
		if !strings.Contains(all, msg) {
			t.Errorf("UI missing blocked message %q", msg)
		}
	}
	if !strings.Contains(all, "You are approving this exact recipient and message.") {
		t.Error("UI missing prominent exact-payload approval warning")
	}
	if !strings.Contains(all, "fetch('/api/dashboard')") {
		t.Error("UI does not call Core dashboard API")
	}
	if !strings.Contains(all, "X-Chase-CSRF") {
		t.Error("UI does not send CSRF token on mutations")
	}
	if !strings.Contains(all, "reason !== 'paused' && reason !== 'gmail_outcome_unknown'") {
		t.Error("UI blocked state lacks guarded Start review retry")
	}
	if n := strings.Count(all, "request_id: newRequestID()"); n != 3 {
		t.Errorf("UI Start review handlers send request_id %d times, want 3 (ready + blocked + completed)", n)
	}
	for _, forbidden := range []string{"gmail.googleapis.com", "api.box.com", "api.stripe.com", "api.resend.com", "pinecone.io"} {
		if strings.Contains(all, forbidden) {
			t.Errorf("UI contains direct provider endpoint %q", forbidden)
		}
	}
}

func TestUIHasStrictCSPAndStaticAssets(t *testing.T) {
	h := &Host{}
	rec := httptest.NewRecorder()
	h.handleUI(rec, httptest.NewRequest("GET", "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("UI CSP = %q, want strict self script policy", csp)
	}
	recJS := httptest.NewRecorder()
	h.handleJS(recJS, httptest.NewRequest("GET", "/static/app.js", nil))
	if recJS.Code != 200 || !strings.Contains(recJS.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("JS handler = %d %q", recJS.Code, recJS.Header().Get("Content-Type"))
	}
	if cc := recJS.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("JS Cache-Control = %q, want no-store", cc)
	}
	recCSS := httptest.NewRecorder()
	h.handleCSS(recCSS, httptest.NewRequest("GET", "/static/app.css", nil))
	if cc := recCSS.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("CSS Cache-Control = %q, want no-store", cc)
	}
}
