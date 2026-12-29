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

const (
	oauthStateCookie = "chase_oauth_state"
	oauthStateTTL    = 10 * time.Minute
)

func randomSecretHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (h *Host) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/google/login", h.handleGoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", h.handleGoogleCallback)
	mux.HandleFunc("POST /auth/logout", h.handleLogout)
	mux.HandleFunc("GET /gmail/connect", h.handleGmailConnect)
	mux.HandleFunc("GET /gmail/callback", h.handleGmailCallback)
	mux.HandleFunc("POST /gmail/disconnect", h.handleGmailDisconnect)
}

func setOAuthCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookie, Value: value, Path: "/",
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
}

func oauthCookie(r *http.Request) string {
	c, err := r.Cookie(oauthStateCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (h *Host) ownerMembership(ctx context.Context, tenant, principal string) (store.Membership, error) {
	var m store.Membership
	if err := store.InTenantReadTx(ctx, h.Pool, tenant, func(db store.DB) error {
		var err error
		m, err = store.GetMembership(ctx, db, tenant, principal)
		return err
	}); err != nil {
		return store.Membership{}, err
	}
	if m.Role != "owner" {
		return store.Membership{}, fmt.Errorf("membership is not owner")
	}
	return m, nil
}

func (h *Host) handleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	if h.OIDC == nil || h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Google OIDC is not configured"))
		return
	}
	state, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	browser, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	nonce, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	verifier, err := security.PKCEVerifier()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rec := store.OAuthStateRecord{
		StateHash: store.HashOAuthToken(state), Kind: "oidc",
		BrowserHash: store.HashOAuthToken(browser), Nonce: nonce,
		CodeVerifier: verifier, RedirectURI: h.Cfg.OIDCRedirectURL,
		ExpiresAt: time.Now().UTC().Add(oauthStateTTL),
	}
	if err := store.SaveOAuthState(r.Context(), h.Pool, rec); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setOAuthCookie(w, browser, int(oauthStateTTL.Seconds()))
	q := url.Values{
		"client_id":             {h.Cfg.GoogleClientID},
		"redirect_uri":          {h.Cfg.OIDCRedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {security.PKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"access_type":           {"online"},
	}
	http.Redirect(w, r, h.Cfg.GoogleAuthURL+"?"+q.Encode(), http.StatusFound)
}

func (h *Host) exchangeCode(ctx context.Context, code, redirectURI, verifier string) (map[string]any, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {h.Cfg.GoogleClientID},
		"client_secret": {h.Cfg.GoogleClientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}
	if verifier != "" {
		form.Set("code_verifier", verifier)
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

func (h *Host) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if h.OIDC == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Google OIDC is not configured"))
		return
	}
	state := r.URL.Query().Get("state")
	browser := oauthCookie(r)
	if state == "" || browser == "" {
		writeErr(w, http.StatusForbidden, fmt.Errorf("missing OAuth state"))
		return
	}
	st, err := store.ConsumeOAuthState(r.Context(), h.Pool, state, browser, "oidc")
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	setOAuthCookie(w, "", -1)
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing OAuth code"))
		return
	}
	tok, err := h.exchangeCode(r.Context(), code, st.RedirectURI, st.CodeVerifier)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	idToken, _ := tok["id_token"].(string)
	id, err := h.OIDC.Verify(r.Context(), idToken, st.Nonce)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	tenant := h.Cfg.TenantID
	if tenant == "" {
		tenant = DemoTenantID
	}
	if h.Cfg.OwnerGoogleSub != "" && h.Cfg.OwnerGoogleSub != id.Subject {
		writeErr(w, http.StatusForbidden, fmt.Errorf("Google subject does not match the authorized Owner"))
		return
	}
	var membership store.Membership
	if err := store.InTenantReadTx(r.Context(), h.Pool, tenant, func(db store.DB) error {
		m, merr := store.GetMembership(r.Context(), db, tenant, id.Email)
		if merr != nil {
			return merr
		}
		if m.Role != "owner" {
			return fmt.Errorf("membership is not owner")
		}
		if m.GoogleSub != "" && m.GoogleSub != id.Subject {
			return fmt.Errorf("Google subject does not match the provisioned Owner")
		}
		membership = m
		return nil
	}); err != nil {
		writeErr(w, http.StatusForbidden, fmt.Errorf("unregistered or unauthorized Google account"))
		return
	}
	if membership.GoogleSub == "" {
		if err := store.InTenantTx(r.Context(), h.Pool, tenant, func(db store.DB) error {
			_, err := store.BindMembershipGoogleSub(r.Context(), db, tenant, membership.Principal, id.Subject)
			return err
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	csrf, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	_, raw, err := h.Sessions.Create(r.Context(), webauth.SessionIn{
		Principal: id.Email, Tenant: tenant,
		Values: map[string]string{"email": id.Email, "google_sub": id.Subject, "csrf": csrf},
		TTL:    24 * time.Hour,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	webauth.SetCookie(w, raw)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Host) handleLogout(w http.ResponseWriter, r *http.Request) {
	// CSRF/Origin checked by registerCSRF when this route is wrapped; authorisation
	// is the live session plus its membership.
	sess, err := h.session(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, webauth.ErrInvalidSession)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	token, _ := webauth.FromRequest(r)
	if token != "" {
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
	if _, err := h.ownerMembership(r.Context(), sess.Tenant, sess.Principal); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	if h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" || h.Vault == nil || h.OIDC == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Gmail OAuth is not configured (Google OAuth credentials, OIDC verifier, and CHASE_GMAIL_KEY required)"))
		return
	}
	state, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	browser, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	nonce, err := randomSecretHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	verifier, err := security.PKCEVerifier()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.SaveOAuthState(r.Context(), h.Pool, store.OAuthStateRecord{
		StateHash: store.HashOAuthToken(state), Kind: "gmail",
		TenantID: sess.Tenant, Principal: sess.Principal,
		BrowserHash: store.HashOAuthToken(browser), Nonce: nonce,
		CodeVerifier: verifier, RedirectURI: h.Cfg.GmailRedirectURL,
		ExpiresAt: time.Now().UTC().Add(oauthStateTTL),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setOAuthCookie(w, browser, int(oauthStateTTL.Seconds()))
	scope := "openid email https://www.googleapis.com/auth/gmail.readonly"
	// Customer sends no longer use Gmail (EmailDelivery/Resend), but
	// the corpus fixture sender still generates demo correspondence
	// from Owner-controlled accounts in local and resend modes.
	if h.Cfg.GmailSendMode == "local" || h.Cfg.GmailSendMode == "resend" {
		scope += " https://www.googleapis.com/auth/gmail.send"
	}
	q := url.Values{
		"client_id":             {h.Cfg.GoogleClientID},
		"redirect_uri":          {h.Cfg.GmailRedirectURL},
		"response_type":         {"code"},
		"scope":                 {scope},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {security.PKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	http.Redirect(w, r, h.Cfg.GoogleAuthURL+"?"+q.Encode(), http.StatusFound)
}

func (h *Host) handleGmailCallback(w http.ResponseWriter, r *http.Request) {
	if h.OIDC == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Google OIDC verifier is not configured"))
		return
	}
	state := r.URL.Query().Get("state")
	browser := oauthCookie(r)
	if state == "" || browser == "" {
		writeErr(w, http.StatusForbidden, fmt.Errorf("missing Gmail OAuth state"))
		return
	}
	st, err := store.ConsumeOAuthState(r.Context(), h.Pool, state, browser, "gmail")
	if err != nil || st.TenantID == "" || st.Principal == "" {
		writeErr(w, http.StatusForbidden, fmt.Errorf("invalid or replayed Gmail OAuth state"))
		return
	}
	setOAuthCookie(w, "", -1)
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing OAuth code"))
		return
	}
	tok, err := h.exchangeCode(r.Context(), code, st.RedirectURI, st.CodeVerifier)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	idToken, _ := tok["id_token"].(string)
	id, err := h.OIDC.Verify(r.Context(), idToken, st.Nonce)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	// The Gmail mailbox must be the authorized Owner's mailbox.
	if err := store.InTenantReadTx(r.Context(), h.Pool, st.TenantID, func(db store.DB) error {
		m, merr := store.GetMembership(r.Context(), db, st.TenantID, st.Principal)
		if merr != nil || m.Role != "owner" {
			return fmt.Errorf("owner membership not valid")
		}
		if m.Principal != id.Email {
			return fmt.Errorf("connected Gmail mailbox does not match the authorized Owner")
		}
		if m.GoogleSub == "" {
			return fmt.Errorf("Owner Google subject is not bound; sign in with Google OIDC before connecting Gmail")
		}
		if m.GoogleSub != id.Subject {
			return fmt.Errorf("connected Google subject does not match the authorized Owner")
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusForbidden, err)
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
	if err := store.InTenantTx(r.Context(), h.Pool, st.TenantID, func(db store.DB) error {
		if err := store.UpsertGmailConnection(r.Context(), db, st.TenantID, st.Principal,
			security.EncodeCiphertext(ct), version, "connected"); err != nil {
			return err
		}
		if err := store.AddAudit(r.Context(), db, st.TenantID, st.Principal, "gmail.connected", st.TenantID,
			map[string]any{"mailbox": id.Email, "subject": id.Subject}); err != nil {
			return err
		}
		_, err := db.Exec(r.Context(), `UPDATE chase_gmail_connections
SET google_sub = $1, mailbox_email = $2, revoked_at = NULL WHERE tenant_id = $3 AND mailbox_role = 'receiver'`,
			id.Subject, id.Email, st.TenantID)
		return err
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Host) handleGmailDisconnect(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	revocation := "not_attempted"
	var encrypted, keyVersion string
	if err := store.InTenantReadTx(r.Context(), h.Pool, sess.Tenant, func(db store.DB) error {
		var gerr error
		encrypted, keyVersion, gerr = store.GetGmailRefreshCiphertext(r.Context(), db, sess.Tenant)
		return gerr
	}); err == nil && encrypted != "" && h.Vault != nil {
		if ct, derr := security.DecodeCiphertext(encrypted); derr == nil {
			if plain, terr := h.Vault.Decrypt(ct, keyVersion); terr == nil {
				revokeCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
				revokeErr := h.revokeGoogleToken(revokeCtx, string(plain))
				cancel()
				for i := range plain {
					plain[i] = 0
				}
				if revokeErr == nil {
					revocation = "succeeded"
				} else {
					revocation = "failed"
				}
			} else {
				revocation = "decrypt_failed"
			}
		} else {
			revocation = "decode_failed"
		}
	}
	if err := store.InTenantTx(r.Context(), h.Pool, sess.Tenant, func(db store.DB) error {
		_, err := db.Exec(r.Context(), `UPDATE chase_gmail_connections
SET encrypted_refresh_token = '', status = 'revoked', revoked_at = now(),
    token_version = token_version + 1, updated_at = now()
WHERE tenant_id = $1 AND mailbox_role = 'receiver'`, sess.Tenant)
		if err != nil {
			return err
		}
		return store.AddAudit(r.Context(), db, sess.Tenant, sess.Principal, "gmail.revoked", sess.Tenant,
			map[string]any{"google_revocation": revocation})
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked", "google_revocation": revocation})
}

func (h *Host) revokeGoogleToken(ctx context.Context, refreshToken string) error {
	endpoint := strings.TrimSpace(h.Cfg.GoogleRevokeURL)
	if endpoint == "" {
		endpoint = "https://oauth2.googleapis.com/revoke"
	}
	if err := validateGoogleEndpointURL(endpoint, "revoke"); err != nil {
		return err
	}
	form := url.Values{"token": {refreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := boundedNoRedirectClient(10 * time.Second).Do(req)
	if err != nil {
		return fmt.Errorf("Google token revocation failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Google token revocation returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// CreateSession is a test/composition helper for pre-provisioned demo sessions.
func (h *Host) CreateSession(ctx context.Context, tenant, principal string, ttl time.Duration) (string, error) {
	csrf, err := randomSecretHex(24)
	if err != nil {
		return "", err
	}
	_, token, err := h.Sessions.Create(ctx, webauth.SessionIn{
		Tenant: tenant, Principal: principal,
		Values: map[string]string{"email": principal, "csrf": csrf}, TTL: ttl,
	})
	return token, err
}
