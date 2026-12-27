package security

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestServiceTokenRoundTripAndExpiry(t *testing.T) {
	codec, err := NewServiceTokenCodec(bytes.Repeat([]byte{0x44}, 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	codec.SetClock(func() time.Time { return now })
	tok, err := codec.Sign(ServiceClaims{
		Tenant: "tenant-a", Principal: "chase-provider-worker",
		Audience: "chase-provider-worker", Role: "provider",
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := codec.Verify(tok, "chase-provider-worker")
	if err != nil || claims.Tenant != "tenant-a" {
		t.Fatalf("Verify = %+v, %v", claims, err)
	}
	if _, err := codec.Verify(tok, "chase-notification-worker"); !errors.Is(err, ErrServiceTokenAudience) {
		t.Fatalf("wrong audience err = %v", err)
	}
	if _, err := codec.Verify(tok+".tamper", "chase-provider-worker"); !errors.Is(err, ErrServiceTokenInvalid) {
		t.Fatalf("tampered token err = %v", err)
	}
	now = now.Add(10 * time.Minute)
	if _, err := codec.Verify(tok, "chase-provider-worker"); !errors.Is(err, ErrServiceTokenExpired) {
		t.Fatalf("expired token err = %v", err)
	}
}
