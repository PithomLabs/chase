package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Provider contract conformance (prompt8.2 §5). These suites run
// against the deterministic local adapters (LOCAL CONTRACT PASS) and
// the production adapters behind fake transports (PRODUCTION ADAPTER
// TEST PASS). They prove application-level contract behavior only;
// they never claim live Box/Pinecone execution.

func TestLocalBoxContract(t *testing.T) {
	ctx := context.Background()
	content := "Page one terms.\fPayment terms are net 15 days."
	sum := sha256.Sum256([]byte(content))
	ops := NewLocalBoxOps()
	ops.SetFolderParent("case", "root")
	ops.PutFileInFolder("f1", "v1", "case", "SOW.pdf", content)

	got, err := ops.Verify(ctx, BoxVerifyRequest{TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.FileID != "f1" || got.VersionID != "v1" || got.SHA256 != hex.EncodeToString(sum[:]) || len(got.PageTexts) != 2 || !strings.Contains(got.PageTexts[1], "net 15") {
		t.Fatalf("verify response = %+v", got)
	}
	// Stale version must not verify.
	if _, err := ops.Verify(ctx, BoxVerifyRequest{TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v2"}); err == nil {
		t.Fatal("stale Box version accepted")
	}
	// Missing file must not verify.
	if _, err := ops.Verify(ctx, BoxVerifyRequest{TenantID: "t1", TenantRootID: "root", BoxFileID: "missing", BoxVersionID: "v1"}); err == nil {
		t.Fatal("missing Box file accepted")
	}
	// Outside the tenant root must not verify.
	if _, err := ops.Verify(ctx, BoxVerifyRequest{TenantID: "t1", TenantRootID: "other-root", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("Box file outside tenant root accepted")
	}
	t.Log("LOCAL CONTRACT PASS box")
}

func pineRecord(id, chunkID, text string) VectorRecord {
	return VectorRecord{
		ID: id, ChunkID: chunkID, Text: text, DocumentID: "doc-" + id,
		BoxFileID: "file-" + id, BoxVersionID: "v1", ContentHash: "hash-" + id,
		Page: 2, Section: "Payment", ChunkIndex: 0,
	}
}

func TestLocalPineconeContract(t *testing.T) {
	ctx := context.Background()
	ops := NewLocalPineconeOps()
	_, err := ops.Upsert(ctx, PineconeUpsertRequest{TenantID: "t1", Namespace: "t1", Records: []VectorRecord{
		pineRecord("c1", "chunk-1", "The governing payment terms are net 15 days from invoice receipt."),
		pineRecord("c2", "chunk-2", "A separate logo project quote for the spring campaign."),
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Paraphrased query (different wording, shared concepts) still
	// discovers the relevant chunk first.
	res, err := ops.Query(ctx, PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "invoice payment deadline terms", TopK: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) == 0 || res.Candidates[0].ChunkID != "chunk-1" {
		t.Fatalf("paraphrase query candidates = %+v, want chunk-1 first", res.Candidates)
	}
	// Metadata round-trips intact (discovery candidate, not proof).
	top := res.Candidates[0]
	if top.DocumentID != "doc-c1" || top.BoxFileID != "file-c1" || top.BoxVersionID != "v1" || top.ContentHash != "hash-c1" || top.Page != 2 || top.Section != "Payment" {
		t.Fatalf("candidate metadata = %+v", top)
	}
	// Ordering is stable across repeated identical queries.
	res2, err := ops.Query(ctx, PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "invoice payment deadline terms", TopK: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Candidates) != len(res.Candidates) {
		t.Fatalf("unstable result count: %d vs %d", len(res.Candidates), len(res2.Candidates))
	}
	for i := range res.Candidates {
		if res2.Candidates[i].ID != res.Candidates[i].ID {
			t.Fatalf("unstable ordering at %d: %+v vs %+v", i, res.Candidates, res2.Candidates)
		}
	}
	// No-result behavior: an empty namespace yields no candidates.
	// (The local token-hash embed always overlaps some bigram bucket,
	// so gibberish text is not a deterministic no-result probe.)
	none, err := ops.Query(ctx, PineconeQueryRequest{TenantID: "t-empty", Namespace: "t-empty", Query: "payment terms invoice", TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(none.Candidates) != 0 {
		t.Fatalf("no-result query returned %+v", none.Candidates)
	}
	// Missing provenance metadata is rejected at upsert.
	bad := pineRecord("bad", "chunk-bad", "text")
	bad.BoxFileID = ""
	if _, err := ops.Upsert(ctx, PineconeUpsertRequest{TenantID: "t1", Namespace: "t1", Records: []VectorRecord{bad}}); err == nil {
		t.Fatal("record missing Box provenance accepted")
	}
	// Duplicate chunk identities stay visible (no silent dedupe).
	ops2 := NewLocalPineconeOps()
	dup := pineRecord("d1", "dup-chunk", "payment terms invoice")
	dup2 := pineRecord("d2", "dup-chunk", "payment terms invoice copy")
	if _, err := ops2.Upsert(ctx, PineconeUpsertRequest{TenantID: "t1", Namespace: "t1", Records: []VectorRecord{dup, dup2}}); err != nil {
		t.Fatal(err)
	}
	dres, err := ops2.Query(ctx, PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "payment terms invoice", TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(dres.Candidates) != 2 {
		t.Fatalf("duplicate chunk candidates = %+v, want both visible", dres.Candidates)
	}
	t.Log("LOCAL CONTRACT PASS pinecone")
}

func TestProductionAdapterContractErrors(t *testing.T) {
	ctx := context.Background()
	// Box: upstream failure propagates as an error, never a pass.
	boxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer boxSrv.Close()
	boxOps := &LiveBoxOps{Token: "t", BaseURL: boxSrv.URL}
	if _, err := boxOps.Verify(ctx, BoxVerifyRequest{TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1"}); err == nil {
		t.Fatal("upstream Box failure accepted as verified")
	}
	// Pinecone: empty matches are a clean no-result, not an error.
	pineSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"matches":[]}`))
	}))
	defer pineSrv.Close()
	pineOps, err := NewLivePineconeOps("k", pineSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := pineOps.Query(ctx, PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "anything", TopK: 3})
	if err != nil || len(res.Candidates) != 0 {
		t.Fatalf("empty Pinecone result = %+v, %v", res, err)
	}
	t.Log("PRODUCTION ADAPTER TEST PASS")
}
