package host

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/security"
)

// The manifest must mirror docs/demo-corpus-delivery.md exactly: 14
// messages in packet order, five thread groups (6/2/2/2/2), sender roles
// client x6, distractor x2, AP x2, client x4.
func TestCorpusManifestExactPacket(t *testing.T) {
	want := []CorpusMessage{
		{Seq: 1, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Question about invoice INV-001", Body: "Hi — we received invoice INV-001 for 40 hours of design work and want to confirm the rate and hours before our AP team processes it."},
		{Seq: 2, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Re: Question about invoice INV-001", Body: "Our records show the senior design rate as USD 150 per hour. Is that the rate you applied to this invoice? We also want to check whether the delivery acceptance covers all 40 hours."},
		{Seq: 3, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Re: Question about invoice INV-001", Body: "We are disputing the hours for now: our design lead thought the December delivery was closer to 30 hours, not 40. We do not want to pay the invoice until we reconcile that difference."},
		{Seq: 4, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Re: Question about invoice INV-001", Body: "Please send us the exact SOW payment clause and the December delivery acceptance so we can compare the 30-hour and 40-hour figures."},
		{Seq: 5, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Re: Question about invoice INV-001", Body: "Our finance team says the December work was delivered and accepted, but they are still checking whether all of it was senior design rather than support design."},
		{Seq: 6, SenderRole: CorpusRoleClient, ThreadGroup: "thread1", Subject: "Re: Question about invoice INV-001", Body: "Could you point us to the governing agreement's payment terms and the rate that applies to this invoice? We will review that before approving payment."},
		{Seq: 7, SenderRole: CorpusRoleDistractor, ThreadGroup: "thread2", Subject: "New logo project quote", Body: "Separately, could you send a rough quote for a new logo for our spring campaign? No urgency — we are just planning."},
		{Seq: 8, SenderRole: CorpusRoleDistractor, ThreadGroup: "thread2", Subject: "Re: New logo project quote", Body: "Thanks. The logo work is unrelated to invoice INV-001; please keep it on a separate thread."},
		{Seq: 9, SenderRole: CorpusRoleAP, ThreadGroup: "thread3", Subject: "Wire confirmation", Body: "Our accounting team sent a wire for PO-2025-44 this morning. Please do not confuse that wire with invoice INV-001."},
		{Seq: 10, SenderRole: CorpusRoleAP, ThreadGroup: "thread3", Subject: "Re: Wire confirmation", Body: "The wire reference is for PO-2025-44 only; we will send a separate remittance advice if it is ever applied to another invoice."},
		{Seq: 11, SenderRole: CorpusRoleClient, ThreadGroup: "thread4", Subject: "Re: Delivery accepted", Body: "Confirming that Acme accepted the December design delivery on December 16. We are still reviewing the invoice hours before payment."},
		{Seq: 12, SenderRole: CorpusRoleClient, ThreadGroup: "thread4", Subject: "Re: Delivery accepted", Body: "The acceptance covers the December delivery; it does not by itself resolve our question about the 30-hour versus 40-hour allocation."},
		{Seq: 13, SenderRole: CorpusRoleClient, ThreadGroup: "thread5", Subject: "Re: Payment sent for INV-001", Body: "Our AP system says invoice INV-001 was paid yesterday. Please stop any collection follow-up for this invoice."},
		{Seq: 14, SenderRole: CorpusRoleClient, ThreadGroup: "thread5", Subject: "Re: Payment sent for INV-001", Body: "I do not have the remittance reference in front of me, but the payment claim is for INV-001. Please confirm on your side."},
	}
	got := CorpusManifest()
	if len(got) != len(want) {
		t.Fatalf("manifest len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("message %d mismatch:\n got %+v\nwant %+v", i+1, got[i], want[i])
		}
	}
	if h1, h2 := CorpusManifestHash(), CorpusManifestHash(); h1 == "" || h1 != h2 {
		t.Fatalf("manifest hash unstable: %q vs %q", h1, h2)
	}
}

func TestValidateSenderIdentity(t *testing.T) {
	clients := []string{"Client@Example.Test"}
	receiver := "ask@pithomlabs.com"
	cases := []struct {
		name    string
		role    string
		email   string
		sub     string
		others  map[string]string
		wantErr bool
	}{
		{name: "client matches configured list case-insensitively", role: CorpusRoleClient, email: "client@example.test", sub: "sub-1"},
		{name: "client not in configured list", role: CorpusRoleClient, email: "other@example.test", sub: "sub-1", wantErr: true},
		{name: "distractor outside client list", role: CorpusRoleDistractor, email: "logo@example.test", sub: "sub-2"},
		{name: "distractor inside client list rejected", role: CorpusRoleDistractor, email: "client@example.test", sub: "sub-2", wantErr: true},
		{name: "ap equals receiver rejected", role: CorpusRoleAP, email: "ask@pithomlabs.com", sub: "sub-3", wantErr: true},
		{name: "ap collides with client role email", role: CorpusRoleAP, email: "client@example.test", sub: "sub-3", others: map[string]string{CorpusRoleClient: "client@example.test"}, wantErr: true},
		{name: "ap distinct ok", role: CorpusRoleAP, email: "ap@example.test", sub: "sub-3", others: map[string]string{CorpusRoleClient: "client@example.test", CorpusRoleDistractor: "logo@example.test"}},
		{name: "empty subject rejected", role: CorpusRoleClient, email: "client@example.test", sub: "", wantErr: true},
		{name: "invalid role rejected", role: "receiver", email: "client@example.test", sub: "sub-1", wantErr: true},
		{name: "malformed email rejected", role: CorpusRoleClient, email: "not-an-email", sub: "sub-1", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSenderIdentity(tc.role, tc.email, tc.sub, clients, receiver, tc.others)
			if tc.wantErr && err == nil {
				t.Fatalf("want error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("want ok, got %v", err)
			}
		})
	}
}

// Sender OAuth: the Owner session starts the flow, Google verifies the
// sender identity at callback, and only an identity that validates for
// the role is vaulted. A client-list identity presented for the
// distractor role must be rejected and store nothing.
func TestSenderConnectCallbackBindsVerifiedIdentity(t *testing.T) {
	gw := newGoldenWorldWithConfig(t, func(c *Config) {
		c.ClientSenderEmails = "client@example.test"
		c.GmailRedirectURL = "http://127.0.0.1:8080/gmail/callback"
	})
	h := gw.host
	ctx := context.Background()
	tokenSrv := testTokenEndpoint(t, `,"refresh_token":"sender-refresh-1"`)
	defer tokenSrv.Close()
	h.Cfg.GoogleTokenURL = tokenSrv.URL

	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "owner-sub-1", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ := startOAuth(t, gw, "/auth/google/login", "")
	resp, _ := callback(t, gw, "/auth/google/callback", state, browser)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("owner callback status = %d, want 302", resp.StatusCode)
	}
	var sessionToken string
	for _, c := range resp.Cookies() {
		if c.Name == webauth.CookieName {
			sessionToken = c.Value
		}
	}
	if sessionToken == "" {
		t.Fatal("no session cookie from owner login")
	}

	// Client sender: verified identity matches the configured list.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "client-sub-1", Email: "client@example.test", EmailVerified: true}, nil
	}}
	state, browser, location := startOAuth(t, gw, "/gmail/sender/connect?role=client", sessionToken)
	if !strings.Contains(location, "redirect_uri=http%3A%2F%2F127.0.0.1%3A8080%2Fgmail%2Fsender%2Fclient%2Fcallback") {
		t.Fatalf("sender connect redirect_uri wrong: %s", location)
	}
	if !strings.Contains(location, "gmail.send") {
		t.Fatalf("sender connect missing gmail.send scope: %s", location)
	}
	resp, _ = callback(t, gw, "/gmail/sender/client/callback", state, browser)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("sender callback status = %d, want 302", resp.StatusCode)
	}
	var connEmail, connSub, connStatus string
	if err := h.Pool.QueryRow(ctx, `SELECT mailbox_email, google_sub, status FROM chase_gmail_connections WHERE tenant_id=$1 AND mailbox_role='client'`, DemoTenantID).Scan(&connEmail, &connSub, &connStatus); err != nil {
		t.Fatal(err)
	}
	if connEmail != "client@example.test" || connSub != "client-sub-1" || connStatus != "connected" {
		t.Fatalf("client sender connection = email=%q sub=%q status=%q", connEmail, connSub, connStatus)
	}

	// Distractor presenting the client identity must be rejected.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "client-sub-1", Email: "client@example.test", EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/gmail/sender/connect?role=distractor", sessionToken)
	resp, _ = callback(t, gw, "/gmail/sender/distractor/callback", state, browser)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("distractor-with-client-identity status = %d, want 403", resp.StatusCode)
	}
	var distractorRows int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_connections WHERE tenant_id=$1 AND mailbox_role='distractor' AND status='connected'`, DemoTenantID).Scan(&distractorRows); err != nil {
		t.Fatal(err)
	}
	if distractorRows != 0 {
		t.Fatalf("distractor connection stored despite rejected identity")
	}
}
