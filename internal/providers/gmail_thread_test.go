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
	sender := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	sender.Transport = NewGmailTransport(ts.URL, ts.Client())
	resp, err := sender.Send(context.Background(), GmailSendRequest{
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

func TestGmailReaderExtractsRFCMessageIDHeader(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"gm-7","threadId":"th-7","snippet":"hi",
			"payload":{"headers":[
				{"name":"From","value":"Client <billing@acme.test>"},
				{"name":"Message-ID","value":"<abc123@acme.test>"},
				{"name":"Subject","value":"Re: Invoice INV-001"}
			],"body":{"data":"aGVsbG8"}}
		}`))
	}))
	defer ts.Close()
	reader := &HTTPGmailReader{BaseURL: ts.URL, Client: ts.Client(), Token: func(context.Context) (string, error) { return "test-token", nil }}
	msg, err := reader.Get(context.Background(), "gm-7")
	if err != nil {
		t.Fatal(err)
	}
	if msg.RFC822MessageID != "<abc123@acme.test>" {
		t.Fatalf("RFC822MessageID = %q, want <abc123@acme.test>", msg.RFC822MessageID)
	}
	if msg.ThreadID != "th-7" || msg.ID != "gm-7" {
		t.Fatalf("gmail ids conflated: %+v", msg)
	}
}
