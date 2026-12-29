// Package ownerapproval implements plan-bound, expiring, single-use Owner
// authorization for CHASE live infrastructure mutations. Approval signatures
// are verified against an Owner-held ECDSA P-256 browser signing key
// registered through the OIDC-authenticated approval server; agent-written
// approval files and ambient environment variables are never accepted.
package ownerapproval

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/pithomlabs/chase/internal/safeio"
)

const (
	PlanVersion     = 1
	ApprovalVersion = 1
)

// PlanExpiry is the fixed expiry stamped on generated deployment
// plans (Owner-directed: 2027-02-28, end of day UTC). Plans are
// short-lived credentials in effect; the long window exists so a
// reviewed digest stays signable across the demo preparation
// period. Generation after this instant fails closed.
func PlanExpiry() time.Time {
	return time.Date(2027, time.February, 28, 23, 59, 59, 0, time.UTC)
}

type Target struct {
	Service string `json:"service"`
	Kind    string `json:"kind"` // fly-app, sprite, neon-database
	Name    string `json:"name"`
}

type Plan struct {
	Version    int                 `json:"version"`
	Profile    string              `json:"profile"`
	IssuedAt   time.Time           `json:"issued_at"`
	ExpiresAt  time.Time           `json:"expires_at"`
	Targets    []Target            `json:"targets"`
	Operations []string            `json:"operations"`
	Migrations []string            `json:"migrations"`
	SecretKeys map[string][]string `json:"secret_keys"`
	// PublicConfig binds exact non-secret configuration values
	// (sender identity + send mode) into the digest and the
	// approval page. Whitelisted keys only — secret values never
	// enter the plan.
	PublicConfig      map[string]string `json:"public_config,omitempty"`
	SeedActions       []string          `json:"seed_actions"`
	ConfigFingerprint string            `json:"config_fingerprint"`
	Digest            string            `json:"digest,omitempty"`
}

func NormalizePlan(p Plan) Plan {
	p.IssuedAt = p.IssuedAt.UTC().Truncate(time.Second)
	p.ExpiresAt = p.ExpiresAt.UTC().Truncate(time.Second)
	sort.Slice(p.Targets, func(i, j int) bool {
		if p.Targets[i].Service != p.Targets[j].Service {
			return p.Targets[i].Service < p.Targets[j].Service
		}
		if p.Targets[i].Kind != p.Targets[j].Kind {
			return p.Targets[i].Kind < p.Targets[j].Kind
		}
		return p.Targets[i].Name < p.Targets[j].Name
	})
	sort.Strings(p.Operations)
	sort.Strings(p.Migrations)
	sort.Strings(p.SeedActions)
	if p.SecretKeys != nil {
		keys := make(map[string][]string, len(p.SecretKeys))
		for k, v := range p.SecretKeys {
			cp := append([]string(nil), v...)
			sort.Strings(cp)
			keys[k] = cp
		}
		p.SecretKeys = keys
	}
	if p.PublicConfig != nil {
		pub := make(map[string]string, len(p.PublicConfig))
		for k, v := range p.PublicConfig {
			pub[k] = v
		}
		p.PublicConfig = pub
	}
	return p
}

func canonicalPlanBytes(p Plan) ([]byte, error) {
	p = NormalizePlan(p)
	p.Digest = ""
	return json.Marshal(p)
}

func (p Plan) ComputeDigest() (string, error) {
	raw, err := canonicalPlanBytes(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (p Plan) WithDigest() (Plan, error) {
	d, err := p.ComputeDigest()
	if err != nil {
		return Plan{}, err
	}
	p.Digest = d
	return p, nil
}

func (p Plan) HasOperation(op string) bool {
	for _, o := range p.Operations {
		if o == op {
			return true
		}
	}
	return false
}

func PlanPath(stateDir string) string { return filepath.Join(stateDir, "live-plan.json") }

func SavePlan(stateDir string, p Plan) (Plan, error) {
	if p.Version == 0 {
		p.Version = PlanVersion
	}
	p = NormalizePlan(p)
	if p.Profile != "live" {
		return Plan{}, fmt.Errorf("only live deployment plans are approvable")
	}
	if p.IssuedAt.IsZero() || p.ExpiresAt.IsZero() || !p.ExpiresAt.After(p.IssuedAt) {
		return Plan{}, fmt.Errorf("plan expiry must be after issue time")
	}
	if len(p.Targets) == 0 || len(p.Operations) == 0 {
		return Plan{}, fmt.Errorf("plan targets and operations required")
	}
	if err := safeio.EnsureDir(stateDir, 0o700); err != nil {
		return Plan{}, err
	}
	withDigest, err := p.WithDigest()
	if err != nil {
		return Plan{}, err
	}
	raw, err := json.MarshalIndent(withDigest, "", "  ")
	if err != nil {
		return Plan{}, err
	}
	if err := safeio.WriteFileAtomic(PlanPath(stateDir), raw, 0o600); err != nil {
		return Plan{}, err
	}
	return withDigest, nil
}

func LoadPlan(stateDir string) (Plan, error) {
	raw, err := safeio.ReadFile(PlanPath(stateDir), 0o600, true)
	if err != nil {
		return Plan{}, fmt.Errorf("deployment plan unavailable: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		return Plan{}, fmt.Errorf("deployment plan malformed")
	}
	recomputed, err := p.ComputeDigest()
	if err != nil {
		return Plan{}, err
	}
	if p.Digest == "" || p.Digest != recomputed {
		return Plan{}, fmt.Errorf("deployment plan digest mismatch")
	}
	return p, nil
}

// VerifyPlanUnchanged rejects any plan drift from the saved approved plan.
func VerifyPlanUnchanged(saved, current Plan) error {
	sd, err := saved.ComputeDigest()
	if err != nil {
		return err
	}
	cd, err := current.ComputeDigest()
	if err != nil {
		return err
	}
	if sd != cd || saved.Digest != "" && saved.Digest != cd {
		return fmt.Errorf("deployment plan changed after approval; generate and approve a new plan")
	}
	return nil
}
