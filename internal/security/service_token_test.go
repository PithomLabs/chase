package security

import (
	"context"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"
)

func testEd25519(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestCoreTokenClaimsAndNegativeCases(t *testing.T) {
	pub, priv := testEd25519(t)
	iss, err := NewCoreTokenIssuer(priv, "core-v1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1798340000, 0)
	iss.SetClock(func() time.Time { return now })
	ver, err := NewCoreTokenVerifier(map[string]ed25519.PublicKey{"core-v1": pub})
	if err != nil {
		t.Fatal(err)
	}
	ver.SetClock(func() time.Time { return now })
	tok, err := iss.Sign(CoreTokenClaims{
		Audience: AudienceProviderWorker, Subject: ComponentProvider,
		Tenant: "tenant-a", Operations: []string{"box.verify", "pinecone.query"},
		ExpiresAt: now.Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ver.Verify(context.Background(), tok, AudienceProviderWorker, "box.verify")
	if err != nil || claims.Tenant != "tenant-a" || claims.TokenID == "" || claims.KeyID != "core-v1" {
		t.Fatalf("Verify = %+v, %v", claims, err)
	}
	if _, err := ver.Verify(context.Background(), tok, AudienceNotification, "box.verify"); !errors.Is(err, ErrCoreTokenAudience) {
		t.Fatalf("wrong audience err = %v", err)
	}
	if _, err := ver.Verify(context.Background(), tok, AudienceProviderWorker, "gmail.send"); !errors.Is(err, ErrCoreTokenOperation) {
		t.Fatalf("wrong operation err = %v", err)
	}
	if _, err := ver.Verify(context.Background(), tok+".", AudienceProviderWorker, "box.verify"); !errors.Is(err, ErrCoreTokenInvalid) {
		t.Fatalf("tampered err = %v", err)
	}
	ver.SetClock(func() time.Time { return now.Add(2 * time.Minute) })
	if _, err := ver.Verify(context.Background(), tok, AudienceProviderWorker, "box.verify"); !errors.Is(err, ErrCoreTokenExpired) {
		t.Fatalf("expired err = %v", err)
	}
	// Rotation: verifier with only a different key ID rejects the old token.
	pub2, _ := testEd25519(t)
	ver2, _ := NewCoreTokenVerifier(map[string]ed25519.PublicKey{"core-v2": pub2})
	if _, err := ver2.Verify(context.Background(), tok, AudienceProviderWorker, "box.verify"); !errors.Is(err, ErrCoreTokenInvalid) {
		t.Fatalf("old key after rotation err = %v", err)
	}
}

func TestComponentCannotForgeAnotherComponent(t *testing.T) {
	pubA, privA := testEd25519(t)
	pubB, privB := testEd25519(t)
	signerA, err := NewComponentSigner(ComponentAgent, privA)
	if err != nil {
		t.Fatal(err)
	}
	signerB, err := NewComponentSigner(ComponentInference, privB)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	tokA, err := signerA.Sign("tenant-a", now)
	if err != nil {
		t.Fatal(err)
	}
	ver, err := NewComponentVerifier(map[string]ed25519.PublicKey{
		ComponentAgent: pubA, ComponentInference: pubB,
	})
	if err != nil {
		t.Fatal(err)
	}
	if claims, err := ver.Verify(tokA, ComponentAgent); err != nil || claims.Tenant != "tenant-a" {
		t.Fatalf("agent verify = %+v, %v", claims, err)
	}
	if _, err := ver.Verify(tokA, ComponentProvider); !errors.Is(err, ErrComponentTokenInvalid) {
		t.Fatalf("agent token as provider err = %v", err)
	}
	// A different component's private key cannot mint the agent identity.
	tokB, _ := signerB.Sign("tenant-a", now)
	if _, err := ver.Verify(tokB, ComponentAgent); !errors.Is(err, ErrComponentTokenInvalid) {
		t.Fatalf("inference token as agent err = %v", err)
	}
	// Component identity material cannot mint Core authorization, and a
	// Core-issued token is not accepted as a component identity token.
	coreVer, err := NewCoreTokenVerifier(map[string]ed25519.PublicKey{"core": pubA})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coreVer.Verify(context.Background(), tokA, AudienceAgentPoll, ""); err == nil {
		t.Fatal("component identity token accepted as Core authorization")
	}
	issuer, err := NewCoreTokenIssuer(privA, "core")
	if err != nil {
		t.Fatal(err)
	}
	coreTok, err := issuer.Sign(CoreTokenClaims{
		Audience: AudienceAgentRun, Subject: ComponentAgent, Tenant: "tenant-a",
		ExpiresAt: now.Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ver.Verify(coreTok, ComponentAgent); !errors.Is(err, ErrComponentTokenInvalid) {
		t.Fatalf("Core token accepted as component identity: %v", err)
	}
}
