package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/execa"
	"github.com/PithomLabs/miniapp-studio/t1/webauth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

type maxBodyReader struct {
	r io.Reader
	n int64
}

func (m *maxBodyReader) Read(p []byte) (int, error) {
	if m.n <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > m.n {
		p = p[:m.n]
	}
	n, err := m.r.Read(p)
	m.n -= int64(n)
	return n, err
}

func decodeJSON(r *http.Request, out any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(body)) == "" {
		return fmt.Errorf("empty JSON body")
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values in request")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	msg := "request failed"
	if err != nil {
		msg = err.Error()
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeErrCode additionally carries a safe typed classification code so
// authenticated machine callers (the agent) can log the class without
// logging raw error text.
func writeErrCode(w http.ResponseWriter, status int, err error, code string) {
	msg := "request failed"
	if err != nil {
		msg = err.Error()
	}
	doc := map[string]string{"error": msg}
	if code != "" {
		doc["code"] = code
	}
	writeJSON(w, status, doc)
}

func (h *Host) registerRoutes() {
	mux := h.HTTP.Mux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "chase-core"})
	})
	mux.HandleFunc("GET /{$}", h.handleUI)
	mux.HandleFunc("GET /static/app.css", h.handleCSS)
	mux.HandleFunc("GET /static/app.js", h.handleJS)
	mux.HandleFunc("GET /api/dashboard", h.handleDashboard)
	mux.HandleFunc("POST /api/run-agent", h.handleRunAgent)
	mux.HandleFunc("POST /api/approve", h.handleDecision("approve"))
	mux.HandleFunc("POST /api/reject", h.handleDecision("reject"))
	mux.HandleFunc("POST /api/escalate", h.handleEscalate)
	mux.HandleFunc("POST /api/stripe/checkout", h.handleStripeCheckout)
	mux.HandleFunc("POST /api/gmail/sync", h.handleGmailSync)
	mux.HandleFunc("POST /api/gmail/bind-thread", h.handleGmailBindThread)
	mux.HandleFunc("POST /internal/agent/poll", h.handleAgentPoll)
	mux.HandleFunc("POST /internal/agent/context", h.handleAgentContext)
	mux.HandleFunc("POST /internal/agent/evidence/search", h.handleAgentEvidenceSearch)
	mux.HandleFunc("POST /internal/agent/draft", h.handleAgentDraft)
	mux.HandleFunc("POST /internal/agent/proposal", h.handleAgentProposal)
	mux.HandleFunc("POST /internal/agent/runs/fail", h.handleAgentRunFail)
	mux.HandleFunc("POST /internal/service-token/consume", h.handleServiceTokenConsume)
	mux.HandleFunc("POST /webhooks/stripe", h.handleStripeWebhook)
	mux.HandleFunc("POST /webhooks/resend", h.handleResendWebhook)
	h.registerAuthRoutes(mux)
	h.registerCorpusRoutes(mux)
}

func (h *Host) session(r *http.Request) (webauth.Session, error) {
	token, err := webauth.FromRequest(r)
	if err != nil {
		return webauth.Session{}, err
	}
	return h.Sessions.Validate(r.Context(), token)
}

// configuredPublicOrigin derives the browser-facing origin from the
// configured OAuth redirect URLs (scheme://host). Behind a
// TLS-terminating proxy (Fly) the app sees plain HTTP, so r.TLS alone
// cannot identify the public scheme; the configured redirect origin
// is authoritative when present.
func (h *Host) configuredPublicOrigin() string {
	for _, raw := range []string{h.Cfg.OIDCRedirectURL, h.Cfg.GmailRedirectURL} {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err == nil && u.Scheme != "" && u.Host != "" {
			return u.Scheme + "://" + u.Host
		}
	}
	return ""
}

// forwardedProtoIsHTTPS reports whether the serving proxy marked the
// browser-facing scheme as https (Fly-Forwarded-Proto takes
// precedence over X-Forwarded-Proto).
func forwardedProtoIsHTTPS(r *http.Request) bool {
	for _, hdr := range []string{"Fly-Forwarded-Proto", "X-Forwarded-Proto"} {
		v := strings.ToLower(strings.TrimSpace(r.Header.Get(hdr)))
		if i := strings.Index(v, ","); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		if v == "https" {
			return true
		}
		if v != "" {
			return false
		}
	}
	return false
}

func (h *Host) checkCSRF(r *http.Request, sess webauth.Session) bool {
	expected := sess.Values["csrf"]
	if expected == "" {
		return false
	}
	got := r.Header.Get("X-Chase-CSRF")
	if got == "" || got != expected {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		allowed := strings.TrimRight(r.Header.Get("X-Chase-Origin"), "/")
		if allowed == "" {
			allowed = h.configuredPublicOrigin()
		}
		if allowed == "" {
			scheme := "http"
			if r.TLS != nil || forwardedProtoIsHTTPS(r) {
				scheme = "https"
			}
			allowed = scheme + "://" + r.Host
		}
		if strings.TrimRight(origin, "/") != allowed {
			return false
		}
	}
	return true
}

func bearer(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(v), "bearer ") {
		return strings.TrimSpace(v[7:])
	}
	if v := strings.TrimSpace(r.Header.Get("X-Chase-Service-Token")); v != "" {
		return v
	}
	return ""
}

func (h *Host) sessionOwner(r *http.Request) (webauth.Session, error) {
	sess, err := h.session(r)
	if err != nil {
		return webauth.Session{}, err
	}
	if _, err := h.ownerMembership(r.Context(), sess.Tenant, sess.Principal); err != nil {
		return webauth.Session{}, err
	}
	return sess, nil
}

func ownerErrorStatus(err error) int {
	if errors.Is(err, webauth.ErrInvalidSession) {
		return http.StatusUnauthorized
	}
	return http.StatusForbidden
}

func (h *Host) handleDashboard(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	state, err := execa.InvokeQuery(r.Context(), h.Exec, h.Bundle.DashboardOp,
		sess.Tenant, sess.Principal, app.DashboardInput{InvoiceID: r.URL.Query().Get("invoice_id")})
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	state.CSRFToken = sess.Values["csrf"]
	corpusSection, cerr := h.corpusDashboardSection(r.Context(), sess.Tenant)
	if cerr != nil {
		writeErr(w, http.StatusInternalServerError, cerr)
		return
	}
	state.Corpus = corpusSection
	writeJSON(w, http.StatusOK, state)
}

func (h *Host) handleRunAgent(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in app.RunRequestInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.InvoiceID) == "" || strings.TrimSpace(in.RequestID) == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invoice_id and request_id required"))
		return
	}
	out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.RunRequestOp,
		sess.Tenant, sess.Principal, in)
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Host) handleDecision(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, err := h.sessionOwner(r)
		if err != nil {
			writeErr(w, ownerErrorStatus(err), err)
			return
		}
		if !h.checkCSRF(r, sess) {
			writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
			return
		}
		var in app.ApprovalDecisionInput
		if err := decodeJSON(r, &in); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		in.Decision = decision
		out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.DecideApprovalOp,
			sess.Tenant, sess.Principal, in)
		if err != nil {
			writeErr(w, statusForError(err), err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func (h *Host) handleEscalate(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in app.EscalationInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.EscalateOp,
		sess.Tenant, sess.Principal, in)
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Host) handleGmailSync(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	in := app.GmailSyncInput{SyncID: strings.TrimSpace(r.Header.Get("Idempotency-Key"))}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &in); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	if strings.TrimSpace(in.SyncID) == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("sync_id or Idempotency-Key required"))
		return
	}
	out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.GmailSyncOp,
		sess.Tenant, sess.Principal, in)
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Host) handleGmailBindThread(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in app.GmailBindThreadInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.GmailBindThreadOp,
		sess.Tenant, sess.Principal, in)
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Host) handleStripeCheckout(w http.ResponseWriter, r *http.Request) {
	sess, err := h.sessionOwner(r)
	if err != nil {
		writeErr(w, ownerErrorStatus(err), err)
		return
	}
	if !h.checkCSRF(r, sess) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("CSRF/origin validation failed"))
		return
	}
	var in app.StripeCheckoutInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.CheckoutID) == "" {
		in.CheckoutID = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	if strings.TrimSpace(in.CheckoutID) == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("checkout_id or Idempotency-Key required"))
		return
	}
	out, err := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.StripeCheckoutOp,
		sess.Tenant, sess.Principal, in)
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- Role 2a long-poll protocol ---

type agentPollOutput struct {
	Run   *domain.AgentRun `json:"run"`
	Token string           `json:"token,omitempty"`
}

func (h *Host) componentClaims(r *http.Request, expectedComponent string) (security.ComponentClaims, error) {
	if h.Components == nil {
		return security.ComponentClaims{}, fmt.Errorf("component identity verifier unavailable")
	}
	raw := bearer(r)
	if raw == "" {
		return security.ComponentClaims{}, fmt.Errorf("component bearer token required")
	}
	claims, err := h.Components.Verify(raw, expectedComponent)
	if err != nil {
		return security.ComponentClaims{}, err
	}
	fresh, err := store.ConsumeComponentNonce(r.Context(), h.Pool, claims.Component, claims.Nonce, time.Unix(claims.ExpiresAt, 0))
	if err != nil {
		return security.ComponentClaims{}, err
	}
	if !fresh {
		return security.ComponentClaims{}, security.ErrComponentTokenInvalid
	}
	return claims, nil
}

func (h *Host) handleAgentPoll(w http.ResponseWriter, r *http.Request) {
	claims, err := h.componentClaims(r, security.ComponentAgent)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	principal := claims.Principal
	if principal == "" {
		principal = security.ComponentAgent
	}
	deadline := time.Now().Add(h.Cfg.AgentPollTimeout)
	for {
		var run domain.AgentRun
		err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
			var cerr error
			run, cerr = store.ClaimQueuedRun(r.Context(), db, claims.Tenant, principal, h.Cfg.AgentLease)
			return cerr
		})
		if err == nil {
			runToken, serr := h.Tokens.Sign(security.CoreTokenClaims{
				Tenant: claims.Tenant, Subject: security.ComponentAgent,
				Audience: security.AudienceAgentRun, RunID: run.ID,
				Operations: []string{"agent.context.read", "agent.evidence.search", "agent.draft", "agent.proposal.submit", "agent.run.fail"},
				ExpiresAt:  time.Now().Add(5 * time.Minute).Unix(),
			})
			if serr != nil {
				writeErr(w, http.StatusInternalServerError, serr)
				return
			}
			writeJSON(w, http.StatusOK, agentPollOutput{Run: &run, Token: runToken})
			return
		}
		if !errors.Is(err, store.ErrNoQueuedRun) {
			writeErr(w, statusForError(err), err)
			return
		}
		if time.Now().After(deadline) {
			writeJSON(w, http.StatusOK, agentPollOutput{})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (h *Host) runClaims(r *http.Request, operation string) (security.CoreTokenClaims, error) {
	if h.CoreVerifier == nil {
		return security.CoreTokenClaims{}, fmt.Errorf("Core token verifier unavailable")
	}
	raw := bearer(r)
	if raw == "" {
		return security.CoreTokenClaims{}, fmt.Errorf("run bearer token required")
	}
	claims, err := h.CoreVerifier.Verify(r.Context(), raw, security.AudienceAgentRun, operation)
	if err != nil {
		return security.CoreTokenClaims{}, err
	}
	fresh, err := store.ConsumeCoreTokenNonce(r.Context(), h.Pool, claims.Tenant, claims.TokenID,
		claims.Audience, operation, time.Unix(claims.ExpiresAt, 0))
	if err != nil {
		return security.CoreTokenClaims{}, err
	}
	if !fresh {
		return security.CoreTokenClaims{}, security.ErrCoreTokenReplay
	}
	return claims, nil
}

// logConsumeDiag emits behavior-neutral diagnostics for one consume
// call: outcome class, HTTP status, total elapsed, store-call elapsed
// (dominated by pool-acquire wait when the pool is starved), and pool
// acquire deltas across the window. Never logs tokens, invocation
// keys, fingerprints, or payloads.
func (h *Host) logConsumeDiag(operation, outcome string, httpStatus int, runID string, start, storeStart time.Time, before *pgxpool.Stat) {
	var acquireDelta, emptyDelta int64
	var acquireWaitDelta time.Duration
	if before != nil && h.Pool != nil {
		after := h.Pool.Stat()
		acquireDelta = after.AcquireCount() - before.AcquireCount()
		emptyDelta = after.EmptyAcquireCount() - before.EmptyAcquireCount()
		acquireWaitDelta = after.EmptyAcquireWaitTime() - before.EmptyAcquireWaitTime()
	}
	slog.Info("service token consume",
		"operation", operation, "outcome", outcome, "http_status", httpStatus,
		"run_id", runID, "elapsed_ms", time.Since(start).Milliseconds(),
		"store_elapsed_ms", time.Since(storeStart).Milliseconds(),
		"pool_acquires", acquireDelta, "pool_empty_acquires", emptyDelta,
		"pool_acquire_wait_ms", acquireWaitDelta.Milliseconds())
}

func (h *Host) handleServiceTokenConsume(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	storeStart := start
	var poolBefore *pgxpool.Stat
	if h.Pool != nil {
		poolBefore = h.Pool.Stat()
	}
	if h.CoreVerifier == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("Core token verifier unavailable"))
		return
	}
	var in struct {
		Audience  string `json:"audience"`
		Operation string `json:"operation"`
		// InvocationKey + RequestFingerprint bind this consume to
		// one immutable logical invocation. They are accepted ONLY
		// for replay-safe read operations (providers.ReplaySafeOperation):
		// an exact retry after a lost response then returns the
		// stored receipt. Mutating operations must not carry an
		// invocation identity — receipt idempotency would let a
		// replay re-execute a side effect — and consume strictly
		// single-use instead.
		InvocationKey      string `json:"invocation_key"`
		RequestFingerprint string `json:"request_fingerprint"`
	}
	if err := decodeJSON(r, &in); err != nil || in.Audience == "" || in.Operation == "" ||
		(in.InvocationKey == "") != (in.RequestFingerprint == "") {
		h.logConsumeDiag(in.Operation, "bad_request", http.StatusBadRequest, "", start, storeStart, poolBefore)
		writeErr(w, http.StatusBadRequest, fmt.Errorf("audience and operation required; invocation fields must be both present or both absent"))
		return
	}
	if in.InvocationKey != "" && !providers.ReplaySafeOperation(in.Operation) {
		h.logConsumeDiag(in.Operation, "invocation_not_allowed", http.StatusBadRequest, "", start, storeStart, poolBefore)
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invocation replay not allowed for operation %q", in.Operation))
		return
	}
	raw := bearer(r)
	if raw == "" {
		h.logConsumeDiag(in.Operation, "missing_token", http.StatusUnauthorized, "", start, storeStart, poolBefore)
		writeErr(w, http.StatusUnauthorized, fmt.Errorf("service token required"))
		return
	}
	claims, err := h.CoreVerifier.Verify(r.Context(), raw, in.Audience, in.Operation)
	if err != nil {
		h.logConsumeDiag(in.Operation, "verify_failed", statusForError(err), "", start, storeStart, poolBefore)
		writeErr(w, statusForError(err), err)
		return
	}
	storeStart = time.Now()
	expiresAt := time.Unix(claims.ExpiresAt, 0)
	if in.InvocationKey == "" {
		// Strict single-use consumption (all mutating operations,
		// and replay-safe operations from pre-identity workers):
		// the first consume executes; every retry is rejected
		// before the handler can run again.
		fresh, err := store.ConsumeCoreTokenNonce(r.Context(), h.Pool, claims.Tenant, claims.TokenID,
			claims.Audience, in.Operation, expiresAt)
		if err != nil {
			h.logConsumeDiag(in.Operation, "store_error", http.StatusInternalServerError, claims.RunID, start, storeStart, poolBefore)
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if !fresh {
			h.logConsumeDiag(in.Operation, "replay_rejected", http.StatusUnauthorized, claims.RunID, start, storeStart, poolBefore)
			writeErr(w, http.StatusUnauthorized, security.ErrCoreTokenReplay)
			return
		}
		h.logConsumeDiag(in.Operation, "fresh", http.StatusOK, claims.RunID, start, storeStart, poolBefore)
		writeJSON(w, http.StatusOK, map[string]any{"consumed": true, "audience": in.Audience, "operation": in.Operation})
		return
	}
	receiptID, fresh, err := store.ConsumeServiceTokenInvocation(r.Context(), h.Pool,
		claims.Tenant, claims.TokenID, claims.RunID,
		claims.Audience, in.Operation, in.InvocationKey, in.RequestFingerprint,
		expiresAt)
	if err != nil {
		if errors.Is(err, store.ErrTokenInvocationMismatch) {
			h.logConsumeDiag(in.Operation, "invocation_mismatch", http.StatusUnauthorized, claims.RunID, start, storeStart, poolBefore)
			writeErr(w, http.StatusUnauthorized, security.ErrCoreTokenReplay)
			return
		}
		h.logConsumeDiag(in.Operation, "store_error", http.StatusInternalServerError, claims.RunID, start, storeStart, poolBefore)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	outcome := "fresh"
	if !fresh {
		outcome = "replayed"
	}
	h.logConsumeDiag(in.Operation, outcome, http.StatusOK, claims.RunID, start, storeStart, poolBefore)
	resp := map[string]any{"consumed": true, "receipt_id": receiptID, "audience": in.Audience, "operation": in.Operation}
	if !fresh {
		resp["replayed"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Host) handleAgentContext(w http.ResponseWriter, r *http.Request) {
	claims, err := h.runClaims(r, "agent.context.read")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	var out app.AgentContextOutput
	if err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		var cerr error
		out, cerr = h.Service.AgentContext(r.Context(), db, claims.Tenant, claims.RunID)
		return cerr
	}); err != nil {
		switch {
		case errors.Is(err, app.ErrGmailUnavailable):
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepGmailRetrieving, domain.BlockedGmailExpired, "")
		case errors.Is(err, app.ErrGmailNoCorrespondence):
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepGmailRetrieving, domain.BlockedGmailNoCorrespondence, "")
		case errors.Is(err, app.ErrClientCorrespondenceUnmatched):
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepCorrespondencePreflight, domain.BlockedClientCorrespondenceUnmatched, "")
		}
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Host) handleAgentEvidenceSearch(w http.ResponseWriter, r *http.Request) {
	claims, err := h.runClaims(r, "agent.evidence.search")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	var in app.EvidenceSearchInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Split phases: short read tx (load + searching/running event),
	// provider calls with NO transaction held, short write tx
	// (persist). Stage-skip: when verified refs already persist for
	// this run, skip discovery and re-verify them against Box.
	var load *app.EvidenceLoad
	if err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		var lerr error
		load, lerr = h.Service.LoadEvidenceContext(r.Context(), db, claims.Tenant, claims.RunID)
		return lerr
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	progress := func(step, status, detail string) {
		_ = store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
			return store.AddRunEvent(r.Context(), db, claims.Tenant, claims.RunID, step, status, detail)
		})
	}
	var outcome *app.EvidenceOutcome
	if len(load.ExistingRefs) > 0 {
		outcome = h.Service.ReverifyEvidenceRefs(r.Context(), load, progress)
	} else {
		outcome = h.Service.RunEvidenceProviders(r.Context(), load, in.Query, progress)
	}
	if err := outcome.Err(); err != nil {
		failures, unavailable := app.EvidenceFailuresFromError(err)
		summary := app.SummarizeEvidenceFailures(failures)
		detailFor := func(code string) string {
			if summary == "" {
				return ""
			}
			return domain.BlockedMessage(code) + " [" + summary + "]"
		}
		step := domain.StepEvidenceVerifying
		for _, f := range failures {
			if f.Stage == "pinecone_query" {
				step = domain.StepEvidenceSearching
				break
			}
		}
		switch {
		case app.EvidenceRecoverable(err):
			// Strict transient-only failure: record a recoverable
			// failed cycle (bounded) and keep the run reclaimable
			// instead of terminal-blocking. The fourth transient
			// cycle terminal-blocks below.
			switch h.recordEvidenceTransientFailure(r.Context(), claims.Tenant, claims.RunID, step, failures, app.EvidenceRetryAfter(err)) {
			case evidenceTransientRecorded, evidenceTransientPersistFailed:
				writeErrCode(w, http.StatusBadGateway, fmt.Errorf("evidence check temporarily unavailable (%s)", summary), domain.BlockedEvidenceCheckUnavailable)
				return
			case evidenceTransientExhausted:
				h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, step, domain.BlockedEvidenceCheckUnavailable, detailFor(domain.BlockedEvidenceCheckUnavailable))
			}
		case errors.Is(err, app.ErrEvidenceCheckUnavailable) || unavailable:
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, step, domain.BlockedEvidenceCheckUnavailable, detailFor(domain.BlockedEvidenceCheckUnavailable))
		case errors.Is(err, app.ErrNoEvidenceCandidate):
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepEvidenceSearching, domain.BlockedPineconeNoCandidate, detailFor(domain.BlockedPineconeNoCandidate))
		case errors.Is(err, app.ErrEvidenceUnverifiable):
			h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepEvidenceVerifying, domain.BlockedBoxUnverifiable, detailFor(domain.BlockedBoxUnverifiable))
		}
		writeErr(w, statusForError(err), err)
		return
	}
	if err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		return h.Service.PersistEvidenceOutcome(r.Context(), db, load, outcome)
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, app.EvidenceSearchOutput{Candidates: outcome.Verified})
}

// persistRunFailure records a terminal run failure outside any rolled-back
// evidence transaction, on a detached bounded context so a cancelling
// client cannot lose the failure record. detail carries only safe
// classification codes; empty detail uses the public blocked message.
// persistRunFailure atomically transitions an ACTIVE run to failed
// and records its blocked event (guarded; an already-terminal run is
// left untouched). A persistence failure is returned so callers never
// report a run as blocked when its terminal state was not recorded;
// the run then remains active and truthfully reclaimable/reportable
// through its normal lifecycle instead of appearing blocked.
func (h *Host) persistRunFailure(ctx context.Context, tenant, runID, step, code, detail string) error {
	if detail == "" {
		detail = domain.BlockedMessage(code)
	}
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := store.InTenantTx(dctx, h.Pool, tenant, func(db store.DB) error {
		transitioned, err := store.FailRunIfActive(dctx, db, tenant, runID, code)
		if err != nil {
			return err
		}
		if !transitioned {
			return fmt.Errorf("run %s is not active; terminal state unchanged", runID)
		}
		return store.AddRunEvent(dctx, db, tenant, runID, step, "blocked", detail)
	})
	if err != nil {
		slog.Error("persist run failure failed", "run_id", runID, "step", step, "code", code, "error", err)
		return err
	}
	return nil
}

// recordDraftTransientFailure persists a visible, typed transient
// drafting failure outside any failed transaction, with a bounded
// detached context. The run is NOT failed: it stays active and
// reclaimable, and this event is never a terminal blocked state.
func (h *Host) recordDraftTransientFailure(ctx context.Context, tenant, runID string, class app.DraftFailureClass) {
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	detail := fmt.Sprintf("inference temporarily unavailable (%s); will retry", class.Code)
	if err := store.InTenantTx(dctx, h.Pool, tenant, func(db store.DB) error {
		return store.AddRunEvent(dctx, db, tenant, runID, domain.StepProposalDrafting, "failed", detail)
	}); err != nil {
		slog.Error("record transient draft failure failed", "run_id", runID, "code", class.Code, "error", err)
	}
}

const (
	evidenceTransientRecorded = iota
	evidenceTransientExhausted
	evidenceTransientPersistFailed
)

// evidenceFailureCounts derives (consecutive, total) transient
// evidence failures from the run's event history: total counts every
// failed evidence event; consecutive counts the trailing failures
// since the last completed evidence event (a search/verify success
// resets it).
func evidenceFailureCounts(events []domain.AgentRunEvent) (consecutive, total int) {
	for _, e := range events {
		if e.Step != domain.StepEvidenceSearching && e.Step != domain.StepEvidenceVerifying {
			continue
		}
		switch e.Status {
		case "failed":
			total++
			consecutive++
		case "completed":
			// Only a completed VERIFYING stage resets the
			// consecutive counter: in the split flow the
			// searching/completed progress event commits before
			// Box verification runs, so it must not mask an
			// ongoing failure streak. Verification completion is
			// written only by the persist phase on success.
			if e.Step == domain.StepEvidenceVerifying {
				consecutive = 0
			}
		}
	}
	return consecutive, total
}

// recordEvidenceTransientFailure persists one recoverable evidence
// failure cycle outside the rolled-back search transaction: a typed
// `failed` event on the evidence step, plus a lease extension honoring
// the provider's Retry-After so reclaim cannot call the provider
// early. The run is NOT failed. Recovery is exhausted after three
// consecutive transient failures or six total per run (see
// evidenceFailureCounts); the caller then terminal-blocks. Cycle
// counting is events-based (advisory under concurrent reclaim races;
// guarded terminal transitions preserve correctness). Persistence
// failure leaves DB state untouched and the caller still answers
// transiently.
func (h *Host) recordEvidenceTransientFailure(ctx context.Context, tenant, runID, step string, failures []app.EvidenceFailure, retryAfter time.Duration) int {
	summary := app.SummarizeEvidenceFailures(failures)
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	outcome := evidenceTransientPersistFailed
	cycles := 0
	err := store.InTenantTx(dctx, h.Pool, tenant, func(db store.DB) error {
		events, err := store.ListRunEvents(dctx, db, tenant, runID)
		if err != nil {
			return err
		}
		consecutive, total := evidenceFailureCounts(events)
		// The failure being recorded now is included prospectively:
		// if it would reach either bound, this cycle is terminal.
		consecutive++
		total++
		cycles = total
		if consecutive > app.MaxConsecutiveEvidenceTransientFailures || total > app.MaxEvidenceTransientFailuresPerRun {
			outcome = evidenceTransientExhausted
			return nil
		}
		detail := fmt.Sprintf("evidence check temporarily unavailable (%s); will retry", summary)
		if err := store.AddRunEvent(dctx, db, tenant, runID, step, "failed", detail); err != nil {
			return err
		}
		if retryAfter > 0 {
			if _, err := store.ExtendRunLeaseAfter(dctx, db, tenant, runID, retryAfter); err != nil {
				return err
			}
		}
		outcome = evidenceTransientRecorded
		return nil
	})
	if err != nil {
		slog.Error("record transient evidence failure failed", "run_id", runID, "step", step, "error", err)
		return evidenceTransientPersistFailed
	}
	switch outcome {
	case evidenceTransientRecorded:
		slog.Info("evidence transient failure recorded; run remains recoverable", "run_id", runID, "cycle", cycles+1, "retry_after_ms", retryAfter.Milliseconds(), "codes", summary)
	case evidenceTransientExhausted:
		slog.Info("evidence transient cycles exhausted; terminal block follows", "run_id", runID, "cycles", cycles, "codes", summary)
	}
	return outcome
}

// handleAgentRunFail records an agent-reported permanent failure as a
// terminal blocked run. Only allowlisted codes are accepted; the
// transition is guarded (409 when the run is no longer active) and
// atomic with the blocked event, so a run is never reported blocked
// unless that terminal state was persisted.
func (h *Host) handleAgentRunFail(w http.ResponseWriter, r *http.Request) {
	claims, err := h.runClaims(r, "agent.run.fail")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var step, blocked string
	switch in.Code {
	case "no_client_facts":
		step, blocked = domain.StepCorrespondencePreflight, domain.BlockedClientCorrespondenceUnmatched
	case "empty_draft":
		step, blocked = domain.StepProposalDrafting, domain.BlockedAgentEmptyDraft
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown agent failure code %q", in.Code))
		return
	}
	transitioned := false
	err = store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		ok, err := store.FailRunIfActive(r.Context(), db, claims.Tenant, claims.RunID, blocked)
		if err != nil {
			return err
		}
		transitioned = ok
		if !ok {
			return nil
		}
		return store.AddRunEvent(r.Context(), db, claims.Tenant, claims.RunID, step, "blocked", domain.BlockedMessage(blocked))
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !transitioned {
		writeErr(w, http.StatusConflict, fmt.Errorf("run is not active"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"failed": true})
}

func (h *Host) handleAgentDraft(w http.ResponseWriter, r *http.Request) {
	claims, err := h.runClaims(r, "agent.draft")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	var in app.AgentDraftInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(in.EvidenceIDs) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, fmt.Errorf("verified evidence_ids required before drafting"))
		return
	}
	var inputs app.DraftInputs
	var reused *providers.InferenceResponse
	err = store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		run, err := store.GetRun(r.Context(), db, claims.Tenant, claims.RunID)
		if err != nil {
			return err
		}
		// Stage-skip: a persisted proposal IS the durable draft for
		// this run. Reuse it verbatim instead of recomposing.
		if existing, gerr := store.GetProposalByRun(r.Context(), db, claims.Tenant, claims.RunID); gerr == nil {
			reused = &providers.InferenceResponse{
				Subject: existing.Subject, Body: existing.Body,
				Explanation: existing.Explanation, Limitations: existing.Limitations,
			}
			return store.AddRunEvent(r.Context(), db, claims.Tenant, claims.RunID, domain.StepProposalDrafting, "running", "preparing evidence-backed response")
		}
		inv, err := store.GetInvoice(r.Context(), db, claims.Tenant, run.InvoiceID)
		if err != nil {
			return err
		}
		client, err := store.GetClient(r.Context(), db, claims.Tenant, inv.ClientID)
		if err != nil {
			return err
		}
		refs, err := h.Service.ResolveEvidenceForRun(r.Context(), db, claims.Tenant, claims.RunID, in.EvidenceIDs)
		if err != nil {
			return err
		}
		msgs, err := store.ListGmailMessagesForCase(r.Context(), db, claims.Tenant, client.ID, inv.ID, 15)
		if err != nil {
			return err
		}
		inputs = app.DraftInputs{Invoice: inv, Client: client, Evidence: refs, Messages: msgs}
		if err := store.AddRunEvent(r.Context(), db, claims.Tenant, claims.RunID, domain.StepProposalDrafting, "running", "preparing evidence-backed response"); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	// The sendable draft is composed deterministically from the
	// typed facts loaded above (composer-v1). No inference call is
	// made on this path: model generation loops or budget
	// exhaustion can no longer block a valid draft, and no
	// model-generated wording enters the customer email.
	var out providers.InferenceResponse
	if reused != nil {
		out = *reused
	} else {
		out = app.ComposeDraft(inputs)
	}
	if err == nil && (strings.TrimSpace(out.Subject) == "" || strings.TrimSpace(out.Body) == "") {
		err = app.ErrAgentEmptyDraft
	}
	if err == nil {
		err = providers.ValidateInferenceResponse(out)
	}
	if err != nil {
		class := app.ClassifyDraftErr(err)
		if class.Permanent {
			blocked := class.BlockedCode
			if blocked == "" {
				blocked = domain.BlockedAgentInferenceFailed
			}
			detail := ""
			if blocked != domain.BlockedAgentEmptyDraft {
				detail = fmt.Sprintf("%s [%s]", domain.BlockedMessage(blocked), class.Code)
			}
			if err := h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, blocked, detail); err != nil {
				// Terminal state was NOT persisted: never report the
				// permanent-failure result as handled. The run remains
				// whatever its durable state says (active/reclaimable
				// or previously terminal under its original code).
				writeErrCode(w, http.StatusInternalServerError, fmt.Errorf("inference draft failed (%s); terminal state not persisted", class.Code), "persistence_failed")
				return
			}
			writeErrCode(w, http.StatusUnprocessableEntity, fmt.Errorf("inference draft failed (%s)", class.Code), class.Code)
		} else {
			h.recordDraftTransientFailure(r.Context(), claims.Tenant, claims.RunID, class)
			writeErrCode(w, http.StatusBadGateway, fmt.Errorf("inference draft failed (%s)", class.Code), class.Code)
		}
		return
	}
	if err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		return store.AddRunEvent(r.Context(), db, claims.Tenant, claims.RunID, domain.StepProposalDrafting, "completed", "draft ready")
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func truncateForPrompt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// proposalErrorClass names the typed failure class for diagnostics.
// Behavior-neutral: feeds logs only, never control flow.
// proposalErrorDetail renders sanitized diagnostic detail: submission
// stage plus SQLSTATE/constraint when the failure is a database error.
// Never includes error text, payloads, or document content.
func proposalErrorDetail(err error) string {
	parts := []string{"stage=" + valueOrUnknown(app.ProposalStageOf(err))}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		parts = append(parts, "sqlstate="+pgErr.Code)
		if pgErr.ConstraintName != "" {
			parts = append(parts, "constraint="+pgErr.ConstraintName)
		}
	}
	return strings.Join(parts, " ")
}

func valueOrUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

func proposalErrorClass(err error) string {
	switch {
	case errors.Is(err, domain.ErrInvalidProposal):
		return "invalid_proposal"
	case errors.Is(err, domain.ErrNoGoverningSOW):
		return "no_governing_sow"
	case errors.Is(err, domain.ErrAmbiguousGoverningSOW):
		return "ambiguous_governing_sow"
	case errors.Is(err, domain.ErrUnverifiedEvidence):
		return "unverified_evidence"
	case errors.Is(err, app.ErrEvidenceUnverifiable):
		return "evidence_unverifiable"
	case errors.Is(err, app.ErrEvidenceCheckUnavailable):
		return "evidence_check_unavailable"
	case errors.Is(err, app.ErrClientCorrespondenceUnmatched):
		return "client_correspondence_unmatched"
	case errors.Is(err, app.ErrProposalRace):
		return "proposal_race"
	case errors.Is(err, app.ErrRunNotActive):
		return "run_not_active"
	case errors.Is(err, store.ErrNotFound):
		return "not_found"
	}
	return "unclassified"
}

// submitProposalOrchestrated runs submission as three short phases:
// Prepare (reads + external Box verification, no write tx held across
// the network), Persist (bundle command, short write tx), then
// StartApprovalFlow (separate command, idempotent). A flow-start
// failure after persist commits leaves the proposal discoverable;
// the next attempt resolves via the recorded-proposal pre-check and
// retries only the missing startup step.
func (h *Host) submitProposalOrchestrated(r *http.Request, claims security.CoreTokenClaims, p domain.AgentProposal) (app.ProposalSubmitOutput, error) {
	var zero app.ProposalSubmitOutput
	var prep *app.PreparedProposal
	err := store.InTenantTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		var perr error
		prep, perr = h.Service.PrepareProposal(r.Context(), db, claims.Tenant, claims.RunID, p)
		return perr
	})
	if err != nil {
		return zero, err
	}
	var out app.ProposalSubmitOutput
	if prep.ExistingID != "" {
		err = store.InTenantReadTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
			var rerr error
			out, _, rerr = h.Service.RecordedProposalOutput(r.Context(), db, claims.Tenant, claims.RunID)
			return rerr
		})
		if err != nil {
			return zero, err
		}
	} else {
		out, err = execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.PersistProposalOp,
			claims.Tenant, claims.Subject, app.ProposalPersistInput{RunID: claims.RunID, Prepared: prep})
		if err != nil && errors.Is(err, app.ErrProposalRace) {
			// Concurrent winner committed first: resolve via
			// read-back with canonical payload verification.
			if rerr := h.resolveProposalRace(r, claims, prep, &out); rerr != nil {
				return zero, rerr
			}
		} else if err != nil {
			return zero, err
		}
	}
	if out.ExecRef == "" && out.ApprovalID != "" {
		startOut, serr := execa.InvokeCommand(r.Context(), h.Exec, h.Bundle.StartApprovalFlowOp,
			claims.Tenant, claims.Subject, app.StartApprovalFlowInput{ApprovalID: out.ApprovalID, SendInput: out.SendInput})
		if serr != nil {
			return zero, serr
		}
		out.ExecRef = startOut.ExecRef
	}
	return out, nil
}

// resolveProposalRace reads the winning proposal after a 23505 insert
// race and verifies it is the canonical same logical submission.
func (h *Host) resolveProposalRace(r *http.Request, claims security.CoreTokenClaims, prep *app.PreparedProposal, out *app.ProposalSubmitOutput) error {
	var resolveErr error
	err := store.InTenantReadTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		existing, gerr := store.GetProposalByRun(r.Context(), db, claims.Tenant, claims.RunID)
		if gerr != nil {
			resolveErr = gerr
			return nil
		}
		if !app.CanonicalPreparedMatches(existing, prep) {
			resolveErr = fmt.Errorf("%w: existing proposal payload differs", domain.ErrInvalidProposal)
			return nil
		}
		*out, _, resolveErr = h.Service.RecordedProposalOutput(r.Context(), db, claims.Tenant, claims.RunID)
		return nil
	})
	if err != nil {
		return err
	}
	return resolveErr
}

// MaxConsecutiveProposalFailures bounds transient/unclassified
// proposal submission retries before the run blocks visibly.
const MaxConsecutiveProposalFailures = 3

// proposalFailureCounts counts trailing consecutive proposal
// submission failures (drafting failed events with the submission
// prefix) since the last completed drafting event.
func proposalFailureCounts(events []domain.AgentRunEvent) int {
	n := 0
	for _, e := range events {
		if e.Step != domain.StepProposalDrafting {
			continue
		}
		switch {
		case e.Status == "completed":
			n = 0
		case e.Status == "failed" && strings.HasPrefix(e.Detail, "proposal submission failed"):
			n++
		}
	}
	return n
}

// recordProposalTransientFailure persists one transient proposal
// failure and terminalizes the run after the consecutive bound.
func (h *Host) recordProposalTransientFailure(ctx context.Context, tenant, runID string, err error) {
	detail := "proposal submission failed: " + proposalErrorDetail(err)
	txErr := store.InTenantTx(ctx, h.Pool, tenant, func(db store.DB) error {
		if err := store.AddRunEvent(ctx, db, tenant, runID, domain.StepProposalDrafting, "failed", detail); err != nil {
			return err
		}
		events, err := store.ListRunEvents(ctx, db, tenant, runID)
		if err != nil {
			return err
		}
		if proposalFailureCounts(events) < MaxConsecutiveProposalFailures {
			return nil
		}
		transitioned, err := store.FailRunIfActive(ctx, db, tenant, runID, domain.BlockedProposalSubmissionFailed)
		if err != nil {
			return err
		}
		if !transitioned {
			return nil
		}
		return store.AddRunEvent(ctx, db, tenant, runID, domain.StepProposalDrafting, "blocked", domain.BlockedMessage(domain.BlockedProposalSubmissionFailed))
	})
	if txErr != nil {
		slog.Error("record proposal transient failure failed", "run_id", runID, "error", txErr)
	}
}

// failProposalSubmission logs sanitized failure detail, terminalizes
// known permanent classes visibly, and answers the agent.
func (h *Host) failProposalSubmission(w http.ResponseWriter, r *http.Request, claims security.CoreTokenClaims, err error) {
	slog.Warn("proposal submission failed",
		"run_id", claims.RunID, "error_class", proposalErrorClass(err),
		"error_detail", proposalErrorDetail(err),
		"http_status", statusForError(err))
	switch {
	case errors.Is(err, domain.ErrInvalidProposal):
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedAgentInvalidProposal, "")
	case errors.Is(err, domain.ErrNoGoverningSOW):
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedGoverningEvidenceMissing, "")
	case errors.Is(err, domain.ErrAmbiguousGoverningSOW):
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedGoverningSOWAmbiguous, "")
	case errors.Is(err, app.ErrEvidenceCheckUnavailable):
		failures, _ := app.EvidenceFailuresFromError(err)
		summary := app.SummarizeEvidenceFailures(failures)
		detail := ""
		if summary != "" {
			detail = domain.BlockedMessage(domain.BlockedEvidenceCheckUnavailable) + " [" + summary + "]"
		}
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedEvidenceCheckUnavailable, detail)
	case errors.Is(err, app.ErrClientCorrespondenceUnmatched):
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedClientCorrespondenceUnmatched, "")
	case errors.Is(err, domain.ErrUnverifiedEvidence), errors.Is(err, app.ErrEvidenceUnverifiable):
		h.persistRunFailure(r.Context(), claims.Tenant, claims.RunID, domain.StepProposalDrafting, domain.BlockedBoxUnverifiable, "")
	default:
		// Transient/unclassified: stage-local bounded retry. Each
		// failure is recorded; three consecutive proposal failures
		// terminalize visibly instead of reclaim-looping forever.
		h.recordProposalTransientFailure(r.Context(), claims.Tenant, claims.RunID, err)
	}
	writeErr(w, statusForError(err), err)
}

func (h *Host) handleAgentProposal(w http.ResponseWriter, r *http.Request) {
	claims, err := h.runClaims(r, "agent.proposal.submit")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	var p domain.AgentProposal
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p.RunRef = claims.RunID
	// The run's invoice is authoritative in Core; the command re-verifies it.
	var run domain.AgentRun
	if err := store.InTenantReadTx(r.Context(), h.Pool, claims.Tenant, func(db store.DB) error {
		var rerr error
		run, rerr = store.GetRun(r.Context(), db, claims.Tenant, claims.RunID)
		return rerr
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	p.InvoiceRef = run.InvoiceID
	out, err := h.submitProposalOrchestrated(r, claims, p)
	if err != nil {
		h.failProposalSubmission(w, r, claims, err)
		return
	}
	// Supporting Resend notification is best-effort and never blocks proposal/approval.
	if h.Cfg.NotificationWorkerURL != "" && h.Service.Notifications != nil {
		go func(tenant, invoiceID, owner string) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			resp, nerr := h.Service.Notifications.SendApprovalNeeded(ctx, appNotificationRequest(tenant, owner, invoiceID))
			dbctx, dbcancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer dbcancel()
			_ = store.InTenantTx(dbctx, h.Pool, tenant, func(db store.DB) error {
				status, pid := "blocked", ""
				if nerr == nil {
					status, pid = "sent", resp.ProviderID
				}
				return store.InsertNotification(dbctx, db, "ntf_"+invoiceID, tenant, "approval-needed", owner, "Approval needed", status, pid)
			})
		}(claims.Tenant, run.InvoiceID, h.Cfg.OwnerEmail)
	}
	writeJSON(w, http.StatusOK, app.AgentProposalResponse{
		Accepted: true, ProposalID: out.ProposalID, ApprovalID: out.ApprovalID,
		PayloadDigest: out.PayloadDigest, Status: "proposed",
	})
}

func (h *Host) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := providers.VerifyStripeSignature(r.Header.Get("Stripe-Signature"), raw,
		h.Cfg.StripeWebhookSecret, time.Now().UTC(), 5*time.Minute); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var ev struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID           string `json:"id"`
				Customer     string `json:"customer"`
				Subscription string `json:"subscription"`
				Status       string `json:"status"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil || ev.ID == "" || ev.Type == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("malformed stripe webhook"))
		return
	}
	q := store.FromPGPool(h.Pool)
	tenant := ""
	if ev.Data.Object.ID != "" {
		if found, rerr := store.TenantForCheckout(r.Context(), q, ev.Data.Object.ID); rerr == nil && found != "" {
			tenant = found
		}
	}
	if tenant == "" && ev.Data.Object.Customer != "" {
		if found, rerr := store.TenantForStripeCustomer(r.Context(), q, ev.Data.Object.Customer); rerr == nil && found != "" {
			tenant = found
		}
	}
	if tenant == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("stripe event does not match a known CHASE checkout/customer"))
		return
	}
	var inserted bool
	if err := store.InTenantTx(r.Context(), h.Pool, tenant, func(db store.DB) error {
		var ierr error
		inserted, ierr = store.InsertStripeEvent(r.Context(), db, tenant, ev.ID, ev.Type)
		if ierr != nil || !inserted {
			return ierr
		}
		plan := "standard"
		if ev.Data.Object.ID != "" {
			var sessionTenant, checkoutPlan string
			err := db.QueryRow(r.Context(),
				`SELECT tenant_id, plan FROM chase_stripe_checkouts WHERE session_id = $1`,
				ev.Data.Object.ID).Scan(&sessionTenant, &checkoutPlan)
			if err == nil {
				if sessionTenant != tenant {
					return fmt.Errorf("stripe checkout tenant mismatch")
				}
				if checkoutPlan != "" {
					plan = checkoutPlan
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if err := applyStripeEntitlement(r.Context(), db, tenant, plan, ev.Type,
			ev.Data.Object.ID, ev.Data.Object.Customer, ev.Data.Object.Subscription, ev.Data.Object.Status); err != nil {
			return err
		}
		return store.AddAudit(r.Context(), db, tenant, "stripe-webhook",
			"stripe.event", ev.ID, map[string]any{"type": ev.Type})
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "duplicate": !inserted, "event_id": ev.ID})
}

func applyStripeEntitlement(ctx context.Context, db store.DB, tenant, plan, eventType, sessionID, customer, subscription, status string) error {
	switch eventType {
	case "checkout.session.completed":
		if customer == "" {
			return fmt.Errorf("checkout.session event missing customer")
		}
		if sessionID != "" {
			if err := store.SetStripeCheckoutCustomer(ctx, db, sessionID, customer, "completed"); err != nil {
				return err
			}
		}
		if err := store.UpsertStripeCustomer(ctx, db, tenant, customer); err != nil {
			return err
		}
		return store.UpsertEntitlement(ctx, db, tenant, plan, "active", customer, subscription)
	case "customer.subscription.created", "customer.subscription.updated":
		if customer == "" {
			return fmt.Errorf("subscription event missing customer")
		}
		entStatus := "active"
		switch status {
		case "active", "trialing":
			entStatus = "active"
		case "past_due", "unpaid", "incomplete":
			entStatus = "past_due"
		case "canceled", "incomplete_expired":
			entStatus = "canceled"
		default:
			entStatus = "unknown"
		}
		return store.UpsertEntitlement(ctx, db, tenant, plan, entStatus, customer, subscription)
	case "customer.subscription.deleted":
		return store.UpsertEntitlement(ctx, db, tenant, plan, "canceled", customer, subscription)
	default:
		return nil
	}
}

func (h *Host) handleResendWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	eventID := strings.TrimSpace(r.Header.Get("svix-id"))
	if err := providers.VerifyResendSignature(
		eventID, r.Header.Get("svix-timestamp"), r.Header.Get("svix-signature"),
		raw, h.Cfg.ResendWebhookSecret, time.Now().UTC(), 5*time.Minute); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var ev struct {
		Type string `json:"type"`
		Data struct {
			EmailID string `json:"email_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil || ev.Type == "" || ev.Data.EmailID == "" || eventID == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("malformed resend webhook"))
		return
	}
	tenant, err := store.TenantForNotification(r.Context(), store.FromPGPool(h.Pool), ev.Data.EmailID)
	if err != nil || tenant == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("resend event does not match a known CHASE notification"))
		return
	}
	var inserted bool
	if err := store.InTenantTx(r.Context(), h.Pool, tenant, func(db store.DB) error {
		var ierr error
		inserted, ierr = store.InsertResendEvent(r.Context(), db, tenant, eventID, ev.Type)
		if ierr != nil || !inserted {
			return ierr
		}
		return store.AddAudit(r.Context(), db, tenant, "resend-webhook",
			"resend.event", eventID, map[string]any{"type": ev.Type, "email_id": ev.Data.EmailID})
	}); err != nil {
		writeErr(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "duplicate": !inserted, "event_id": eventID})
}

func appNotificationRequest(tenant, owner, invoiceID string) providers.ResendRequest {
	_ = owner
	return providers.ResendRequest{
		TenantID: tenant, InvoiceID: invoiceID,
		Kind: providers.NotificationApprovalNeeded,
	}
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, webauth.ErrInvalidSession):
		return http.StatusUnauthorized
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrApprovalPayloadChanged), errors.Is(err, domain.ErrApprovalExpired), errors.Is(err, domain.ErrApprovalConsumed):
		return http.StatusConflict
	case errors.Is(err, app.ErrEvidenceCheckUnavailable):
		return http.StatusBadGateway
	case errors.Is(err, app.ErrClientCorrespondenceUnmatched):
		return http.StatusUnprocessableEntity
	case errors.Is(err, app.ErrAgentEmptyDraft):
		return http.StatusUnprocessableEntity
	case errors.Is(err, domain.ErrInvalidProposal), errors.Is(err, domain.ErrInvalidApprovalPayload),
		errors.Is(err, domain.ErrEscalationReasonRequired), errors.Is(err, domain.ErrUnverifiedEvidence),
		errors.Is(err, app.ErrEvidenceUnverifiable), errors.Is(err, domain.ErrCrossTenant):
		return http.StatusUnprocessableEntity
	case errors.Is(err, security.ErrComponentTokenInvalid), errors.Is(err, security.ErrComponentTokenExpired),
		errors.Is(err, security.ErrCoreTokenInvalid), errors.Is(err, security.ErrCoreTokenExpired),
		errors.Is(err, security.ErrCoreTokenAudience), errors.Is(err, security.ErrCoreTokenOperation),
		errors.Is(err, security.ErrCoreTokenReplay):
		return http.StatusUnauthorized
	case errors.Is(err, execa.ErrDenied):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}
