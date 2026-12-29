package providers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/security"
)

const MaxWorkerBody = 2 << 20

type BoxOps interface {
	Verify(ctx context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error)
	UploadIndex(ctx context.Context, req BoxUploadIndexRequest) (BoxUploadIndexResponse, error)
}

type PineconeOps interface {
	Upsert(ctx context.Context, req PineconeUpsertRequest) (PineconeUpsertResponse, error)
	Query(ctx context.Context, req PineconeQueryRequest) (PineconeQueryResponse, error)
}

type StripeOps interface {
	CreateCheckout(ctx context.Context, req StripeCheckoutRequest) (StripeCheckoutResponse, error)
}

type ResendOps interface {
	SendApprovalNeeded(ctx context.Context, req ResendMessage) (ResendResponse, error)
	// SendCustomerEmail executes one approved customer email. It
	// returns explicit neutral outcomes for provider responses and a
	// non-nil error only for infrastructure failure.
	SendCustomerEmail(ctx context.Context, req EmailDeliveryRequest) (EmailDeliveryResponse, error)
	// RetrieveCustomerEmail looks up a previously accepted message
	// by provider ID without sending anything.
	RetrieveCustomerEmail(ctx context.Context, providerMessageID string) (EmailDeliveryResponse, error)
}

type InferenceOps interface {
	Infer(ctx context.Context, req InferenceRequest) (InferenceResponse, error)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// workerErrorEnvelope is the safe structured error contract between workers
// and Core. Messages are fixed strings per code; raw backend/provider error
// text (which can echo upstream bodies) is never returned.
type workerErrorEnvelope struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	// RetryAfterMs is the provider's clamped minimum wait in
	// milliseconds (429/5xx mappings only). Safe integer; no raw
	// provider header text ever crosses the envelope.
	RetryAfterMs int64 `json:"retry_after_ms,omitempty"`
	// FailureClass is the normalized safe failure taxonomy
	// (gateway_transport, transport_error, upstream_http,
	// worker_internal, malformed_response, validation_failure).
	FailureClass string `json:"failure_class,omitempty"`
	// UpstreamStatus is the provider HTTP status, when available.
	UpstreamStatus int `json:"upstream_status,omitempty"`
	// Transport is the worker-side path kind: gateway, direct, local.
	Transport string `json:"transport,omitempty"`
	// RequestID correlates this envelope with the worker diagnostic log.
	RequestID string `json:"request_id,omitempty"`
}

var workerCodeMessages = map[string]string{
	"box_root_required":          "tenant document root is not configured",
	"box_metadata_mismatch":      "document metadata does not match the registered source",
	"box_outside_root":           "document is outside the registered tenant root",
	"box_extraction_failed":      "document text could not be extracted",
	"upstream_http_4xx":          "upstream provider rejected the request",
	"upstream_http_429":          "upstream provider rate limited the request",
	"upstream_http_5xx":          "upstream provider failed",
	"timeout":                    "provider check timed out",
	"transport_error":            "provider connection failed",
	"internal_error":             "provider check failed",
	"inference_empty_response":   "inference returned an empty draft",
	"inference_invalid_response": "inference returned an invalid response",
	"inference_token_limit":      "inference exhausted its token budget",
	"malformed_response":         "upstream provider returned an invalid response",
	"digest_mismatch":            "approved payload digest does not match the delivery intent",
	"from_mismatch":              "sender does not match the configured sending identity",
	"provider_mismatch":          "delivery provider or mode does not match this operation",
	"idempotency_mismatch":       "idempotency key does not match the approved send",
	"provider_version_mismatch":  "approved provider version does not match the worker adapter version",
	"token_rejected":             "service token rejected",
	"token_replay_rejected":      "service token replay rejected",
	"replay_unavailable":         "token replay authority unavailable",
}

func writeWorkerError(w http.ResponseWriter, status int, code string) {
	writeWorkerErrorRetryAfter(w, status, code, 0)
}

func writeWorkerErrorRetryAfter(w http.ResponseWriter, status int, code string, retryAfter time.Duration) {
	msg := workerCodeMessages[code]
	if msg == "" {
		msg = workerCodeMessages["internal_error"]
		code = "internal_error"
	}
	env := workerErrorEnvelope{Error: msg, Code: code}
	if retryAfter > 0 {
		clamped := clampRetryAfter(retryAfter)
		env.RetryAfterMs = clamped.Milliseconds()
		w.Header().Set("Retry-After", strconv.FormatInt(int64(clamped/time.Second), 10))
	}
	writeJSON(w, status, env)
}

type workerAuthError struct {
	status int
	code   string
}

func (e *workerAuthError) Error() string { return "worker auth: " + e.code }

func writeWorkerAuthError(w http.ResponseWriter, err error) {
	writeWorkerAuthErrorDiag(w, err, "unknown", "")
}

// writeWorkerAuthErrorDiag logs an operation-tagged authentication
// diagnostic (worker logs only; the envelope is unchanged) and writes
// the existing safe auth envelope.
func writeWorkerAuthErrorDiag(w http.ResponseWriter, err error, operation, transport string) {
	status, code := http.StatusUnauthorized, "token_rejected"
	var ae *workerAuthError
	if errors.As(err, &ae) {
		status, code = ae.status, ae.code
	}
	slog.Warn("provider worker authentication failed", "operation", operation, "code", code,
		"status", status, "transport", transport, "request_id", newWorkerRequestID())
	writeWorkerError(w, status, code)
}

func newWorkerRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}

// transportPather is implemented by live backends that can report
// their transport kind for diagnostics.
type transportPather interface {
	TransportPath() string
}

func transportOf(op any) string {
	if tp, ok := op.(transportPather); ok {
		return tp.TransportPath()
	}
	return "local"
}

func transportFailureClass(transport string) string {
	if transport == "gateway" {
		return "gateway_transport"
	}
	return "transport_error"
}

// classifyWorkerFailure maps a backend error to its envelope code,
// HTTP status, normalized failure class, and upstream status. The six
// classes (prompt19 approval #3): gateway_transport (through the Fly
// gateway), transport_error (direct provider transport),
// upstream_http (upstream response with status), worker_internal,
// malformed_response, validation_failure.
func classifyWorkerFailure(err error, transport string) (httpStatus int, code, class string, upstreamStatus int) {
	switch {
	case errors.Is(err, ErrBoxRootRequired):
		return http.StatusUnprocessableEntity, "box_root_required", "validation_failure", 0
	case errors.Is(err, ErrBoxMetadataMismatch):
		return http.StatusUnprocessableEntity, "box_metadata_mismatch", "validation_failure", 0
	case errors.Is(err, ErrBoxOutsideRoot):
		return http.StatusUnprocessableEntity, "box_outside_root", "validation_failure", 0
	case errors.Is(err, ErrBoxExtractionFailed):
		return http.StatusUnprocessableEntity, "box_extraction_failed", "validation_failure", 0
	case errors.Is(err, ErrInferenceTokenLimit):
		return http.StatusBadGateway, "inference_token_limit", "validation_failure", 0
	case errors.Is(err, ErrMalformedResponse):
		return http.StatusBadGateway, "malformed_response", "malformed_response", 0
	}
	var httpErr *ProviderHTTPError
	var netErr net.Error
	switch {
	case errors.As(err, &httpErr):
		code = "upstream_http_4xx"
		switch {
		case httpErr.Status == http.StatusTooManyRequests:
			code = "upstream_http_429"
		case httpErr.Status >= 500:
			code = "upstream_http_5xx"
		}
		return http.StatusBadGateway, code, "upstream_http", httpErr.Status
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return http.StatusGatewayTimeout, "timeout", transportFailureClass(transport), 0
	case errors.As(err, &netErr):
		return http.StatusBadGateway, "transport_error", transportFailureClass(transport), 0
	default:
		return http.StatusBadGateway, "internal_error", "worker_internal", 0
	}
}

// workerDiag carries per-handler diagnostic context into
// writeProviderErrorDiag.
type workerDiag struct {
	Operation string
	Transport string
	Start     time.Time
	RequestID string
}

func (d workerDiag) operationFor(err error) string {
	if d.Operation != "" {
		return d.Operation
	}
	var he *ProviderHTTPError
	if errors.As(err, &he) && he.Op != "" {
		return he.Op
	}
	var ce *ProviderCallError
	if errors.As(err, &ce) && ce.Op != "" {
		return ce.Op
	}
	return "unknown"
}

// writeProviderErrorDiag logs one structured diagnostic line and
// maps a backend error to a safe typed envelope immediately before
// responding. Only safe enums/numbers cross into logs or the
// envelope: never credentials, headers, bodies, or document content.
// Deterministic validation sentinels become non-retryable 422 codes;
// upstream HTTP, timeout, transport, malformed, and internal failures
// become bounded retryable 502/504 codes.
func writeProviderErrorDiag(w http.ResponseWriter, err error, diag workerDiag) {
	if diag.RequestID == "" {
		diag.RequestID = newWorkerRequestID()
	}
	httpStatus, code, class, upstreamStatus := classifyWorkerFailure(err, diag.Transport)
	retryAfter := retryAfterFromErr(err)
	env := workerErrorEnvelope{
		Error: workerCodeMessages[code], Code: code,
		FailureClass: class, UpstreamStatus: upstreamStatus,
		Transport: diag.Transport, RequestID: diag.RequestID,
	}
	if env.Error == "" {
		env.Error = workerCodeMessages["internal_error"]
	}
	if retryAfter > 0 && class == "upstream_http" {
		clamped := clampRetryAfter(retryAfter)
		env.RetryAfterMs = clamped.Milliseconds()
		w.Header().Set("Retry-After", strconv.FormatInt(int64(clamped/time.Second), 10))
	}
	attrs := []any{
		"operation", diag.operationFor(err), "request_id", diag.RequestID,
		"failure_class", class, "upstream_status", upstreamStatus,
		"transport", diag.Transport, "retry_after_ms", retryAfter.Milliseconds(),
	}
	if !diag.Start.IsZero() {
		attrs = append(attrs, "elapsed_ms", time.Since(diag.Start).Milliseconds())
	}
	slog.Warn("provider worker operation failed", attrs...)
	writeJSON(w, httpStatus, env)
}

// writeProviderError maps a backend error to a safe envelope,
// generating its own diagnostic context (used by the notification
// and inference servers).
func writeProviderError(w http.ResponseWriter, err error) {
	writeProviderErrorDiag(w, err, workerDiag{})
}

// readWorkerBody reads the bounded request body once so handlers
// can both fingerprint the invocation and decode it.
func readWorkerBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, MaxWorkerBody+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body unreadable"})
		return nil, false
	}
	if len(raw) > MaxWorkerBody {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "body too large"})
		return nil, false
	}
	if strings.TrimSpace(string(raw)) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty json body"})
		return nil, false
	}
	return raw, true
}

func decodeWorkerBody(w http.ResponseWriter, raw []byte, out any) bool {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed json"})
		return false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "trailing json data"})
		return false
	}
	return true
}

func decodeBounded(w http.ResponseWriter, r *http.Request, out any) bool {
	raw, ok := readWorkerBody(w, r)
	if !ok {
		return false
	}
	return decodeWorkerBody(w, raw, out)
}

// invocationIdentity derives the immutable logical-invocation
// identity for replay consumption from the audience, operation,
// and exact request bytes. Identical retries derive identically;
// any body change is a different invocation.
func invocationIdentity(audience, operation string, raw []byte) (invocationKey, fingerprint string) {
	sum := sha256.Sum256(raw)
	fingerprint = hex.EncodeToString(sum[:])
	keySum := sha256.Sum256([]byte(audience + "\x00" + operation + "\x00" + fingerprint))
	return hex.EncodeToString(keySum[:]), fingerprint
}

func serviceClaims(r *http.Request, verifier *security.CoreTokenVerifier, replay ReplayChecker, audience, operation string, rawBody []byte) (security.CoreTokenClaims, error) {
	if verifier == nil {
		return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusServiceUnavailable, code: "internal_error"}
	}
	tok := strings.TrimSpace(r.Header.Get(ServiceHeader))
	if tok == "" {
		return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusUnauthorized, code: "token_rejected"}
	}
	claims, err := verifier.Verify(r.Context(), tok, audience, operation)
	if err != nil {
		return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusUnauthorized, code: "token_rejected"}
	}
	if replay == nil {
		return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusServiceUnavailable, code: "replay_unavailable"}
	}
	// Only replay-safe (read-only) operations carry an invocation
	// identity; mutating operations consume strictly single-use so
	// a lost response can never re-execute a side effect.
	invocationKey, fingerprint := "", ""
	if ReplaySafeOperation(operation) {
		invocationKey, fingerprint = invocationIdentity(audience, operation, rawBody)
	}
	if err := replay.Check(r.Context(), tok, audience, operation, invocationKey, fingerprint); err != nil {
		switch {
		case errors.Is(err, ErrReplayRejected):
			return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusUnauthorized, code: "token_replay_rejected"}
		case errors.Is(err, ErrReplayUnavailable):
			return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusServiceUnavailable, code: "replay_unavailable"}
		default:
			return security.CoreTokenClaims{}, &workerAuthError{status: http.StatusServiceUnavailable, code: "replay_unavailable"}
		}
	}
	return claims, nil
}

func tenantNamespace(tenant string) string {
	prefix := strings.TrimSpace(os.Getenv("PINECONE_NAMESPACE_PREFIX"))
	if prefix == "" {
		return tenant
	}
	return prefix + tenant
}

func rejectTenantMismatch(w http.ResponseWriter, bodyTenant, tokenTenant string) bool {
	if bodyTenant != "" && bodyTenant != tokenTenant {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "tenant does not match authenticated service token"})
		return true
	}
	return false
}

type ProviderServer struct {
	Tokens   *security.CoreTokenVerifier
	Replay   ReplayChecker
	Box      BoxOps
	Pinecone PineconeOps
	Stripe   StripeOps
}

const (
	ProviderAudience     = security.AudienceProviderWorker
	NotificationAudience = security.AudienceNotification
	InferenceAudience    = security.AudienceInference
)

func (s *ProviderServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "provider"})
	})
	mux.HandleFunc("/v1/box/verify", func(w http.ResponseWriter, r *http.Request) {
		var req BoxVerifyRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "box.verify", raw)
		if err != nil {
			writeWorkerAuthErrorDiag(w, err, "box.verify", transportOf(s.Box))
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		req.TenantID = claims.Tenant
		if s.Box == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "box backend unavailable"})
			return
		}
		start := time.Now()
		out, err := s.Box.Verify(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "box.verify", Transport: transportOf(s.Box), Start: start})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/box/evidence-index", func(w http.ResponseWriter, r *http.Request) {
		var req BoxUploadIndexRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "box.evidence-index", raw)
		if err != nil {
			writeWorkerAuthErrorDiag(w, err, "box.evidence-index", transportOf(s.Box))
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		req.TenantID = claims.Tenant
		if s.Box == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "box backend unavailable"})
			return
		}
		start := time.Now()
		out, err := s.Box.UploadIndex(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "box.evidence-index", Transport: transportOf(s.Box), Start: start})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/upsert", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeUpsertRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.upsert", raw)
		if err != nil {
			writeWorkerAuthErrorDiag(w, err, "pinecone.upsert", transportOf(s.Pinecone))
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		ns := tenantNamespace(claims.Tenant)
		if req.Namespace != "" && req.Namespace != ns {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "caller-selected namespace is not authoritative"})
			return
		}
		req.TenantID = claims.Tenant
		req.Namespace = ns
		if s.Pinecone == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "pinecone backend unavailable"})
			return
		}
		start := time.Now()
		out, err := s.Pinecone.Upsert(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "pinecone.upsert", Transport: transportOf(s.Pinecone), Start: start})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/query", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeQueryRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.query", raw)
		if err != nil {
			writeWorkerAuthErrorDiag(w, err, "pinecone.query", transportOf(s.Pinecone))
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		ns := tenantNamespace(claims.Tenant)
		if req.Namespace != "" && req.Namespace != ns {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "caller-selected namespace is not authoritative"})
			return
		}
		req.TenantID = claims.Tenant
		req.Namespace = ns
		if s.Pinecone == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "pinecone backend unavailable"})
			return
		}
		start := time.Now()
		out, err := s.Pinecone.Query(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "pinecone.query", Transport: transportOf(s.Pinecone), Start: start})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/stripe/checkout", func(w http.ResponseWriter, r *http.Request) {
		var req StripeCheckoutRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "stripe.checkout", raw)
		if err != nil {
			writeWorkerAuthErrorDiag(w, err, "stripe.checkout", transportOf(s.Stripe))
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		req.TenantID = claims.Tenant
		if s.Stripe == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "stripe backend unavailable"})
			return
		}
		start := time.Now()
		out, err := s.Stripe.CreateCheckout(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "stripe.checkout", Transport: transportOf(s.Stripe), Start: start})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

type NotificationServer struct {
	Tokens     *security.CoreTokenVerifier
	Replay     ReplayChecker
	Resend     ResendOps
	OwnerEmail string
	// ResendFrom is the configured sender identity customer sends
	// must match exactly (the backend's From). Empty fails closed.
	ResendFrom string
	// CustomerAdapterVersion is the worker's supported adapter
	// version (e.g. ResendAdapterVersion). The approved
	// ProviderVersion in each request must match it exactly;
	// empty fails closed for customer.send.
	CustomerAdapterVersion string
}

func (s *NotificationServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "notification"})
	})
	mux.HandleFunc("/v1/resend/approval-needed", func(w http.ResponseWriter, r *http.Request) {
		var req ResendRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, NotificationAudience, "resend.approval-needed", raw)
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		if req.Kind != NotificationApprovalNeeded {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "unsupported notification kind"})
			return
		}
		if strings.TrimSpace(req.InvoiceID) == "" || len(req.InvoiceID) > 128 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invoice_id required"})
			return
		}
		owner := strings.TrimSpace(s.OwnerEmail)
		if owner == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "notification owner template recipient unavailable"})
			return
		}
		if s.Resend == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "resend backend unavailable"})
			return
		}
		msg := ResendMessage{
			TenantID: claims.Tenant,
			To:       owner,
			Subject:  "Approval needed: invoice " + req.InvoiceID,
			Text: "CHASE prepared an evidence-backed response for invoice " + req.InvoiceID +
				". Review and approve it in CHASE Core.",
			Kind: NotificationApprovalNeeded,
		}
		out, err := s.Resend.SendApprovalNeeded(r.Context(), msg)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/resend/customer-send", func(w http.ResponseWriter, r *http.Request) {
		var req EmailDeliveryRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, NotificationAudience, "customer.send", raw)
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		req.TenantID = claims.Tenant
		start := time.Now()
		diag := workerDiag{Operation: "customer.send", Transport: transportOf(s.Resend), Start: start}
		if s.Resend == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "resend backend unavailable"})
			return
		}
		if strings.TrimSpace(s.ResendFrom) == "" {
			writeWorkerError(w, http.StatusServiceUnavailable, "internal_error")
			return
		}
		if req.Provider != "resend" || req.Mode != "resend" {
			writeWorkerError(w, http.StatusUnprocessableEntity, "provider_mismatch")
			return
		}
		if strings.TrimSpace(s.CustomerAdapterVersion) == "" {
			writeWorkerError(w, http.StatusServiceUnavailable, "internal_error")
			return
		}
		if req.ProviderVersion != s.CustomerAdapterVersion {
			writeWorkerError(w, http.StatusUnprocessableEntity, "provider_version_mismatch")
			return
		}
		if req.From != s.ResendFrom {
			writeWorkerError(w, http.StatusUnprocessableEntity, "from_mismatch")
			return
		}
		digest, derr := domain.ComputeApprovalDigest(payloadFromEmailRequest(req))
		if derr != nil || digest != req.PayloadDigest {
			writeWorkerError(w, http.StatusUnprocessableEntity, "digest_mismatch")
			return
		}
		if req.IdempotencyKey != IdempotencyKeyFor(req.ActionID, req.PayloadDigest) {
			writeWorkerError(w, http.StatusUnprocessableEntity, "idempotency_mismatch")
			return
		}
		out, err := s.Resend.SendCustomerEmail(r.Context(), req)
		if err != nil {
			writeProviderErrorDiag(w, err, diag)
			return
		}
		slog.Info("provider worker operation completed", "operation", "customer.send",
			"action_id", req.ActionID, "outcome", string(out.Outcome),
			"provider_message_id", out.ProviderMessageID, "diagnostic", out.Diagnostic,
			"duration_ms", time.Since(start).Milliseconds())
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/resend/customer-reconcile", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TenantID          string `json:"tenant_id"`
			ProviderMessageID string `json:"provider_message_id"`
		}
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, NotificationAudience, "customer.reconcile", raw)
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		if s.Resend == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "resend backend unavailable"})
			return
		}
		if strings.TrimSpace(req.ProviderMessageID) == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "provider_message_id required"})
			return
		}
		start := time.Now()
		out, err := s.Resend.RetrieveCustomerEmail(r.Context(), req.ProviderMessageID)
		if err != nil {
			writeProviderErrorDiag(w, err, workerDiag{Operation: "customer.reconcile", Transport: transportOf(s.Resend), Start: start})
			return
		}
		slog.Info("provider worker operation completed", "operation", "customer.reconcile",
			"outcome", string(out.Outcome), "provider_message_id", out.ProviderMessageID,
			"diagnostic", out.Diagnostic, "duration_ms", time.Since(start).Milliseconds())
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

// payloadFromEmailRequest rebuilds the canonical approval payload
// from a delivery request so the worker can recompute and compare
// the approved digest before invoking the provider adapter.
func payloadFromEmailRequest(req EmailDeliveryRequest) domain.ApprovalPayload {
	return domain.ApprovalPayload{
		TenantID: req.TenantID, Owner: req.Owner, Action: req.Action,
		Recipient: req.To, Subject: req.Subject, Body: req.TextBody,
		InvoiceID: req.InvoiceID, InvoiceNumber: req.InvoiceNumber,
		InvoiceRevision: req.InvoiceRevision,
		From:            req.From, Provider: req.Provider, Mode: req.Mode,
		ProviderVersion: req.ProviderVersion, Cc: req.Cc, Bcc: req.Bcc,
		HtmlBody: req.HtmlBody, MessageID: req.MessageID,
		InReplyTo: req.InReplyTo, References: req.References,
	}
}

type InferenceServer struct {
	Tokens    *security.CoreTokenVerifier
	Replay    ReplayChecker
	Inference InferenceOps
}

func (s *InferenceServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "inference"})
	})
	mux.HandleFunc("/v1/infer", func(w http.ResponseWriter, r *http.Request) {
		var req InferenceRequest
		raw, ok := readWorkerBody(w, r)
		if !ok {
			return
		}
		claims, err := serviceClaims(r, s.Tokens, s.Replay, InferenceAudience, "infer", raw)
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeWorkerBody(w, raw, &req) {
			return
		}
		if rejectTenantMismatch(w, req.TenantID, claims.Tenant) {
			return
		}
		req.TenantID = claims.Tenant
		if err := ValidateInferenceRequest(req); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		if s.Inference == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "inference backend unavailable"})
			return
		}
		out, err := s.Inference.Infer(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		if err := ValidateInferenceResponse(out); err != nil {
			if errors.Is(err, ErrInferenceEmptyResponse) {
				writeWorkerError(w, http.StatusBadGateway, "inference_empty_response")
				return
			}
			// Fixed safe diagnostic only: never echo validation detail
			// (which could embed response-derived content) to callers.
			writeWorkerError(w, http.StatusBadGateway, "inference_invalid_response")
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

var ErrUnauthorized = errors.New("provider worker: unauthorized")
