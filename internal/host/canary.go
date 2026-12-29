package host

import (
	"context"
	"errors"
	"time"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// CanaryResult is the outcome of the synthetic deployment BoxVerify.
// All fields are safe enums/numbers/identifiers — never provider
// bodies, headers, or document content.
type CanaryResult struct {
	Passed         bool
	FailureClass   string
	Code           string
	UpstreamStatus int
	Transport      string
	RequestID      string
	Elapsed        time.Duration
}

// boxVerifier matches the ProviderClient surface the canary uses.
type boxVerifier interface {
	BoxVerify(ctx context.Context, req providers.BoxVerifyRequest) (providers.BoxVerifyResponse, error)
}

// CanaryBoxVerify runs one read-only BoxVerify through the caller's
// real provider client (same worker authentication path and
// operation as evidence verification) and applies the same post-fetch
// source checks via app.ValidateFetchedBoxResponse.
func CanaryBoxVerify(ctx context.Context, v boxVerifier, tenantID, tenantRoot, fileID, versionID, wantHash string) CanaryResult {
	start := time.Now()
	res := CanaryResult{}
	if v == nil {
		res.FailureClass, res.Code = "worker_internal", "provider_unavailable"
		res.Elapsed = time.Since(start)
		return res
	}
	resp, err := v.BoxVerify(ctx, providers.BoxVerifyRequest{
		TenantID: tenantID, TenantRootID: tenantRoot,
		BoxFileID: fileID, BoxVersionID: versionID,
	})
	res.Elapsed = time.Since(start)
	if err != nil {
		res.FailureClass, res.Code = "worker_internal", "provider_error"
		var ce *providers.ProviderCallError
		var he *providers.ProviderHTTPError
		switch {
		case errors.As(err, &ce):
			res.Code = ce.Code
			res.UpstreamStatus = ce.UpstreamStatus
			res.Transport = ce.Transport
			res.RequestID = ce.RequestID
			res.FailureClass = ce.FailureClass
			if res.FailureClass == "" {
				if ce.UpstreamStatus > 0 {
					res.FailureClass = "upstream_http"
				} else {
					res.FailureClass = "worker_internal"
				}
			}
		case errors.As(err, &he):
			res.Code = "upstream_http"
			res.UpstreamStatus = he.Status
			res.FailureClass = "upstream_http"
		}
		return res
	}
	doc := domain.Document{BoxFileID: fileID, BoxVersionID: versionID, ContentHash: wantHash}
	if code := app.ValidateFetchedBoxResponse(doc, resp); code != "" {
		res.FailureClass, res.Code = "validation_failure", code
		return res
	}
	res.Passed = true
	return res
}

// RunCanary verifies the registered SOW document (doc-sow) through
// the host's real provider client. Read-only: one BoxVerify call, no
// writes, no workers or listeners started by this path.
func (h *Host) RunCanary(ctx context.Context) (CanaryResult, error) {
	tenantID := h.Cfg.TenantID
	var root, fileID, versionID, wantHash string
	err := store.InTenantTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		if err := db.QueryRow(ctx, `SELECT box_root_id FROM chase_tenants WHERE id = $1`, tenantID).Scan(&root); err != nil {
			return err
		}
		return db.QueryRow(ctx, `SELECT box_file_id, box_version_id, content_hash FROM chase_documents WHERE tenant_id = $1 AND id = 'doc-sow'`, tenantID).Scan(&fileID, &versionID, &wantHash)
	})
	if err != nil {
		return CanaryResult{}, err
	}
	var verifier boxVerifier
	if h.Service != nil && h.Service.Providers != nil {
		verifier = h.Service.Providers
	}
	return CanaryBoxVerify(ctx, verifier, tenantID, root, fileID, versionID, wantHash), nil
}
