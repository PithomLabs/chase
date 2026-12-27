package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrServiceTokenInvalid  = errors.New("security: service token invalid")
	ErrServiceTokenExpired  = errors.New("security: service token expired")
	ErrServiceTokenAudience = errors.New("security: service token audience mismatch")
)

// ServiceClaims binds a short-lived internal CHASE service token to a tenant
// and audience. This is CHASE's own component-to-component authorization; it is
// not a replacement for Miniapp Studio's tenant/principal authorization.
type ServiceClaims struct {
	Tenant    string `json:"tenant"`
	Principal string `json:"principal"`
	Audience  string `json:"aud"`
	Role      string `json:"role,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	ExpiresAt int64  `json:"exp"`
}

type ServiceTokenCodec struct {
	secret []byte
	now    func() time.Time
}

func NewServiceTokenCodec(secret []byte) (*ServiceTokenCodec, error) {
	if len(secret) < 32 {
		return nil, fmt.Errorf("security: service token secret must be at least 32 bytes")
	}
	return &ServiceTokenCodec{secret: append([]byte(nil), secret...), now: time.Now}, nil
}

func (c *ServiceTokenCodec) SetClock(now func() time.Time) {
	if now != nil {
		c.now = now
	}
}

func (c *ServiceTokenCodec) Sign(claims ServiceClaims) (string, error) {
	if strings.TrimSpace(claims.Tenant) == "" || strings.TrimSpace(claims.Audience) == "" {
		return "", fmt.Errorf("%w: tenant and audience required", ErrServiceTokenInvalid)
	}
	if claims.ExpiresAt == 0 {
		claims.ExpiresAt = c.now().Add(5 * time.Minute).Unix()
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

func (c *ServiceTokenCodec) Verify(token, audience string) (ServiceClaims, error) {
	var out ServiceClaims
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return out, ErrServiceTokenInvalid
	}
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(parts[0]))
	want := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(got, want) {
		return out, ErrServiceTokenInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return out, ErrServiceTokenInvalid
	}
	if strings.TrimSpace(out.Tenant) == "" || strings.TrimSpace(out.Principal) == "" {
		return out, ErrServiceTokenInvalid
	}
	if out.Audience != audience {
		return out, ErrServiceTokenAudience
	}
	if c.now().Unix() >= out.ExpiresAt {
		return out, ErrServiceTokenExpired
	}
	return out, nil
}

// SignHexSecret is a convenience for deployment configs that provide a
// base64/hex secret through the Taskfile.
func ParseServiceSecret(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("security: service token secret required")
	}
	if key, err := ParseKey(raw); err == nil {
		return key, nil
	}
	if len(raw) >= 32 {
		return []byte(raw), nil
	}
	return nil, fmt.Errorf("security: service token secret must be at least 32 bytes or a 32-byte key")
}
