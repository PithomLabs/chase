package security

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	IssuerCore             = "chase-core"
	AudienceAgentPoll      = "chase-agent-poll"
	AudienceAgentRun       = "chase-agent-run"
	AudienceProviderWorker = "chase-provider-worker"
	AudienceNotification   = "chase-notification-worker"
	AudienceInference      = "chase-inference-worker"

	ComponentAgent        = "chase-agent"
	ComponentProvider     = "chase-provider-worker"
	ComponentNotification = "chase-notification-worker"
	ComponentInference    = "chase-inference-worker"
)

var (
	ErrCoreTokenInvalid      = errors.New("security: Core token invalid")
	ErrCoreTokenExpired      = errors.New("security: Core token expired")
	ErrCoreTokenAudience     = errors.New("security: Core token audience mismatch")
	ErrCoreTokenOperation    = errors.New("security: Core token operation not permitted")
	ErrCoreTokenReplay       = errors.New("security: Core token replay rejected")
	ErrComponentTokenInvalid = errors.New("security: component token invalid")
	ErrComponentTokenExpired = errors.New("security: component token expired")
)

// CoreTokenClaims are minted only by CHASE Core and verified by components.
// Components receive only public verification keys, never Core's signing key.
type CoreTokenClaims struct {
	Issuer     string   `json:"iss"`
	Audience   string   `json:"aud"`
	Subject    string   `json:"sub"`
	Tenant     string   `json:"tenant"`
	Operations []string `json:"ops,omitempty"`
	RunID      string   `json:"run_id,omitempty"`
	IssuedAt   int64    `json:"iat"`
	ExpiresAt  int64    `json:"exp"`
	TokenID    string   `json:"jti"`
	KeyID      string   `json:"kid"`
}

func DecodeEd25519Material(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("security: key material required")
	}
	if b, err := hex.DecodeString(raw); err == nil && len(b) > 0 {
		return b, nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(raw); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	return nil, fmt.Errorf("security: key material must be base64 or hex")
}

func ParseEd25519PrivateKey(raw string) (ed25519.PrivateKey, error) {
	b, err := DecodeEd25519Material(raw)
	if err != nil {
		return nil, err
	}
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(append([]byte(nil), b...)), nil
	default:
		return nil, fmt.Errorf("security: Ed25519 private key must be 32-byte seed or 64-byte key")
	}
}

func ParseEd25519PublicKey(raw string) (ed25519.PublicKey, error) {
	b, err := DecodeEd25519Material(raw)
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("security: Ed25519 public key must be 32 bytes")
	}
	return ed25519.PublicKey(append([]byte(nil), b...)), nil
}

func PublicKeyString(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}

func randomTokenID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// CoreTokenIssuer holds CHASE Core's Ed25519 signing key. Never place it in an
// agent, worker, repository file, log, or evidence document.
type CoreTokenIssuer struct {
	private ed25519.PrivateKey
	keyID   string
	now     func() time.Time
}

func NewCoreTokenIssuer(private ed25519.PrivateKey, keyID string) (*CoreTokenIssuer, error) {
	if len(private) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("security: Ed25519 private key required")
	}
	if strings.TrimSpace(keyID) == "" {
		keyID = "core-v1"
	}
	return &CoreTokenIssuer{private: append(ed25519.PrivateKey(nil), private...), keyID: keyID, now: time.Now}, nil
}

func (i *CoreTokenIssuer) SetClock(now func() time.Time) {
	if now != nil {
		i.now = now
	}
}

func (i *CoreTokenIssuer) KeyID() string { return i.keyID }

func (i *CoreTokenIssuer) PublicKey() ed25519.PublicKey {
	return i.private.Public().(ed25519.PublicKey)
}

func (i *CoreTokenIssuer) Sign(claims CoreTokenClaims) (string, error) {
	if claims.Tenant == "" || claims.Subject == "" || claims.Audience == "" {
		return "", fmt.Errorf("%w: audience, subject, and tenant required", ErrCoreTokenInvalid)
	}
	now := i.now().UTC()
	if claims.IssuedAt == 0 {
		claims.IssuedAt = now.Unix()
	}
	if claims.ExpiresAt == 0 {
		claims.ExpiresAt = now.Add(5 * time.Minute).Unix()
	}
	if claims.ExpiresAt <= claims.IssuedAt {
		return "", fmt.Errorf("%w: expiry must be after issue time", ErrCoreTokenInvalid)
	}
	if claims.TokenID == "" {
		claims.TokenID = randomTokenID()
	}
	claims.Issuer = IssuerCore
	claims.KeyID = i.keyID
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	p := base64.RawURLEncoding.EncodeToString(payload)
	sig := ed25519.Sign(i.private, []byte(p))
	return p + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// CoreTokenVerifier verifies Core-issued tokens using public keys only.
type CoreTokenVerifier struct {
	keys map[string]ed25519.PublicKey
	now  func() time.Time
}

func NewCoreTokenVerifier(keys map[string]ed25519.PublicKey) (*CoreTokenVerifier, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("security: at least one Core verification key required")
	}
	cp := make(map[string]ed25519.PublicKey, len(keys))
	for kid, key := range keys {
		if strings.TrimSpace(kid) == "" || len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("security: invalid Core verification key %q", kid)
		}
		cp[kid] = append(ed25519.PublicKey(nil), key...)
	}
	return &CoreTokenVerifier{keys: cp, now: time.Now}, nil
}

func ParseCorePublicKeys(raw string) (map[string]ed25519.PublicKey, error) {
	out := map[string]ed25519.PublicKey{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("security: Core public key entries must be kid:base64")
		}
		pub, err := ParseEd25519PublicKey(kv[1])
		if err != nil {
			return nil, err
		}
		out[strings.TrimSpace(kv[0])] = pub
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("security: no Core public keys configured")
	}
	return out, nil
}

func (v *CoreTokenVerifier) SetClock(now func() time.Time) {
	if now != nil {
		v.now = now
	}
}

func (v *CoreTokenVerifier) Verify(ctx context.Context, raw, audience, operation string) (CoreTokenClaims, error) {
	var out CoreTokenClaims
	_ = ctx
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 2 {
		return out, ErrCoreTokenInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return out, ErrCoreTokenInvalid
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return out, ErrCoreTokenInvalid
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return out, ErrCoreTokenInvalid
	}
	key, ok := v.keys[out.KeyID]
	if !ok {
		return out, ErrCoreTokenInvalid
	}
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(key, []byte(parts[0]), sig) {
		return out, ErrCoreTokenInvalid
	}
	if out.Issuer != IssuerCore {
		return out, ErrCoreTokenInvalid
	}
	if out.Audience != audience {
		return out, ErrCoreTokenAudience
	}
	if out.Tenant == "" || out.Subject == "" || out.TokenID == "" {
		return out, ErrCoreTokenInvalid
	}
	now := v.now().UTC().Unix()
	if out.ExpiresAt <= now {
		return out, ErrCoreTokenExpired
	}
	if out.IssuedAt > now+60 {
		return out, ErrCoreTokenInvalid
	}
	if operation != "" {
		allowed := false
		for _, op := range out.Operations {
			if op == operation || op == "*" {
				allowed = true
				break
			}
		}
		if !allowed {
			return out, ErrCoreTokenOperation
		}
	}
	return out, nil
}

// ComponentClaims authenticate a component's own inbound call to Core.
type ComponentClaims struct {
	Component string `json:"component"`
	Tenant    string `json:"tenant"`
	Principal string `json:"principal,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"nonce"`
}

type ComponentSigner struct {
	component string
	private   ed25519.PrivateKey
}

func NewComponentSigner(component string, private ed25519.PrivateKey) (*ComponentSigner, error) {
	if component == "" || len(private) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("security: component name and Ed25519 private key required")
	}
	return &ComponentSigner{component: component, private: append(ed25519.PrivateKey(nil), private...)}, nil
}

func (s *ComponentSigner) Component() string { return s.component }

func (s *ComponentSigner) Sign(tenant string, now time.Time) (string, error) {
	if tenant == "" {
		return "", fmt.Errorf("%w: tenant required", ErrComponentTokenInvalid)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	claims := ComponentClaims{
		Component: s.component, Tenant: tenant, Principal: s.component,
		IssuedAt: now.Unix(), ExpiresAt: now.Add(2 * time.Minute).Unix(),
		Nonce: randomTokenID(),
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	p := base64.RawURLEncoding.EncodeToString(raw)
	return p + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(s.private, []byte(p))), nil
}

type ComponentVerifier struct {
	keys map[string]ed25519.PublicKey
	now  func() time.Time
}

func NewComponentVerifier(keys map[string]ed25519.PublicKey) (*ComponentVerifier, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("security: at least one component public key required")
	}
	return &ComponentVerifier{keys: keys, now: time.Now}, nil
}

func (v *ComponentVerifier) SetClock(now func() time.Time) {
	if now != nil {
		v.now = now
	}
}

func (v *ComponentVerifier) Verify(raw, expectedComponent string) (ComponentClaims, error) {
	var out ComponentClaims
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 2 {
		return out, ErrComponentTokenInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return out, ErrComponentTokenInvalid
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return out, ErrComponentTokenInvalid
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return out, ErrComponentTokenInvalid
	}
	if expectedComponent != "" && out.Component != expectedComponent {
		return out, ErrComponentTokenInvalid
	}
	key, ok := v.keys[out.Component]
	if !ok || len(sig) != ed25519.SignatureSize || !ed25519.Verify(key, []byte(parts[0]), sig) {
		return out, ErrComponentTokenInvalid
	}
	now := v.now().UTC().Unix()
	if out.ExpiresAt <= now {
		return out, ErrComponentTokenExpired
	}
	if out.Tenant == "" || out.Nonce == "" {
		return out, ErrComponentTokenInvalid
	}
	return out, nil
}

// NonceHash binds a component request nonce to its component for replay
// bookkeeping.
func NonceHash(component, nonce string) string {
	sum := sha256.Sum256([]byte(component + "\x1f" + nonce))
	return hex.EncodeToString(sum[:])
}
