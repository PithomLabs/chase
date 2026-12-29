package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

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
	var ae *workerAuthError
	if errors.As(err, &ae) {
		writeWorkerError(w, ae.status, ae.code)
		return
	}
	writeWorkerError(w, http.StatusUnauthorized, "token_rejected")
}

// writeProviderError maps a backend error to a safe envelope. Deterministic
// Box validation sentinels become non-retryable 422 codes; upstream HTTP,
// timeout, and transport failures become retryable 502/504 codes.
func writeProviderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrBoxRootRequired):
		writeWorkerError(w, http.StatusUnprocessableEntity, "box_root_required")
	case errors.Is(err, ErrBoxMetadataMismatch):
		writeWorkerError(w, http.StatusUnprocessableEntity, "box_metadata_mismatch")
	case errors.Is(err, ErrBoxOutsideRoot):
		writeWorkerError(w, http.StatusUnprocessableEntity, "box_outside_root")
	case errors.Is(err, ErrBoxExtractionFailed):
		writeWorkerError(w, http.StatusUnprocessableEntity, "box_extraction_failed")
	case errors.Is(err, ErrInferenceTokenLimit):
		writeWorkerError(w, http.StatusBadGateway, "inference_token_limit")
	default:
		var httpErr *ProviderHTTPError
		var netErr net.Error
		switch {
		case errors.As(err, &httpErr):
			switch {
			case httpErr.Status == http.StatusTooManyRequests:
				writeWorkerErrorRetryAfter(w, http.StatusBadGateway, "upstream_http_429", httpErr.RetryAfter)
			case httpErr.Status >= 500:
				writeWorkerErrorRetryAfter(w, http.StatusBadGateway, "upstream_http_5xx", httpErr.RetryAfter)
			default:
				writeWorkerError(w, http.StatusBadGateway, "upstream_http_4xx")
			}
		case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
			writeWorkerError(w, http.StatusGatewayTimeout, "timeout")
		case errors.As(err, &netErr):
			writeWorkerError(w, http.StatusBadGateway, "transport_error")
		default:
			writeWorkerError(w, http.StatusBadGateway, "internal_error")
		}
	}
}

func decodeBounded(w http.ResponseWriter, r *http.Request, out any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, MaxWorkerBody+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body unreadable"})
		return false
	}
	if len(raw) > MaxWorkerBody {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "body too large"})
		return false
	}
	if strings.TrimSpace(string(raw)) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty json body"})
		return false
	}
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

func serviceClaims(r *http.Request, verifier *security.CoreTokenVerifier, replay ReplayChecker, audience, operation string) (security.CoreTokenClaims, error) {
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
	if err := replay.Check(r.Context(), tok, audience, operation); err != nil {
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
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "box.verify")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
		out, err := s.Box.Verify(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/box/evidence-index", func(w http.ResponseWriter, r *http.Request) {
		var req BoxUploadIndexRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "box.evidence-index")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
		out, err := s.Box.UploadIndex(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/upsert", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeUpsertRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.upsert")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
		out, err := s.Pinecone.Upsert(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/query", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeQueryRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.query")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
		out, err := s.Pinecone.Query(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/stripe/checkout", func(w http.ResponseWriter, r *http.Request) {
		var req StripeCheckoutRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "stripe.checkout")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
		out, err := s.Stripe.CreateCheckout(r.Context(), req)
		if err != nil {
			writeProviderError(w, err)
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
}

func (s *NotificationServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "notification"})
	})
	mux.HandleFunc("/v1/resend/approval-needed", func(w http.ResponseWriter, r *http.Request) {
		var req ResendRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, NotificationAudience, "resend.approval-needed")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
	return mux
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
		claims, err := serviceClaims(r, s.Tokens, s.Replay, InferenceAudience, "infer")
		if err != nil {
			writeWorkerAuthError(w, err)
			return
		}
		if !decodeBounded(w, r, &req) {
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
