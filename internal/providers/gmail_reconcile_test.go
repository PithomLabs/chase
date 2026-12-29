package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeSentServer emulates paginated Gmail list + full message fetch.
type fakeSentMsg struct {
	id, thread, to, subject, body string
}

func fakeSentServer(t *testing.T, msgs []fakeSentMsg, pageSize int, queries *[]string) *httptest.Server {
	t.Helper()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/gmail/v1/users/me/messages/") {
			id := strings.TrimPrefix(r.URL.Path, "/gmail/v1/users/me/messages/")
			for _, m := range msgs {
				if m.id == id {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"id": m.id, "threadId": m.thread,
						"payload": map[string]any{
							"headers": []map[string]string{
								{"name": "To", "value": m.to},
								{"name": "Subject", "value": m.subject},
							},
							"body": map[string]string{"data": base64.RawURLEncoding.EncodeToString([]byte(m.body))},
						},
					})
					return
				}
			}
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/gmail/v1/users/me/messages" {
			q := r.URL.Query()
			if queries != nil {
				*queries = append(*queries, q.Get("q"))
			}
			start := 0
			if tok := q.Get("pageToken"); tok != "" {
				if _, err := fmt.Sscanf(tok, "p%d", &start); err != nil {
					http.Error(w, "bad token", 400)
					return
				}
				start *= pageSize
			}
			end := start + pageSize
			if end > len(msgs) {
				end = len(msgs)
			}
			page := make([]map[string]string, 0)
			for _, m := range msgs[start:end] {
				page = append(page, map[string]string{"id": m.id, "threadId": m.thread})
			}
			resp := map[string]any{"messages": page}
			if end < len(msgs) {
				resp["nextPageToken"] = fmt.Sprintf("p%d", end/pageSize)
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func TestSearchSentByRecipientSubjectPaginatesToUniqueBodyMatch(t *testing.T) {
	msgs := []fakeSentMsg{
		{id: "m1", thread: "t1", to: "billing@acme.test", subject: "S", body: "different body"},
		{id: "m2", thread: "t2", to: "Billing <billing@acme.test>", subject: "S", body: "Hello\r\nWorld\r\n"},
		{id: "m3", thread: "t3", to: "billing@acme.test", subject: "Other", body: "Hello\nWorld"},
	}
	var queries []string
	srv := fakeSentServer(t, msgs, 1, &queries) // pageSize 1 forces 3 pages
	r := &LegacyGmailReconciler{Transport: NewGmailTransport(srv.URL, srv.Client())}
	ref, thread, found, diag, err := r.SearchSentByRecipientSubject(context.Background(), "tenant", "billing@acme.test", "S", "Hello\nWorld\n")
	if err != nil || !found || ref != "m2" || thread != "t2" {
		t.Fatalf("ref=%q thread=%q found=%v err=%v, want m2/t2 unique body match across pages", ref, thread, found, err)
	}
	// Recipient-only query (subject stays out of Gmail query parsing);
	// exact subject/body verification happens on fetched messages.
	if len(queries) == 0 || queries[0] != "in:sent to:billing@acme.test" {
		t.Fatalf("queries = %v, want recipient-only sent query", queries)
	}
	if !strings.Contains(diag, "candidates=3") || !strings.Contains(diag, "verified=1") {
		t.Fatalf("diag = %q, want candidate/verified counts", diag)
	}
}

func TestSearchSentAmbiguousAndNoMatch(t *testing.T) {
	msgs := []fakeSentMsg{
		{id: "m1", thread: "t1", to: "billing@acme.test", subject: "S", body: "B"},
		{id: "m2", thread: "t2", to: "billing@acme.test", subject: "S", body: "B"},
	}
	srv := fakeSentServer(t, msgs, 1, nil)
	r := &LegacyGmailReconciler{Transport: NewGmailTransport(srv.URL, srv.Client())}
	if _, _, found, _, err := r.SearchSentByRecipientSubject(context.Background(), "tenant", "billing@acme.test", "S", "B"); err == nil || found {
		t.Fatalf("ambiguous: found=%v err=%v, want ambiguous error, no found", found, err)
	}
	_, _, found, diag, err := r.SearchSentByRecipientSubject(context.Background(), "tenant", "billing@acme.test", "S", "nope")
	if err != nil || found {
		t.Fatalf("no-match: found=%v err=%v, want inconclusive not-found", found, err)
	}
	if !strings.Contains(diag, "body-mismatch") {
		t.Fatalf("diag = %q, want body-mismatch reason codes (no bodies logged)", diag)
	}
	// Empty recorded body can never be evidence.
	if _, _, _, _, err := r.SearchSentByRecipientSubject(context.Background(), "tenant", "billing@acme.test", "S", ""); err == nil {
		t.Fatal("empty recorded body accepted as evidence")
	}
}

func TestSearchByMessageIDUsesBracketedQuery(t *testing.T) {
	var queries []string
	srv := fakeSentServer(t, []fakeSentMsg{{id: "m9", thread: "t9"}}, 100, &queries)
	r := &LegacyGmailReconciler{Transport: NewGmailTransport(srv.URL, srv.Client())}
	ref, _, found, err := r.SearchByMessageID(context.Background(), "tenant", "act_prop_x@chase.local")
	if err != nil || !found || ref != "m9" {
		t.Fatalf("ref=%q found=%v err=%v", ref, found, err)
	}
	if len(queries) == 0 || queries[0] != "rfc822msgid:<act_prop_x@chase.local>" {
		t.Fatalf("queries = %v, want bracketed rfc822msgid", queries)
	}
}

func TestRepairMojibake(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Re: Invoice INV-001 â€” governing", "Re: Invoice INV-001 — governing"},
		{"Re: Invoice INV-001 — governing", "Re: Invoice INV-001 — governing"}, // already correct UTF-8
		{"plain ascii subject", "plain ascii subject"},
		{"café fermé", "café fermé"}, // latin-1-looking but valid UTF-8, unchanged
	}
	for _, tc := range cases {
		if got := repairMojibake(tc.in); got != tc.want {
			t.Fatalf("repairMojibake(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSearchSentHandlesGmailMojibakeSubject(t *testing.T) {
	// Gmail decoded our raw UTF-8 subject header as Latin-1 bytes:
	// the API returns "â€”" where we sent "—".
	msgs := []fakeSentMsg{
		{id: "m1", thread: "t1", to: "billing@acme.test",
			subject: "Re: Invoice INV-001 â€” governing terms", body: "Body — with dash"},
	}
	srv := fakeSentServer(t, msgs, 100, nil)
	r := &LegacyGmailReconciler{Transport: NewGmailTransport(srv.URL, srv.Client())}
	ref, _, found, _, err := r.SearchSentByRecipientSubject(context.Background(), "tenant",
		"billing@acme.test", "Re: Invoice INV-001 — governing terms", "Body — with dash")
	if err != nil || !found || ref != "m1" {
		t.Fatalf("ref=%q found=%v err=%v, want m1 via mojibake-repaired subject", ref, found, err)
	}
}
