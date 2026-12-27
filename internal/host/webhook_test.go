package host

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/providers"
)

func TestWebhookSignaturesAndDedupe(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.StripeWebhookSecret = "whsec_stripe_test"
	h.Cfg.ResendWebhookSecret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

	post := func(path string, body []byte, headers map[string]string) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, gw.core.URL+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		doc := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&doc)
		return resp.StatusCode, doc
	}

	stripeBody := []byte(`{"id":"evt_stripe_1","type":"checkout.session.completed","data":{"object":{"metadata":{"tenant_id":"tenant-acme-demo"}}}}`)
	ts := time.Now().Unix()
	sig := providers.SignStripeSignature(stripeBody, ts, h.Cfg.StripeWebhookSecret)
	code, doc := post("/webhooks/stripe", stripeBody, map[string]string{"Stripe-Signature": sig})
	if code != 200 || doc["duplicate"] != false || doc["received"] != true {
		t.Fatalf("stripe first = %d %+v", code, doc)
	}
	code, doc = post("/webhooks/stripe", stripeBody, map[string]string{"Stripe-Signature": sig})
	if code != 200 || doc["duplicate"] != true {
		t.Fatalf("stripe duplicate = %d %+v", code, doc)
	}
	code, _ = post("/webhooks/stripe", stripeBody, map[string]string{"Stripe-Signature": "t=1,v1=bad"})
	if code != 400 {
		t.Fatalf("bad stripe signature status = %d, want 400", code)
	}
	var stripeCount int
	_ = h.Pool.QueryRow(t.Context(), `SELECT count(*) FROM chase_stripe_events WHERE event_id = 'evt_stripe_1'`).Scan(&stripeCount)
	if stripeCount != 1 {
		t.Fatalf("stripe event rows = %d, want 1", stripeCount)
	}

	resendBody := []byte(`{"type":"email.delivered","data":{"tenant_id":"tenant-acme-demo","email_id":"em_1"}}`)
	rts := strconv.FormatInt(ts, 10)
	rsig := providers.SignResendSignature("svix_msg_1", rts, resendBody, h.Cfg.ResendWebhookSecret)
	code, doc = post("/webhooks/resend", resendBody, map[string]string{
		"svix-id": "svix_msg_1", "svix-timestamp": rts, "svix-signature": rsig,
	})
	if code != 200 || doc["duplicate"] != false {
		t.Fatalf("resend first = %d %+v", code, doc)
	}
	code, doc = post("/webhooks/resend", resendBody, map[string]string{
		"svix-id": "svix_msg_1", "svix-timestamp": rts, "svix-signature": rsig,
	})
	if code != 200 || doc["duplicate"] != true {
		t.Fatalf("resend duplicate = %d %+v", code, doc)
	}
	var resendCount int
	_ = h.Pool.QueryRow(t.Context(), `SELECT count(*) FROM chase_resend_events WHERE event_id = 'svix_msg_1'`).Scan(&resendCount)
	if resendCount != 1 {
		t.Fatalf("resend event rows = %d, want 1", resendCount)
	}
}
