package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

func randomState() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (h *Host) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/google/login", h.handleGoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", h.handleGoogleCallback)
	mux.HandleFunc("GET /auth/logout", h.handleLogout)
	mux.HandleFunc("GET /gmail/connect", h.handleGmailConnect)
	mux.HandleFunc("GET /gmail/callback", h.handleGmailCallback)
}

func (h *Host) putState(st oauthState) (string, error) {
	raw, err := randomState()
	if err != nil {
		return "", err
	}
	if st.ExpiresAt.IsZero() {
		st.ExpiresAt = time.Now().UTC().Add(10 * time.Minute)
	}
	h.oauthMu.Lock()
	h.oauthStates[raw] = st
	h.oauthMu.Unlock()
	return raw, nil
}

func (h *Host) takeState(raw string) (oauthState, bool) {
	h.oauthMu.Lock()
	defer h.oauthMu.Unlock()
	st, ok := h.oauthStates[raw]
	if ok {
		delete(h.oauthStates, raw)
	}
	if !ok || time.Now().UTC().After(st.ExpiresAt) {
		return oauthState{}, false
	}
	return st, true
}

func (h *Host) handleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	if h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Google OIDC is not configured"))
		return
	}
	state, err := h.putState(oauthState{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	q := url.Values{
		"client_id":     {h.Cfg.GoogleClientID},
		"redirect_uri":  {h.Cfg.OIDCRedirectURL},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"access_type":   {"online"},
	}
	http.Redirect(w, r, h.Cfg.GoogleAuthURL+"?"+q.Encode(), http.StatusFound)
}

func (h *Host) exchangeCode(ctx context.Context, code, redirect string) (map[string]any, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {h.Cfg.GoogleClientID},
		"client_secret": {h.Cfg.GoogleClientSecret},
		"redirect_uri":  {redirect},
		"grant_type":    {"authorization_code"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.Cfg.GoogleTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Google token exchange failed: HTTP %d", resp.StatusCode)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Host) verifyGoogleIDToken(ctx context.Context, idToken string) (email string, err error) {
	if idToken == "" {
		return "", fmt.Errorf("missing id_token")
	}
	u := h.Cfg.GoogleTokenInfoURL + "?" + url.Values{"id_token": {idToken}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Google tokeninfo failed: HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Aud           string `json:"aud"`
		Email         string `json:"email"`
		EmailVerified string `json:"email_verified"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	if doc.Aud != h.Cfg.GoogleClientID {
		return "", fmt.Errorf("Google id_token audience mismatch")
	}
	if doc.Email == "" || (doc.EmailVerified != "true" && doc.EmailVerified != "1") {
		return "", fmt.Errorf("Google id_token email not verified")
	}
	return doc.Email, nil
}

func (h *Host) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.takeState(r.URL.Query().Get("state")); !ok {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid OAuth state"))
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing OAuth code"))
		return
	}
	tok, err := h.exchangeCode(r.Context(), code, h.Cfg.OIDCRedirectURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	idToken, _ := tok["id_token"].(string)
	email, err := h.verifyGoogleIDToken(r.Context(), idToken)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	// The demo has one pre-provisioned tenant; Google identity maps to its Owner membership.
	_, raw, err := h.Sessions.Create(r.Context(), webauth.SessionIn{
		Principal: email, Tenant: h.Cfg.TenantID, Values: map[string]string{"email": email}, TTL: 24 * time.Hour,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	webauth.SetCookie(w, raw)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Host) handleLogout(w http.ResponseWriter, r *http.Request) {
	if token, err := webauth.FromRequest(r); err == nil {
		_ = h.Sessions.Revoke(r.Context(), token)
	}
	webauth.SetCookie(w, "")
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Host) handleGmailConnect(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, webauth.ErrInvalidSession)
		return
	}
	if h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" || h.Vault == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Gmail OAuth is not configured (Google OAuth credentials and CHASE_GMAIL_KEY required)"))
		return
	}
	state, err := h.putState(oauthState{Tenant: sess.Tenant, Principal: sess.Principal})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	q := url.Values{
		"client_id":     {h.Cfg.GoogleClientID},
		"redirect_uri":  {h.Cfg.GmailRedirectURL},
		"response_type": {"code"},
		"scope":         {"https://www.googleapis.com/auth/gmail.readonly https://www.googleapis.com/auth/gmail.send"},
		"state":         {state},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
	}
	http.Redirect(w, r, h.Cfg.GoogleAuthURL+"?"+q.Encode(), http.StatusFound)
}

func (h *Host) handleGmailCallback(w http.ResponseWriter, r *http.Request) {
	st, ok := h.takeState(r.URL.Query().Get("state"))
	if !ok || st.Tenant == "" || st.Principal == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid Gmail OAuth state"))
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing OAuth code"))
		return
	}
	tok, err := h.exchangeCode(r.Context(), code, h.Cfg.GmailRedirectURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	refresh, _ := tok["refresh_token"].(string)
	if refresh == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Google did not return a refresh_token; revoke and reconnect Gmail"))
		return
	}
	if h.Vault == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Gmail vault not configured"))
		return
	}
	ct, version, err := h.Vault.Encrypt([]byte(refresh))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.InTenantTx(r.Context(), h.Pool, st.Tenant, func(db store.DB) error {
		return store.UpsertGmailConnection(r.Context(), db, st.Tenant, st.Principal,
			security.EncodeCiphertext(ct), version, "connected")
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

// CreateSession is a test/composition helper for pre-provisioned demo sessions.
func (h *Host) CreateSession(ctx context.Context, tenant, principal string, ttl time.Duration) (string, error) {
	_, token, err := h.Sessions.Create(ctx, webauth.SessionIn{
		Tenant: tenant, Principal: principal, Values: map[string]string{"email": principal}, TTL: ttl,
	})
	return token, err
}
