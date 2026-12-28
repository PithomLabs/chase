package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func startOAuth(t *testing.T, gw *goldenWorld, path, sessionToken string) (state, browser, location string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, gw.core.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sessionToken != "" {
		req.Header.Set("Cookie", webauth.CookieName+"="+sessionToken)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("%s status = %d, want 302", path, resp.StatusCode)
	}
	location = resp.Header.Get("Location")
	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	state = u.Query().Get("state")
	for _, c := range resp.Cookies() {
		if c.Name == oauthStateCookie {
			browser = c.Value
		}
	}
	if state == "" || browser == "" {
		t.Fatalf("%s redirect missing state/browser cookie: state=%q browser=%q location=%q", path, state, browser, location)
	}
	return state, browser, location
}

func callback(t *testing.T, gw *goldenWorld, path, state, browser string) (*http.Response, []byte) {
	t.Helper()
	u := gw.core.URL + path + "?" + url.Values{"state": {state}, "code": {"oauth-code"}}.Encode()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	if browser != "" {
		req.Header.Set("Cookie", oauthStateCookie+"="+browser)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := []byte{}
	if resp.Body != nil {
		buf := make([]byte, 4096)
		n, _ := resp.Body.Read(buf)
		body = buf[:n]
	}
	return resp, body
}

func testTokenEndpoint(t *testing.T, extra string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"fake-id-token"` + extra + `}`))
	}))
}

func TestOIDCLoginRequiresProvisionedOwnerAndValidState(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	tokenSrv := testTokenEndpoint(t, "")
	defer tokenSrv.Close()
	h.Cfg.GoogleTokenURL = tokenSrv.URL

	// Configured Owner can log in and the first verified subject binds.
	h.OIDC = fakeOIDCVerifier{verify: func(_ context.Context, _, nonce string) (security.OIDCIdentity, error) {
		if nonce == "" {
			t.Fatal("missing nonce")
		}
		return security.OIDCIdentity{Subject: "owner-sub-1", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ := startOAuth(t, gw, "/auth/google/login", "")
	resp, _ := callback(t, gw, "/auth/google/callback", state, browser)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("owner callback status = %d, want 302", resp.StatusCode)
	}
	var sessionCookie string
	for _, c := range resp.Cookies() {
		if c.Name == webauth.CookieName {
			sessionCookie = c.Value
		}
	}
	if sessionCookie == "" {
		t.Fatal("owner callback set no session cookie")
	}
	sess, err := h.Sessions.Validate(ctx, sessionCookie)
	if err != nil || sess.Tenant != DemoTenantID || sess.Principal != h.Cfg.OwnerEmail {
		t.Fatalf("session = %+v, %v", sess, err)
	}
	var boundSub string
	if err := h.Pool.QueryRow(ctx, `SELECT google_sub FROM chase_memberships WHERE tenant_id=$1 AND principal=$2`,
		DemoTenantID, h.Cfg.OwnerEmail).Scan(&boundSub); err != nil || boundSub != "owner-sub-1" {
		t.Fatalf("membership google_sub = %q, err=%v", boundSub, err)
	}

	// Replayed state is rejected.
	if resp, _ := callback(t, gw, "/auth/google/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("replayed callback status = %d, want 403", resp.StatusCode)
	}

	// Unregistered verified Google account is rejected.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "attacker-sub", Email: "attacker@example.test", EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/auth/google/login", "")
	if resp, _ := callback(t, gw, "/auth/google/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unknown account status = %d, want 403", resp.StatusCode)
	}

	// Wrong subject for the Owner email is rejected.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "wrong-sub", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/auth/google/login", "")
	if resp, _ := callback(t, gw, "/auth/google/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong subject status = %d, want 403", resp.StatusCode)
	}

	// Missing browser cookie, tampered state, and expired state are rejected.
	state, _, _ = startOAuth(t, gw, "/auth/google/login", "")
	if resp, _ := callback(t, gw, "/auth/google/callback", state, ""); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing browser binding status = %d, want 403", resp.StatusCode)
	}
	state, browser, _ = startOAuth(t, gw, "/auth/google/login", "")
	if resp, _ := callback(t, gw, "/auth/google/callback", state+"x", browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tampered state status = %d, want 403", resp.StatusCode)
	}
	state, browser, _ = startOAuth(t, gw, "/auth/google/login", "")
	if _, err := h.Pool.Exec(ctx, `UPDATE chase_oauth_states SET expires_at = now() - interval '1 second' WHERE state_hash = $1`,
		store.HashOAuthToken(state)); err != nil {
		t.Fatal(err)
	}
	if resp, _ := callback(t, gw, "/auth/google/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired state status = %d, want 403", resp.StatusCode)
	}
}

func TestGmailOAuthOwnerBindingAndDisconnect(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	tokenSrv := testTokenEndpoint(t, `,"refresh_token":"refresh-1"`)
	defer tokenSrv.Close()
	h.Cfg.GoogleTokenURL = tokenSrv.URL
	sess, err := h.CreateSession(ctx, DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong mailbox identity must be rejected and write nothing.
	// (SeedDemo pre-registers the client-role connection; the attempt
	// must not change the row set.)
	var baseline int
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_connections WHERE tenant_id=$1`, DemoTenantID).Scan(&baseline)
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "other-sub", Email: "other@example.test", EmailVerified: true}, nil
	}}
	state, browser, _ := startOAuth(t, gw, "/gmail/connect", sess)
	if resp, _ := callback(t, gw, "/gmail/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong mailbox status = %d, want 403", resp.StatusCode)
	}
	var cnt int
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_connections WHERE tenant_id=$1`, DemoTenantID).Scan(&cnt)
	if cnt != baseline {
		t.Fatalf("wrong mailbox wrote %d connection rows (baseline %d)", cnt, baseline)
	}

	// The Owner mailbox requires a bound Google subject; email equality alone
	// is insufficient.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "owner-sub-1", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/gmail/connect", sess)
	if resp, _ := callback(t, gw, "/gmail/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unbound-subject gmail callback status = %d, want 403", resp.StatusCode)
	}
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(ctx, `UPDATE chase_memberships SET google_sub='owner-sub-1' WHERE tenant_id=$1 AND principal=$2`,
			DemoTenantID, h.Cfg.OwnerEmail)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Mismatched subject with the same Owner email is rejected.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "different-sub", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/gmail/connect", sess)
	if resp, _ := callback(t, gw, "/gmail/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mismatched-subject gmail callback status = %d, want 403", resp.StatusCode)
	}
	// A Google revocation endpoint is invoked on disconnect without exposing the
	// token in audit evidence.
	var revokedToken string
	revokeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		revokedToken = r.Form.Get("token")
		w.WriteHeader(http.StatusOK)
	}))
	defer revokeSrv.Close()
	h.Cfg.GoogleRevokeURL = revokeSrv.URL
	// The Owner mailbox succeeds when the stable subject matches.
	h.OIDC = fakeOIDCVerifier{verify: func(context.Context, string, string) (security.OIDCIdentity, error) {
		return security.OIDCIdentity{Subject: "owner-sub-1", Email: h.Cfg.OwnerEmail, EmailVerified: true}, nil
	}}
	state, browser, _ = startOAuth(t, gw, "/gmail/connect", sess)
	if resp, _ := callback(t, gw, "/gmail/callback", state, browser); resp.StatusCode != http.StatusFound {
		t.Fatalf("owner gmail callback status = %d, want 302", resp.StatusCode)
	}
	var status, mailbox, ct string
	if err := h.Pool.QueryRow(ctx, `SELECT status, mailbox_email, encrypted_refresh_token FROM chase_gmail_connections WHERE tenant_id=$1 AND mailbox_role='receiver'`,
		DemoTenantID).Scan(&status, &mailbox, &ct); err != nil {
		t.Fatal(err)
	}
	if status != "connected" || mailbox != h.Cfg.OwnerEmail || ct == "" {
		t.Fatalf("connection status=%q mailbox=%q ciphertext_empty=%v", status, mailbox, ct == "")
	}

	// Replaying the OAuth state is rejected.
	if resp, _ := callback(t, gw, "/gmail/callback", state, browser); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("replayed gmail state status = %d, want 403", resp.StatusCode)
	}

	// Disconnect requires CSRF and revokes the connection without exposing tokens.
	csrf := csrfForToken(t, gw, sess)
	req, _ := http.NewRequest(http.MethodPost, gw.core.URL+"/gmail/disconnect", strings.NewReader(`{}`))
	req.Header.Set("Cookie", webauth.CookieName+"="+sess)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Chase-CSRF", csrf)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("disconnect status = %d", resp.StatusCode)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT status, encrypted_refresh_token FROM chase_gmail_connections WHERE tenant_id=$1 AND mailbox_role='receiver'`,
		DemoTenantID).Scan(&status, &ct); err != nil {
		t.Fatal(err)
	}
	if status != "revoked" || ct != "" {
		t.Fatalf("after disconnect status=%q ciphertext_empty=%v", status, ct == "")
	}
	if revokedToken != "refresh-1" {
		t.Fatalf("Google revocation endpoint did not receive the refresh token, got %q", revokedToken)
	}
	var revokeAudit string
	if err := h.Pool.QueryRow(ctx, `SELECT detail->>'google_revocation' FROM chase_audit_records
WHERE tenant_id=$1 AND action='gmail.revoked' ORDER BY created_at DESC LIMIT 1`, DemoTenantID).Scan(&revokeAudit); err != nil {
		t.Fatal(err)
	}
	if revokeAudit != "succeeded" {
		t.Fatalf("google revocation audit = %q", revokeAudit)
	}
}

func csrfForToken(t *testing.T, gw *goldenWorld, token string) string {
	t.Helper()
	var csrf string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT values->>'csrf' FROM chase_sessions WHERE token_hash=$1`,
		store.HashOAuthToken(token)).Scan(&csrf); err != nil {
		t.Fatal(err)
	}
	if csrf == "" {
		t.Fatal("session has no csrf token")
	}
	return csrf
}

func TestCSRFOriginAndLogoutPOST(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	sess, err := h.CreateSession(context.Background(), DemoTenantID, h.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	csrf := csrfForToken(t, gw, sess)
	post := func(path, csrfHeader, origin string) int {
		req, _ := http.NewRequest(http.MethodPost, gw.core.URL+path, strings.NewReader(`{"invoice_id":"`+DemoInvoiceID+`","request_id":"req-auth-csrf"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", webauth.CookieName+"="+sess)
		if csrfHeader != "" {
			req.Header.Set("X-Chase-CSRF", csrfHeader)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("/api/run-agent", "", gw.core.URL); code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", code)
	}
	if code := post("/api/run-agent", csrf, "http://evil.example"); code != http.StatusForbidden {
		t.Fatalf("wrong Origin status = %d, want 403", code)
	}
	if code := post("/api/run-agent", csrf, gw.core.URL); code != http.StatusOK {
		t.Fatalf("valid CSRF/Origin status = %d, want 200", code)
	}
	// Logout is POST-only and CSRF-protected.
	getReq, _ := http.NewRequest(http.MethodGet, gw.core.URL+"/auth/logout", nil)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /auth/logout status = %d, want 405", getResp.StatusCode)
	}
	if code := post("/auth/logout", "", ""); code != http.StatusForbidden {
		t.Fatalf("logout without CSRF status = %d, want 403", code)
	}
	req, _ := http.NewRequest(http.MethodPost, gw.core.URL+"/auth/logout", nil)
	req.Header.Set("Cookie", webauth.CookieName+"="+sess)
	req.Header.Set("X-Chase-CSRF", csrf)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("CSRF-protected logout status = %d, want 302", resp.StatusCode)
	}
	if _, err := h.Sessions.Validate(context.Background(), sess); err == nil {
		t.Fatal("session survived logout")
	}
}

// Behind a TLS-terminating proxy (Fly) the app sees plain HTTP while
// the browser Origin is https. The allowed origin must come from the
// configured public redirect origin (or the forwarded proto), never
// from r.TLS alone — otherwise every authenticated POST fails live.
func TestCSRFOriginBehindTLSProxy(t *testing.T) {
	post := func(t *testing.T, gw *goldenWorld, sess, csrf, origin string, headers map[string]string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, gw.core.URL+"/api/run-agent", strings.NewReader(`{"invoice_id":"`+DemoInvoiceID+`","request_id":"req-auth-proxy"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", webauth.CookieName+"="+sess)
		req.Header.Set("X-Chase-CSRF", csrf)
		req.Header.Set("Origin", origin)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// Configured public origin (live shape: https redirect URLs,
	// plain-HTTP app behind the proxy).
	gw := newGoldenWorldWithConfig(t, func(c *Config) {
		c.OIDCRedirectURL = "https://chase-core.fly.dev/auth/google/callback"
		c.GmailRedirectURL = "https://chase-core.fly.dev/gmail/callback"
	})
	sess, err := gw.host.CreateSession(context.Background(), DemoTenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	csrf := csrfForToken(t, gw, sess)
	if code := post(t, gw, sess, csrf, "https://chase-core.fly.dev", nil); code != http.StatusOK {
		t.Fatalf("proxy-shaped request with configured origin status = %d, want 200", code)
	}
	if code := post(t, gw, sess, csrf, "https://evil.example", nil); code != http.StatusForbidden {
		t.Fatalf("wrong https origin status = %d, want 403", code)
	}

	// No configured redirect origin: forwarded proto decides scheme.
	gw2 := newGoldenWorld(t)
	sess2, err := gw2.host.CreateSession(context.Background(), DemoTenantID, gw2.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	csrf2 := csrfForToken(t, gw2, sess2)
	httpsOrigin := "https://" + strings.TrimPrefix(gw2.core.URL, "http://")
	if code := post(t, gw2, sess2, csrf2, httpsOrigin, map[string]string{"Fly-Forwarded-Proto": "https"}); code != http.StatusOK {
		t.Fatalf("forwarded-proto https origin status = %d, want 200", code)
	}
	if code := post(t, gw2, sess2, csrf2, httpsOrigin, nil); code != http.StatusForbidden {
		t.Fatalf("https origin without proxy signal status = %d, want 403", code)
	}
}
