package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

func TestWebhookSignaturesAndDedupe(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	h.Cfg.StripeWebhookSecret = "whsec_stripe_test"
	h.Cfg.ResendWebhookSecret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		if err := store.UpsertStripeCustomer(ctx, db, DemoTenantID, "cus_test_1"); err != nil {
			return err
		}
		if err := store.UpsertStripeCheckout(ctx, db, "cs_test_1", DemoTenantID, "standard", "price_test", ""); err != nil {
			return err
		}
		return store.InsertNotification(ctx, db, "ntf_wh_1", DemoTenantID,
			"approval-needed", "owner@acme-demo.test", "Approval needed", "sent", "local-resend-wh-1")
	}); err != nil {
		t.Fatal(err)
	}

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

	stripeBody := []byte(`{"id":"evt_stripe_1","type":"checkout.session.completed","data":{"object":{"id":"cs_test_1","customer":"cus_test_1","subscription":"sub_test_1","status":"active"}}}`)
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
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_stripe_events WHERE event_id = 'evt_stripe_1'`).Scan(&stripeCount)
	if stripeCount != 1 {
		t.Fatalf("stripe event rows = %d, want 1", stripeCount)
	}
	var entStatus, entPlan, payState string
	if err := h.Pool.QueryRow(ctx, `SELECT status, plan FROM chase_entitlements WHERE tenant_id=$1`, DemoTenantID).Scan(&entStatus, &entPlan); err != nil {
		t.Fatal(err)
	}
	if entStatus != "active" || entPlan != "standard" {
		t.Fatalf("entitlement = %s/%s, want active/standard", entStatus, entPlan)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT payment_state FROM chase_invoices WHERE id=$1`, DemoInvoiceID).Scan(&payState); err != nil {
		t.Fatal(err)
	}
	if payState != domain.PaymentUnpaid {
		t.Fatalf("Stripe SaaS webhook changed Promise Ledger payment_state to %q", payState)
	}
	// Unknown resource mapping is rejected; no fallback tenant is used.
	unknownStripe := []byte(`{"id":"evt_stripe_unknown","type":"checkout.session.completed","data":{"object":{"id":"cs_unknown","customer":"cus_unknown","status":"active"}}}`)
	usig := providers.SignStripeSignature(unknownStripe, ts, h.Cfg.StripeWebhookSecret)
	if code, _ := post("/webhooks/stripe", unknownStripe, map[string]string{"Stripe-Signature": usig}); code != 400 {
		t.Fatalf("unknown stripe event status = %d, want 400", code)
	}

	resendBody := []byte(`{"type":"email.delivered","data":{"email_id":"local-resend-wh-1"}}`)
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
	_ = h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_resend_events WHERE event_id = 'svix_msg_1'`).Scan(&resendCount)
	if resendCount != 1 {
		t.Fatalf("resend event rows = %d, want 1", resendCount)
	}
	unknownResend := []byte(`{"type":"email.delivered","data":{"email_id":"unknown-email"}}`)
	ursig := providers.SignResendSignature("svix_msg_unknown", rts, unknownResend, h.Cfg.ResendWebhookSecret)
	if code, _ := post("/webhooks/resend", unknownResend, map[string]string{
		"svix-id": "svix_msg_unknown", "svix-timestamp": rts, "svix-signature": ursig,
	}); code != 400 {
		t.Fatalf("unknown resend event status = %d, want 400", code)
	}
}
