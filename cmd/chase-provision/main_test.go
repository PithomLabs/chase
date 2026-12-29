package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/ownerapproval"
	"github.com/pithomlabs/chase/internal/ownerconfig"
)

func TestAmbientAuthorizationEnvVarDoesNotAuthorizeMutation(t *testing.T) {
	t.Setenv("CHASE_OWNER_AUTHORIZATION", "approved")
	dir := t.TempDir()
	if _, _, err := authorizeOperation("../../config/chase-config.json", dir, "live", "deploy"); err == nil {
		t.Fatal("ambient env var or missing approved plan allowed external mutation")
	}
}

func TestDeploymentPlanBindsStructuralTargetsAndKeyNames(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "config", "chase-config.json")
	m, err := ownerconfig.LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"CHASE_CORE_APP":                "chase-core",
		"CHASE_AGENT_APP":               "chase-agent",
		"CHASE_PROVIDER_WORKER_APP":     "chase-provider",
		"CHASE_NOTIFICATION_WORKER_APP": "chase-notification",
		"CHASE_INFERENCE_WORKER_APP":    "chase-inference",
		"NEON_PROJECT_ID":               "proj-1",
		"NEON_BRANCH_ID":                "branch-1",
		"NEON_BRANCH_NAME":              "main",
		"CHASE_TENANT_ID":               "tenant-acme-demo",
		"BOX_TENANT_ROOT_FOLDER_ID":     "box-root",
		"CHASE_GMAIL_SEND_MODE":         "resend",
		"CHASE_DELIVERY_FROM":           "CHASE <onboarding@resend.dev>",
		"RESEND_FROM":                   "CHASE <onboarding@resend.dev>",
	}
	now := time.Now().UTC().Truncate(time.Second)
	p, err := buildDeploymentPlan(m, manifestPath, values, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Targets) == 0 {
		t.Fatal("plan missing targets")
	}
	digest, err := p.ComputeDigest()
	if err != nil || digest == "" {
		t.Fatal(err)
	}
	joined := strings.Join(p.Operations, ",") + strings.Join(p.Migrations, ",")
	if strings.Contains(joined, "provision") || strings.Contains(joined, "seed") {
		t.Fatalf("plan authorizes out-of-scope operations: %s", joined)
	}
	if !strings.Contains(joined, "deploy") || !strings.Contains(joined, "migrate") || !strings.Contains(joined, "secrets") || !strings.Contains(joined, "000004_gmail_send_attempts.up.sql") {
		t.Fatalf("plan missing operations/migrations: %s", joined)
	}
	for _, a := range p.SeedActions {
		if strings.HasPrefix(a, "box-provision") || strings.HasPrefix(a, "pinecone-ensure") || strings.HasPrefix(a, "stripe-ensure") {
			t.Fatalf("functional seed action leaked into scoped plan: %s", a)
		}
	}
	if len(p.SecretKeys["core"]) == 0 || len(p.SecretKeys["provider-worker"]) == 0 {
		t.Fatalf("plan missing secret key names: %+v", p.SecretKeys)
	}
	if _, ok := p.SecretKeys["taskfile"]; !ok {
		t.Fatalf("taskfile secrets not scoped in plan: %+v", p.SecretKeys)
	}
	clone := func(in map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	// Structural change must change plan digest.
	changed := clone(values)
	changed["CHASE_CORE_APP"] = "chase-core-other"
	p2, err := buildDeploymentPlan(m, manifestPath, changed, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if p2.ConfigFingerprint != p.ConfigFingerprint {
		t.Fatal("unexpected manifest fingerprint change")
	}
	d2, _ := p2.ComputeDigest()
	if d2 == digest {
		t.Fatal("plan digest did not change when target app changed")
	}
	// Changing only a secret value must not change structural plan digest.
	changedSecret := clone(values)
	changedSecret["BOX_ACCESS_TOKEN"] = "different-secret-value"
	p3, err := buildDeploymentPlan(m, manifestPath, changedSecret, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	d3, _ := p3.ComputeDigest()
	if d3 != digest {
		t.Fatal("secret value change altered structural plan digest")
	}
	_ = ownerapproval.PlanVersion
}

func TestPlanBoundAuthorizationRejectsDriftAndReplay(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.json")
	manifest := `{"version":1,"keys":[
{"name":"CHASE_CORE_APP","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"CHASE_AGENT_APP","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"CHASE_PROVIDER_WORKER_APP","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"CHASE_NOTIFICATION_WORKER_APP","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"CHASE_INFERENCE_WORKER_APP","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"NEON_PROJECT_ID","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"NEON_BRANCH_NAME","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["taskfile"],"acquisition":"generated"},
{"name":"CHASE_TENANT_ID","profiles":["live"],"required_for":[],"secret":false,"format":"identifier","destinations":["core"],"acquisition":"generated"},
{"name":"CHASE_DATABASE_URL","profiles":["live"],"required_for":[],"secret":true,"format":"postgres_url","destinations":["core","taskfile"],"acquisition":"generated"}
]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"CHASE_CORE_APP":                "chase-core",
		"CHASE_AGENT_APP":               "chase-agent",
		"CHASE_PROVIDER_WORKER_APP":     "chase-provider-worker",
		"CHASE_NOTIFICATION_WORKER_APP": "chase-notification-worker",
		"CHASE_INFERENCE_WORKER_APP":    "chase-inference-worker",
		"NEON_PROJECT_ID":               "proj-1",
		"NEON_BRANCH_NAME":              "chase",
		"CHASE_TENANT_ID":               "tenant-acme-demo",
		"CHASE_DATABASE_URL":            "postgres://runtime:pw@db.example.test/chase?sslmode=verify-full",
	}
	if err := ownerconfig.WriteEnvFile(filepath.Join(dir, "live.env"), values); err != nil {
		t.Fatal(err)
	}
	m, err := ownerconfig.LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for k := range values {
		sources[k] = "generated"
	}
	if err := ownerconfig.SaveProvenance(dir, "live", ownerconfig.ProvenanceRecord{
		Version: 1, Profile: "live", UpdatedAt: time.Now().UTC(), Sources: sources,
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	plan, err := buildDeploymentPlan(m, manifestPath, values, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ownerapproval.SavePlan(filepath.Join(dir, "state"), plan)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]byte, 32)
	y := make([]byte, 32)
	priv.PublicKey.X.FillBytes(x)
	priv.PublicKey.Y.FillBytes(y)
	jwk := `{"kty":"EC","crv":"P-256","x":"` + base64.RawURLEncoding.EncodeToString(x) + `","y":"` + base64.RawURLEncoding.EncodeToString(y) + `"}`
	key, err := ownerapproval.ParseOwnerKeyJWK(jwk, "owner@example.test", "owner-sub", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerapproval.SaveOwnerKey(filepath.Join(dir, "state"), key); err != nil {
		t.Fatal(err)
	}
	approval := ownerapproval.Approval{
		Version: ownerapproval.ApprovalVersion, PlanDigest: saved.Digest, Profile: "live",
		OwnerEmail: "owner@example.test", OwnerSubject: "owner-sub", KeyID: key.KeyID,
		Scope: append([]string(nil), saved.Operations...), ExpiresAt: saved.ExpiresAt,
		Nonce: "nonce-1", IssuedAt: now,
	}
	sig, err := ownerapproval.SignMessageRaw(priv, approval.Payload().Message())
	if err != nil {
		t.Fatal(err)
	}
	approval.Signature = sig
	if err := ownerapproval.SaveApproval(filepath.Join(dir, "state"), approval); err != nil {
		t.Fatal(err)
	}
	// Plan drift after approval is rejected before any operation consumption.
	drifted := map[string]string{}
	for k, v := range values {
		drifted[k] = v
	}
	drifted["CHASE_CORE_APP"] = "chase-core-changed"
	if err := ownerconfig.WriteEnvFile(filepath.Join(dir, "live.env"), drifted); err != nil {
		t.Fatal(err)
	}
	if _, _, err := authorizeOperation(manifestPath, dir, "live", "deploy"); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("drifted plan accepted: %v", err)
	}
	if err := ownerconfig.WriteEnvFile(filepath.Join(dir, "live.env"), values); err != nil {
		t.Fatal(err)
	}
	// A valid Owner-signed approval authorizes each operation once.
	if _, _, err := authorizeOperation(manifestPath, dir, "live", "deploy"); err != nil {
		t.Fatalf("valid approval rejected: %v", err)
	}
	if _, _, err := authorizeOperation(manifestPath, dir, "live", "deploy"); err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("replayed operation accepted: %v", err)
	}
}

func TestCanaryPassedGate(t *testing.T) {
	if !canaryPassed("CANARY box_verify: PASS elapsed_ms=42\n") {
		t.Fatal("PASS line not accepted")
	}
	if canaryPassed("CANARY box_verify: FAIL class=upstream_http code=upstream_http_5xx\n") {
		t.Fatal("FAIL line accepted")
	}
	if canaryPassed("") {
		t.Fatal("empty output accepted")
	}
	if canaryPassed("CANARY box_verify: BLOCKED\n") {
		t.Fatal("BLOCKED line accepted")
	}
}
