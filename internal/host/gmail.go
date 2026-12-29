package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/app"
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

// gmailSyncReader abstracts the Gmail listing/fetch surface used by
// sync (production: HTTPGmailReader; tests: fakes).
type gmailSyncReader interface {
	Get(ctx context.Context, id string) (providers.GmailMessage, error)
	ListRecentDetailed(ctx context.Context, query string, maxTotal int) ([]providers.GmailMessage, []providers.GmailFetchFailure, error)
}

// SyncGmail fetches Gmail messages through Core's Gmail extension and
// stores them as correspondence. This is separate from approved
// customer sending. Listing paginates to completion (bounded cap);
// per-message fetch failures are recorded and retried next sync —
// never silently dropped. Messages are grouped by authoritative
// logical corpus thread when a delivery record exists, otherwise by
// provider thread ID (provider IDs are always preserved verbatim).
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
	return h.syncGmailWithReader(ctx, reader, tenantID)
}

func syncFailureClass(err error) string {
	var pe *providers.ProviderHTTPError
	if errors.As(err, &pe) {
		return fmt.Sprintf("http_%d", pe.Status)
	}
	return "fetch_failed"
}

func (h *Host) syncGmailWithReader(ctx context.Context, reader gmailSyncReader, tenantID string) (int, error) {
	// Phase R: retry previously failed fetches first (by ID).
	var retryIDs []string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		var lerr error
		retryIDs, lerr = store.ListGmailSyncFailureIDs(ctx, db, tenantID, 100)
		return lerr
	}); err != nil {
		return 0, err
	}
	var msgs []providers.GmailMessage
	var failures []providers.GmailFetchFailure
	seen := map[string]bool{}
	for _, id := range retryIDs {
		m, gerr := reader.Get(ctx, id)
		if gerr != nil {
			failures = append(failures, providers.GmailFetchFailure{ID: id, Class: syncFailureClass(gerr)})
			continue
		}
		if !seen[m.ID] {
			seen[m.ID] = true
			msgs = append(msgs, m)
		}
	}
	listed, listedFailures, err := reader.ListRecentDetailed(ctx, "", 500)
	if err != nil {
		return 0, err
	}
	for _, m := range listed {
		if !seen[m.ID] {
			seen[m.ID] = true
			msgs = append(msgs, m)
		}
	}
	failures = append(failures, listedFailures...)

	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		candidates, err := store.ListCaseCandidates(ctx, db, tenantID)
		if err != nil {
			return err
		}
		type threadGroup struct {
			logical string
			msgs    []providers.GmailMessage
			fulls   []store.GmailMessageFull
		}
		groups := map[string]*threadGroup{}
		var groupKeys []string
		for _, m := range msgs {
			threadID := strings.TrimSpace(m.ThreadID)
			if threadID == "" {
				threadID = m.ID
			}
			m.ThreadID = threadID
			logical, seq, hasLogical := store.CorpusLogicalForGmailMessage(ctx, db, tenantID, m.ID)
			key := "provider:" + threadID
			if hasLogical {
				key = "logical:" + logical
			}
			g, ok := groups[key]
			if !ok {
				g = &threadGroup{logical: logical}
				groups[key] = g
				groupKeys = append(groupKeys, key)
			}
			g.msgs = append(g.msgs, m)
			full := store.GmailMessageFull{
				GmailMessageRef: domainGmailRef(m),
				BodyText:        m.Body,
			}
			if hasLogical {
				full.LogicalThreadID = logical
				full.CorpusSeq = seq
			}
			g.fulls = append(g.fulls, full)
		}
		sort.Strings(groupKeys)
		bindings := map[string]*store.GmailThreadBinding{} // provider thread -> binding
		for _, key := range groupKeys {
			g := groups[key]
			providerThreads := map[string]bool{}
			for _, m := range g.msgs {
				providerThreads[m.ThreadID] = true
			}
			var groupBinding *store.GmailThreadBinding
			for pt := range providerThreads {
				b, berr := store.GetGmailThreadBinding(ctx, db, tenantID, pt)
				if berr != nil {
					return berr
				}
				if b != nil {
					bindings[pt] = b
					if groupBinding == nil {
						groupBinding = b
					}
				}
			}
			if groupBinding == nil {
				if cand, ok := h.matchCaseThread(g.msgs, candidates); ok {
					now := time.Now().UTC()
					for pt := range providerThreads {
						b := &store.GmailThreadBinding{
							TenantID: tenantID, ThreadID: pt,
							ClientID: cand.ClientID, InvoiceID: cand.InvoiceID,
							BindingSource: "config", ConfirmedAt: &now,
						}
						if err := store.BindGmailThread(ctx, db, *b); err != nil {
							return err
						}
						bindings[pt] = b
					}
					groupBinding = bindings[firstProviderThread(g.msgs)]
				}
			}
			// Logical siblings inherit the group binding for case
			// association; a provider thread bound to a different
			// case keeps its own binding (per-thread precedence).
			for i := range g.fulls {
				pt := g.msgs[i].ThreadID
				if b := bindings[pt]; b != nil {
					g.fulls[i].ClientID = b.ClientID
					g.fulls[i].InvoiceID = b.InvoiceID
				} else if groupBinding != nil {
					g.fulls[i].ClientID = groupBinding.ClientID
					g.fulls[i].InvoiceID = groupBinding.InvoiceID
				}
			}
		}
		inserted := map[string]bool{}
		for _, key := range groupKeys {
			for _, full := range groups[key].fulls {
				if inserted[full.ID] {
					continue
				}
				inserted[full.ID] = true
				if err := store.InsertGmailMessage(ctx, db, tenantID, full); err != nil {
					return err
				}
				if err := store.ClearGmailSyncFailure(ctx, db, tenantID, full.ID); err != nil {
					return err
				}
			}
		}
		for _, f := range failures {
			if inserted[f.ID] {
				continue
			}
			if err := store.RecordGmailSyncFailure(ctx, db, tenantID, f.ID, f.Class); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(msgs), nil
}

func firstProviderThread(msgs []providers.GmailMessage) string {
	if len(msgs) == 0 {
		return ""
	}
	return msgs[0].ThreadID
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

// legacyReconcilerForSweep builds the read-only legacy Gmail
// reconciler (search only; it cannot send). The OAuth token function
// is attached only when the vault is configured; otherwise searches
// run unauthenticated (local fakes) or fail closed at Google.
func (h *Host) legacyReconcilerForSweep() *providers.LegacyGmailReconciler {
	if h.legacyReconciler != nil {
		return h.legacyReconciler
	}
	base := strings.TrimSpace(h.Cfg.GmailBaseURL)
	if base == "" {
		base = "https://gmail.googleapis.com"
	}
	r := &providers.LegacyGmailReconciler{
		Transport: providers.NewGmailTransport(base, &http.Client{Timeout: 15 * time.Second}),
	}
	if h.Vault != nil {
		r.AccessToken = h.gmailAccessToken
	}
	return r
}

// sweepCancelWorkflow fences a stuck approval workflow so it can
// never repeatedly attempt an ambiguous effect. It returns nil only
// when the runtime positively confirms the fence (cancel applied,
// or the workflow is already terminal — Cancel is idempotent-nil
// there). An empty execRef means the approval never started a
// workflow. Any other failure propagates: callers must not search
// or finalize on an unconfirmed fence.
func (h *Host) sweepCancelWorkflow(ctx context.Context, tenantID, execRef, actionID string) error {
	if strings.TrimSpace(execRef) == "" {
		return nil
	}
	if h.FlowRT == nil {
		return fmt.Errorf("sweep: flow runtime unavailable to fence workflow %s for action %s", execRef, actionID)
	}
	// Exec refs are opaque engine refs ("v1:<hash>"), resolved via
	// the Start-written miniapp_exec_refs row to the workflow's
	// logical key (the durable_workflows id) — never parsed.
	// miniapp_exec_refs is FORCE-RLS tenant-scoped (Studio 000007),
	// so resolution must run inside a tenant-armed transaction;
	// a bare pool query is invisible under the NOBYPASSRLS
	// production role.
	var workflowID string
	err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return db.QueryRow(ctx, `SELECT logical_key FROM miniapp_exec_refs
WHERE exec_ref = $1 AND tenant_id = $2`, execRef, tenantID).Scan(&workflowID)
	})
	if err != nil {
		return fmt.Errorf("sweep: resolve workflow for exec ref %s (action %s): %w", execRef, actionID, err)
	}
	if err := h.FlowRT.Cancel(ctx, tenantID, workflowID, "chase-core-sweep"); err != nil {
		// CAS race: the workflow may have reached a terminal state
		// between Cancel's check and its compare-and-swap. A
		// re-read that confirms terminal is a confirmed fence;
		// anything else propagates (abort + retry next sweep).
		if h.FlowSt != nil {
			if wf, gerr := h.FlowSt.GetWorkflow(ctx, tenantID, workflowID); gerr == nil && wf.Status.Terminal() {
				slog.Info("sweep workflow already terminal", "action_id", actionID, "flow_exec_ref", execRef, "status", string(wf.Status))
				return nil
			}
		}
		slog.Warn("sweep workflow cancel failed", "action_id", actionID, "flow_exec_ref", execRef, "error", err.Error())
		return fmt.Errorf("sweep: fence workflow %s for action %s: %w", execRef, actionID, err)
	}
	slog.Info("sweep workflow canceled", "action_id", actionID, "flow_exec_ref", execRef)
	return nil
}

type sweepActionContext struct {
	provider        string
	effectID        string
	rfc822MessageID string
	status          string
	approvalID      string
	proposalID      string
	execRef         string
	owner           string
	propAction      string
	subject         string
	body            string
	invoiceID       string
	invoiceNumber   string
	invoiceRevision int64
	clientEmail     string
	attemptOutcome  string
	attemptProvID   string
	attemptThreadID string
	attemptDetail   string
}

func loadSweepActionContext(ctx context.Context, db store.DB, tenantID, actionID string) (*sweepActionContext, error) {
	c := &sweepActionContext{}
	var attemptProvID, attemptThreadID, attemptOutcome, attemptDetail *string
	err := db.QueryRow(ctx, `
SELECT x.provider, x.effect_id, x.rfc822_message_id, x.status,
       ap.id, ap.proposal_id, ap.flow_exec_ref, ap.owner,
       p.action, p.subject, p.body, p.invoice_id,
       i.number, i.revision, cl.contact_email,
       a.outcome, a.provider_message_id, a.thread_id, a.detail
FROM chase_external_actions x
JOIN chase_approvals ap ON ap.tenant_id = x.tenant_id AND ap.id = x.approval_id
JOIN chase_proposals p ON p.tenant_id = x.tenant_id AND p.id = ap.proposal_id
JOIN chase_invoices i ON i.tenant_id = x.tenant_id AND i.id = p.invoice_id
JOIN chase_clients cl ON cl.tenant_id = x.tenant_id AND cl.id = i.client_id
LEFT JOIN chase_gmail_send_attempts a ON a.tenant_id = x.tenant_id AND a.action_id = x.id
WHERE x.tenant_id = $1 AND x.id = $2`, tenantID, actionID).Scan(
		&c.provider, &c.effectID, &c.rfc822MessageID, &c.status,
		&c.approvalID, &c.proposalID, &c.execRef, &c.owner,
		&c.propAction, &c.subject, &c.body, &c.invoiceID,
		&c.invoiceNumber, &c.invoiceRevision, &c.clientEmail,
		&attemptOutcome, &attemptProvID, &attemptThreadID, &attemptDetail)
	if err != nil {
		return nil, err
	}
	if attemptOutcome != nil {
		c.attemptOutcome = *attemptOutcome
	}
	if attemptProvID != nil {
		c.attemptProvID = *attemptProvID
	}
	if attemptThreadID != nil {
		c.attemptThreadID = *attemptThreadID
	}
	if attemptDetail != nil {
		c.attemptDetail = *attemptDetail
	}
	return c, nil
}

func (c *sweepActionContext) messageID(actionID string) string {
	if strings.TrimSpace(c.rfc822MessageID) != "" {
		return c.rfc822MessageID
	}
	// Pre-E1 legacy sends derived Message-ID as act_<proposal>@chase.local
	// (the action ID is act_<proposal>).
	return actionID + "@chase.local"
}

func (c *sweepActionContext) sendInput(tenantID, actionID string) app.GmailSendInput {
	return app.GmailSendInput{
		TenantID: tenantID, InvoiceID: c.invoiceID, ProposalID: c.proposalID,
		ApprovalID: c.approvalID, ActionID: actionID,
		Recipient: c.clientEmail, Subject: c.subject, Body: c.body,
		Owner: c.owner, InvoiceNumber: c.invoiceNumber, InvoiceRevision: c.invoiceRevision,
		Action: c.propAction, MessageID: c.messageID(actionID),
		Provider: c.provider,
	}
}

// SweepStaleGmailAttempts is called by the Core recovery job on the
// existing ops River client. Duties, in order:
//  1. Finalize provider_applied attempts (provider reported success,
//     Flow receipt lost) through the shared receipt transaction —
//     never by calling the provider again.
//  2. Promote aged pending actions whose attempt outcome is unknown
//     to UNKNOWN (blocking blind retries).
//  3. Reconcile-search legacy Gmail UNKNOWN effects that have no
//     recorded provider ID (Step 0 shape) via the read-only legacy
//     reconciler; found messages finalize as applied.
//
// Every touched action's workflow is canceled/fenced regardless of
// reconciliation outcome, so no workflow can keep repeatedly
// attempting an ambiguous effect. Actions stay UNKNOWN when
// unresolved; the reconciler keeps retrying on later sweeps.
func (h *Host) SweepStaleGmailAttempts(ctx context.Context, olderThan time.Time) (int, error) {
	tenantID := h.Cfg.TenantID
	if tenantID == "" {
		tenantID = DemoTenantID
	}
	updated := 0

	// Phase 0: expired token consumption cleanup (best-effort;
	// rows are inert after expiry and JTIs are never reused).
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return store.DeleteExpiredTokenConsumptions(ctx, db)
	}); err != nil {
		slog.Warn("expired token consumption cleanup failed", "error", err.Error())
	}

	// Phase 1+2: pending actions with aged attempts.
	var pendingIDs []string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		rows, err := db.Query(ctx, `
SELECT x.id FROM chase_external_actions x
JOIN chase_gmail_send_attempts a ON a.tenant_id = x.tenant_id AND a.action_id = x.id
WHERE x.tenant_id = $1 AND x.status = 'pending'
  AND a.outcome IN ('provider_applied','unknown','initiated') AND a.updated_at < $2
ORDER BY a.updated_at LIMIT 100`, tenantID, olderThan.UTC())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			pendingIDs = append(pendingIDs, id)
		}
		return rows.Err()
	}); err != nil {
		return 0, err
	}
	var sweepErrs []error
	for _, actionID := range pendingIDs {
		n, err := h.sweepPendingAttempt(ctx, tenantID, actionID)
		if err != nil {
			slog.Warn("sweep pending attempt failed", "action_id", actionID, "error", err.Error())
			sweepErrs = append(sweepErrs, err)
			continue
		}
		updated += n
	}

	// Phase 3: legacy Gmail UNKNOWNs without recorded provider IDs.
	var legacyIDs []string
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		rows, err := db.Query(ctx, `
SELECT x.id FROM chase_external_actions x
WHERE x.tenant_id = $1 AND x.provider = 'gmail' AND x.status = 'unknown' AND x.effect_id <> ''
  AND NOT EXISTS (SELECT 1 FROM chase_gmail_send_attempts a
                  WHERE a.tenant_id = x.tenant_id AND a.action_id = x.id AND a.provider_message_id <> '')
ORDER BY x.updated_at LIMIT 100`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			legacyIDs = append(legacyIDs, id)
		}
		return rows.Err()
	}); err != nil {
		return updated, errors.Join(append(sweepErrs, err)...)
	}
	if len(legacyIDs) > 0 {
		reconciler := h.legacyReconcilerForSweep()
		for _, actionID := range legacyIDs {
			n, err := h.sweepLegacyUnknown(ctx, tenantID, actionID, reconciler)
			if err != nil {
				slog.Warn("sweep legacy reconcile failed", "action_id", actionID, "error", err.Error())
				sweepErrs = append(sweepErrs, err)
				continue
			}
			updated += n
		}
	}
	return updated, errors.Join(sweepErrs...)
}

func (h *Host) sweepPendingAttempt(ctx context.Context, tenantID, actionID string) (int, error) {
	var ac *sweepActionContext
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		var err error
		ac, err = loadSweepActionContext(ctx, db, tenantID, actionID)
		return err
	}); err != nil {
		return 0, err
	}
	if ac == nil || ac.status != "pending" {
		return 0, nil
	}
	// Fence first: never finalize or promote on an unconfirmed
	// cancellation; the sweep retries this candidate later.
	if err := h.sweepCancelWorkflow(ctx, tenantID, ac.execRef, actionID); err != nil {
		return 0, err
	}
	if ac.attemptOutcome == "provider_applied" && strings.TrimSpace(ac.attemptProvID) != "" {
		// Finalize through the shared receipt transaction without
		// any new provider call.
		resp := providers.EmailDeliveryResponse{
			Outcome: providers.EmailApplied, Provider: ac.provider,
			ProviderMessageID: ac.attemptProvID, ProviderThreadID: ac.attemptThreadID,
			MessageID: ac.messageID(actionID), EffectID: ac.effectID,
		}
		if resp.EffectID == "" {
			resp.EffectID = ac.effectID
		}
		in := ac.sendInput(tenantID, actionID)
		if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
			return h.Service.RecordEmailResult(ctx, db, in, resp)
		}); err != nil {
			return 0, err
		}
		slog.Info("sweep finalized provider-applied attempt", "action_id", actionID, "provider", ac.provider)
		return 1, nil
	}
	// Aged ambiguous attempt without usable provider evidence:
	// promote to UNKNOWN (preserving IDs) and fence the workflow.
	detail := "provider attempt recorded without completed Flow receipt; outcome requires reconciliation"
	if ac.attemptDetail != "" {
		detail = ac.attemptDetail
	}
	err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		n, err := db.Exec(ctx, `UPDATE chase_external_actions
SET status='unknown', effect_id=$1, evidence=$2, updated_at=now()
WHERE tenant_id=$3 AND id=$4 AND status='pending'`, ac.effectID, detail, tenantID, actionID)
		if err != nil {
			return err
		}
		if n != 1 {
			return nil
		}
		if err := store.UpsertGmailSendAttempt(ctx, db, store.GmailSendAttempt{
			TenantID: tenantID, ActionID: actionID, EffectID: ac.effectID,
			Outcome: "unknown", Detail: detail,
		}); err != nil {
			return err
		}
		var runID string
		_ = db.QueryRow(ctx, `SELECT run_id FROM chase_proposals WHERE tenant_id=$1 AND id=$2`,
			tenantID, ac.proposalID).Scan(&runID)
		if runID != "" {
			if err := store.AddRunEvent(ctx, db, tenantID, runID, domain.StepGmailSend, "blocked", detail); err != nil {
				return err
			}
		}
		return store.AddAudit(ctx, db, tenantID, "chase-core", "gmail.unknown", actionID,
			map[string]any{"detail": detail, "effect_id": ac.effectID, "source": "recovery_sweep"})
	})
	if err != nil {
		return 0, err
	}
	return 1, nil
}

func (h *Host) sweepLegacyUnknown(ctx context.Context, tenantID, actionID string, reconciler *providers.LegacyGmailReconciler) (int, error) {
	var ac *sweepActionContext
	if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		var err error
		ac, err = loadSweepActionContext(ctx, db, tenantID, actionID)
		return err
	}); err != nil {
		return 0, err
	}
	if ac == nil || ac.status != "unknown" {
		return 0, nil
	}
	// Fence first, regardless of outcome: the stuck workflow must
	// never keep attempting the ambiguous effect while the
	// independent reconciler searches. An unconfirmed fence aborts
	// this candidate (no search, no finalize) for the next sweep.
	if err := h.sweepCancelWorkflow(ctx, tenantID, ac.execRef, actionID); err != nil {
		return 0, err
	}
	providerRef, threadID, found, err := reconciler.SearchByMessageID(ctx, tenantID, ac.messageID(actionID))
	if err != nil {
		return 0, err
	}
	via := "message-id search"
	if !found {
		// Gmail rewrites caller-supplied Message-IDs on send, so
		// pre-E1 sends are permanently invisible to rfc822msgid
		// search. Fall back to sent-mail evidence: recipient +
		// subject + exact recorded-body verification (unique
		// match only; see LegacyGmailReconciler).
		var diag string
		providerRef, threadID, found, diag, err = reconciler.SearchSentByRecipientSubject(ctx, tenantID, ac.clientEmail, ac.subject, ac.body)
		if err != nil {
			return 0, err
		}
		via = "sent search"
		if !found {
			slog.Info("sweep legacy sent-search inconclusive", "action_id", actionID, "diagnostics", diag)
		}
	}
	if !found {
		// Inconclusive (including eventual-consistency absence):
		// remains UNKNOWN; a later sweep searches again.
		return 0, nil
	}
	resp := providers.EmailDeliveryResponse{
		Outcome: providers.EmailApplied, Provider: "gmail",
		ProviderMessageID: providerRef, ProviderThreadID: threadID,
		MessageID: ac.messageID(actionID), EffectID: ac.effectID, Reconciled: true,
	}
	in := ac.sendInput(tenantID, actionID)
	if err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return h.Service.RecordEmailResult(ctx, db, in, resp)
	}); err != nil {
		return 0, err
	}
	slog.Info("sweep legacy reconciled unknown send", "action_id", actionID, "provider_message_id", providerRef, "via", via)
	return 1, nil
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
