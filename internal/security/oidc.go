package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
)

var (
	ErrOIDCNonce = errors.New("security: OIDC nonce mismatch")
	ErrOIDCEmail = errors.New("security: OIDC email missing or unverified")
)

type OIDCIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
}

type OIDCVerifier interface {
	Verify(ctx context.Context, rawIDToken, expectedNonce string) (OIDCIdentity, error)
}

// GoogleOIDCVerifier uses the official provider discovery/JWKS and go-oidc's
// signature, issuer, audience, and expiry validation.
type GoogleOIDCVerifier struct {
	verifier *oidc.IDTokenVerifier
}

func NewGoogleOIDCVerifier(ctx context.Context, issuer, clientID string) (*GoogleOIDCVerifier, error) {
	if issuer == "" {
		issuer = "https://accounts.google.com"
	}
	if clientID == "" {
		return nil, fmt.Errorf("security: OIDC client ID required")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("security: OIDC discovery: %w", err)
	}
	return &GoogleOIDCVerifier{verifier: provider.Verifier(&oidc.Config{ClientID: clientID})}, nil
}

func NewGoogleOIDCVerifierFrom(verifier *oidc.IDTokenVerifier) *GoogleOIDCVerifier {
	return &GoogleOIDCVerifier{verifier: verifier}
}

func (v *GoogleOIDCVerifier) Verify(ctx context.Context, rawIDToken, expectedNonce string) (OIDCIdentity, error) {
	if v == nil || v.verifier == nil {
		return OIDCIdentity{}, fmt.Errorf("security: OIDC verifier unavailable")
	}
	tok, err := v.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return OIDCIdentity{}, fmt.Errorf("security: OIDC token invalid: %w", err)
	}
	if tok.Nonce != expectedNonce || expectedNonce == "" {
		return OIDCIdentity{}, ErrOIDCNonce
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := tok.Claims(&claims); err != nil {
		return OIDCIdentity{}, err
	}
	if claims.Email == "" || !claims.EmailVerified {
		return OIDCIdentity{}, ErrOIDCEmail
	}
	return OIDCIdentity{Subject: tok.Subject, Email: claims.Email, EmailVerified: claims.EmailVerified}, nil
}

// PKCEVerifier returns a random RFC 7636 code_verifier.
func PKCEVerifier() (string, error) {
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// PKCEChallenge computes the S256 challenge for a verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
