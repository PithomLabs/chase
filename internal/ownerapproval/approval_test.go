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
		SeedActions:       []string{"verify-box-docs", "pinecone-upsert"},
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
