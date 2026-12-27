package security

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

type oidcTestSigner struct {
	iss      string
	clientID string
	priv     *rsa.PrivateKey
	verifier *GoogleOIDCVerifier
}

func newOIDCTestSigner(t *testing.T) *oidcTestSigner {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := oidc.NewVerifier("https://issuer.example", &oidc.StaticKeySet{
		PublicKeys: []crypto.PublicKey{&priv.PublicKey},
	}, &oidc.Config{ClientID: "client-1"})
	return &oidcTestSigner{
		iss: "https://issuer.example", clientID: "client-1", priv: priv,
		verifier: NewGoogleOIDCVerifierFrom(verifier),
	}
}

func (s *oidcTestSigner) token(t *testing.T, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: s.priv}, nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (s *oidcTestSigner) claims(now time.Time, overrides map[string]any) map[string]any {
	c := map[string]any{
		"iss": s.iss, "aud": s.clientID, "sub": "google-sub-1",
		"email": "owner@acme.test", "email_verified": true,
		"nonce": "nonce-1", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	for k, v := range overrides {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	return c
}

func TestGoogleOIDCVerifierPositiveAndNegative(t *testing.T) {
	s := newOIDCTestSigner(t)
	now := time.Now().UTC()
	ctx := context.Background()
	valid := s.token(t, s.claims(now, nil))
	id, err := s.verifier.Verify(ctx, valid, "nonce-1")
	if err != nil || id.Subject != "google-sub-1" || id.Email != "owner@acme.test" || !id.EmailVerified {
		t.Fatalf("valid Verify = %+v, %v", id, err)
	}
	cases := []struct {
		name  string
		claim map[string]any
		nonce string
	}{
		{"nonce mismatch", nil, "nonce-2"},
		{"wrong issuer", map[string]any{"iss": "https://evil.example"}, "nonce-1"},
		{"wrong audience", map[string]any{"aud": "other-client"}, "nonce-1"},
		{"expired", map[string]any{"exp": now.Add(-time.Minute).Unix()}, "nonce-1"},
		{"email unverified", map[string]any{"email_verified": false}, "nonce-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := s.token(t, s.claims(now, tc.claim))
			if _, err := s.verifier.Verify(ctx, tok, tc.nonce); err == nil {
				t.Fatal("invalid OIDC token accepted")
			} else if tc.name == "nonce mismatch" && !errors.Is(err, ErrOIDCNonce) {
				t.Fatalf("nonce error = %v, want ErrOIDCNonce", err)
			}
		})
	}
	if _, err := s.verifier.Verify(ctx, valid+"x", "nonce-1"); err == nil {
		t.Fatal("tampered OIDC token accepted")
	}
}
