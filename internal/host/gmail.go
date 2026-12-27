package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

// gmailAccessToken decrypts the Core-held refresh token and exchanges it for a
// short-lived access token. The token never leaves Core or enters a prompt.
func (h *Host) gmailAccessToken(ctx context.Context, tenantID string) (string, error) {
	if h.Vault == nil {
		return "", fmt.Errorf("Gmail vault not configured (set CHASE_GMAIL_KEY and version)")
	}
	if h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" {
		return "", fmt.Errorf("Google OAuth client not configured")
	}
	var encrypted, keyVersion string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		var err error
		encrypted, keyVersion, err = store.GetGmailRefreshCiphertext(ctx, db, tenantID)
		return err
	}); err != nil {
		return "", err
	}
	ct, err := security.DecodeCiphertext(encrypted)
	if err != nil {
		return "", fmt.Errorf("Gmail refresh token decode: %w", err)
	}
	plain, err := h.Vault.Decrypt(ct, keyVersion)
	if err != nil {
		return "", fmt.Errorf("Gmail refresh token decrypt: %w", err)
	}
	defer func() {
		for i := range plain {
			plain[i] = 0
		}
	}()
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {string(plain)},
		"client_id":     {h.Cfg.GoogleClientID},
		"client_secret": {h.Cfg.GoogleClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.Cfg.GoogleTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
			_, err := db.Exec(ctx, `UPDATE chase_gmail_connections SET status='expired', updated_at=now() WHERE tenant_id=$1`, tenantID)
			if err == nil {
				err = store.AddAudit(ctx, db, tenantID, "chase-core", "gmail.token_refresh_failed", tenantID, map[string]any{"status": resp.StatusCode})
			}
			return err
		})
		return "", fmt.Errorf("Gmail token refresh failed (HTTP %d)", resp.StatusCode)
	}
	var doc struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.AccessToken == "" {
		return "", fmt.Errorf("Gmail token refresh returned no access token")
	}
	return doc.AccessToken, nil
}

// SyncGmail fetches bounded Gmail messages through Core's Gmail extension and
// stores them as correspondence. This is separate from approved Gmail sending.
func (h *Host) SyncGmail(ctx context.Context, tenantID string) (int, error) {
	access, err := h.gmailAccessToken(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	reader := &providers.HTTPGmailReader{
		BaseURL: h.Cfg.GmailBaseURL,
		Client:  &http.Client{Timeout: 20 * time.Second},
		Token:   func(context.Context) (string, error) { return access, nil },
	}
	msgs, err := reader.ListRecent(ctx, "", 25)
	if err != nil {
		return 0, err
	}
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		for _, m := range msgs {
			if err := store.InsertGmailMessage(ctx, db, tenantID, store.GmailMessageFull{
				GmailMessageRef: domainGmailRef(m),
				BodyText:        m.Body,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(msgs), nil
}

// domainGmailRef keeps the provider type conversion in one place.
func domainGmailRef(m providers.GmailMessage) (ref domain.GmailMessageRef) {
	ref.ID, ref.ThreadID = m.ID, m.ThreadID
	ref.From, ref.To, ref.Subject = m.From, m.To, m.Subject
	ref.Snippet, ref.ReceivedAt = m.Snippet, m.ReceivedAt
	return ref
}

// recordGmailUnknown persists the ambiguous-send business state and evidence.
// It is invoked by the Gmail provider extension on the real Flow/Effect failure
// path and never receives token material.
func (h *Host) recordGmailUnknown(ctx context.Context, req providers.GmailSendRequest, detail string) {
	if len(detail) > 500 {
		detail = detail[:500]
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = store.InTenantTx(cleanupCtx, h.Pool, req.TenantID, func(db store.DB) error {
		actionID := "act_" + req.ProposalID
		n, err := db.Exec(cleanupCtx, `UPDATE chase_external_actions
SET status = 'unknown', evidence = $1, updated_at = now()
WHERE tenant_id = $2 AND id = $3`, detail, req.TenantID, actionID)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("unknown Gmail action row not found")
		}
		var runID string
		if err := db.QueryRow(cleanupCtx, `SELECT run_id FROM chase_proposals
WHERE tenant_id = $1 AND id = $2`, req.TenantID, req.ProposalID).Scan(&runID); err != nil {
			return err
		}
		if err := store.AddRunEvent(cleanupCtx, db, req.TenantID, runID,
			domain.StepGmailSend, "blocked", detail); err != nil {
			return err
		}
		return store.AddAudit(cleanupCtx, db, req.TenantID, "chase-core",
			"gmail.unknown", actionID, map[string]any{"detail": detail})
	})
}
