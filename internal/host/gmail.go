package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

// gmailAccessToken decrypts the Core-held receiver refresh token and
// exchanges it for a short-lived access token.
func (h *Host) gmailAccessToken(ctx context.Context, tenantID string) (string, error) {
	return h.gmailAccessTokenForRole(ctx, tenantID, store.GmailRoleReceiver)
}

// gmailAccessTokenForRole mints a short-lived access token for one
// mailbox role (receiver or a corpus sender). The token never leaves
// Core or enters a prompt.
func (h *Host) gmailAccessTokenForRole(ctx context.Context, tenantID, role string) (string, error) {
	if h.Vault == nil {
		return "", fmt.Errorf("Gmail vault not configured (set CHASE_GMAIL_KEY and version)")
	}
	if h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" {
		return "", fmt.Errorf("Google OAuth client not configured")
	}
	if err := validateGoogleEndpointURL(h.Cfg.GoogleTokenURL, "token"); err != nil {
		return "", err
	}
	var encrypted, keyVersion string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		var err error
		encrypted, keyVersion, err = store.GetGmailRefreshCiphertextForRole(ctx, db, tenantID, role)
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
	resp, err := boundedNoRedirectClient(15 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
			_, err := db.Exec(ctx, `UPDATE chase_gmail_connections SET status='expired', updated_at=now() WHERE tenant_id=$1 AND mailbox_role=$2`, tenantID, role)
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
		candidates, err := store.ListCaseCandidates(ctx, db, tenantID)
		if err != nil {
			return err
		}
		threads := map[string][]providers.GmailMessage{}
		for _, m := range msgs {
			threadID := strings.TrimSpace(m.ThreadID)
			if threadID == "" {
				threadID = m.ID
			}
			threads[threadID] = append(threads[threadID], m)
		}
		bindings := map[string]*store.GmailThreadBinding{}
		for threadID, threadMsgs := range threads {
			b, berr := store.GetGmailThreadBinding(ctx, db, tenantID, threadID)
			if berr != nil {
				return berr
			}
			if b == nil {
				if cand, ok := h.matchCaseThread(threadMsgs, candidates); ok {
					now := time.Now().UTC()
					b = &store.GmailThreadBinding{
						TenantID: tenantID, ThreadID: threadID,
						ClientID: cand.ClientID, InvoiceID: cand.InvoiceID,
						BindingSource: "config", ConfirmedAt: &now,
					}
					if err := store.BindGmailThread(ctx, db, *b); err != nil {
						return err
					}
				}
			}
			if b != nil {
				bindings[threadID] = b
			}
		}
		for _, m := range msgs {
			threadID := strings.TrimSpace(m.ThreadID)
			if threadID == "" {
				threadID = m.ID
			}
			full := store.GmailMessageFull{
				GmailMessageRef: domainGmailRef(m),
				BodyText:        m.Body,
			}
			if b := bindings[threadID]; b != nil {
				full.ClientID = b.ClientID
				full.InvoiceID = b.InvoiceID
			}
			if err := store.InsertGmailMessage(ctx, db, tenantID, full); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(msgs), nil
}

func (h *Host) clientSenderEmails() []string {
	var out []string
	for _, part := range strings.Split(h.Cfg.ClientSenderEmails, ",") {
		if e := strings.ToLower(strings.TrimSpace(part)); e != "" {
			out = append(out, e)
		}
	}
	return out
}

func messageParticipants(m providers.GmailMessage) []string {
	var out []string
	for _, raw := range []string{m.From, m.To} {
		addrs, err := mail.ParseAddressList(raw)
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if e := strings.ToLower(strings.TrimSpace(a.Address)); e != "" {
				out = append(out, e)
			}
		}
	}
	return out
}

func hasWord(text, word string) bool {
	word = strings.ToLower(strings.TrimSpace(word))
	if word == "" {
		return false
	}
	for _, field := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-'
	}) {
		if field == word {
			return true
		}
	}
	return false
}

func hasNegatedContext(text string) bool {
	lower := strings.ToLower(text)
	// Markers must name invoice exclusion explicitly. Generic phrases
	// like "rather than" appear in legitimate dispute correspondence
	// (benchmark corpus thread1) and must not suppress binding.
	for _, marker := range []string{"unrelated", "do not confuse", "not related", "different invoice", "not invoice"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func (h *Host) matchCaseThread(msgs []providers.GmailMessage, candidates []store.CaseCandidate) (store.CaseCandidate, bool) {
	if len(msgs) == 0 || len(candidates) == 0 {
		return store.CaseCandidate{}, false
	}
	participants := map[string]bool{}
	var subjectText, bodyText strings.Builder
	for _, m := range msgs {
		for _, p := range messageParticipants(m) {
			participants[p] = true
		}
		subjectText.WriteString(strings.ToLower(m.Subject + " "))
		bodyText.WriteString(strings.ToLower(m.Subject + " " + m.Snippet + " " + m.Body + " "))
	}
	allText := bodyText.String()
	if hasNegatedContext(allText) {
		return store.CaseCandidate{}, false
	}
	extra := map[string]bool{}
	for _, e := range h.clientSenderEmails() {
		extra[e] = true
	}
	var best store.CaseCandidate
	bestScore := 0
	tie := false
	for _, c := range candidates {
		contact := strings.ToLower(strings.TrimSpace(c.ContactEmail))
		senderAllowed := contact != "" && participants[contact]
		if !senderAllowed {
			for e := range extra {
				if participants[e] {
					senderAllowed = true
					break
				}
			}
		}
		if !senderAllowed {
			continue
		}
		score := 0
		invoice := strings.ToLower(strings.TrimSpace(c.InvoiceNumber))
		if invoice != "" && (hasWord(subjectText.String(), invoice) || hasWord(allText, invoice)) {
			score += 2
		}
		clientPhrase := strings.ToLower(strings.TrimSpace(c.ClientName))
		if clientPhrase != "" && strings.Contains(allText, clientPhrase) {
			score++
		} else {
			for _, token := range strings.Fields(clientPhrase) {
				if len(token) >= 3 && hasWord(allText, token) {
					score++
					break
				}
			}
		}
		if score == 0 {
			continue
		}
		if score > bestScore {
			best = c
			bestScore = score
			tie = false
		} else if score == bestScore {
			tie = true
		}
	}
	if bestScore == 0 || tie {
		return store.CaseCandidate{}, false
	}
	return best, true
}

// domainGmailRef keeps the provider type conversion in one place.
func domainGmailRef(m providers.GmailMessage) (ref domain.GmailMessageRef) {
	ref.ID, ref.ThreadID = m.ID, m.ThreadID
	ref.From, ref.To, ref.Subject = m.From, m.To, m.Subject
	ref.RFC822MessageID = m.RFC822MessageID
	ref.Snippet, ref.ReceivedAt = m.Snippet, m.ReceivedAt
	return ref
}

func (h *Host) recordDeliveryNotApplied(ctx context.Context, req providers.EmailDeliveryRequest, detail, effectID string) error {
	if len(detail) > 500 {
		detail = detail[:500]
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return store.InTenantTx(cleanupCtx, h.Pool, req.TenantID, func(db store.DB) error {
		actionID := "act_" + req.ProposalID
		n, err := db.Exec(cleanupCtx, `UPDATE chase_external_actions
SET status = 'failed', effect_id = $2, evidence = $1, updated_at = now()
WHERE tenant_id = $3 AND id = $4 AND status = 'pending'`, detail, effectID, req.TenantID, actionID)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("not-applied Gmail action row not found")
		}
		runID, err := gmailProposalRunID(cleanupCtx, db, req.TenantID, req.ProposalID)
		if err != nil {
			return err
		}
		if err := store.UpsertGmailSendAttempt(cleanupCtx, db, store.GmailSendAttempt{
			TenantID: req.TenantID, ActionID: actionID, EffectID: effectID,
			Outcome: "not_applied", Detail: detail,
		}); err != nil {
			return err
		}
		if err := store.AddRunEvent(cleanupCtx, db, req.TenantID, runID,
			domain.StepGmailSend, "blocked", detail); err != nil {
			return err
		}
		return store.AddAudit(cleanupCtx, db, req.TenantID, "chase-core",
			"gmail.not_applied", actionID, map[string]any{"detail": detail, "effect_id": effectID})
	})
}

// recordDeliveryUnknown persists the ambiguous-send business state and evidence.
// It is invoked by the Gmail provider extension or the recovery sweep and
// never receives token material. Persistence failures are returned so the
// caller cannot silently leave an action pending.
func (h *Host) recordDeliveryUnknown(ctx context.Context, req providers.EmailDeliveryRequest, detail, effectID string) error {
	if len(detail) > 500 {
		detail = detail[:500]
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return store.InTenantTx(cleanupCtx, h.Pool, req.TenantID, func(db store.DB) error {
		actionID := "act_" + req.ProposalID
		n, err := db.Exec(cleanupCtx, `UPDATE chase_external_actions
SET status = 'unknown', effect_id = $2, evidence = $1, updated_at = now()
WHERE tenant_id = $3 AND id = $4 AND status IN ('pending','unknown')`, detail, effectID, req.TenantID, actionID)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("unknown Gmail action row not found")
		}
		runID, err := gmailProposalRunID(cleanupCtx, db, req.TenantID, req.ProposalID)
		if err != nil {
			return err
		}
		if err := store.UpsertGmailSendAttempt(cleanupCtx, db, store.GmailSendAttempt{
			TenantID: req.TenantID, ActionID: actionID, EffectID: effectID,
			Outcome: "unknown", Detail: detail,
		}); err != nil {
			return err
		}
		if err := store.AddRunEvent(cleanupCtx, db, req.TenantID, runID,
			domain.StepGmailSend, "blocked", detail); err != nil {
			return err
		}
		return store.AddAudit(cleanupCtx, db, req.TenantID, "chase-core",
			"gmail.unknown", actionID, map[string]any{"detail": detail, "effect_id": effectID})
	})
}

// recordDeliveryProviderApplied records a complete provider success before the
// Flow receipt transaction. If the framework fails after the provider call,
// the action stays pending only until the recovery sweep promotes it to
// UNKNOWN; it never silently looks healthy.
func (h *Host) recordDeliveryProviderApplied(ctx context.Context, req providers.EmailDeliveryRequest, resp providers.EmailDeliveryResponse, effectID string) error {
	if strings.TrimSpace(effectID) == "" || strings.TrimSpace(resp.ProviderMessageID) == "" {
		return fmt.Errorf("emaildelivery: incomplete provider attempt evidence")
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return store.InTenantTx(cleanupCtx, h.Pool, req.TenantID, func(db store.DB) error {
		actionID := "act_" + req.ProposalID
		n, err := db.Exec(cleanupCtx, `UPDATE chase_external_actions
SET effect_id = $1, updated_at = now(),
    rfc822_message_id = CASE WHEN $4 <> '' THEN $4 ELSE rfc822_message_id END
WHERE tenant_id = $2 AND id = $3 AND status IN ('pending','unknown','applied')`,
			effectID, req.TenantID, actionID, resp.MessageID)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("provider-attempt Gmail action row not found")
		}
		return store.UpsertGmailSendAttempt(cleanupCtx, db, store.GmailSendAttempt{
			TenantID: req.TenantID, ActionID: actionID, EffectID: effectID,
			Outcome: "provider_applied", ProviderMessageID: resp.ProviderMessageID,
			ThreadID: resp.ProviderThreadID, Detail: "provider reported applied; awaiting Flow receipt",
		})
	})
}

func gmailProposalRunID(ctx context.Context, q store.Queryer, tenantID, proposalID string) (string, error) {
	var runID string
	if err := q.QueryRow(ctx, `SELECT run_id FROM chase_proposals
WHERE tenant_id = $1 AND id = $2`, tenantID, proposalID).Scan(&runID); err != nil {
		return "", err
	}
	return runID, nil
}

// SweepStaleGmailAttempts is called by the Core recovery job on the existing
// ops River client. A provider attempt recorded longer than olderThan without
// a completed Flow receipt is promoted to UNKNOWN, preserving EffectID and
// blocking blind retries.
func (h *Host) SweepStaleGmailAttempts(ctx context.Context, olderThan time.Time) (int, error) {
	tenantID := h.Cfg.TenantID
	if tenantID == "" {
		tenantID = DemoTenantID
	}
	type stale struct {
		actionID, effectID, detail string
		proposalID                 string
	}
	var candidates []stale
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		rows, err := db.Query(ctx, `
SELECT a.action_id, a.effect_id, a.detail, p.id
FROM chase_gmail_send_attempts a
JOIN chase_external_actions x ON x.tenant_id = a.tenant_id AND x.id = a.action_id
LEFT JOIN chase_proposals p ON p.tenant_id = x.tenant_id AND p.id = substr(x.id, 5)
WHERE a.tenant_id = $1 AND a.outcome IN ('provider_applied','unknown')
  AND a.updated_at < $2 AND x.status = 'pending'
ORDER BY a.updated_at LIMIT 100`, tenantID, olderThan.UTC())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s stale
			var proposalID *string
			if err := rows.Scan(&s.actionID, &s.effectID, &s.detail, &proposalID); err != nil {
				return err
			}
			if proposalID != nil {
				s.proposalID = *proposalID
			}
			candidates = append(candidates, s)
		}
		return rows.Err()
	}); err != nil {
		return 0, err
	}
	updated := 0
	for _, c := range candidates {
		detail := "provider attempt recorded without completed Flow receipt; outcome requires reconciliation"
		if c.detail != "" {
			detail = c.detail
		}
		err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
			n, err := db.Exec(ctx, `UPDATE chase_external_actions
SET status='unknown', effect_id=$1, evidence=$2, updated_at=now()
WHERE tenant_id=$3 AND id=$4 AND status='pending'`, c.effectID, detail, tenantID, c.actionID)
			if err != nil || n != 1 {
				return err
			}
			if err := store.UpsertGmailSendAttempt(ctx, db, store.GmailSendAttempt{
				TenantID: tenantID, ActionID: c.actionID, EffectID: c.effectID,
				Outcome: "unknown", Detail: detail,
			}); err != nil {
				return err
			}
			var runID string
			if c.proposalID != "" {
				_ = db.QueryRow(ctx, `SELECT run_id FROM chase_proposals WHERE tenant_id=$1 AND id=$2`,
					tenantID, c.proposalID).Scan(&runID)
			}
			if runID != "" {
				if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepGmailSend, "blocked", detail); err != nil {
					return err
				}
			}
			return store.AddAudit(ctx, db, tenantID, "chase-core", "gmail.unknown", c.actionID,
				map[string]any{"detail": detail, "effect_id": c.effectID, "source": "recovery_sweep"})
		})
		if err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

func boundedNoRedirectClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("Google endpoint redirects are rejected")
		},
	}
}

// validateGoogleEndpointURL enforces fixed HTTPS Google endpoints outside
// loopback test/demo origins.
func validateGoogleEndpointURL(raw, kind string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("Google %s endpoint invalid", kind)
	}
	rawPath := strings.TrimSpace(raw)
	if strings.Contains(u.Path, "..") || strings.Contains(rawPath, "..") || u.User != nil {
		return fmt.Errorf("Google %s endpoint path rejected", kind)
	}
	host := strings.ToLower(u.Hostname())
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if loopback {
		return nil
	}
	if u.Scheme != "https" {
		return fmt.Errorf("Google %s endpoint must use HTTPS", kind)
	}
	if !strings.HasSuffix(host, ".googleapis.com") && !strings.HasSuffix(host, ".google.com") && host != "accounts.google.com" {
		return fmt.Errorf("Google %s endpoint host is not a trusted Google endpoint", kind)
	}
	return nil
}
