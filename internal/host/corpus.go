package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

// Corpus sender roles. The receiver mailbox keeps mailbox_role
// "receiver" (see store); these three are the controlled demo senders.
const (
	CorpusRoleClient     = "client"
	CorpusRoleDistractor = "distractor"
	CorpusRoleAP         = "ap"
)

// CorpusMessage is one entry of the exact demo corpus manifest. Content
// mirrors docs/demo-corpus-delivery.md verbatim; do not edit subjects or
// bodies without amending that packet in the same change.
type CorpusMessage struct {
	Seq         int    `json:"seq"`
	SenderRole  string `json:"sender_role"`
	ThreadGroup string `json:"thread_group"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
}

// CorpusManifest returns the 14-message demo corpus in packet order:
// Thread 1 (client, 1-6), Thread 2 (distractor, 7-8), Thread 3 (AP,
// 9-10), Thread 4 (client, 11-12), Thread 5 (client, 13-14).
func CorpusManifest() []CorpusMessage {
	return []CorpusMessage{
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
}

// CorpusManifestHash identifies the exact manifest content a delivery
// run was created for; changing any subject/body/sender changes the hash
// and therefore requires a fresh delivery generation.
func CorpusManifestHash() string {
	raw, _ := json.Marshal(CorpusManifest())
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func corpusClientSenderEmails(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if email := strings.ToLower(strings.TrimSpace(strings.Trim(part, "\"'"))); email != "" {
			out = append(out, email)
		}
	}
	return out
}

func validCorpusRole(role string) bool {
	switch role {
	case CorpusRoleClient, CorpusRoleDistractor, CorpusRoleAP:
		return true
	}
	return false
}

// validateSenderIdentity binds a verified Google identity (email +
// subject from the ID token) to a corpus sender role. The client role
// must be in the configured client sender list; distractor/AP identities
// must stay outside it and must not collide with the receiver mailbox
// or another sender role's identity.
func validateSenderIdentity(role, email, subject string, clientSenders []string, receiverEmail string, otherRoleEmails map[string]string) error {
	if !validCorpusRole(role) {
		return fmt.Errorf("invalid corpus sender role %q", role)
	}
	if strings.TrimSpace(subject) == "" {
		return fmt.Errorf("verified Google subject is empty")
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Address != strings.TrimSpace(email) {
		return fmt.Errorf("verified Google email %q is not a plain mailbox", email)
	}
	lower := strings.ToLower(addr.Address)
	inClientList := false
	for _, c := range clientSenders {
		if strings.ToLower(strings.TrimSpace(c)) == lower {
			inClientList = true
		}
	}
	if role == CorpusRoleClient {
		if !inClientList {
			return fmt.Errorf("connected account is not the configured controlled client sender")
		}
	} else if inClientList {
		return fmt.Errorf("distractor/AP sender must not be a configured client sender")
	}
	if receiverEmail != "" && strings.EqualFold(lower, strings.TrimSpace(receiverEmail)) {
		return fmt.Errorf("sender account must differ from the receiver mailbox")
	}
	for otherRole, otherEmail := range otherRoleEmails {
		if otherRole != role && strings.EqualFold(lower, strings.TrimSpace(otherEmail)) {
			return fmt.Errorf("sender account collides with the %s sender identity", otherRole)
		}
	}
	return nil
}

// corpusSenderRedirectURL derives a sender callback URL from the
// configured Gmail receiver callback by swapping the path tail.
func (h *Host) corpusSenderRedirectURL(role string) (string, error) {
	base := strings.TrimSpace(h.Cfg.GmailRedirectURL)
	const tail = "/gmail/callback"
	if !strings.HasSuffix(base, tail) {
		return "", fmt.Errorf("Gmail redirect URL does not end with %s", tail)
	}
	return strings.TrimSuffix(base, tail) + "/gmail/sender/" + role + "/callback", nil
}

func (h *Host) registerCorpusRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /gmail/sender/connect", h.handleSenderConnect)
	mux.HandleFunc("GET /gmail/sender/{role}/callback", h.handleSenderCallback)
	mux.HandleFunc("POST /gmail/sender/disconnect", h.handleSenderDisconnect)
	mux.HandleFunc("POST /api/corpus/send", h.handleCorpusSend)
}

// handleSenderConnect starts OAuth for one controlled corpus sender
// account. The Owner session authorizes initiation; the connected
// identity is whatever Google verifies at callback, bound by role.
func (h *Host) handleSenderConnect(w http.ResponseWriter, r *http.Request) {
	role := strings.TrimSpace(r.URL.Query().Get("role"))
	if !validCorpusRole(role) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid corpus sender role %q", role))
		return
	}
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if h.OIDC == nil || h.Cfg.GoogleClientID == "" || h.Cfg.GoogleClientSecret == "" || h.Vault == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("sender OAuth is not configured"))
		return
	}
	redirectURI, err := h.corpusSenderRedirectURL(role)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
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
		StateHash: store.HashOAuthToken(state), Kind: "gmail_sender",
		BrowserHash: store.HashOAuthToken(browser), Nonce: nonce,
		CodeVerifier: verifier, RedirectURI: redirectURI,
		TenantID: sess.Tenant, Principal: sess.Principal,
		ExpiresAt: time.Now().UTC().Add(oauthStateTTL),
	}
	if err := store.SaveOAuthState(r.Context(), h.Pool, rec); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	setOAuthCookie(w, browser, int(oauthStateTTL.Seconds()))
	q := url.Values{
		"client_id":             {h.Cfg.GoogleClientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid email https://www.googleapis.com/auth/gmail.readonly https://www.googleapis.com/auth/gmail.send"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {security.PKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	http.Redirect(w, r, h.Cfg.GoogleAuthURL+"?"+q.Encode(), http.StatusFound)
}

// handleSenderCallback completes a sender OAuth flow: verifies the ID
// token, binds the verified identity to the role, and vaults the
// refresh token. The initiating Owner principal comes from the state.
func (h *Host) handleSenderCallback(w http.ResponseWriter, r *http.Request) {
	role := strings.TrimSpace(r.PathValue("role"))
	if !validCorpusRole(role) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid corpus sender role %q", role))
		return
	}
	if h.OIDC == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Google OIDC verifier is not configured"))
		return
	}
	state := r.URL.Query().Get("state")
	browser := oauthCookie(r)
	if state == "" || browser == "" {
		writeErr(w, http.StatusForbidden, fmt.Errorf("missing Gmail sender OAuth state"))
		return
	}
	st, err := store.ConsumeOAuthState(r.Context(), h.Pool, state, browser, "gmail_sender")
	if err != nil || st.TenantID == "" || st.Principal == "" {
		writeErr(w, http.StatusForbidden, fmt.Errorf("invalid or replayed Gmail sender OAuth state"))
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
	refresh, _ := tok["refresh_token"].(string)
	if refresh == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Google did not return a refresh_token; revoke and reconnect the sender account"))
		return
	}
	if h.Vault == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Gmail vault not configured"))
		return
	}
	// Bind the verified identity to the role before vaulting anything.
	var receiverEmail string
	otherEmails := map[string]string{}
	if err := store.InTenantReadTx(r.Context(), h.Pool, st.TenantID, func(db store.DB) error {
		if m, merr := h.ownerMembership(r.Context(), st.TenantID, st.Principal); merr != nil {
			return merr
		} else if m.Principal != st.Principal {
			return fmt.Errorf("initiating principal is not the workspace Owner")
		}
		if recv, rerr := store.GetGmailConnectionByRole(r.Context(), db, st.TenantID, store.GmailRoleReceiver); rerr == nil {
			receiverEmail = recv.MailboxEmail
		}
		if receiverEmail == "" {
			receiverEmail = h.Cfg.OwnerEmail
		}
		for _, other := range []string{CorpusRoleClient, CorpusRoleDistractor, CorpusRoleAP} {
			if other == role {
				continue
			}
			if c, cerr := store.GetGmailConnectionByRole(r.Context(), db, st.TenantID, other); cerr == nil && c.Status == "connected" {
				otherEmails[other] = c.MailboxEmail
			}
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	if err := validateSenderIdentity(role, id.Email, id.Subject,
		corpusClientSenderEmails(h.Cfg.ClientSenderEmails), receiverEmail, otherEmails); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	ct, version, err := h.Vault.Encrypt([]byte(refresh))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.InTenantTx(r.Context(), h.Pool, st.TenantID, func(db store.DB) error {
		if err := store.UpsertGmailConnectionByRole(r.Context(), db, st.TenantID, role, st.Principal,
			id.Email, id.Subject, security.EncodeCiphertext(ct), version); err != nil {
			return err
		}
		return store.AddAudit(r.Context(), db, st.TenantID, st.Principal, "gmail_sender.connected", st.TenantID,
			map[string]any{"role": role, "mailbox": id.Email, "subject": id.Subject})
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Host) handleSenderDisconnect(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &in); err != nil || !validCorpusRole(in.Role) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid corpus sender role"))
		return
	}
	revocation := "not_attempted"
	var encrypted, keyVersion string
	if err := store.InTenantReadTx(r.Context(), h.Pool, sess.Tenant, func(db store.DB) error {
		var gerr error
		encrypted, keyVersion, gerr = store.GetGmailRefreshCiphertextForRole(r.Context(), db, sess.Tenant, in.Role)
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
			}
		}
	}
	if err := store.InTenantTx(r.Context(), h.Pool, sess.Tenant, func(db store.DB) error {
		if _, err := db.Exec(r.Context(), `UPDATE chase_gmail_connections
SET encrypted_refresh_token = '', status = 'revoked', revoked_at = now(),
    token_version = token_version + 1, updated_at = now()
WHERE tenant_id = $1 AND mailbox_role = $2`, sess.Tenant, in.Role); err != nil {
			return err
		}
		return store.AddAudit(r.Context(), db, sess.Tenant, sess.Principal, "gmail_sender.revoked", sess.Tenant,
			map[string]any{"role": in.Role, "google_revocation": revocation})
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked", "role": in.Role, "google_revocation": revocation})
}

func corpusEffectID(manifestHash string, generation, seq int) string {
	return fmt.Sprintf("corpus-%s-g%d-%d", manifestHash[:12], generation, seq)
}

func corpusMessageIDHeader(manifestHash string, generation, seq int) string {
	return fmt.Sprintf("chase-corpus-%s-g%d-%d@chase.local", manifestHash[:12], generation, seq)
}

var corpusRoles = []string{CorpusRoleClient, CorpusRoleDistractor, CorpusRoleAP}

// corpusDashboardSection assembles the Owner-session corpus projection:
// sender connection status, exact manifest, and durable delivery
// progress for the latest generation. No credential material leaves Core.
func (h *Host) corpusDashboardSection(ctx context.Context, tenant string) (*domain.CorpusDashboard, error) {
	out := &domain.CorpusDashboard{
		Recipient:      strings.TrimSpace(h.Cfg.OwnerEmail),
		Manifest:       make([]domain.CorpusManifestEntry, 0, 14),
		Total:          len(CorpusManifest()),
		DeliveryStatus: "not_started",
	}
	for _, m := range CorpusManifest() {
		out.Manifest = append(out.Manifest, domain.CorpusManifestEntry{
			Seq: m.Seq, SenderRole: m.SenderRole, ThreadGroup: m.ThreadGroup,
			Subject: m.Subject, Body: m.Body,
		})
	}
	hash := CorpusManifestHash()
	err := store.InTenantReadTx(ctx, h.Pool, tenant, func(db store.DB) error {
		byRole := map[string]domain.GmailConnection{}
		for _, role := range append([]string{store.GmailRoleReceiver}, corpusRoles...) {
			c, cerr := store.GetGmailConnectionByRole(ctx, db, tenant, role)
			if cerr != nil && !errors.Is(cerr, store.ErrNotFound) {
				return cerr
			}
			if cerr == nil {
				byRole[role] = c
			}
		}
		if recv, ok := byRole[store.GmailRoleReceiver]; ok && recv.MailboxEmail != "" {
			out.Recipient = recv.MailboxEmail
		}
		others := map[string]string{}
		for _, role := range corpusRoles {
			if c, ok := byRole[role]; ok && c.Status == "connected" {
				others[role] = c.MailboxEmail
			}
		}
		ready := true
		for _, role := range corpusRoles {
			st := domain.CorpusSenderStatus{Role: role, Status: "disconnected"}
			if c, ok := byRole[role]; ok {
				st.Status = c.Status
				if c.Status == "connected" {
					st.Email = c.MailboxEmail
					if verr := validateSenderIdentity(role, c.MailboxEmail, c.GoogleSub,
						corpusClientSenderEmails(h.Cfg.ClientSenderEmails), out.Recipient, others); verr != nil {
						st.Status = "invalid"
						ready = false
					}
				} else {
					ready = false
				}
			} else {
				ready = false
			}
			out.Senders = append(out.Senders, st)
		}
		out.Ready = ready
		gen, ok, gerr := store.LatestCorpusGeneration(ctx, db, tenant, hash)
		if gerr != nil {
			return gerr
		}
		if !ok {
			return nil
		}
		out.Generation = gen
		rows, err := store.ListCorpusSends(ctx, db, tenant, hash, gen)
		if err != nil {
			return err
		}
		out.Total = len(rows)
		unknown := false
		for _, r := range rows {
			switch r.Status {
			case "applied":
				out.Applied++
			case "unknown":
				unknown = true
			}
		}
		switch {
		case out.Applied == out.Total && out.Total > 0:
			out.DeliveryStatus = "complete"
		case unknown:
			out.DeliveryStatus = "unknown"
		case out.Applied > 0:
			out.DeliveryStatus = "in_progress"
		default:
			out.DeliveryStatus = "pending"
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type corpusSendRequest struct {
	NewDelivery bool `json:"new_delivery"`
}

// handleCorpusSend is the single explicit Owner action that starts or
// resumes corpus delivery. It validates sender identities, ensures the
// durable run rows, and launches the sequential engine in-process;
// progress is observed through the dashboard payload. A completed run
// is never resent unless new_delivery is set explicitly.
func (h *Host) handleCorpusSend(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in corpusSendRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &in); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	ctx := r.Context()
	hash := CorpusManifestHash()
	manifest := CorpusManifest()
	var generation, applied int
	var senderEmails map[string]string
	var recipient string
	err = store.InTenantReadTx(ctx, h.Pool, sess.Tenant, func(db store.DB) error {
		recv, rerr := store.GetGmailConnectionByRole(ctx, db, sess.Tenant, store.GmailRoleReceiver)
		if rerr != nil {
			return fmt.Errorf("receiver mailbox is not connected")
		}
		if recv.Status != "connected" {
			return fmt.Errorf("receiver mailbox is not connected")
		}
		recipient = recv.MailboxEmail
		if recipient == "" {
			recipient = strings.TrimSpace(h.Cfg.OwnerEmail)
		}
		senderEmails = map[string]string{}
		others := map[string]string{}
		for _, role := range corpusRoles {
			c, cerr := store.GetGmailConnectionByRole(ctx, db, sess.Tenant, role)
			if cerr != nil {
				return fmt.Errorf("corpus sender %s is not connected", role)
			}
			if c.Status != "connected" {
				return fmt.Errorf("corpus sender %s is not connected", role)
			}
			senderEmails[role] = c.MailboxEmail
			others[role] = c.MailboxEmail
		}
		for _, role := range corpusRoles {
			c, cerr := store.GetGmailConnectionByRole(ctx, db, sess.Tenant, role)
			if cerr != nil {
				return cerr
			}
			if verr := validateSenderIdentity(role, c.MailboxEmail, c.GoogleSub,
				corpusClientSenderEmails(h.Cfg.ClientSenderEmails), recipient, others); verr != nil {
				return fmt.Errorf("corpus sender %s: %w", role, verr)
			}
		}
		gen, ok, gerr := store.LatestCorpusGeneration(ctx, db, sess.Tenant, hash)
		if gerr != nil {
			return gerr
		}
		if !ok {
			generation = 1
			return nil
		}
		rows, lerr := store.ListCorpusSends(ctx, db, sess.Tenant, hash, gen)
		if lerr != nil {
			return lerr
		}
		for _, row := range rows {
			if row.Status == "applied" {
				applied++
			}
		}
		generation = gen
		if applied == len(rows) && len(rows) == len(manifest) {
			if in.NewDelivery {
				generation = gen + 1
				applied = 0
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	seeds := make([]store.CorpusSendSeed, 0, len(manifest))
	for _, m := range manifest {
		seeds = append(seeds, store.CorpusSendSeed{
			Seq: m.Seq, SenderRole: m.SenderRole, SenderEmail: senderEmails[m.SenderRole],
			Recipient: recipient, Subject: m.Subject, ThreadGroup: m.ThreadGroup,
			EffectID:        corpusEffectID(hash, generation, m.Seq),
			MessageIDHeader: corpusMessageIDHeader(hash, generation, m.Seq),
		})
	}
	if err := store.InTenantTx(ctx, h.Pool, sess.Tenant, func(db store.DB) error {
		if err := store.EnsureCorpusRun(ctx, db, sess.Tenant, hash, generation, seeds); err != nil {
			return err
		}
		return store.AddAudit(ctx, db, sess.Tenant, sess.Principal, "corpus.send_requested", sess.Tenant,
			map[string]any{"generation": generation, "manifest_hash": hash, "recipient": recipient})
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if applied < len(manifest) {
		go h.runCorpusDelivery(context.Background(), sess.Tenant, sess.Principal, hash, generation)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"generation": generation, "applied": applied, "total": len(manifest),
		"status": "running", "recipient": recipient,
	})
}

// corpusConnStub satisfies the capability connection contract in direct
// transport mode, where all Gmail HTTP goes through GmailTransport and
// the framework connection is never used.
type corpusConnStub struct{}

func (corpusConnStub) Do(_ any, _ sdk.ProviderRequest) (sdk.ProviderResponse, error) {
	return sdk.ProviderResponse{}, fmt.Errorf("corpus sends use the direct Gmail transport")
}

func (h *Host) markCorpusOutcome(ctx context.Context, tenant, effectID, status, providerMessageID, providerThreadID, detail string) error {
	return store.InTenantTx(ctx, h.Pool, tenant, func(db store.DB) error {
		return store.MarkCorpusSendByEffect(ctx, db, tenant, effectID, status, providerMessageID, providerThreadID, detail)
	})
}

// corpusSenderCapability builds the direct-transport Gmail send
// capability for one sender role, with outcome recorders persisting
// each attempt against its corpus delivery row.
func (h *Host) corpusSenderCapability(tenant, role string) *providers.GmailSendCapability {
	capability := providers.NewGmailSendCapability()
	capability.AccessToken = func(ctx context.Context, tenantID string) (string, error) {
		return h.gmailAccessTokenForRole(ctx, tenantID, role)
	}
	base := strings.TrimSpace(h.Cfg.GmailBaseURL)
	if base == "" {
		base = "https://gmail.googleapis.com"
	}
	capability.Transport = providers.NewGmailTransport(base, &http.Client{Timeout: 20 * time.Second})
	capability.UnknownRecorder = func(ctx context.Context, _ providers.GmailSendRequest, detail, effectID string) error {
		return h.markCorpusOutcome(ctx, tenant, effectID, "unknown", "", "", detail)
	}
	capability.NotAppliedRecorder = func(ctx context.Context, _ providers.GmailSendRequest, detail, effectID string) error {
		return h.markCorpusOutcome(ctx, tenant, effectID, "not_applied", "", "", detail)
	}
	capability.AppliedAttemptRecorder = func(ctx context.Context, _ providers.GmailSendRequest, resp providers.GmailSendResponse) error {
		return h.markCorpusOutcome(ctx, tenant, resp.EffectID, "applied", resp.ProviderMessageID, resp.ThreadID, "")
	}
	return capability
}

// runCorpusDelivery executes one delivery generation sequentially in
// manifest order. A session-level advisory lock makes the run safe
// across Core replicas: only one process delivers a generation at a
// time. Unknown outcomes reconcile by Message-ID search before any
// retry and stop the run; applied messages are never resent.
func (h *Host) runCorpusDelivery(ctx context.Context, tenant, principal, manifestHash string, generation int) {
	conn, err := h.Pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()
	lockKey := fmt.Sprintf("chase-corpus|%s|%s|%d", tenant, manifestHash, generation)
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, lockKey).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() {
		_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtext($1))`, lockKey)
	}()
	runErr := h.runCorpusDeliveryLocked(ctx, tenant, manifestHash, generation)
	auditCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = store.InTenantTx(auditCtx, h.Pool, tenant, func(db store.DB) error {
		if runErr == nil {
			return store.AddAudit(auditCtx, db, tenant, principal, "corpus.send_completed", tenant,
				map[string]any{"generation": generation, "manifest_hash": manifestHash})
		}
		detail := runErr.Error()
		if runes := []rune(detail); len(runes) > 300 {
			detail = string(runes[:300])
		}
		return store.AddAudit(auditCtx, db, tenant, principal, "corpus.send_failed", tenant,
			map[string]any{"generation": generation, "manifest_hash": manifestHash, "error": detail})
	})
}

func (h *Host) runCorpusDeliveryLocked(ctx context.Context, tenant, manifestHash string, generation int) error {
	manifestBySeq := map[int]CorpusMessage{}
	for _, m := range CorpusManifest() {
		manifestBySeq[m.Seq] = m
	}
	var rows []store.CorpusSend
	if err := store.InTenantReadTx(ctx, h.Pool, tenant, func(db store.DB) error {
		var lerr error
		rows, lerr = store.ListCorpusSends(ctx, db, tenant, manifestHash, generation)
		return lerr
	}); err != nil {
		return err
	}
	if len(rows) != len(manifestBySeq) {
		return fmt.Errorf("corpus generation %d has %d rows, want %d", generation, len(rows), len(manifestBySeq))
	}
	type threadState struct {
		threadID string
		headers  []string
	}
	threads := map[string]*threadState{}
	applyThread := func(group, threadID, messageIDHeader string) {
		st := threads[group]
		if st == nil {
			st = &threadState{}
			threads[group] = st
		}
		if threadID != "" {
			st.threadID = threadID
		}
		for _, existing := range st.headers {
			if existing == messageIDHeader {
				return
			}
		}
		st.headers = append(st.headers, messageIDHeader)
	}
	buildRequest := func(row store.CorpusSend) providers.GmailSendRequest {
		req := providers.GmailSendRequest{
			TenantID: tenant, Recipient: row.Recipient, Subject: row.Subject,
			Body: manifestBySeq[row.Seq].Body, PayloadDigest: manifestHash,
			MessageID: row.MessageIDHeader,
		}
		if st := threads[row.ThreadGroup]; st != nil && st.threadID != "" {
			req.ThreadID = st.threadID
			wrapped := make([]string, len(st.headers))
			for i, hdr := range st.headers {
				wrapped[i] = "<" + hdr + ">"
			}
			req.InReplyTo = wrapped[len(wrapped)-1]
			req.References = strings.Join(wrapped, " ")
		}
		return req
	}
	caps := map[string]*providers.GmailSendCapability{}
	capFor := func(role string) *providers.GmailSendCapability {
		if c, ok := caps[role]; ok {
			return c
		}
		c := h.corpusSenderCapability(tenant, role)
		caps[role] = c
		return c
	}
	for _, row := range rows {
		capability := capFor(row.SenderRole)
		switch row.Status {
		case "applied":
			applyThread(row.ThreadGroup, row.ProviderThreadID, row.MessageIDHeader)
			continue
		case "unknown":
			resp, outcome, rerr := capability.Reconcile(ctx, corpusConnStub{}, buildRequest(row), sdk.EffectID(row.EffectID))
			if rerr != nil || outcome != sdk.OutcomeApplied {
				return fmt.Errorf("corpus seq %d reconcile outcome=%v: %v", row.Seq, outcome, rerr)
			}
			applyThread(row.ThreadGroup, resp.ThreadID, row.MessageIDHeader)
			continue
		case "pending", "not_applied":
			resp, err := capability.Call(ctx, corpusConnStub{}, buildRequest(row), sdk.EffectID(row.EffectID))
			if err != nil {
				return fmt.Errorf("corpus seq %d send: %w", row.Seq, err)
			}
			applyThread(row.ThreadGroup, resp.ThreadID, row.MessageIDHeader)
		default:
			return fmt.Errorf("corpus seq %d has invalid status %q", row.Seq, row.Status)
		}
	}
	return nil
}
