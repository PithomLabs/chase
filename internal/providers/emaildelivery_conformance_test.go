package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"

)

func conformanceRequest() EmailDeliveryRequest {
	return EmailDeliveryRequest{
		TenantID: "t1", ActionID: "act_p1", To: "billing@acme.test",
		Subject: "Re: Invoice", TextBody: "Hello",
		MessageID: "chase-prop1@resend.dev", Provider: "resend", Mode: "resend",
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

// P0 regression (D8, v0.1.0): the customer-send route was removed
// from the Notification Worker. Resend remains available only for
// CHASE transactional notifications (approval-needed, reconcile).
func TestNotificationWorkerCustomerSendRouteRemoved(t *testing.T) {
	resend := NewLocalResendOps()
	_, ver := testCoreTokens(t)
	ts := httptest.NewServer((&NotificationServer{
		Tokens: ver, Replay: AllowAllReplay{}, Resend: resend,
		OwnerEmail: "owner@acme.test",
	}).Handler())
	defer ts.Close()
	for _, tc := range []struct{ path, method string }{
		{"/v1/resend/customer-send", http.MethodPost},
	} {
		req, _ := http.NewRequest(tc.method, ts.URL+tc.path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s %s = %d, want 404 (route removed)", tc.method, tc.path, resp.StatusCode)
		}
	}
	if len(resend.Sent) != 0 {
		t.Fatalf("provider invoked for removed customer-send route: %d sends", len(resend.Sent))
	}
}

// Legacy reconcile lookup only: SendCustomerEmail was removed in
// v0.1.0 (D8); RetrieveCustomerEmail remains for pre-removal effects.
func TestLiveResendOpsRetrieveClassification(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"re_1","headers":{"Message-ID":"<provider-mid@resend.dev>"}}`))
	}))
	defer ts.Close()
	ops, err := NewLiveResendOpsWithBase("test-key", "CHASE <onboarding@resend.dev>", ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ops.RetrieveCustomerEmail(context.Background(), "re_1")
	if err != nil || resp.Outcome != EmailApplied || !resp.Reconciled {
		t.Fatalf("retrieve: %+v %v", resp, err)
	}
	if resp.MessageID != "<provider-mid@resend.dev>" {
		t.Fatalf("retrieved Message-ID = %q, want provider value", resp.MessageID)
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
