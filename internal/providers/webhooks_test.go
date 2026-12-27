package providers

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestStripeSignatureVerify(t *testing.T) {
	now := time.Unix(1798340000, 0)
	payload := []byte(`{"id":"evt_1"}`)
	header := SignStripeSignature(payload, now.Unix(), "whsec_test")
	if err := VerifyStripeSignature(header, payload, "whsec_test", now, 5*time.Minute); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifyStripeSignature(header, []byte(`{"id":"evt_2"}`), "whsec_test", now, 5*time.Minute); err == nil {
		t.Fatal("mutated payload accepted")
	}
	if err := VerifyStripeSignature(header, payload, "whsec_test", now.Add(10*time.Minute), 5*time.Minute); err == nil {
		t.Fatal("stale timestamp accepted")
	}
}

func TestResendSignatureVerify(t *testing.T) {
	now := time.Unix(1798340000, 0)
	payload := []byte(`{"type":"email.delivered"}`)
	secret := "whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	ts := "1798340000"
	sig := SignResendSignature("msg_1", ts, payload, secret)
	if err := VerifyResendSignature("msg_1", ts, sig, payload, secret, now, time.Minute); err != nil {
		t.Fatalf("valid resend signature rejected: %v", err)
	}
	if err := VerifyResendSignature("msg_2", ts, sig, payload, secret, now, time.Minute); err == nil {
		t.Fatal("signature accepted for a different event id")
	}
	if err := VerifyResendSignature("msg_1", ts, sig, []byte(`{"type":"email.bounced"}`), secret, now, time.Minute); err == nil {
		t.Fatal("mutated payload accepted")
	}
	if err := VerifyResendSignature("msg_1", ts, sig, payload, secret, now.Add(5*time.Minute), time.Minute); err == nil {
		t.Fatal("stale resend signature accepted")
	}
}
