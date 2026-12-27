package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/security"
)

func fxConnForTest(origin string) (*fx.Conn, error) {
	return fx.NewConn(&http.Client{Timeout: 5 * time.Second}, origin, 1<<20)
}

func testCodec(t *testing.T) *security.ServiceTokenCodec {
	t.Helper()
	c, err := security.NewServiceTokenCodec([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProviderWorkerRequiresServiceToken(t *testing.T) {
	codec := testCodec(t)
	box := NewLocalBoxOps()
	box.PutFile("f1", "v1", "SOW", "hello")
	ts := httptest.NewServer((&ProviderServer{Tokens: codec, Box: box}).Handler())
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	unauth := NewProviderClient(conn, func(context.Context, string) (string, error) { return "bogus", nil })
	if _, err := unauth.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "t1", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("bogus service token accepted")
	}
	tok, err := codec.Sign(security.ServiceClaims{
		Tenant: "t1", Principal: "core", Audience: ProviderAudience, Role: "core",
	})
	if err != nil {
		t.Fatal(err)
	}
	authed := NewProviderClient(conn, func(context.Context, string) (string, error) { return tok, nil })
	got, err := authed.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "t1", BoxFileID: "f1", BoxVersionID: "v1"})
	if err != nil || !got.Verified || got.Name != "SOW" {
		t.Fatalf("BoxVerify = %+v, %v", got, err)
	}
	if _, err := authed.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "other", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("cross-tenant body tenant was accepted")
	}
}

func TestProviderWorkerTenantComesFromToken(t *testing.T) {
	codec := testCodec(t)
	box := NewLocalBoxOps()
	box.PutFile("f1", "v1", "SOW", "hello")
	ts := httptest.NewServer((&ProviderServer{Tokens: codec, Box: box}).Handler())
	defer ts.Close()
	tok, _ := codec.Sign(security.ServiceClaims{
		Tenant: "tenant-a", Principal: "core", Audience: ProviderAudience, Role: "core",
	})
	conn, _ := fxConnForTest(ts.URL)
	client := NewProviderClient(conn, func(context.Context, string) (string, error) { return tok, nil })
	if _, err := client.BoxVerify(context.Background(), BoxVerifyRequest{TenantID: "tenant-b", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("worker accepted body tenant differing from token tenant")
	}
}

func TestLocalPineconeQueryMetadata(t *testing.T) {
	ops := NewLocalPineconeOps()
	_, err := ops.Upsert(context.Background(), PineconeUpsertRequest{
		TenantID: "t1", Namespace: "t1", Records: []VectorRecord{
			{ID: "c1", Text: "The governing agreement says net 15 payment terms.", DocumentID: "d1",
				BoxFileID: "f1", BoxVersionID: "v1", ContentHash: "h1", Page: 2, Section: "Payment"},
			{ID: "c2", Text: "A separate logo project is unrelated.", DocumentID: "d2",
				BoxFileID: "f2", BoxVersionID: "v2", ContentHash: "h2", Page: 1},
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
	// Another tenant's namespace is isolated.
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
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		rawBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"gm-1","threadId":"th-1"}`))
	}))
	defer ts.Close()
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	cap := NewGmailSendCapability()
	resp, err := cap.Call(context.Background(), conn, GmailSendRequest{
		TenantID: "t1", InvoiceID: "i1", ApprovalID: "a1", ProposalID: "p1",
		Recipient: "billing@acme.test", Subject: "Re: Invoice", Body: "Hello Acme",
		PayloadDigest: "digest", MessageID: "m1@chase.local",
	}, "effect-1")
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if gotPath != "/gmail/v1/users/me/messages/send" {
		t.Fatalf("gmail path = %q", gotPath)
	}
	if resp.ProviderMessageID != "gm-1" || resp.ThreadID != "th-1" || resp.EffectID != "effect-1" || resp.Status != "applied" {
		t.Fatalf("response = %+v", resp)
	}
	if len(rawBody) == 0 || !strings.Contains(string(rawBody), "raw") {
		t.Fatalf("send body = %q", rawBody)
	}
	if got := cap.Classify(&ProviderHTTPError{Op: "x", Status: 400}); got != sdk.OutcomeNotApplied {
		t.Fatalf("classify 400 = %v", got)
	}
	if got := cap.Classify(errors.New("network")); got != sdk.OutcomeUnknown {
		t.Fatalf("classify network = %v", got)
	}
}
