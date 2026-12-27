package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	SendApprovalNeeded(ctx context.Context, req ResendRequest) (ResendResponse, error)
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
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed json"})
		return false
	}
	return true
}

func serviceClaims(r *http.Request, codec *security.ServiceTokenCodec, audience string) (security.ServiceClaims, error) {
	if codec == nil {
		return security.ServiceClaims{}, fmt.Errorf("service token codec unavailable")
	}
	tok := strings.TrimSpace(r.Header.Get(ServiceHeader))
	if tok == "" {
		return security.ServiceClaims{}, fmt.Errorf("service token missing")
	}
	return codec.Verify(tok, audience)
}

func rejectTenantMismatch(w http.ResponseWriter, bodyTenant, tokenTenant string) bool {
	if bodyTenant != "" && bodyTenant != tokenTenant {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "tenant does not match authenticated service token"})
		return true
	}
	return false
}

type ProviderServer struct {
	Tokens   *security.ServiceTokenCodec
	Box      BoxOps
	Pinecone PineconeOps
	Stripe   StripeOps
}

const ProviderAudience = "chase-provider-worker"

func (s *ProviderServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "provider"})
	})
	mux.HandleFunc("/v1/box/verify", func(w http.ResponseWriter, r *http.Request) {
		var req BoxVerifyRequest
		claims, err := serviceClaims(r, s.Tokens, ProviderAudience)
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
		claims, err := serviceClaims(r, s.Tokens, ProviderAudience)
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
		claims, err := serviceClaims(r, s.Tokens, ProviderAudience)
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
		if req.Namespace == "" {
			req.Namespace = claims.Tenant
		}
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
		claims, err := serviceClaims(r, s.Tokens, ProviderAudience)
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
		if req.Namespace == "" {
			req.Namespace = claims.Tenant
		}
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
		claims, err := serviceClaims(r, s.Tokens, ProviderAudience)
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
	Tokens *security.ServiceTokenCodec
	Resend ResendOps
}

const NotificationAudience = "chase-notification-worker"

func (s *NotificationServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "notification"})
	})
	mux.HandleFunc("/v1/resend/approval-needed", func(w http.ResponseWriter, r *http.Request) {
		var req ResendRequest
		claims, err := serviceClaims(r, s.Tokens, NotificationAudience)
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
		if s.Resend == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "resend backend unavailable"})
			return
		}
		out, err := s.Resend.SendApprovalNeeded(r.Context(), req)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

type InferenceServer struct {
	Tokens    *security.ServiceTokenCodec
	Inference InferenceOps
}

const InferenceAudience = "chase-inference-worker"

func (s *InferenceServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "worker": "inference"})
	})
	mux.HandleFunc("/v1/infer", func(w http.ResponseWriter, r *http.Request) {
		var req InferenceRequest
		claims, err := serviceClaims(r, s.Tokens, InferenceAudience)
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
		if s.Inference == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "inference backend unavailable"})
			return
		}
		out, err := s.Inference.Infer(r.Context(), req)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	return mux
}

var ErrUnauthorized = errors.New("provider worker: unauthorized")
