package ownerapproval

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pithomlabs/chase/internal/safeio"
	"github.com/pithomlabs/chase/internal/security"
)

type ServerConfig struct {
	StateDir      string
	Plan          Plan
	OwnerEmail    string
	OwnerSubject  string
	ClientID      string
	ClientSecret  string
	AuthURL       string
	TokenURL      string
	RedirectURL   string
	Verifier      security.OIDCVerifier
	Now           func() time.Time
	HTTPClient    *http.Client
	SessionCookie string
}

type approvalSession struct {
	Email     string
	Subject   string
	ExpiresAt time.Time
	Nonce     string
	NonceUsed bool
}

const (
	oauthStateCookie = "chase_approval_oauth"
	loginStateTTL    = 10 * time.Minute
)

type loginState struct {
	Browser   string
	Nonce     string
	Verifier  string
	Redirect  string
	ExpiresAt time.Time
}

type ApprovalServer struct {
	cfg      ServerConfig
	mu       sync.Mutex
	sessions map[string]*approvalSession
	logins   map[string]*loginState
}

func NewApprovalServer(cfg ServerConfig) (*ApprovalServer, error) {
	if cfg.StateDir == "" || cfg.OwnerEmail == "" {
		return nil, fmt.Errorf("state dir and Owner email required")
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	if cfg.SessionCookie == "" {
		cfg.SessionCookie = "chase_owner_approval"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("redirect rejected for OIDC endpoints")
		}}
	}
	if cfg.Plan.Digest == "" {
		return nil, fmt.Errorf("deployment plan required")
	}
	return &ApprovalServer{cfg: cfg, sessions: map[string]*approvalSession{}, logins: map[string]*loginState{}}, nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *ApprovalServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /login", s.handleLogin)
	mux.HandleFunc("GET /auth/callback", s.handleCallback)
	mux.HandleFunc("GET /api/plan", s.handlePlanAPI)
	mux.HandleFunc("POST /api/register-key", s.handleRegisterKey)
	mux.HandleFunc("POST /api/approve", s.handleApprove)
	mux.HandleFunc("GET /static/approve.js", s.handleJS)
	return mux
}

func (s *ApprovalServer) sessionFromRequest(r *http.Request) *approvalSession {
	c, err := r.Cookie(s.cfg.SessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.sessions[c.Value]
	if sess == nil || !s.cfg.Now().Before(sess.ExpiresAt) {
		return nil
	}
	cp := *sess
	return &cp
}

func (s *ApprovalServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFromRequest(r)
	if sess == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><body><h1>CHASE Owner Approval</h1><p>Sign in with the authorized Owner Google account to review the CHASE deployment plan.</p><a href="/login">Sign in with Google</a></body></html>`)
		return
	}
	nonce, err := randomHex(16)
	if err != nil {
		http.Error(w, "approval nonce generation failed", http.StatusInternalServerError)
		return
	}
	cookie, _ := r.Cookie(s.cfg.SessionCookie)
	s.mu.Lock()
	if live := s.sessions[cookie.Value]; live != nil {
		live.Nonce = nonce
		live.NonceUsed = false
	}
	s.mu.Unlock()
	payload := ApprovalPayload{
		PlanDigest: s.cfg.Plan.Digest, Profile: s.cfg.Plan.Profile,
		OwnerEmail: sess.Email, Scope: s.cfg.Plan.Operations,
		ExpiresAt: s.cfg.Plan.ExpiresAt, Nonce: nonce,
	}
	msg := payload.Message()
	var ops strings.Builder
	for _, op := range s.cfg.Plan.Operations {
		fmt.Fprintf(&ops, "<li>%s</li>", html.EscapeString(op))
	}
	var targets strings.Builder
	for _, t := range s.cfg.Plan.Targets {
		fmt.Fprintf(&targets, "<li>%s (%s): %s</li>", html.EscapeString(t.Service), html.EscapeString(t.Kind), html.EscapeString(t.Name))
	}
	var migrations strings.Builder
	for _, m := range s.cfg.Plan.Migrations {
		fmt.Fprintf(&migrations, "<li>%s</li>", html.EscapeString(m))
	}
	// Partition SeedActions: deployment bindings (source/evidence)
	// are displayed under their own heading; anything else is a
	// functional seed action.
	var bindings, seedActions strings.Builder
	for _, a := range s.cfg.Plan.SeedActions {
		if strings.HasPrefix(a, "source-commit:") || strings.HasPrefix(a, "source-tree:") ||
			strings.HasPrefix(a, "execution-plan-sha256:") || strings.HasPrefix(a, "evidence-manifest") {
			fmt.Fprintf(&bindings, "<li>%s</li>", html.EscapeString(a))
		} else {
			fmt.Fprintf(&seedActions, "<li>%s</li>", html.EscapeString(a))
		}
	}
	pubKeys := make([]string, 0, len(s.cfg.Plan.PublicConfig))
	for k := range s.cfg.Plan.PublicConfig {
		pubKeys = append(pubKeys, k)
	}
	sort.Strings(pubKeys)
	var publicConfig strings.Builder
	for _, k := range pubKeys {
		fmt.Fprintf(&publicConfig, "<li><code>%s=%s</code></li>", html.EscapeString(k), html.EscapeString(s.cfg.Plan.PublicConfig[k]))
	}
	secretKeys := make([]string, 0)
	for svc, keys := range s.cfg.Plan.SecretKeys {
		for _, k := range keys {
			secretKeys = append(secretKeys, svc+":"+k)
		}
	}
	sort.Strings(secretKeys)
	var secrets strings.Builder
	for _, k := range secretKeys {
		fmt.Fprintf(&secrets, "<li>%s</li>", html.EscapeString(k))
	}
	page := `<!doctype html><html><head><meta charset="utf-8"><title>CHASE Owner Approval</title><style>body{font-family:system-ui;max-width:720px;margin:32px auto;padding:0 16px}code,pre{background:#f2f5f8;padding:4px 6px;border-radius:4px;word-break:break-all}button{padding:10px 16px;margin:8px 8px 8px 0}pre{white-space:pre-wrap}</style></head><body>` +
		`<h1>CHASE Deployment Approval</h1>` +
		`<p>Signed in as <strong>` + html.EscapeString(sess.Email) + `</strong>. Review the exact plan below. Approval is cryptographically bound to the plan digest, targets, operations, migrations, secret key names, public sender configuration, source/evidence bindings, and expiry. Secret values are never part of the plan.</p>` +
		`<p>Plan digest: <code id="plan-digest">` + html.EscapeString(s.cfg.Plan.Digest) + `</code></p>` +
		`<p>Issued: <code>` + html.EscapeString(s.cfg.Plan.IssuedAt.Format(time.RFC3339)) + `</code> · Expires: <code>` + html.EscapeString(s.cfg.Plan.ExpiresAt.Format(time.RFC3339)) + `</code></p>` +
		`<p>Manifest fingerprint: <code>` + html.EscapeString(s.cfg.Plan.ConfigFingerprint) + `</code></p>` +
		`<h2>Targets</h2><ul>` + targets.String() + `</ul>` +
		`<h2>Operations</h2><ul>` + ops.String() + `</ul>` +
		`<h2>Migrations</h2><ul>` + migrations.String() + `</ul>` +
		`<h2>Public sender configuration (exact values bound by this digest)</h2><ul>` + publicConfig.String() + `</ul>` +
		`<h2>Source and evidence bindings</h2><ul>` + bindings.String() + `</ul>` +
		seedActionsSection(seedActions.String()) +
		`<h2>Secret key names (values are never shown)</h2><ul>` + secrets.String() + `</ul>` +
		`<h2>Payload to sign</h2><pre id="approval-message">` + html.EscapeString(msg) + `</pre>` +
		`<button id="register-key" type="button">1. Register Owner approval key</button>` +
		`<button id="approve" type="button" disabled>2. Approve this exact plan</button>` +
		`<p id="status"></p><script src="/static/approve.js" defer></script></body></html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'")
	_, _ = io.WriteString(w, page)
}

// seedActionsSection renders the functional seed-actions heading
// only when non-binding seed entries exist (current plans carry
// bindings only).
func seedActionsSection(items string) string {
	if items == "" {
		return ""
	}
	return `<h2>Seed actions</h2><ul>` + items + `</ul>`
}

func (s *ApprovalServer) handleJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	_, _ = io.WriteString(w, `let ownerPrivateKey = null;
function b64u(buf) { const bytes = new Uint8Array(buf); let s=''; for (const b of bytes) s += String.fromCharCode(b); return btoa(s).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,''); }
const statusEl = document.getElementById('status');
const registerBtn = document.getElementById('register-key');
const approveBtn = document.getElementById('approve');
registerBtn.onclick = async () => {
  try {
    const pair = await crypto.subtle.generateKey({name:'ECDSA', namedCurve:'P-256'}, false, ['sign','verify']);
    ownerPrivateKey = pair.privateKey;
    const jwk = await crypto.subtle.exportKey('jwk', pair.publicKey);
    const res = await fetch('/api/register-key', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({jwk})});
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'key registration failed');
    statusEl.textContent = 'Owner approval key registered (' + data.key_id + ').';
    approveBtn.disabled = false;
  } catch (e) { statusEl.textContent = 'Error: ' + e.message; }
};
approveBtn.onclick = async () => {
  try {
    if (!ownerPrivateKey) throw new Error('register key first');
    const msg = document.getElementById('approval-message').textContent;
    const sigBuf = await crypto.subtle.sign({name:'ECDSA', hash:'SHA-256'}, ownerPrivateKey, new TextEncoder().encode(msg));
    const res = await fetch('/api/approve', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({signature:b64u(sigBuf)})});
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'approval failed');
    statusEl.textContent = 'Approved. Plan digest ' + data.plan_digest;
    approveBtn.disabled = true;
  } catch (e) { statusEl.textContent = 'Error: ' + e.message; }
};`)
}

func (s *ApprovalServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Verifier == nil || s.cfg.ClientID == "" || s.cfg.AuthURL == "" || s.cfg.TokenURL == "" || s.cfg.RedirectURL == "" {
		http.Error(w, "OIDC approval login is not configured", http.StatusServiceUnavailable)
		return
	}
	state, err := randomHex(24)
	if err != nil {
		http.Error(w, "state error", http.StatusInternalServerError)
		return
	}
	browser, err := randomHex(24)
	if err != nil {
		http.Error(w, "state error", http.StatusInternalServerError)
		return
	}
	nonce, err := randomHex(24)
	if err != nil {
		http.Error(w, "state error", http.StatusInternalServerError)
		return
	}
	verifier, err := security.PKCEVerifier()
	if err != nil {
		http.Error(w, "PKCE error", http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.logins[state] = &loginState{
		Browser: browser, Nonce: nonce, Verifier: verifier,
		Redirect: s.cfg.RedirectURL, ExpiresAt: s.cfg.Now().Add(loginStateTTL),
	}
	// prune very old states
	for k, v := range s.logins {
		if !s.cfg.Now().Before(v.ExpiresAt) {
			delete(s.logins, k)
		}
	}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: browser, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(loginStateTTL.Seconds())})
	q := url.Values{
		"client_id": {s.cfg.ClientID}, "redirect_uri": {s.cfg.RedirectURL},
		"response_type": {"code"}, "scope": {"openid email profile"},
		"state": {state}, "nonce": {nonce},
		"code_challenge": {security.PKCEChallenge(verifier)}, "code_challenge_method": {"S256"},
		"access_type": {"online"},
	}
	http.Redirect(w, r, s.cfg.AuthURL+"?"+q.Encode(), http.StatusFound)
}

func (s *ApprovalServer) handleCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	browserCookie, err := r.Cookie(oauthStateCookie)
	if state == "" || err != nil || browserCookie.Value == "" {
		s.rejectCallback(w, "missing")
		return
	}
	s.mu.Lock()
	st := s.logins[state]
	delete(s.logins, state)
	s.mu.Unlock()
	reason := ""
	switch {
	case st == nil:
		reason = "unknown_state"
	case subtle.ConstantTimeCompare([]byte(st.Browser), []byte(browserCookie.Value)) != 1:
		reason = "browser_mismatch"
	case !s.cfg.Now().Before(st.ExpiresAt):
		reason = "expired"
	}
	if reason != "" {
		s.rejectCallback(w, reason)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: "", Path: "/", MaxAge: -1})
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing OAuth code", http.StatusBadRequest)
		return
	}
	form := url.Values{
		"code": {code}, "client_id": {s.cfg.ClientID}, "client_secret": {s.cfg.ClientSecret},
		"redirect_uri": {st.Redirect}, "grant_type": {"authorization_code"}, "code_verifier": {st.Verifier},
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		http.Error(w, "token exchange unavailable", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		http.Error(w, "Google token exchange failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		http.Error(w, "Google token exchange rejected", http.StatusForbidden)
		return
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil || tok.IDToken == "" {
		http.Error(w, "Google token response malformed", http.StatusForbidden)
		return
	}
	id, err := s.cfg.Verifier.Verify(r.Context(), tok.IDToken, st.Nonce)
	if err != nil || !id.EmailVerified {
		http.Error(w, "Google identity rejected", http.StatusForbidden)
		return
	}
	if id.Email != s.cfg.OwnerEmail || (s.cfg.OwnerSubject != "" && id.Subject != s.cfg.OwnerSubject) {
		http.Error(w, "not the authorized CHASE Owner", http.StatusForbidden)
		return
	}
	token, err := randomHex(24)
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.sessions[token] = &approvalSession{Email: id.Email, Subject: id.Subject, ExpiresAt: s.cfg.Now().Add(time.Hour)}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: s.cfg.SessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 3600})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *ApprovalServer) rejectCallback(w http.ResponseWriter, reason string) {
	log.Printf("ownerapproval: approval OAuth callback rejected reason=%s", reason)
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	title, detail := callbackRejectionText(reason)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	_, _ = io.WriteString(w, `<!doctype html><html><head><meta charset="utf-8"><title>CHASE Owner Approval</title></head><body>`+
		`<h1>CHASE Owner Approval</h1><p>`+html.EscapeString(title)+`</p><p>`+html.EscapeString(detail)+`</p>`+
		`<p><a href="/login">Sign in again</a></p>`+
		`<p>Start from http://localhost:8099/ — not 127.0.0.1 — so the sign-in cookie matches the OAuth callback, finish within 10 minutes, and do not reuse or refresh this callback URL.</p>`+
		`</body></html>`)
}

func callbackRejectionText(reason string) (string, string) {
	switch reason {
	case "missing":
		return "missing approval OAuth state", "This sign-in did not carry its browser cookie. It was probably started on a different loopback host (127.0.0.1 instead of localhost). Sign in again from http://localhost:8099/."
	case "browser_mismatch":
		return "invalid or expired approval OAuth state", "This sign-in belongs to a different browser session, usually because signing in was started on 127.0.0.1 while the OAuth callback returned to localhost (or vice versa). Sign in again from http://localhost:8099/."
	case "expired":
		return "invalid or expired approval OAuth state", "This sign-in expired after 10 minutes. Sign in again and finish the Google step promptly."
	default:
		return "invalid or expired approval OAuth state", "This sign-in is unknown to this server instance. It may have been issued before a server restart or already used. Sign in again for a fresh one; do not refresh this callback URL."
	}
}

func (s *ApprovalServer) handlePlanAPI(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFromRequest(r)
	if sess == nil {
		writeJSONError(w, http.StatusUnauthorized, "Owner login required")
		return
	}
	cookie, _ := r.Cookie(s.cfg.SessionCookie)
	s.mu.Lock()
	nonce := ""
	if live := s.sessions[cookie.Value]; live != nil {
		nonce = live.Nonce
	}
	s.mu.Unlock()
	payload := ApprovalPayload{PlanDigest: s.cfg.Plan.Digest, Profile: s.cfg.Plan.Profile, OwnerEmail: sess.Email,
		Scope: s.cfg.Plan.Operations, ExpiresAt: s.cfg.Plan.ExpiresAt, Nonce: nonce}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"plan": s.cfg.Plan, "approval_message": payload.Message(),
	})
}

func (s *ApprovalServer) handleRegisterKey(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFromRequest(r)
	if sess == nil {
		writeJSONError(w, http.StatusUnauthorized, "Owner login required")
		return
	}
	var in struct {
		JWK json.RawMessage `json:"jwk"`
	}
	if err := decodeStrict(r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid key registration request")
		return
	}
	key, err := ParseOwnerKeyJWK(string(in.JWK), sess.Email, sess.Subject, s.cfg.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := SaveOwnerKey(s.cfg.StateDir, key); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Owner key storage failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"key_id": key.KeyID})
}

func (s *ApprovalServer) handleApprove(w http.ResponseWriter, r *http.Request) {
	sess := s.sessionFromRequest(r)
	if sess == nil {
		writeJSONError(w, http.StatusUnauthorized, "Owner login required")
		return
	}
	cookie, _ := r.Cookie(s.cfg.SessionCookie)
	var in struct {
		Signature string `json:"signature"`
	}
	if err := decodeStrict(r, &in); err != nil || strings.TrimSpace(in.Signature) == "" {
		writeJSONError(w, http.StatusBadRequest, "signature required")
		return
	}
	s.mu.Lock()
	live := s.sessions[cookie.Value]
	if live == nil || live.Nonce == "" || live.NonceUsed {
		s.mu.Unlock()
		writeJSONError(w, http.StatusConflict, "approval challenge missing or already used")
		return
	}
	nonce := live.Nonce
	s.mu.Unlock()
	key, err := LoadOwnerKey(s.cfg.StateDir)
	if err != nil {
		writeJSONError(w, http.StatusConflict, "Owner approval key is not registered")
		return
	}
	if key.OwnerEmail != sess.Email || (key.OwnerSubject != "" && key.OwnerSubject != sess.Subject) {
		writeJSONError(w, http.StatusForbidden, "Owner key does not match session")
		return
	}
	approval := Approval{
		Version: ApprovalVersion, PlanDigest: s.cfg.Plan.Digest, Profile: s.cfg.Plan.Profile,
		OwnerEmail: sess.Email, OwnerSubject: sess.Subject, KeyID: key.KeyID,
		Scope:     append([]string(nil), s.cfg.Plan.Operations...),
		ExpiresAt: s.cfg.Plan.ExpiresAt, Nonce: nonce, IssuedAt: s.cfg.Now().UTC(),
		Signature: in.Signature,
	}
	pub, err := key.PublicKey()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Owner key invalid")
		return
	}
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Signature, "="))
	if err != nil || !VerifyRawP256Signature(pub, []byte(approval.Payload().Message()), sig) {
		writeJSONError(w, http.StatusForbidden, "Owner signature verification failed")
		return
	}
	if err := VerifyApproval(s.cfg.StateDir, s.cfg.Plan, approval, s.cfg.Plan.Operations[0], s.cfg.Now()); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	if err := SaveApproval(s.cfg.StateDir, approval); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "approval storage failed")
		return
	}
	s.mu.Lock()
	if live != nil {
		live.NonceUsed = true
	}
	s.mu.Unlock()
	// Append-only non-secret approval audit.
	audit := fmt.Sprintf("%s approved plan %s operations=%s expires=%s\n",
		s.cfg.Now().UTC().Format(time.RFC3339), s.cfg.Plan.Digest,
		strings.Join(s.cfg.Plan.Operations, ","), s.cfg.Plan.ExpiresAt.Format(time.RFC3339))
	if err := safeio.EnsureDir(s.cfg.StateDir, 0o700); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "audit storage failed")
		return
	}
	f, err := safeio.OpenAppend(filepath.Join(s.cfg.StateDir, "approval-audit.log"), 0o600)
	if err == nil {
		_, _ = f.WriteString(audit)
		_ = f.Close()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "approved", "plan_digest": s.cfg.Plan.Digest})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func decodeStrict(r *http.Request, out any) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return fmt.Errorf("empty body")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing data")
	}
	return nil
}
