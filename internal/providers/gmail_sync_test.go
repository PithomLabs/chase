package providers

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func gmailFullDoc(id, threadID, subject, body string) string {
	data := base64.RawURLEncoding.EncodeToString([]byte(body))
	return fmt.Sprintf(`{"id":%q,"threadId":%q,"snippet":"s","payload":{"headers":[
		{"name":"From","value":"billing@acme.test"},
		{"name":"Subject","value":%q},
		{"name":"Message-ID","value":"<%s@x>"}],
		"body":{"data":%q}},"internalDate":"1766191200000"}`,
		id, threadID, subject, id, data)
}

func TestListRecentDetailedPaginatesAndCollectsFailures(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/gmail/v1/users/me/messages":
			if r.URL.Query().Get("pageToken") == "" {
				_, _ = w.Write([]byte(`{"messages":[{"id":"gm1","threadId":"th1"},{"id":"gm2","threadId":"th2"}],"nextPageToken":"tok2"}`))
				return
			}
			_, _ = w.Write([]byte(`{"messages":[{"id":"gm3","threadId":"th3"}]}`))
		case r.URL.Path == "/gmail/v1/users/me/messages/gm2":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
		case strings.HasPrefix(r.URL.Path, "/gmail/v1/users/me/messages/"):
			id := strings.TrimPrefix(r.URL.Path, "/gmail/v1/users/me/messages/")
			_, _ = w.Write([]byte(gmailFullDoc(id, "th-"+id, "Re: Delivery accepted", "body of "+id)))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()
	reader := &HTTPGmailReader{BaseURL: ts.URL, Client: ts.Client(), Token: func(context.Context) (string, error) { return "tok", nil }}
	msgs, failed, err := reader.ListRecentDetailed(context.Background(), "", 500)
	if err != nil {
		t.Fatalf("ListRecentDetailed: %v", err)
	}
	if len(msgs) != 2 || msgs[0].ID != "gm1" || msgs[1].ID != "gm3" {
		t.Fatalf("msgs = %+v, want gm1+gm3 across pages", msgs)
	}
	if len(failed) != 1 || failed[0].ID != "gm2" || failed[0].Class != "http_500" {
		t.Fatalf("failed = %+v, want [{gm2 http_500}] (batch must not abort)", failed)
	}
	// Cap honored across pages.
	msgs, failed, err = reader.ListRecentDetailed(context.Background(), "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs)+len(failed) != 2 {
		t.Fatalf("cap=2 got %d msgs %d failed, want total 2", len(msgs), len(failed))
	}
}
