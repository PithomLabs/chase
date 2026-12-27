package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/pithomlabs/chase/internal/pdftext"
)

func TestLiveBoxVerifyRootAncestryAndPageExtraction(t *testing.T) {
	pdf := pdftext.BuildPDF("SOW", []string{"Page one text", "Payment terms are net 15."})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files/f1":
			_, _ = io.WriteString(w, `{"id":"f1","type":"file","name":"SOW.pdf","size":99,"parent":{"id":"child","type":"folder"}}`)
		case "/folders/child":
			_, _ = io.WriteString(w, `{"id":"child","type":"folder","name":"case","parent":{"id":"root","type":"folder"}}`)
		case "/folders/root":
			_, _ = io.WriteString(w, `{"id":"root","type":"folder","name":"tenant-root","parent":{"id":"0","type":"folder"}}`)
		case "/folders/0":
			_, _ = io.WriteString(w, `{"id":"0","type":"folder","name":"All Files","parent":{"id":"","type":""}}`)
		case "/files/f1/content":
			_, _ = w.Write(pdf)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ops := &LiveBoxOps{Token: "t", BaseURL: server.URL}
	got, err := ops.Verify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "root", BoxFileID: "f1", BoxVersionID: "v1",
	})
	if err != nil || !got.Verified || len(got.PageTexts) != 2 || !strings.Contains(got.PageTexts[1], "net 15") {
		t.Fatalf("Verify = %+v, %v", got, err)
	}
	if _, err := ops.Verify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", TenantRootID: "other-root", BoxFileID: "f1", BoxVersionID: "v1",
	}); err == nil {
		t.Fatal("file outside tenant root accepted")
	}
	if _, err := ops.Verify(context.Background(), BoxVerifyRequest{
		TenantID: "t1", BoxFileID: "f1", BoxVersionID: "v1",
	}); err == nil {
		t.Fatal("missing tenant root accepted")
	}
}

func TestLiveBoxUploadRejectsOutsideRootAndMalformedResponse(t *testing.T) {
	uploadCalls := 0
	var uploadResponse string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/folders/child":
			_, _ = io.WriteString(w, `{"id":"child","type":"folder","parent":{"id":"root","type":"folder"}}`)
		case "/folders/outside":
			_, _ = io.WriteString(w, `{"id":"outside","type":"folder","parent":{"id":"root2","type":"folder"}}`)
		case "/folders/root2":
			_, _ = io.WriteString(w, `{"id":"root2","type":"folder","parent":{"id":"0","type":"folder"}}`)
		case "/folders/0":
			_, _ = io.WriteString(w, `{"id":"0","type":"folder","parent":{"id":"","type":""}}`)
		case "/upload":
			uploadCalls++
			_, _ = io.WriteString(w, uploadResponse)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ops := &LiveBoxOps{Token: "t", BaseURL: server.URL, UploadURL: server.URL + "/upload"}
	if _, err := ops.UploadIndex(context.Background(), BoxUploadIndexRequest{
		TenantID: "t1", TenantRootID: "root", FolderID: "outside", Name: "index.md", Content: "x",
	}); err == nil {
		t.Fatal("upload outside tenant root accepted")
	}
	if uploadCalls != 0 {
		t.Fatalf("upload called %d times for outside-root request", uploadCalls)
	}
	uploadResponse = `{"entries":[]}`
	if _, err := ops.UploadIndex(context.Background(), BoxUploadIndexRequest{
		TenantID: "t1", TenantRootID: "root", FolderID: "child", Name: "index.md", Content: "x",
	}); err == nil {
		t.Fatal("malformed/empty upload response accepted")
	}
	uploadResponse = `not-json`
	if _, err := ops.UploadIndex(context.Background(), BoxUploadIndexRequest{
		TenantID: "t1", TenantRootID: "root", FolderID: "child", Name: "index.md", Content: "x",
	}); err == nil {
		t.Fatal("malformed upload JSON accepted")
	}
}

func TestLivePineconePreservesMetadataAndRejectsMalformed(t *testing.T) {
	var mu sync.Mutex
	var upsertBody map[string]any
	var queryBody map[string]any
	var sawVersion, sawAPIKey bool
	queryResponse := `{"matches":[{"_id":"c1","_score":0.8,"tenant_id":"t1","document_id":"d1","box_file_id":"f1","box_version_id":"v1","content_hash":"h1","chunk_id":"c1","page":2,"section":"Payment","text":"net 15"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		sawVersion = r.Header.Get("X-Pinecone-Api-Version") == "2026-10"
		sawAPIKey = r.Header.Get("Api-Key") == "k"
		switch {
		case r.URL.Path == "/namespaces/t1/documents/upsert":
			_ = json.Unmarshal(raw, &upsertBody)
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"upserted_count":1}`)
		case r.URL.Path == "/namespaces/t1/documents/search":
			_ = json.Unmarshal(raw, &queryBody)
			_, _ = io.WriteString(w, queryResponse)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ops, err := NewLivePineconeOps("k", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ops.Upsert(context.Background(), PineconeUpsertRequest{
		TenantID: "t1", Namespace: "t1", Records: []VectorRecord{{
			ID: "c1", ChunkID: "c1", Text: "net 15", DocumentID: "d1",
			BoxFileID: "f1", BoxVersionID: "v1", ContentHash: "h1",
			Page: 2, Section: "Payment", ChunkIndex: 0,
		}},
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	mu.Lock()
	if !sawVersion || !sawAPIKey {
		t.Fatalf("missing Pinecone API headers version=%v key=%v", sawVersion, sawAPIKey)
	}
	docs, _ := upsertBody["documents"].([]any)
	if len(docs) != 1 {
		t.Fatalf("upsert body = %+v", upsertBody)
	}
	doc := docs[0].(map[string]any)
	if doc["page"] != float64(2) || doc["section"] != "Payment" || doc["chunk_id"] != "c1" || doc["tenant_id"] != "t1" || doc["text"] != "net 15" {
		t.Fatalf("upsert document = %+v", doc)
	}
	mu.Unlock()
	res, err := ops.Query(context.Background(), PineconeQueryRequest{
		TenantID: "t1", Namespace: "t1", Query: "payment terms", TopK: 1,
	})
	if err != nil || len(res.Candidates) != 1 || res.Candidates[0].ChunkID != "c1" || res.Candidates[0].Page != 2 {
		t.Fatalf("Query = %+v, %v", res, err)
	}
	mu.Lock()
	filter := queryBody["filter"].(map[string]any)
	if filter["tenant_id"].(map[string]any)["$eq"] != "t1" {
		t.Fatalf("query filter = %+v", filter)
	}
	sb := queryBody["score_by"].([]any)
	if len(sb) != 1 || sb[0].(map[string]any)["type"] != "text" {
		t.Fatalf("query score_by = %+v", queryBody["score_by"])
	}
	mu.Unlock()
	// Malformed JSON must fail, not return empty success.
	queryResponse = `{not json`
	if _, err := ops.Query(context.Background(), PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "x"}); err == nil {
		t.Fatal("malformed Pinecone JSON accepted")
	}
	// Missing required page/section/chunk metadata must fail.
	queryResponse = `{"matches":[{"_id":"c1","_score":0.8,"tenant_id":"t1","document_id":"d1","box_file_id":"f1","box_version_id":"v1","content_hash":"h1","text":"x"}]}`
	if _, err := ops.Query(context.Background(), PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "x"}); err == nil {
		t.Fatal("partial Pinecone hit accepted")
	}
	// Missing/incorrect tenant metadata must fail.
	queryResponse = `{"matches":[{"_id":"c1","_score":0.8,"tenant_id":"other","document_id":"d1","box_file_id":"f1","box_version_id":"v1","content_hash":"h1","chunk_id":"c1","page":1,"section":"s","text":"x"}]}`
	if _, err := ops.Query(context.Background(), PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "x"}); err == nil {
		t.Fatal("cross-tenant Pinecone hit accepted")
	}
	_ = fmt.Sprint(upsertBody, queryBody)
}

func TestConnectorGatewayModeOmitsProviderCredentials(t *testing.T) {
	var authSeen, apiKeySeen bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authSeen = r.Header.Get("Authorization") != ""
		apiKeySeen = r.Header.Get("Api-Key") != ""
		switch {
		case strings.HasSuffix(r.URL.Path, "/documents/upsert"):
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"upserted_count":0}`)
		case strings.HasSuffix(r.URL.Path, "/documents/search"):
			_, _ = io.WriteString(w, `{"matches":[]}`)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer server.Close()
	// Direct construction with gateway flag models the gateway URL path.
	pine := &LivePineconeOps{IndexHost: server.URL, gateway: true}
	if _, err := pine.Query(context.Background(), PineconeQueryRequest{TenantID: "t1", Namespace: "t1", Query: "x"}); err != nil {
		t.Fatal(err)
	}
	if authSeen || apiKeySeen {
		t.Fatalf("gateway request leaked credentials auth=%v apiKey=%v", authSeen, apiKeySeen)
	}
	box := &LiveBoxOps{BaseURL: server.URL, gateway: true}
	if err := box.getJSON(context.Background(), server.URL+"/files/f1", &map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if authSeen {
		t.Fatal("gateway Box request sent Authorization header")
	}
	if _, err := NewLiveBoxOps("", "https://api.box.com/2.0", "https://upload.box.com/api/2.0/files/content"); err == nil {
		t.Fatal("Box gateway mode accepted arbitrary non-gateway URL")
	}
	if _, err := NewLivePineconeOps("", "http://example.com"); err == nil {
		t.Fatal("Pinecone accepted plain HTTP index host")
	}
}
