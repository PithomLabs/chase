package host

import (
	"strings"
	"testing"
)

func TestEmbeddedUIHasFourStatesAndSixBlockedReasons(t *testing.T) {
	html := string(uiHTML)
	for _, state := range []string{`'ready'`, `'running'`, `'needs_approval'`, `'completed'`} {
		if !strings.Contains(html, state) {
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
	} {
		if !strings.Contains(html, msg) {
			t.Errorf("UI missing blocked message %q", msg)
		}
	}
	if !strings.Contains(html, "You are approving this exact recipient and message.") {
		t.Error("UI missing prominent exact-payload approval warning")
	}
	if !strings.Contains(html, "fetch('/api/dashboard')") {
		t.Error("UI does not call Core dashboard API")
	}
	for _, forbidden := range []string{"gmail.googleapis.com", "api.box.com", "api.stripe.com", "api.resend.com", "pinecone.io"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("UI contains direct provider endpoint %q", forbidden)
		}
	}
}
