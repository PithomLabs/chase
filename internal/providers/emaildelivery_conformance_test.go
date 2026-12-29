package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/security"
)

// fakeCustomerTransport scripts Notification Worker responses for
// the Resend adapter conformance checks.
type fakeCustomerTransport struct {
	sendResp  EmailDeliveryResponse
	sendErr   error
	retrResp  EmailDeliveryResponse
	retrErr   error
	sendCalls atomic.Int32
}

func (f *fakeCustomerTransport) SendCustomerEmail(_ context.Context, _ EmailDeliveryRequest) (EmailDeliveryResponse, error) {
	f.sendCalls.Add(1)
	return f.sendResp, f.sendErr
}

func (f *fakeCustomerTransport) RetrieveCustomerEmail(_ context.Context, _, _ string) (EmailDeliveryResponse, error) {
	return f.retrResp, f.retrErr
}

func conformanceRequest() EmailDeliveryRequest {
	return EmailDeliveryRequest{
		TenantID: "t1", ActionID: "act_p1", To: "billing@acme.test",
		Subject: "Re: Invoice", TextBody: "Hello",
		MessageID: "chase-prop1@resend.dev", Provider: "resend", Mode: "resend",
	}
}

func TestResendAdapterConformance(t *testing.T) {
	ctx := context.Background()
	// Applied passthrough with provider identity preserved.
	ft := &fakeCustomerTransport{sendResp: EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend", ProviderMessageID: "re_1", MessageID: "chase-prop1@resend.dev"}}
	adapter := NewResendEmailAdapter(ft)
	resp, err := adapter.Send(ctx, nil, conformanceRequest(), "eff-1")
	if err != nil || resp.Outcome != EmailApplied || resp.ProviderMessageID != "re_1" {
		t.Fatalf("applied: %+v %v", resp, err)
	}
	// 409 idempotency conflict (transport reports unknown) stays unknown.
	ft.sendResp = EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "resend_idempotency_conflict_409"}
	resp, _ = adapter.Send(ctx, nil, conformanceRequest(), "eff-1")
	if resp.Outcome != EmailUnknown {
		t.Fatalf("409: %+v, want unknown", resp)
	}
	// Transport failure is unknown with the error preserved.
	ft.sendResp = EmailDeliveryResponse{}
	ft.sendErr = errors.New("conn reset")
	resp, err = adapter.Send(ctx, nil, conformanceRequest(), "eff-1")
	if err == nil || resp.Outcome != EmailUnknown {
		t.Fatalf("transport: %+v %v, want unknown+err", resp, err)
	}
	ft.sendErr = nil
	// Reconcile without a provider ID is inconclusive, never simulated.
	if _, err := adapter.Reconcile(ctx, nil, ReconcileRef{TenantID: "t1"}); !errors.Is(err, ErrReconcileInconclusive) {
		t.Fatalf("reconcile no-id err = %v, want inconclusive", err)
	}
	ft.retrResp = EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend", ProviderMessageID: "re_1"}
	resp, err = adapter.Reconcile(ctx, nil, ReconcileRef{TenantID: "t1", ProviderMessageID: "re_1"})
	if err != nil || resp.Outcome != EmailApplied {
		t.Fatalf("reconcile hit: %+v %v", resp, err)
	}
	ft.retrResp = EmailDeliveryResponse{Outcome: EmailNotApplied, Provider: "resend", Diagnostic: "resend_rejected_404"}
	resp, err = adapter.Reconcile(ctx, nil, ReconcileRef{TenantID: "t1", ProviderMessageID: "re_missing"})
	if err != nil || resp.Outcome != EmailNotApplied {
		t.Fatalf("reconcile authoritative absence: %+v %v", resp, err)
	}
	g := adapter.Guarantees()
	if g.IdempotencyRetention != 24*time.Hour || !g.ReconcileByProviderID || g.ReconcileByMessageID || g.SupportsMessageIDInput {
		t.Fatalf("resend guarantees = %+v, want declared 24h retention, provider-id lookup only, no Message-ID guarantee", g)
	}
}

func fakeGmailServer(t *testing.T, sendStatus int, sendBody string, listBody string) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(sendStatus)
			_, _ = w.Write([]byte(sendBody))
			return
		}
		_, _ = w.Write([]byte(listBody))
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

func TestLocalAdapterConformance(t *testing.T) {
	ctx := context.Background()
	adapter := NewLocalEmailAdapter()
	req := conformanceRequest()
	req.Provider = "local"
	req.Mode = "local"

	ts, _ := fakeGmailServer(t, 200, `{"id":"gm-1","threadId":"th-1"}`, `{}`)
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := adapter.Send(ctx, conn, req, "eff-1")
	if err != nil || resp.Outcome != EmailApplied || resp.ProviderMessageID != "gm-1" || resp.ProviderThreadID != "th-1" {
		t.Fatalf("applied: %+v %v", resp, err)
	}
	// Malformed success (missing thread) is unknown, never applied.
	ts2, _ := fakeGmailServer(t, 200, `{"id":"gm-only"}`, `{}`)
	conn2, _ := fxConnForTest(ts2.URL)
	resp, _ = adapter.Send(ctx, conn2, req, "eff-1")
	if resp.Outcome != EmailUnknown {
		t.Fatalf("malformed success: %+v, want unknown", resp)
	}
	// Known rejection vs ambiguity.
	ts3, _ := fakeGmailServer(t, 400, `{"error":"bad"}`, `{}`)
	conn3, _ := fxConnForTest(ts3.URL)
	resp, _ = adapter.Send(ctx, conn3, req, "eff-1")
	if resp.Outcome != EmailNotApplied {
		t.Fatalf("400: %+v, want not_applied", resp)
	}
	ts4, _ := fakeGmailServer(t, 500, `{"error":"boom"}`, `{}`)
	conn4, _ := fxConnForTest(ts4.URL)
	resp, _ = adapter.Send(ctx, conn4, req, "eff-1")
	if resp.Outcome != EmailUnknown {
		t.Fatalf("500: %+v, want unknown", resp)
	}
	// Reconcile: found -> applied; absent -> inconclusive (never not_applied).
	ts5, _ := fakeGmailServer(t, 200, `{}`, `{"messages":[{"id":"gm-9","threadId":"th-9"}]}`)
	conn5, _ := fxConnForTest(ts5.URL)
	resp, err = adapter.Reconcile(ctx, conn5, ReconcileRef{TenantID: "t1", MessageID: "chase-prop1@resend.dev"})
	if err != nil || resp.Outcome != EmailApplied || !resp.Reconciled {
		t.Fatalf("reconcile found: %+v %v", resp, err)
	}
	ts6, _ := fakeGmailServer(t, 200, `{}`, `{}`)
	conn6, _ := fxConnForTest(ts6.URL)
	resp, err = adapter.Reconcile(ctx, conn6, ReconcileRef{TenantID: "t1", MessageID: "chase-prop1@resend.dev"})
	if !errors.Is(err, ErrReconcileInconclusive) || resp.Outcome != EmailUnknown {
		t.Fatalf("reconcile absent: %+v %v, want inconclusive unknown", resp, err)
	}
	if g := adapter.Guarantees(); g.IdempotencyRetention != 0 || !g.ReconcileByMessageID {
		t.Fatalf("local guarantees = %+v", g)
	}
}

// scriptedAdapter is a capability-test adapter with declared retention.
type scriptedAdapter struct {
	g        AdapterGuarantees
	resp     EmailDeliveryResponse
	calls    atomic.Int32
	recCalls atomic.Int32
	events   *[]string
}

func (a *scriptedAdapter) Send(_ any, _ sdk.Connection, _ EmailDeliveryRequest, _ string) (EmailDeliveryResponse, error) {
	a.calls.Add(1)
	if a.events != nil {
		*a.events = append(*a.events, "send")
	}
	return a.resp, nil
}
func (a *scriptedAdapter) Reconcile(_ any, _ sdk.Connection, _ ReconcileRef) (EmailDeliveryResponse, error) {
	a.recCalls.Add(1)
	return EmailDeliveryResponse{Outcome: EmailUnknown}, ErrReconcileInconclusive
}
func (a *scriptedAdapter) Guarantees() AdapterGuarantees { return a.g }

func TestEmailDeliveryCapabilityRetentionEnforced(t *testing.T) {
	ctx := context.Background()
	conn, err := fxConnForTest("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	adapter := &scriptedAdapter{
		g:    AdapterGuarantees{Provider: "resend", Version: ResendAdapterVersion, IdempotencyRetention: 24 * time.Hour},
		resp: EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend", ProviderMessageID: "re_1"},
	}
	now := time.Now().UTC()
	var unknownDetails []string
	capability := NewEmailDeliveryCapability(adapter)
	capability.Clock = func() time.Time { return now }
	capability.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return now.Add(-25 * time.Hour), true, nil
	}
	capability.UnknownRecorder = func(_ context.Context, _ EmailDeliveryRequest, detail, _ string) error {
		unknownDetails = append(unknownDetails, detail)
		return nil
	}
	capability.RecordInitiated = func(context.Context, EmailDeliveryRequest, string) error { return nil }
	resp, err := capability.Call(ctx, conn, conformanceRequest(), "eff-old")
	if !errors.Is(err, ErrEmailOutcomeUnknown) || resp.Outcome != EmailUnknown {
		t.Fatalf("expired retention: %+v %v, want unknown sentinel", resp, err)
	}
	if adapter.calls.Load() != 0 {
		t.Fatalf("provider called %d times after retention expiry, want 0", adapter.calls.Load())
	}
	if len(unknownDetails) != 1 {
		t.Fatalf("unknown recorder calls = %d, want 1", len(unknownDetails))
	}
	// Within retention the provider is called normally.
	capability.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return now.Add(-time.Hour), true, nil
	}
	var appliedEffect string
	capability.AppliedAttemptRecorder = func(_ context.Context, _ EmailDeliveryRequest, r EmailDeliveryResponse, effectID string) error {
		appliedEffect = effectID
		if r.ProviderMessageID != "re_1" {
			t.Errorf("applied recorder provider id = %q", r.ProviderMessageID)
		}
		return nil
	}
	resp, err = capability.Call(ctx, conn, conformanceRequest(), "eff-fresh")
	if err != nil || resp.Outcome != EmailApplied || appliedEffect != "eff-fresh" {
		t.Fatalf("within retention: %+v %v appliedEffect=%q", resp, err, appliedEffect)
	}
	if adapter.calls.Load() != 1 {
		t.Fatalf("provider calls = %d, want 1", adapter.calls.Load())
	}
}

func TestEmailDeliveryCapabilityOutcomeRecording(t *testing.T) {
	ctx := context.Background()
	conn, err := fxConnForTest("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name        string
		adapterResp EmailDeliveryResponse
		wantErr     error
		wantSDK     sdk.Outcome
	}{
		{"not_applied", EmailDeliveryResponse{Outcome: EmailNotApplied, Provider: "resend", Diagnostic: "resend_rejected_422"}, ErrEmailOutcomeNotApplied, sdk.OutcomeNotApplied},
		{"unknown", EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "resend_idempotency_conflict_409"}, ErrEmailOutcomeUnknown, sdk.OutcomeUnknown},
		{"applied_without_id", EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend"}, ErrEmailOutcomeUnknown, sdk.OutcomeUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &scriptedAdapter{g: AdapterGuarantees{Provider: "resend"}, resp: tc.adapterResp}
			capability := NewEmailDeliveryCapability(adapter)
			recorded := ""
			capability.UnknownRecorder = func(_ context.Context, _ EmailDeliveryRequest, detail, _ string) error {
				recorded = "unknown:" + detail
				return nil
			}
			capability.NotAppliedRecorder = func(_ context.Context, _ EmailDeliveryRequest, detail, _ string) error {
				recorded = "not_applied:" + detail
				return nil
			}
			capability.AppliedAttemptRecorder = func(_ context.Context, _ EmailDeliveryRequest, _ EmailDeliveryResponse, _ string) error {
				recorded = "applied"
				return nil
			}
			_, err := capability.Call(ctx, conn, conformanceRequest(), "eff-1")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got := capability.Classify(err); got != tc.wantSDK {
				t.Fatalf("classify = %v, want %v (recorded=%q)", got, tc.wantSDK, recorded)
			}
			if recorded == "" {
				t.Fatal("no recorder invoked")
			}
		})
	}
	// Recorder persistence failures surface with classification preserved.
	adapter := &scriptedAdapter{g: AdapterGuarantees{Provider: "resend"}, resp: EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend"}}
	capability := NewEmailDeliveryCapability(adapter)
	capability.UnknownRecorder = func(_ context.Context, _ EmailDeliveryRequest, _, _ string) error {
		return errors.New("db unavailable")
	}
	if _, err := capability.Call(ctx, conn, conformanceRequest(), "eff-1"); err == nil || !strings.Contains(err.Error(), "outcome persistence failed") {
		t.Fatalf("recorder failure not surfaced: %v", err)
	}
}

func TestIdempotencyKeyStability(t *testing.T) {
	a := IdempotencyKeyFor("act_p1", "digest1")
	if a != IdempotencyKeyFor("act_p1", "digest1") {
		t.Fatal("same approved send must keep the same key")
	}
	if a == IdempotencyKeyFor("act_p1", "digest2") || a == IdempotencyKeyFor("act_p2", "digest1") {
		t.Fatal("distinct cycles must get distinct keys")
	}
}

func validCustomerRequest(t *testing.T) EmailDeliveryRequest {
	t.Helper()
	binding := domain.DeliveryBinding{From: "CHASE <onboarding@resend.dev>", Provider: "resend", Mode: "resend", ProviderVersion: ResendAdapterVersion}
	inv := domain.Invoice{ID: "inv1", TenantID: "t1", ClientID: "c1", Number: "INV-1", Revision: 1}
	client := domain.Client{ID: "c1", TenantID: "t1", ContactEmail: "billing@acme.test"}
	payload := domain.ApprovalPayloadFor("t1", "owner@acme.test", inv, client, "send_email", "Re: INV-1", "Hello", binding, domain.MessageIDFor("prop1", binding.From), "", "")
	digest, err := domain.ComputeApprovalDigest(payload)
	if err != nil {
		t.Fatal(err)
	}
	return EmailDeliveryRequest{
		TenantID: "t1", Owner: "owner@acme.test", ProposalID: "prop1", ApprovalID: "appr1",
		ActionID: "act_prop1", Action: "send_email", InvoiceID: "inv1",
		InvoiceNumber: "INV-1", InvoiceRevision: 1,
		From: binding.From, Provider: "resend", Mode: "resend", ProviderVersion: ResendAdapterVersion,
		To: "billing@acme.test", Subject: "Re: INV-1", TextBody: "Hello",
		MessageID: payload.MessageID, PayloadDigest: digest,
		IdempotencyKey: IdempotencyKeyFor("act_prop1", digest),
	}
}

func TestNotificationWorkerCustomerSendGuards(t *testing.T) {
	iss, ver := testCoreTokens(t)
	resend := NewLocalResendOps()
	ts := httptest.NewServer((&NotificationServer{
		Tokens: ver, Replay: AllowAllReplay{}, Resend: resend,
		OwnerEmail: "owner@acme.test", ResendFrom: "CHASE <onboarding@resend.dev>",
		CustomerAdapterVersion: ResendAdapterVersion,
	}).Handler())
	defer ts.Close()
	post := func(t *testing.T, op string, req EmailDeliveryRequest) int {
		t.Helper()
		tok, err := iss.Sign(security.CoreTokenClaims{
			Audience: NotificationAudience, Subject: security.ComponentNotification,
			Tenant: "t1", Operations: []string{op},
			ExpiresAt: time.Now().Add(time.Minute).Unix(),
		})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(req)
		httpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/resend/customer-send", strings.NewReader(string(raw)))
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set(ServiceHeader, tok)
		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	valid := validCustomerRequest(t)
	if code := post(t, "customer.send", valid); code != 200 {
		t.Fatalf("valid send HTTP %d, want 200", code)
	}
	if n := len(resend.CustomerSends()); n != 1 {
		t.Fatalf("provider sends = %d, want 1", n)
	}
	// Wrong From is rejected before the provider adapter runs.
	bad := valid
	bad.From = "CHASE <other@resend.dev>"
	bad.PayloadDigest = valid.PayloadDigest
	if code := post(t, "customer.send", bad); code == 200 {
		t.Fatal("From mismatch accepted")
	}
	// Tampered body breaks the digest.
	bad = valid
	bad.TextBody = "Tampered"
	if code := post(t, "customer.send", bad); code == 200 {
		t.Fatal("digest mismatch accepted")
	}
	// Wrong idempotency key is rejected.
	bad = valid
	bad.IdempotencyKey = "chase-deadbeef"
	if code := post(t, "customer.send", bad); code == 200 {
		t.Fatal("idempotency mismatch accepted")
	}
	// Approved-version mismatch (digest valid for that version)
	// is rejected by the version check before the adapter runs.
	{
		binding := domain.DeliveryBinding{From: "CHASE <onboarding@resend.dev>", Provider: "resend", Mode: "resend", ProviderVersion: "resend:v999"}
		inv := domain.Invoice{ID: "inv1", TenantID: "t1", ClientID: "c1", Number: "INV-1", Revision: 1}
		client := domain.Client{ID: "c1", TenantID: "t1", ContactEmail: "billing@acme.test"}
		payload := domain.ApprovalPayloadFor("t1", "owner@acme.test", inv, client, "send_email", "Re: INV-1", "Hello", binding, domain.MessageIDFor("prop1", binding.From), "", "")
		d999, err := domain.ComputeApprovalDigest(payload)
		if err != nil {
			t.Fatal(err)
		}
		badVer := valid
		badVer.ProviderVersion = "resend:v999"
		badVer.PayloadDigest = d999
		badVer.IdempotencyKey = IdempotencyKeyFor(badVer.ActionID, d999)
		if code := post(t, "customer.send", badVer); code == 200 {
			t.Fatal("provider version mismatch accepted")
		}
	}
	// Wrong operation token cannot call customer.send.
	if code := post(t, "resend.approval-needed", valid); code == 200 {
		t.Fatal("wrong-operation token accepted for customer.send")
	}
	if n := len(resend.CustomerSends()); n != 1 {
		t.Fatalf("provider sends after rejections = %d, want still 1", n)
	}
}

func TestLiveResendOpsCustomerClassification(t *testing.T) {
	var gotIdemKey, gotFrom string
	var status atomic.Int32
	status.Store(200)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"id":"re_1","headers":{"Message-ID":"<provider-mid@resend.dev>"}}`))
			return
		}
		gotIdemKey = r.Header.Get("Idempotency-Key")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if v, ok := body["from"].(string); ok {
			gotFrom = v
		}
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(`{"id":"re_1"}`))
	}))
	defer ts.Close()
	ops, err := NewLiveResendOpsWithBase("test-key", "CHASE <onboarding@resend.dev>", ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	req := validCustomerRequest(t)
	resp, err := ops.SendCustomerEmail(context.Background(), req)
	if err != nil || resp.Outcome != EmailApplied || resp.ProviderMessageID != "re_1" {
		t.Fatalf("applied: %+v %v", resp, err)
	}
	if gotIdemKey != req.IdempotencyKey {
		t.Fatalf("Idempotency-Key header = %q, want %q", gotIdemKey, req.IdempotencyKey)
	}
	if gotFrom != "CHASE <onboarding@resend.dev>" {
		t.Fatalf("from = %q", gotFrom)
	}
	if resp.MessageID != "<provider-mid@resend.dev>" {
		t.Fatalf("retrieved Message-ID = %q, want provider value", resp.MessageID)
	}
	for _, tc := range []struct {
		status int
		want   EmailOutcome
	}{
		{409, EmailUnknown},
		{422, EmailNotApplied},
		{500, EmailUnknown},
	} {
		status.Store(int32(tc.status))
		resp, err = ops.SendCustomerEmail(context.Background(), req)
		if err != nil || resp.Outcome != tc.want {
			t.Fatalf("status %d: %+v %v, want %s", tc.status, resp, err, tc.want)
		}
	}
	// Retrieve: found -> applied/reconciled; the fake returns 200 here.
	status.Store(200)
	resp, err = ops.RetrieveCustomerEmail(context.Background(), "re_1")
	if err != nil || resp.Outcome != EmailApplied || !resp.Reconciled {
		t.Fatalf("retrieve: %+v %v", resp, err)
	}
}

func TestEmailDeliveryCapabilityRetentionFailsClosed(t *testing.T) {
	ctx := context.Background()
	conn, err := fxConnForTest("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	retAdapter := func() *scriptedAdapter {
		return &scriptedAdapter{
			g:    AdapterGuarantees{Provider: "resend", Version: ResendAdapterVersion, IdempotencyRetention: 24 * time.Hour},
			resp: EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend", ProviderMessageID: "re_1"},
		}
	}
	newCap := func(a *scriptedAdapter) *EmailDeliveryCapability {
		c := NewEmailDeliveryCapability(a)
		c.Clock = func() time.Time { return now }
		c.UnknownRecorder = func(context.Context, EmailDeliveryRequest, string, string) error { return nil }
		c.AppliedAttemptRecorder = func(context.Context, EmailDeliveryRequest, EmailDeliveryResponse, string) error { return nil }
		return c
	}

	// Lookup failure: fail closed, zero dispatches.
	a := retAdapter()
	c := newCap(a)
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return time.Time{}, false, errors.New("db down")
	}
	c.RecordInitiated = func(context.Context, EmailDeliveryRequest, string) error { return nil }
	resp, err := c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if !errors.Is(err, ErrEmailOutcomeUnknown) || resp.Diagnostic != "retention_lookup_failed" || a.calls.Load() != 0 {
		t.Fatalf("lookup failure: %+v %v calls=%d", resp, err, a.calls.Load())
	}

	// Missing anchor mechanism entirely: fail closed.
	a = retAdapter()
	c = newCap(a)
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return time.Time{}, false, nil
	}
	resp, err = c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if !errors.Is(err, ErrEmailOutcomeUnknown) || resp.Diagnostic != "retention_anchor_unavailable" || a.calls.Load() != 0 {
		t.Fatalf("missing mechanism: %+v %v calls=%d", resp, err, a.calls.Load())
	}

	// Anchor write failure: fail closed, no dispatch.
	a = retAdapter()
	c = newCap(a)
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return time.Time{}, false, nil
	}
	c.RecordInitiated = func(context.Context, EmailDeliveryRequest, string) error { return errors.New("insert failed") }
	resp, err = c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if !errors.Is(err, ErrEmailOutcomeUnknown) || resp.Diagnostic != "retention_anchor_failed" || a.calls.Load() != 0 {
		t.Fatalf("anchor failure: %+v %v calls=%d", resp, err, a.calls.Load())
	}

	// Boundary: age == retention exactly refuses dispatch.
	a = retAdapter()
	c = newCap(a)
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return now.Add(-24 * time.Hour), true, nil
	}
	c.RecordInitiated = func(context.Context, EmailDeliveryRequest, string) error { return nil }
	resp, err = c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if !errors.Is(err, ErrEmailOutcomeUnknown) || resp.Diagnostic != "idempotency_retention_expired" || a.calls.Load() != 0 {
		t.Fatalf("boundary: %+v %v calls=%d", resp, err, a.calls.Load())
	}

	// Ordering: the anchor is written strictly before dispatch on
	// the first attempt; a crash-shape retry (anchor exists, no
	// applied record) inside retention dispatches with the same
	// request (same idempotency key by construction).
	a = retAdapter()
	c = newCap(a)
	var events []string
	a.events = &events
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return time.Time{}, false, nil
	}
	c.RecordInitiated = func(_ context.Context, _ EmailDeliveryRequest, _ string) error {
		events = append(events, "initiated")
		return nil
	}
	origSend := a.resp
	_ = origSend
	resp, err = c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if err != nil || resp.Outcome != EmailApplied {
		t.Fatalf("first dispatch: %+v %v", resp, err)
	}
	if len(events) != 2 || events[0] != "initiated" || events[1] != "send" || a.calls.Load() != 1 {
		t.Fatalf("anchor ordering: events=%v calls=%d", events, a.calls.Load())
	}
	// Crash-shape: anchor exists (recorded 1h ago), retry allowed.
	c.FirstAttemptAt = func(context.Context, string, string) (time.Time, bool, error) {
		return now.Add(-time.Hour), true, nil
	}
	c.RecordInitiated = func(context.Context, EmailDeliveryRequest, string) error {
		t.Error("anchor must not be rewritten on retry")
		return nil
	}
	resp, err = c.Call(ctx, conn, conformanceRequest(), "eff-1")
	if err != nil || resp.Outcome != EmailApplied || a.calls.Load() != 2 {
		t.Fatalf("within-retention retry: %+v %v calls=%d", resp, err, a.calls.Load())
	}
}

func TestEmailDeliveryReconcileProviderIDLookupFailure(t *testing.T) {
	ctx := context.Background()
	conn, err := fxConnForTest("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	adapter := &scriptedAdapter{g: AdapterGuarantees{Provider: "resend"}, resp: EmailDeliveryResponse{Outcome: EmailApplied, Provider: "resend", ProviderMessageID: "re_1"}}
	capability := NewEmailDeliveryCapability(adapter)
	capability.ProviderIDFor = func(context.Context, string, string) (string, error) {
		return "", errors.New("db down")
	}
	resp, outcome, err := capability.Reconcile(ctx, conn, conformanceRequest(), "eff-1")
	if outcome != sdk.OutcomeUnknown || !errors.Is(err, ErrReconcileInconclusive) {
		t.Fatalf("outcome=%v err=%v, want unknown+inconclusive", outcome, err)
	}
	if resp.Outcome != EmailUnknown || resp.Diagnostic != "provider_id_lookup_failed" {
		t.Fatalf("resp = %+v", resp)
	}
	if adapter.recCalls.Load() != 0 {
		t.Fatalf("adapter reconcile invoked %d times on lookup failure, want 0", adapter.recCalls.Load())
	}
}
