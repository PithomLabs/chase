package ownerapproval

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/security"
)

func makeKey(t *testing.T) (*ecdsa.PrivateKey, OwnerKey) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]byte, 32)
	y := make([]byte, 32)
	priv.PublicKey.X.FillBytes(x)
	priv.PublicKey.Y.FillBytes(y)
	jwk := `{"kty":"EC","crv":"P-256","x":"` + base64.RawURLEncoding.EncodeToString(x) +
		`","y":"` + base64.RawURLEncoding.EncodeToString(y) + `"}`
	key, err := ParseOwnerKeyJWK(jwk, "owner@example.test", "owner-sub", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return priv, key
}

func makePlan(t *testing.T, now time.Time) Plan {
	t.Helper()
	p := Plan{
		Version: 1, Profile: "live", IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		Targets:           []Target{{Service: "core", Kind: "fly-app", Name: "chase-core"}},
		Operations:        []string{"provision", "migrate", "secrets", "deploy", "seed"},
		Migrations:        []string{"000003", "000004"},
		SecretKeys:        map[string][]string{"core": {"CHASE_DATABASE_URL"}},
		SeedActions:       []string{"source-commit:testcommit", "evidence-manifest-sha256:abc", "verify-box-docs"},
		PublicConfig:      map[string]string{"CHASE_GMAIL_SEND_MODE": "resend", "CHASE_DELIVERY_FROM": "CHASE <onboarding@resend.dev>", "RESEND_FROM": "CHASE <onboarding@resend.dev>"},
		ConfigFingerprint: "fingerprint",
	}
	p, err := p.WithDigest()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func signedApproval(t *testing.T, now time.Time, p Plan, priv *ecdsa.PrivateKey, key OwnerKey, scope []string, expiry time.Time) Approval {
	t.Helper()
	a := Approval{
		Version: 1, PlanDigest: p.Digest, Profile: "live",
		OwnerEmail: "owner@example.test", OwnerSubject: "owner-sub", KeyID: key.KeyID,
		Scope: scope, ExpiresAt: expiry, Nonce: "nonce-1", IssuedAt: now,
	}
	sig, err := SignMessageRaw(priv, a.Payload().Message())
	if err != nil {
		t.Fatal(err)
	}
	a.Signature = sig
	return a
}

func TestPlanBoundSignedApprovalSingleUseAndExpiry(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	priv, key := makeKey(t)
	if err := SaveOwnerKey(dir, key); err != nil {
		t.Fatal(err)
	}
	p := makePlan(t, now)
	saved, err := SavePlan(dir, p)
	if err != nil {
		t.Fatal(err)
	}
	a := signedApproval(t, now, saved, priv, key, saved.Operations, now.Add(30*time.Minute))
	if err := SaveApproval(dir, a); err != nil {
		t.Fatal(err)
	}
	if err := VerifyApproval(dir, saved, a, "provision", now); err != nil {
		t.Fatalf("valid approval rejected: %v", err)
	}
	if err := ConsumeApproval(dir, saved, a, "provision", now); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if err := ConsumeApproval(dir, saved, a, "provision", now); err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("replayed operation accepted: %v", err)
	}
	if _, _, err := RequireApprovedOperation(dir, saved, "migrate", now); err != nil {
		t.Fatalf("second operation in same approved batch should work: %v", err)
	}
	if _, _, err := RequireApprovedOperation(dir, saved, "migrate", now); err == nil {
		t.Fatal("replayed migrate accepted")
	}
	// Wrong operation outside scope.
	if err := VerifyApproval(dir, saved, a, "unrelated-op", now); err == nil {
		t.Fatal("out-of-scope operation accepted")
	}
	// Expiry.
	if err := VerifyApproval(dir, saved, a, "deploy", now.Add(31*time.Minute)); err == nil {
		t.Fatal("expired approval accepted")
	}
	// Changed plan (different target/config fingerprint) invalidates approval.
	changed := saved
	changed.ConfigFingerprint = "different"
	changed, _ = changed.WithDigest()
	if err := VerifyApproval(dir, changed, a, "deploy", now); err == nil {
		t.Fatal("approval accepted for changed plan")
	}
	if err := VerifyPlanUnchanged(saved, changed); err == nil {
		t.Fatal("plan drift accepted")
	}
	// Tampered signature rejected.
	tampered := a
	tampered.Signature = base64.RawURLEncoding.EncodeToString(make([]byte, 64))
	if err := VerifyApproval(dir, saved, tampered, "deploy", now); err == nil {
		t.Fatal("tampered signature accepted")
	}
	// Agent-written approval file without Owner signature rejected.
	unsigned := a
	unsigned.Signature = ""
	_ = SaveApproval(dir, unsigned)
	if err := VerifyApproval(dir, saved, unsigned, "secrets", now); err == nil {
		t.Fatal("unsigned approval accepted")
	}
}

type testOIDC struct{}

func (testOIDC) Verify(context.Context, string, string) (security.OIDCIdentity, error) {
	return security.OIDCIdentity{Subject: "owner-sub", Email: "owner@example.test", EmailVerified: true}, nil
}

func TestApprovalServerOIDCBrowserKeyFlow(t *testing.T) {
	now := time.Now().UTC()
	stateDir := t.TempDir()
	plan := makePlan(t, now)
	plan.ExpiresAt = now.Add(time.Hour)
	plan, err := plan.WithDigest()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SavePlan(stateDir, plan); err != nil {
		t.Fatal(err)
	}
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "fake-code" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"fake-id-token"}`))
	}))
	defer tokenSrv.Close()
	srv, err := NewApprovalServer(ServerConfig{
		StateDir: stateDir, Plan: plan, OwnerEmail: "owner@example.test", OwnerSubject: "owner-sub",
		ClientID: "client", ClientSecret: "secret", AuthURL: "https://accounts.example.test/auth",
		TokenURL: tokenSrv.URL, RedirectURL: "http://127.0.0.1/callback", Verifier: testOIDC{},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Login redirect -> state/browser cookie.
	resp, err := client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	state := loc.Query().Get("state")
	var browserCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "chase_approval_oauth" {
			browserCookie = c
		}
	}
	if state == "" || browserCookie == nil {
		t.Fatal("missing login state/cookie")
	}
	// Callback with browser cookie.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/auth/callback?state="+url.QueryEscape(state)+"&code=fake-code", nil)
	req.AddCookie(browserCookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d", resp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "chase_owner_approval" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("missing approval session cookie")
	}
	// Approval page gives nonce/message.
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(page), plan.Digest) {
		t.Fatalf("approval page status=%d html=%s", resp.StatusCode, page)
	}
	for _, want := range []string{
		"Public sender configuration (exact values bound by this digest)",
		"CHASE_GMAIL_SEND_MODE=resend",
		"CHASE_DELIVERY_FROM=CHASE &lt;onboarding@resend.dev&gt;",
		"Source and evidence bindings",
		"source-commit:testcommit",
		"<h2>Seed actions</h2>",
		"verify-box-docs",
	} {
		if !strings.Contains(string(page), want) {
			t.Fatalf("approval page missing %q\n%s", want, page)
		}
	}
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/plan", nil)
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var planResp struct {
		ApprovalMessage string `json:"approval_message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&planResp)
	resp.Body.Close()
	if planResp.ApprovalMessage == "" {
		t.Fatal("empty approval message")
	}
	// Register browser-held public key.
	priv, key := makeKey(t)
	jwk := `{"kty":"EC","crv":"P-256","x":"` + key.X + `","y":"` + key.Y + `"}`
	body, _ := json.Marshal(map[string]json.RawMessage{"jwk": json.RawMessage(jwk)})
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/register-key", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("register key status = %d", resp.StatusCode)
	}
	// Sign exact message and approve.
	sig, err := SignMessageRaw(priv, planResp.ApprovalMessage)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]string{"signature": sig})
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/approve", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawResp, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", resp.StatusCode, rawResp)
	}
	approval, err := LoadApproval(stateDir, plan.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyApproval(stateDir, plan, approval, "provision", now); err != nil {
		t.Fatalf("server approval invalid: %v", err)
	}
	if err := VerifyApproval(stateDir, plan, approval, "deploy", now.Add(2*time.Hour)); err == nil {
		t.Fatal("approval accepted after expiry")
	}
}

func TestPrivateKeyJWKAndSymlinkRejected(t *testing.T) {
	_, key := makeKey(t)
	privJwk := `{"kty":"EC","crv":"P-256","x":"` + key.X + `","y":"` + key.Y + `","d":"secret"}`
	if _, err := ParseOwnerKeyJWK(privJwk, "owner@example.test", "sub", time.Now()); err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("private JWK accepted: %v", err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "live-plan.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPlan(dir); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink plan accepted: %v", err)
	}
}

func newCallbackServer(t *testing.T, nowFn func() time.Time) *httptest.Server {
	t.Helper()
	plan := makePlan(t, time.Now().UTC())
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "fake-code" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"fake-id-token"}`))
	}))
	t.Cleanup(tokenSrv.Close)
	srv, err := NewApprovalServer(ServerConfig{
		StateDir: t.TempDir(), Plan: plan, OwnerEmail: "owner@example.test", OwnerSubject: "owner-sub",
		ClientID: "client", ClientSecret: "secret", AuthURL: "https://accounts.example.test/auth",
		TokenURL: tokenSrv.URL, RedirectURL: "http://localhost:8099/auth/callback", Verifier: testOIDC{},
		Now: nowFn,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func loginStateAndCookie(t *testing.T, client *http.Client, base string) (string, *http.Cookie) {
	t.Helper()
	resp, err := client.Get(base + "/login")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	state := loc.Query().Get("state")
	var browserCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "chase_approval_oauth" {
			browserCookie = c
		}
	}
	if state == "" || browserCookie == nil {
		t.Fatal("missing login state/cookie")
	}
	return state, browserCookie
}

func callbackAttempt(t *testing.T, client *http.Client, base, state string, cookie *http.Cookie) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, base+"/auth/callback?state="+url.QueryEscape(state)+"&code=fake-code", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func assertCallbackRecovery(t *testing.T, resp *http.Response, body string) {
	t.Helper()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("callback status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `href="/login"`) {
		t.Fatalf("callback rejection body has no fresh-login recovery link: %s", body)
	}
	cleared := false
	for _, c := range resp.Cookies() {
		if c.Name == "chase_approval_oauth" && c.Value == "" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("stale approval OAuth cookie not cleared: %v", resp.Cookies())
	}
}

func captureCallbackLogs(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	fn()
	return buf.String()
}

func TestApprovalCallbackUnknownStateAfterRestartRecovers(t *testing.T) {
	nowFn := func() time.Time { return time.Now().UTC() }
	tsA := newCallbackServer(t, nowFn)
	tsB := newCallbackServer(t, nowFn) // fresh instance == server restarted mid-flow
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	state, cookie := loginStateAndCookie(t, client, tsA.URL)
	var resp *http.Response
	var body string
	logs := captureCallbackLogs(t, func() {
		resp, body = callbackAttempt(t, client, tsB.URL, state, cookie)
	})
	assertCallbackRecovery(t, resp, body)
	if !strings.Contains(logs, "reason=unknown_state") {
		t.Fatalf("logs missing unknown_state reason: %q", logs)
	}
	if strings.Contains(logs, state) || strings.Contains(logs, cookie.Value) {
		t.Fatalf("logs leaked state/browser values: %q", logs)
	}
}

func TestApprovalCallbackBrowserMismatchRecovers(t *testing.T) {
	ts := newCallbackServer(t, func() time.Time { return time.Now().UTC() })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	state, _ := loginStateAndCookie(t, client, ts.URL)
	wrong := &http.Cookie{Name: "chase_approval_oauth", Value: "wrong-browser-value"}
	var resp *http.Response
	var body string
	logs := captureCallbackLogs(t, func() {
		resp, body = callbackAttempt(t, client, ts.URL, state, wrong)
	})
	assertCallbackRecovery(t, resp, body)
	if !strings.Contains(logs, "reason=browser_mismatch") {
		t.Fatalf("logs missing browser_mismatch reason: %q", logs)
	}
}

func TestApprovalCallbackExpiredRecovers(t *testing.T) {
	now := time.Now().UTC()
	ts := newCallbackServer(t, func() time.Time { return now })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	state, cookie := loginStateAndCookie(t, client, ts.URL)
	now = now.Add(11 * time.Minute) // past the 10-minute login-state TTL
	var resp *http.Response
	var body string
	logs := captureCallbackLogs(t, func() {
		resp, body = callbackAttempt(t, client, ts.URL, state, cookie)
	})
	assertCallbackRecovery(t, resp, body)
	if !strings.Contains(logs, "reason=expired") {
		t.Fatalf("logs missing expired reason: %q", logs)
	}
}

func TestApprovalCallbackReplayRejected(t *testing.T) {
	ts := newCallbackServer(t, func() time.Time { return time.Now().UTC() })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	state, cookie := loginStateAndCookie(t, client, ts.URL)
	resp, _ := callbackAttempt(t, client, ts.URL, state, cookie)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("first callback status = %d, want 302", resp.StatusCode)
	}
	resp, body := callbackAttempt(t, client, ts.URL, state, cookie)
	assertCallbackRecovery(t, resp, body)
}

func TestApprovalCallbackMissingCookieRecovers(t *testing.T) {
	ts := newCallbackServer(t, func() time.Time { return time.Now().UTC() })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	state, _ := loginStateAndCookie(t, client, ts.URL)
	resp, body := callbackAttempt(t, client, ts.URL, state, nil)
	assertCallbackRecovery(t, resp, body)
	if !strings.Contains(body, "missing approval OAuth state") {
		t.Fatalf("body missing missing-state message: %s", body)
	}
}

func TestPlanExpiryFixedDate(t *testing.T) {
	want := time.Date(2027, time.February, 28, 23, 59, 59, 0, time.UTC)
	if got := PlanExpiry(); !got.Equal(want) {
		t.Fatalf("PlanExpiry() = %v, want %v", got, want)
	}
}
