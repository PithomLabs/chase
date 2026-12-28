package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Threaded sends must carry Gmail's threadId in the API body and the
// RFC 5322 In-Reply-To/References headers in the raw message, or replies
// fragment into new threads instead of joining the existing one.
func TestGmailSendThreadingHeadersAndThreadID(t *testing.T) {
	var gotBody []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"gm-2","threadId":"th-9"}`))
	}))
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	cap := NewGmailSendCapability()
	cap.Transport = NewGmailTransport(ts.URL, ts.Client())
	resp, err := cap.Call(context.Background(), conn, GmailSendRequest{
		TenantID: "t1", Recipient: "ask@pithomlabs.com",
		Subject: "Re: Question about invoice INV-001", Body: "Follow-up",
		MessageID: "chase-corpus-x-2@chase.local",
		ThreadID:  "th-9", InReplyTo: "<chase-corpus-x-1@chase.local>",
		References: "<chase-corpus-x-1@chase.local>",
	}, "effect-2")
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if resp.ProviderMessageID != "gm-2" || resp.ThreadID != "th-9" {
		t.Fatalf("response = %+v", resp)
	}
	var wire struct {
		Raw      string `json:"raw"`
		ThreadID string `json:"threadId"`
	}
	if err := json.Unmarshal(gotBody, &wire); err != nil {
		t.Fatalf("decode send body: %v (body=%s)", err, gotBody)
	}
	if wire.ThreadID != "th-9" {
		t.Fatalf("send body threadId = %q, want th-9 (body=%s)", wire.ThreadID, gotBody)
	}
	raw, err := base64.RawURLEncoding.DecodeString(wire.Raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "In-Reply-To: <chase-corpus-x-1@chase.local>\r\n") {
		t.Fatalf("raw missing In-Reply-To header:\n%s", raw)
	}
	if !strings.Contains(string(raw), "References: <chase-corpus-x-1@chase.local>\r\n") {
		t.Fatalf("raw missing References header:\n%s", raw)
	}
}
