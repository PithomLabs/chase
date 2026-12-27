package ownerapproval

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/safeio"
)

type ApprovalPayload struct {
	PlanDigest string    `json:"plan_digest"`
	Profile    string    `json:"profile"`
	OwnerEmail string    `json:"owner_email"`
	Scope      []string  `json:"scope"`
	ExpiresAt  time.Time `json:"expires_at"`
	Nonce      string    `json:"nonce"`
}

func (p ApprovalPayload) normalized() ApprovalPayload {
	p.Scope = append([]string(nil), p.Scope...)
	sort.Strings(p.Scope)
	p.ExpiresAt = p.ExpiresAt.UTC().Truncate(time.Second)
	return p
}

// Message returns the exact UTF-8 string signed by the Owner-held browser key.
func (p ApprovalPayload) Message() string {
	raw, _ := json.Marshal(p.normalized())
	return string(raw)
}

type Approval struct {
	Version      int       `json:"version"`
	PlanDigest   string    `json:"plan_digest"`
	Profile      string    `json:"profile"`
	OwnerEmail   string    `json:"owner_email"`
	OwnerSubject string    `json:"owner_subject,omitempty"`
	KeyID        string    `json:"key_id"`
	Scope        []string  `json:"scope"`
	ExpiresAt    time.Time `json:"expires_at"`
	Nonce        string    `json:"nonce"`
	IssuedAt     time.Time `json:"issued_at"`
	Signature    string    `json:"signature"`
}

func (a Approval) Payload() ApprovalPayload {
	return ApprovalPayload{
		PlanDigest: a.PlanDigest, Profile: a.Profile, OwnerEmail: a.OwnerEmail,
		Scope: append([]string(nil), a.Scope...), ExpiresAt: a.ExpiresAt, Nonce: a.Nonce,
	}
}

func (a Approval) HasOperation(op string) bool {
	for _, o := range a.Scope {
		if o == op {
			return true
		}
	}
	return false
}

type OwnerKey struct {
	Version      int       `json:"version"`
	OwnerEmail   string    `json:"owner_email"`
	OwnerSubject string    `json:"owner_subject,omitempty"`
	KeyID        string    `json:"key_id"`
	Kty          string    `json:"kty"`
	Crv          string    `json:"crv"`
	X            string    `json:"x"`
	Y            string    `json:"y"`
	RegisteredAt time.Time `json:"registered_at"`
}

func keyPath(stateDir string) string { return filepath.Join(stateDir, "owner-key.json") }

func ApprovalPath(stateDir, planDigest string) string {
	return filepath.Join(stateDir, "approvals", planDigest+".json")
}

func decodedCoord(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(s), "="))
}

// ParseOwnerKeyJWK parses a public EC P-256 JWK and rejects any private
// component (d) or non-P-256 key.
func ParseOwnerKeyJWK(raw string, ownerEmail, ownerSubject string, now time.Time) (OwnerKey, error) {
	var doc struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		D   string `json:"d"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		// Browsers may include optional JWK members (key_ops/ext/alg). Re-parse
		// permissively while still rejecting any private component.
		var loose map[string]any
		if jerr := json.Unmarshal([]byte(raw), &loose); jerr != nil {
			return OwnerKey{}, fmt.Errorf("invalid owner public JWK")
		}
		if _, hasD := loose["d"]; hasD {
			return OwnerKey{}, fmt.Errorf("private JWK component rejected")
		}
		doc.Kty, _ = loose["kty"].(string)
		doc.Crv, _ = loose["crv"].(string)
		doc.X, _ = loose["x"].(string)
		doc.Y, _ = loose["y"].(string)
	}
	if doc.D != "" {
		return OwnerKey{}, fmt.Errorf("private JWK component rejected")
	}
	if doc.Kty != "EC" || doc.Crv != "P-256" || doc.X == "" || doc.Y == "" {
		return OwnerKey{}, fmt.Errorf("Owner key must be a public EC P-256 JWK")
	}
	xb, err := decodedCoord(doc.X)
	if err != nil || len(xb) != 32 {
		return OwnerKey{}, fmt.Errorf("invalid Owner key X coordinate")
	}
	yb, err := decodedCoord(doc.Y)
	if err != nil || len(yb) != 32 {
		return OwnerKey{}, fmt.Errorf("invalid Owner key Y coordinate")
	}
	x := new(big.Int).SetBytes(xb)
	y := new(big.Int).SetBytes(yb)
	if !elliptic.P256().IsOnCurve(x, y) {
		return OwnerKey{}, fmt.Errorf("Owner key point is not on P-256")
	}
	if strings.TrimSpace(ownerEmail) == "" {
		return OwnerKey{}, fmt.Errorf("Owner email required for key registration")
	}
	sum := sha256.Sum256(append(append([]byte(nil), xb...), yb...))
	return OwnerKey{
		Version: 1, OwnerEmail: ownerEmail, OwnerSubject: ownerSubject,
		KeyID: hex.EncodeToString(sum[:16]), Kty: doc.Kty, Crv: doc.Crv,
		X: doc.X, Y: doc.Y, RegisteredAt: now.UTC(),
	}, nil
}

func (k OwnerKey) PublicKey() (*ecdsa.PublicKey, error) {
	xb, err := decodedCoord(k.X)
	if err != nil {
		return nil, err
	}
	yb, err := decodedCoord(k.Y)
	if err != nil {
		return nil, err
	}
	x := new(big.Int).SetBytes(xb)
	y := new(big.Int).SetBytes(yb)
	if !elliptic.P256().IsOnCurve(x, y) {
		return nil, fmt.Errorf("registered Owner key invalid")
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, nil
}

func SaveOwnerKey(stateDir string, key OwnerKey) error {
	if err := safeio.EnsureDir(stateDir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(key, "", "  ")
	if err != nil {
		return err
	}
	return safeio.WriteFileAtomic(keyPath(stateDir), raw, 0o600)
}

func LoadOwnerKey(stateDir string) (OwnerKey, error) {
	raw, err := safeio.ReadFile(keyPath(stateDir), 0o600, true)
	if err != nil {
		return OwnerKey{}, fmt.Errorf("Owner approval key unavailable: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var key OwnerKey
	if err := dec.Decode(&key); err != nil {
		return OwnerKey{}, fmt.Errorf("Owner approval key malformed")
	}
	if key.OwnerEmail == "" || key.KeyID == "" {
		return OwnerKey{}, fmt.Errorf("Owner approval key incomplete")
	}
	if _, err := key.PublicKey(); err != nil {
		return OwnerKey{}, err
	}
	return key, nil
}

// VerifyRawP256Signature verifies a WebCrypto-style raw r||s P-256 signature.
func VerifyRawP256Signature(pub *ecdsa.PublicKey, message, signature []byte) bool {
	if pub == nil || len(signature) != 64 {
		return false
	}
	r := new(big.Int).SetBytes(signature[:32])
	s := new(big.Int).SetBytes(signature[32:])
	if r.Sign() <= 0 || s.Sign() <= 0 {
		return false
	}
	sum := sha256.Sum256(message)
	return ecdsa.Verify(pub, sum[:], r, s)
}

func SaveApproval(stateDir string, approval Approval) error {
	if approval.Version == 0 {
		approval.Version = ApprovalVersion
	}
	if approval.PlanDigest == "" {
		return fmt.Errorf("approval plan digest required")
	}
	if err := safeio.EnsureDir(filepath.Join(stateDir, "approvals"), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(approval, "", "  ")
	if err != nil {
		return err
	}
	return safeio.WriteFileAtomic(ApprovalPath(stateDir, approval.PlanDigest), raw, 0o600)
}

func LoadApproval(stateDir, planDigest string) (Approval, error) {
	raw, err := safeio.ReadFile(ApprovalPath(stateDir, planDigest), 0o600, true)
	if err != nil {
		return Approval{}, fmt.Errorf("Owner approval unavailable: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var a Approval
	if err := dec.Decode(&a); err != nil {
		return Approval{}, fmt.Errorf("Owner approval malformed")
	}
	return a, nil
}

// VerifyApproval checks origin (Owner-held key signature), plan digest, scope,
// and expiry. It never accepts an unsigned or agent-ambient authorization.
func VerifyApproval(stateDir string, plan Plan, approval Approval, operation string, now time.Time) error {
	planDigest, err := plan.ComputeDigest()
	if err != nil {
		return err
	}
	if plan.Digest == "" || plan.Digest != planDigest {
		return fmt.Errorf("deployment plan digest invalid")
	}
	if plan.Profile != "live" || approval.Profile != "live" {
		return fmt.Errorf("only live deployment plans can be approved")
	}
	if approval.PlanDigest != planDigest {
		return fmt.Errorf("Owner approval is for a different deployment plan")
	}
	if !plan.HasOperation(operation) || !approval.HasOperation(operation) {
		return fmt.Errorf("operation %q is not in the approved plan scope", operation)
	}
	if strings.TrimSpace(approval.Nonce) == "" || strings.TrimSpace(approval.Signature) == "" {
		return fmt.Errorf("Owner approval is incomplete")
	}
	if approval.ExpiresAt.IsZero() || !approval.ExpiresAt.After(now.UTC()) {
		return fmt.Errorf("Owner approval expired")
	}
	if approval.ExpiresAt.After(plan.ExpiresAt.Add(time.Second)) {
		return fmt.Errorf("Owner approval expiry exceeds plan expiry")
	}
	if plan.ExpiresAt.Before(now.UTC()) {
		return fmt.Errorf("deployment plan expired")
	}
	key, err := LoadOwnerKey(stateDir)
	if err != nil {
		return err
	}
	if key.KeyID != approval.KeyID || key.OwnerEmail != approval.OwnerEmail {
		return fmt.Errorf("Owner approval key does not match the registered Owner")
	}
	if approval.OwnerSubject != "" && key.OwnerSubject != "" && approval.OwnerSubject != key.OwnerSubject {
		return fmt.Errorf("Owner subject mismatch")
	}
	pub, err := key.PublicKey()
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(approval.Signature, "="))
	if err != nil {
		return fmt.Errorf("Owner approval signature malformed")
	}
	msg := approval.Payload().Message()
	if !VerifyRawP256Signature(pub, []byte(msg), sig) {
		return fmt.Errorf("Owner approval signature verification failed")
	}
	return nil
}

// ConsumeApproval atomically spends one operation from a verified approval so
// the same approved operation cannot be replayed.
func ConsumeApproval(stateDir string, plan Plan, approval Approval, operation string, now time.Time) error {
	if err := VerifyApproval(stateDir, plan, approval, operation, now); err != nil {
		return err
	}
	digest, err := plan.ComputeDigest()
	if err != nil {
		return err
	}
	marker := filepath.Join(stateDir, "consumed", digest, operation+".json")
	body, _ := json.Marshal(map[string]any{
		"plan_digest": digest, "operation": operation,
		"consumed_at": now.UTC(), "nonce": approval.Nonce,
	})
	err = safeio.CreateExclusive(marker, body, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("approved operation %q was already consumed; a new plan/approval is required", operation)
		}
		return fmt.Errorf("consume approval marker: %w", err)
	}
	return nil
}

// RequireApprovedOperation verifies the saved plan is unchanged, loads its
// Owner approval, and consumes the requested operation atomically.
func RequireApprovedOperation(stateDir string, currentPlan Plan, operation string, now time.Time) (Plan, Approval, error) {
	saved, err := LoadPlan(stateDir)
	if err != nil {
		return Plan{}, Approval{}, err
	}
	if err := VerifyPlanUnchanged(saved, currentPlan); err != nil {
		return Plan{}, Approval{}, err
	}
	approval, err := LoadApproval(stateDir, saved.Digest)
	if err != nil {
		return Plan{}, Approval{}, err
	}
	if err := ConsumeApproval(stateDir, saved, approval, operation, now); err != nil {
		return Plan{}, Approval{}, err
	}
	return saved, approval, nil
}

// SignMessageRaw is a test/helper signer for the P-256 approval message.
func SignMessageRaw(priv *ecdsa.PrivateKey, message string) (string, error) {
	if priv == nil {
		return "", fmt.Errorf("private key required")
	}
	sum := sha256.Sum256([]byte(message))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		return "", err
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
