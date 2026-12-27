package providers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// VerifyStripeSignature validates a Stripe-Signature header (`t=...,v1=...`)
// over the exact request body within tolerance.
func VerifyStripeSignature(header string, payload []byte, secret string, now time.Time, tolerance time.Duration) error {
	if strings.TrimSpace(secret) == "" {
		return fmt.Errorf("stripe webhook secret missing")
	}
	var ts string
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			ts = kv[1]
		case "v1":
			sigs = append(sigs, kv[1])
		}
	}
	if ts == "" || len(sigs) == 0 {
		return fmt.Errorf("stripe signature header malformed")
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("stripe signature timestamp invalid")
	}
	if tolerance > 0 {
		delta := now.Sub(time.Unix(sec, 0))
		if delta < 0 {
			delta = -delta
		}
		if delta > tolerance {
			return fmt.Errorf("stripe signature timestamp outside tolerance")
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(payload)
	want := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range sigs {
		if hmac.Equal([]byte(sig), []byte(want)) {
			return nil
		}
	}
	return fmt.Errorf("stripe signature mismatch")
}

// VerifyResendSignature validates a Svix-style Resend webhook signature.
// secret may use the svix `whsec_` prefix and base64 encoding.
func VerifyResendSignature(id, timestamp, sigHeader string, payload []byte, secret string, now time.Time, tolerance time.Duration) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(timestamp) == "" || strings.TrimSpace(sigHeader) == "" {
		return fmt.Errorf("resend signature headers missing")
	}
	if strings.TrimSpace(secret) == "" {
		return fmt.Errorf("resend webhook secret missing")
	}
	sec := strings.TrimPrefix(secret, "whsec_")
	key, err := base64.StdEncoding.DecodeString(sec)
	if err != nil {
		// Allow a literal secret in local tests as well.
		key = []byte(secret)
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("resend signature timestamp invalid")
	}
	if tolerance > 0 {
		delta := now.Sub(time.Unix(ts, 0))
		if delta < 0 {
			delta = -delta
		}
		if delta > tolerance {
			return fmt.Errorf("resend signature timestamp outside tolerance")
		}
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	mac.Write([]byte("."))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(payload)
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	for _, part := range strings.Fields(sigHeader) {
		piece := strings.TrimPrefix(part, "v1,")
		if hmac.Equal([]byte(piece), []byte(want)) {
			return nil
		}
	}
	return fmt.Errorf("resend signature mismatch")
}

// SignStripeSignature is a test/demo helper mirroring Stripe's signing shape.
func SignStripeSignature(payload []byte, ts int64, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

// SignResendSignature is a test/demo helper mirroring Svix's signing shape.
func SignResendSignature(id, timestamp string, payload []byte, secret string) string {
	key := []byte(secret)
	if decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_")); err == nil {
		key = decoded
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	mac.Write([]byte("."))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(payload)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
