package host

import (
	"context"
	"strings"
	"testing"

	"github.com/pithomlabs/chase/internal/providers"
)

// The canary passes against the golden local Box through the host's
// real provider client (same path evidence verification uses).
func TestCanaryBoxVerifyPass(t *testing.T) {
	gw := newGoldenWorld(t)
	res, err := gw.host.RunCanary(context.Background())
	if err != nil {
		t.Fatalf("RunCanary: %v", err)
	}
	if !res.Passed {
		t.Fatalf("canary = %+v, want PASS", res)
	}
}

// A stubbed upstream 503 surfaces the precise failure class, code,
// upstream status, and correlation ID — and never passes.
func TestCanaryBoxVerifyFailUpstreamClass(t *testing.T) {
	gw := newGoldenWorld(t)
	stub := &stubBoxOps{fail: true, status: 503, real: gw.box}
	swapProviderOps(t, gw, stub, nil)
	res, err := gw.host.RunCanary(context.Background())
	if err != nil {
		t.Fatalf("RunCanary: %v", err)
	}
	if res.Passed {
		t.Fatalf("canary passed against failing Box stub: %+v", res)
	}
	if res.FailureClass != "upstream_http" || res.Code != "upstream_http_5xx" || res.UpstreamStatus != 503 {
		t.Fatalf("canary result = %+v, want upstream_http/upstream_http_5xx/503", res)
	}
	if res.RequestID == "" {
		t.Fatal("canary failure carries no worker request_id")
	}
}

// A hash mismatch is a validation failure using the same source
// checks as evidence verification.
func TestCanaryBoxVerifyHashMismatch(t *testing.T) {
	gw := newGoldenWorld(t)
	ctx := context.Background()
	var root, fileID, versionID string
	if err := gw.host.Pool.QueryRow(ctx, `SELECT box_root_id FROM chase_tenants WHERE id = $1`, DemoTenantID).Scan(&root); err != nil {
		t.Fatal(err)
	}
	if err := gw.host.Pool.QueryRow(ctx, `SELECT box_file_id, box_version_id FROM chase_documents WHERE tenant_id = $1 AND id = 'doc-sow'`, DemoTenantID).Scan(&fileID, &versionID); err != nil {
		t.Fatal(err)
	}
	res := CanaryBoxVerify(ctx, gw.host.Service.Providers, DemoTenantID, root, fileID, versionID, strings.Repeat("0", 64))
	if res.Passed || res.FailureClass != "validation_failure" || res.Code != "hash_mismatch" {
		t.Fatalf("canary result = %+v, want validation_failure/hash_mismatch", res)
	}
}

func TestCanaryBoxVerifyNilVerifier(t *testing.T) {
	res := CanaryBoxVerify(context.Background(), nil, "tenant", "root", "f", "v", "h")
	if res.Passed || res.FailureClass != "worker_internal" || res.Code != "provider_unavailable" {
		t.Fatalf("canary result = %+v, want worker_internal/provider_unavailable", res)
	}
}

// The concrete client type satisfies the canary's verifier surface.
var _ boxVerifier = (*providers.ProviderClient)(nil)
