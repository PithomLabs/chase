package providers

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/security"
)

func fxConnForTest(origin string) (*fx.Conn, error) {
	return fx.NewConn(&http.Client{Timeout: 5 * time.Second}, origin, 1<<20)
}

func testCoreTokens(t *testing.T) (*security.CoreTokenIssuer, *security.CoreTokenVerifier) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	iss, err := security.NewCoreTokenIssuer(priv, "core-v1")
	if err != nil {
		t.Fatal(err)
	}
	ver, err := security.NewCoreTokenVerifier(map[string]ed25519.PublicKey{"core-v1": pub})
	if err != nil {
		t.Fatal(err)
	}
	return iss, ver
}

func signedResolver(t *testing.T, iss *security.CoreTokenIssuer, audience, subject string, ops ...string) TokenResolver {
	t.Helper()
	return func(ctx context.Context, tenant, operation string) (string, error) {
		useOps := ops
		if len(useOps) == 0 {
			useOps = []string{operation}
		}
		return iss.Sign(security.CoreTokenClaims{
			Audience: audience, Subject: subject, Tenant: tenant,
			Operations: useOps, ExpiresAt: time.Now().Add(time.Minute).Unix(),
		})
	}
}

func TestProviderWorkerRequiresCoreToken(t *testing.T) {
	iss, ver := testCoreTokens(t)
	box := NewLocalBoxOps()
	box.PutFileInFolder("f1", "v1", "tenant-root", "SOW", "hello")
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	unauth := NewProviderClient(conn, func(context.Context, string, string) (string, error) {
		return "bogus", nil
	})
	if _, err := unauth.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "t1", TenantRootID: "tenant-root", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("bogus Core token accepted")
	}
	authed := NewProviderClient(conn,
		signedResolver(t, iss, ProviderAudience, security.ComponentProvider, "box.verify"))
	got, err := authed.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "t1", TenantRootID: "tenant-root", BoxFileID: "f1", BoxVersionID: "v1"})
	if err != nil || !got.Verified || got.Name != "SOW" {
		t.Fatalf("BoxVerify = %+v, %v", got, err)
	}
}

func TestProviderWorkerRejectsWrongTenantAndOperation(t *testing.T) {
	iss, ver := testCoreTokens(t)
	box := NewLocalBoxOps()
	box.PutFileInFolder("f1", "v1", "tenant-root", "SOW", "hello")
	ts := httptest.NewServer((&ProviderServer{Tokens: ver, Replay: AllowAllReplay{}, Box: box}).Handler())
	defer ts.Close()
	conn, _ := fxConnForTest(ts.URL)
	fixedTenantResolver := func(ctx context.Context, tenant, operation string) (string, error) {
		return iss.Sign(security.CoreTokenClaims{
			Audience: ProviderAudience, Subject: security.ComponentProvider,
			Tenant: "t1", Operations: []string{operation},
			ExpiresAt: time.Now().Add(time.Minute).Unix(),
		})
	}
	client := NewProviderClient(conn, fixedTenantResolver)
	if _, err := client.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "tenant-b", TenantRootID: "tenant-root", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("tenant mismatch in request body accepted")
	}
	// A token for a different operation cannot call box.verify.
	wrongOp := NewProviderClient(conn,
		signedResolver(t, iss, ProviderAudience, security.ComponentProvider, "pinecone.query"))
	if _, err := wrongOp.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "t1", TenantRootID: "tenant-root", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("wrong operation token accepted")
	}
}

func TestNotificationWorkerRequiresTemplateOnly(t *testing.T) {
	iss, ver := testCoreTokens(t)
	resend := NewLocalResendOps()
	ts := httptest.NewServer((&NotificationServer{
		Tokens: ver, Replay: AllowAllReplay{}, Resend: resend, OwnerEmail: "owner@acme.test",
	}).Handler())
	defer ts.Close()
	conn, _ := fxConnForTest(ts.URL)
	_ = conn
	tok, err := iss.Sign(security.CoreTokenClaims{
		Audience: NotificationAudience, Subject: security.ComponentNotification,
		Tenant: "t1", Operations: []string{"resend.approval-needed"},
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/resend/approval-needed", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(ServiceHeader, tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	// Arbitrary caller-supplied recipient/subject/body must be rejected as
	// unknown fields (the closed request carries only invoice_id/kind).
	if code := post(`{"tenant_id":"t1","invoice_id":"INV-1","kind":"approval-needed","to":"attacker@example.test","subject":"spam","text":"body"}`); code < 400 {
		t.Fatalf("caller-supplied notification fields accepted: HTTP %d", code)
	}
	if len(resend.Sent) != 0 {
		t.Fatalf("resend sent = %d, want 0", len(resend.Sent))
	}
	if code := post(`{"tenant_id":"t1","invoice_id":"INV-1","kind":"other"}`); code < 400 {
		t.Fatalf("unsupported notification kind accepted: HTTP %d", code)
	}
	if code := post(`{"tenant_id":"t1","invoice_id":"INV-1","kind":"approval-needed"}`); code != 200 {
		t.Fatalf("valid notification HTTP %d", code)
	}
	if len(resend.Sent) != 1 {
		t.Fatalf("resend sent = %d, want 1", len(resend.Sent))
	}
	got := resend.Sent[0]
	if got.To != "owner@acme.test" || got.Subject != "Approval needed: invoice INV-1" ||
		!strings.Contains(got.Text, "INV-1") || got.Kind != NotificationApprovalNeeded {
		t.Fatalf("notification template = %+v", got)
	}
}

func TestLocalPineconeQueryMetadata(t *testing.T) {
	ops := NewLocalPineconeOps()
	_, err := ops.Upsert(context.Background(), PineconeUpsertRequest{
		TenantID: "t1", Namespace: "t1", Records: []VectorRecord{
			{ID: "c1", Text: "The governing agreement says net 15 payment terms.", DocumentID: "d1",
				BoxFileID: "f1", BoxVersionID: "v1", ContentHash: "h1", Page: 2, Section: "Payment"},
			{ID: "c2", Text: "A separate logo project is unrelated.", DocumentID: "d2",
				BoxFileID: "f2", BoxVersionID: "v2", ContentHash: "h2", Page: 1, Section: "Other"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := ops.Query(context.Background(), PineconeQueryRequest{
		TenantID: "t1", Namespace: "t1", Query: "governing payment terms net 15", TopK: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].DocumentID != "d1" || res.Candidates[0].Page != 2 {
		t.Fatalf("candidates = %+v", res.Candidates)
	}
	res2, err := ops.Query(context.Background(), PineconeQueryRequest{
		TenantID: "t2", Namespace: "t2", Query: "governing payment terms net 15", TopK: 5,
	})
	if err != nil || len(res2.Candidates) != 0 {
		t.Fatalf("cross-tenant candidates = %+v, %v", res2.Candidates, err)
	}
}

func TestGmailCapabilityCallAndClassify(t *testing.T) {
	var gotPath string
	var rawBody []byte
	var mu sync.Mutex
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath = r.URL.Path
		rawBody, _ = io.ReadAll(r.Body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"gm-1","threadId":"th-1"}`))
	}))
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	cap := NewEmailDeliveryCapability(NewLocalEmailAdapter())
	resp, err := cap.Call(context.Background(), conn, EmailDeliveryRequest{
		TenantID: "t1", InvoiceID: "i1", ApprovalID: "a1", ProposalID: "p1", ActionID: "act_p1",
		To: "billing@acme.test", Subject: "Re: Invoice", TextBody: "Hello Acme",
		PayloadDigest: "digest", MessageID: "m1@chase.local",
	}, "effect-1")
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotPath != "/gmail/v1/users/me/messages/send" {
		t.Fatalf("gmail path = %q", gotPath)
	}
	if len(rawBody) == 0 || !strings.Contains(string(rawBody), "raw") {
		t.Fatalf("send body = %q", rawBody)
	}
	if resp.ProviderMessageID != "gm-1" || resp.ProviderThreadID != "th-1" || resp.EffectID != "effect-1" || resp.Outcome != EmailApplied {
		t.Fatalf("response = %+v", resp)
	}
	if got := cap.Classify(ErrEmailOutcomeNotApplied); got != sdk.OutcomeNotApplied {
		t.Fatalf("classify not-applied sentinel = %v", got)
	}
	if got := cap.Classify(errors.New("network")); got != sdk.OutcomeUnknown {
		t.Fatalf("classify network = %v", got)
	}
}

func TestDecodeBoundedRejectsEmptyAndTrailing(t *testing.T) {
	for _, body := range []string{"", "  ", `{"box_file_id":"f1"} {"x":1}`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var out BoxVerifyRequest
		if decodeBounded(rec, req, &out) {
			t.Errorf("decodeBounded accepted %q", body)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"box_file_id":"f1"}`))
	var out BoxVerifyRequest
	if !decodeBounded(rec, req, &out) || out.BoxFileID != "f1" {
		t.Fatalf("valid body rejected: %+v", out)
	}
}

func TestInferenceWorkerRejectsMalformedAndOversize(t *testing.T) {
	iss, ver := testCoreTokens(t)
	ts := httptest.NewServer((&InferenceServer{Tokens: ver, Replay: AllowAllReplay{}, Inference: NewLocalInferenceOps()}).Handler())
	defer ts.Close()
	tok, err := iss.Sign(security.CoreTokenClaims{
		Audience: InferenceAudience, Subject: security.ComponentInference,
		Tenant: "t1", Operations: []string{"infer"},
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/infer", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(ServiceHeader, tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	if code := post(`{"tenant_id":"t1","purpose":"draft","prompt":"x","invoice_ref":"INV-1"}`); code != 200 {
		t.Fatalf("valid inference request status = %d", code)
	}
	if code := post(`{"tenant_id":"t1","purpose":"draft","prompt":"x","invoice_ref":"INV-1","extra":true}`); code != 400 {
		t.Fatalf("unknown-field request status = %d, want 400", code)
	}
	if code := post(`{"tenant_id":"t1","purpose":"draft","invoice_ref":"INV-1"}`); code != 422 {
		t.Fatalf("missing-prompt request status = %d, want 422", code)
	}
	big := strings.Repeat("a", MaxInferencePromptBytes+1)
	reqBody, _ := json.Marshal(InferenceRequest{
		TenantID: "t1", Purpose: "draft", Prompt: big, InvoiceRef: "INV-1",
	})
	if code := post(string(reqBody)); code != 422 {
		t.Fatalf("oversize prompt status = %d, want 422", code)
	}
}

func TestLiveInferenceRejectsMalformedModelOutput(t *testing.T) {
	for name, content := range map[string]string{
		"not-json":         "this is not json",
		"missing-body":     `{"subject":"Re: Invoice"}`,
		"unknown-field":    `{"subject":"Re: Invoice","body":"ok","extra":"nope"}`,
		"too-long-subject": `{"subject":"` + strings.Repeat("x", MaxInferenceSubjectBytes+1) + `","body":"ok"}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]string{"content": content}}},
				})
			}))
			defer srv.Close()
			ops := &LiveInferenceOps{BaseURL: srv.URL, Model: "test-model"}
			if _, err := ops.Infer(context.Background(), InferenceRequest{
				TenantID: "t1", Purpose: "draft", Prompt: "draft this", InvoiceRef: "INV-1",
			}); err == nil {
				t.Fatalf("malformed model output %s accepted", name)
			}
		})
	}
}

func TestCorpusFixtureSenderUsesAuthorizationHeaderAndSurfacesRecorderFailure(t *testing.T) {
	var sendAuth, reconcileAuth string
	var mu sync.Mutex
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Method == http.MethodPost {
			sendAuth = r.Header.Get("Authorization")
		} else {
			reconcileAuth = r.Header.Get("Authorization")
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"messages":[{"id":"gm-1","threadId":"th-1"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"gm-1","threadId":"th-1"}`))
	}))
	defer ts.Close()
	cap := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	cap.AccessToken = func(context.Context, string) (string, error) { return "fixture-token", nil }
	cap.Transport = NewGmailTransport(ts.URL, &http.Client{Timeout: 5 * time.Second})
	req := GmailSendRequest{
		TenantID: "t1", InvoiceID: "i1", ApprovalID: "a1", ProposalID: "p1",
		Recipient: "billing@acme.test", Subject: "Re: Invoice", Body: "Hello",
		MessageID: "m1@chase.local",
	}
	resp, err := cap.Send(context.Background(), req, "effect-1")
	if err != nil || resp.Status != "applied" {
		t.Fatalf("fixture send = %+v, %v", resp, err)
	}
	if _, outcome, err := cap.Reconcile(context.Background(), req, "effect-1"); err != nil || outcome != sdk.OutcomeApplied {
		t.Fatalf("fixture reconcile outcome=%v err=%v", outcome, err)
	}
	mu.Lock()
	if sendAuth != "Bearer fixture-token" || reconcileAuth != "Bearer fixture-token" {
		t.Fatalf("auth headers send=%q reconcile=%q", sendAuth, reconcileAuth)
	}
	mu.Unlock()
	// Missing token is a definite not-applied auth failure, not an unknown send.
	capBad := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	capBad.AccessToken = func(context.Context, string) (string, error) { return "", errors.New("vault unavailable") }
	capBad.Transport = NewGmailTransport(ts.URL, &http.Client{Timeout: 5 * time.Second})
	if _, err := capBad.Send(context.Background(), req, "effect-2"); err == nil || ClassifyProviderError(err) != sdk.OutcomeNotApplied {
		t.Fatalf("missing token err=%v classify=%v", err, ClassifyProviderError(err))
	}
	// Recorder persistence failures must be surfaced, not silently discarded.
	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"only-id"}`))
	}))
	defer badJSON.Close()
	badConn, _ := fxConnForTest(badJSON.URL)
	capRec := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	capRec.Transport = NewGmailTransport(badJSON.URL, &http.Client{Timeout: 5 * time.Second})
	capRec.UnknownRecorder = func(context.Context, GmailSendRequest, string, string) error {
		return errors.New("db unavailable")
	}
	_ = badConn
	if _, err := capRec.Send(context.Background(), req, "effect-3"); err == nil || !strings.Contains(err.Error(), "outcome persistence failed") {
		t.Fatalf("recorder failure not surfaced: %v", err)
	}
	// A post-call attempt-recorder failure is surfaced as an error (so Flow
	// cannot treat the send as silently confirmed).
	capAppliedRec := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	capAppliedRec.Transport = NewGmailTransport(ts.URL, &http.Client{Timeout: 5 * time.Second})
	capAppliedRec.AppliedRecorder = func(context.Context, GmailSendRequest, GmailSendResponse) error {
		return errors.New("attempt db unavailable")
	}
	if _, err := capAppliedRec.Send(context.Background(), req, "effect-4"); err == nil || !strings.Contains(err.Error(), "persist provider attempt") {
		t.Fatalf("post-call attempt persistence failure not surfaced: %v", err)
	}
}

func TestGmailOutcomeClassificationAndTransportSafety(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 429} {
		if got := ClassifyProviderError(&ProviderHTTPError{Op: "gmail.send", Status: status}); got != sdk.OutcomeNotApplied {
			t.Errorf("HTTP %d classified %v, want NotApplied", status, got)
		}
	}
	for _, status := range []int{500, 502, 503} {
		if got := ClassifyProviderError(&ProviderHTTPError{Op: "gmail.send", Status: status}); got != sdk.OutcomeUnknown {
			t.Errorf("HTTP %d classified %v, want Unknown", status, got)
		}
	}
	if got := ClassifyProviderError(fmt.Errorf("wrapped: %w", &ProviderHTTPError{Status: 400})); got != sdk.OutcomeNotApplied {
		t.Errorf("wrapped 400 classified %v", got)
	}
	if got := ClassifyProviderError(&ProviderAuthError{Op: "gmail", Detail: "vault unavailable"}); got != sdk.OutcomeNotApplied {
		t.Errorf("auth error classified %v", got)
	}
	// Redirects must never forward Authorization.
	redirected := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected++
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal", http.StatusFound)
	}))
	defer redirSrv.Close()
	conn, _ := fxConnForTest(redirSrv.URL)
	_ = conn
	cap := &CorpusFixtureSender{Scope: CorpusFixtureScope}
	cap.AccessToken = func(context.Context, string) (string, error) { return "fixture-token", nil }
	cap.Transport = NewGmailTransport(redirSrv.URL, &http.Client{Timeout: 5 * time.Second})
	if _, err := cap.Send(context.Background(), GmailSendRequest{
		TenantID: "t1", Recipient: "billing@acme.test", Subject: "s", Body: "b",
	}, "eff-redirect"); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect not rejected: %v", err)
	}
	if redirected != 0 {
		t.Fatalf("redirect target received %d requests", redirected)
	}
	if _, err := NewGmailTransport("http://example.com", nil).do(context.Background(), http.MethodPost, "/x", "", nil, nil); err == nil {
		t.Fatal("non-loopback plain HTTP Gmail transport accepted")
	}
	if _, err := NewGmailTransport("https://evil.example", nil).do(context.Background(), http.MethodPost, "/x", "", nil, nil); err == nil {
		t.Fatal("unapproved HTTPS Gmail transport origin accepted")
	}
}

func TestGmailCapabilityRejectsHeaderInjection(t *testing.T) {
	hits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	cap := NewEmailDeliveryCapability(NewLocalEmailAdapter())
	cases := []EmailDeliveryRequest{
		{To: "billing@acme.test\r\nBcc: evil@example.test", Subject: "s", TextBody: "b"},
		{To: "not-an-email", Subject: "s", TextBody: "b"},
		{To: "billing@acme.test", Subject: "s\r\nX-Evil: 1", TextBody: "b"},
		{To: "billing@acme.test", Subject: "s", TextBody: "b", MessageID: "m@test\r\nBcc: evil@example.test"},
	}
	for _, req := range cases {
		if _, err := cap.Call(context.Background(), conn, req, "eff-1"); err == nil {
			t.Errorf("unsafe Gmail request accepted: %+v", req)
		}
	}
	if hits != 0 {
		t.Fatalf("provider hits = %d, want 0 for rejected headers", hits)
	}
}
