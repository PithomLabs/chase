package host

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/pithomlabs/chase/internal/security"
)

type chaseTestKeys struct {
	coreSigningKey string
	corePublicKeys string
	agentPublicKey string
	coreIssuer     *security.CoreTokenIssuer
	coreVerifier   *security.CoreTokenVerifier
	agentSigner    *security.ComponentSigner
}

func newChaseTestKeys(t *testing.T) *chaseTestKeys {
	t.Helper()
	corePub, corePriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := security.NewCoreTokenIssuer(corePriv, "core-v1")
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := security.NewCoreTokenVerifier(map[string]ed25519.PublicKey{"core-v1": corePub})
	if err != nil {
		t.Fatal(err)
	}
	agentPub, agentPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	agentSigner, err := security.NewComponentSigner(security.ComponentAgent, agentPriv)
	if err != nil {
		t.Fatal(err)
	}
	return &chaseTestKeys{
		coreSigningKey: base64.StdEncoding.EncodeToString(corePriv),
		corePublicKeys: "core-v1:" + security.PublicKeyString(corePub),
		agentPublicKey: security.PublicKeyString(agentPub),
		coreIssuer:     issuer,
		coreVerifier:   verifier,
		agentSigner:    agentSigner,
	}
}

type fakeOIDCVerifier struct {
	verify func(ctx context.Context, rawIDToken, expectedNonce string) (security.OIDCIdentity, error)
}

func (f fakeOIDCVerifier) Verify(ctx context.Context, rawIDToken, expectedNonce string) (security.OIDCIdentity, error) {
	if f.verify != nil {
		return f.verify(ctx, rawIDToken, expectedNonce)
	}
	return security.OIDCIdentity{Subject: "test-sub", Email: "owner@acme-demo.test", EmailVerified: true}, nil
}
