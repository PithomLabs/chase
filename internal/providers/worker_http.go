package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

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
		return security.CoreTokenClaims{}, fmt.Errorf("Core token verifier unavailable")
	}
	tok := strings.TrimSpace(r.Header.Get(ServiceHeader))
	if tok == "" {
		return security.CoreTokenClaims{}, fmt.Errorf("Core token missing")
	}
	claims, err := verifier.Verify(r.Context(), tok, audience, operation)
	if err != nil {
		return security.CoreTokenClaims{}, err
	}
	if replay == nil {
		return security.CoreTokenClaims{}, fmt.Errorf("Core token replay checker unavailable")
	}
	if err := replay.Check(r.Context(), tok, audience, operation); err != nil {
		return security.CoreTokenClaims{}, err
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
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/box/evidence-index", func(w http.ResponseWriter, r *http.Request) {
		var req BoxUploadIndexRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "box.evidence-index")
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/upsert", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeUpsertRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.upsert")
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/pinecone/query", func(w http.ResponseWriter, r *http.Request) {
		var req PineconeQueryRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "pinecone.query")
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/v1/stripe/checkout", func(w http.ResponseWriter, r *http.Request) {
		var req StripeCheckoutRequest
		claims, err := serviceClaims(r, s.Tokens, s.Replay, ProviderAudience, "stripe.checkout")
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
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
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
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
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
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
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		if err := ValidateInferenceResponse(out); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

var ErrUnauthorized = errors.New("provider worker: unauthorized")
