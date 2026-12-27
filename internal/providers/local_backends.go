package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// LocalBoxOps is an explicitly local reference implementation for tests and
// offline development. It is never reported as live Box integration.
type LocalBoxOps struct {
	mu    sync.Mutex
	files map[string]BoxVerifyResponse
}

func NewLocalBoxOps() *LocalBoxOps {
	return &LocalBoxOps{files: map[string]BoxVerifyResponse{}}
}

func (b *LocalBoxOps) PutFile(fileID, versionID, name, content string) {
	sum := sha256.Sum256([]byte(content))
	b.mu.Lock()
	defer b.mu.Unlock()
	b.files[fileID+"@"+versionID] = BoxVerifyResponse{
		FileID: fileID, VersionID: versionID, Name: name,
		SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(content)),
		Pages: strings.Count(content, "\n\f") + 1, Verified: true,
	}
}

func (b *LocalBoxOps) Verify(_ context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, ok := b.files[req.BoxFileID+"@"+req.BoxVersionID]
	if !ok {
		return BoxVerifyResponse{}, fmt.Errorf("local box: file %s@%s not found", req.BoxFileID, req.BoxVersionID)
	}
	return f, nil
}

func (b *LocalBoxOps) UploadIndex(_ context.Context, req BoxUploadIndexRequest) (BoxUploadIndexResponse, error) {
	sum := sha256.Sum256([]byte(req.Content))
	fileID := "boxidx-" + hex.EncodeToString(sum[:6])
	versionID := "v1"
	b.PutFile(fileID, versionID, req.Name, req.Content)
	return BoxUploadIndexResponse{FileID: fileID, VersionID: versionID, Bytes: int64(len(req.Content))}, nil
}

// LocalPineconeOps is a deterministic local vector store using token-hash
// embeddings. It is an explicitly labelled local fixture, not Pinecone.
type LocalPineconeOps struct {
	mu      sync.Mutex
	records map[string][]VectorRecord
}

func NewLocalPineconeOps() *LocalPineconeOps {
	return &LocalPineconeOps{records: map[string][]VectorRecord{}}
}

func (p *LocalPineconeOps) Reset() {
	p.mu.Lock()
	p.records = map[string][]VectorRecord{}
	p.mu.Unlock()
}

func (p *LocalPineconeOps) Upsert(_ context.Context, req PineconeUpsertRequest) (PineconeUpsertResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := req.TenantID + "\x1f" + req.Namespace
	p.records[key] = append(p.records[key], req.Records...)
	return PineconeUpsertResponse{Upserted: len(req.Records)}, nil
}

func (p *LocalPineconeOps) Query(_ context.Context, req PineconeQueryRequest) (PineconeQueryResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := req.TenantID + "\x1f" + req.Namespace
	recs := p.records[key]
	type scored struct {
		rec   VectorRecord
		score float64
	}
	qvec := embed(req.Query)
	var hits []scored
	for _, rec := range recs {
		s := cosine(qvec, embed(rec.Text))
		if s > 0 {
			hits = append(hits, scored{rec: rec, score: s})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score == hits[j].score {
			return hits[i].rec.ID < hits[j].rec.ID
		}
		return hits[i].score > hits[j].score
	})
	top := req.TopK
	if top <= 0 || top > 20 {
		top = 5
	}
	if len(hits) > top {
		hits = hits[:top]
	}
	out := make([]PineconeCandidate, 0, len(hits))
	for _, hit := range hits {
		out = append(out, PineconeCandidate{
			ID: hit.rec.ID, Score: hit.score, Text: hit.rec.Text,
			DocumentID: hit.rec.DocumentID, BoxFileID: hit.rec.BoxFileID,
			BoxVersionID: hit.rec.BoxVersionID, ContentHash: hit.rec.ContentHash,
			Page: hit.rec.Page, Section: hit.rec.Section,
		})
	}
	return PineconeQueryResponse{Candidates: out}, nil
}

func embed(text string) []float64 {
	const dim = 64
	v := make([]float64, dim)
	for _, tok := range strings.Fields(strings.ToLower(text)) {
		sum := sha256.Sum256([]byte(strings.Trim(tok, ".,:;!?\"'()[]{}")))
		idx := int(sum[0]) % dim
		v[idx] += 1
	}
	for i := 0; i+1 < len(text); i++ {
		if text[i] == ' ' || text[i+1] == ' ' {
			continue
		}
		sum := sha256.Sum256([]byte(strings.ToLower(text[i : i+2])))
		v[int(sum[0])%dim] += 0.1
	}
	return v
}

func cosine(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (sqrt(na) * sqrt(nb))
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 12; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}

type LocalStripeOps struct{}

func NewLocalStripeOps() *LocalStripeOps { return &LocalStripeOps{} }

func (LocalStripeOps) CreateCheckout(_ context.Context, req StripeCheckoutRequest) (StripeCheckoutResponse, error) {
	if strings.TrimSpace(req.ClientEmail) == "" {
		return StripeCheckoutResponse{}, fmt.Errorf("stripe: client email required")
	}
	sum := sha256.Sum256([]byte(req.TenantID + "|" + req.ClientEmail + "|" + req.Plan))
	id := "cs_test_" + hex.EncodeToString(sum[:8])
	return StripeCheckoutResponse{SessionID: id, URL: "https://checkout.stripe.test/" + id}, nil
}

// LocalResendOps records notifications in memory for deterministic tests.
type LocalResendOps struct {
	mu   sync.Mutex
	Sent []ResendRequest
}

func NewLocalResendOps() *LocalResendOps { return &LocalResendOps{} }

func (r *LocalResendOps) SendApprovalNeeded(_ context.Context, req ResendRequest) (ResendResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Sent = append(r.Sent, req)
	sum := sha256.Sum256([]byte(req.TenantID + "|" + req.To + "|" + req.Subject))
	return ResendResponse{ProviderID: "local-resend-" + hex.EncodeToString(sum[:6])}, nil
}

// LocalInferenceOps produces deterministic structured output for local tests.
type LocalInferenceOps struct{}

func NewLocalInferenceOps() *LocalInferenceOps { return &LocalInferenceOps{} }

func (LocalInferenceOps) Infer(_ context.Context, req InferenceRequest) (InferenceResponse, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return InferenceResponse{}, fmt.Errorf("inference: prompt required")
	}
	draft := "Thank you for raising this. We reviewed the correspondence and the verified governing evidence. "
	if len(req.Evidence) > 0 {
		draft += strings.TrimSpace(req.Evidence[0])
	} else {
		draft += "The invoice remains outstanding under the governing agreement."
	}
	return InferenceResponse{
		Subject:     "Re: Invoice " + req.InvoiceRef,
		Body:        draft,
		Explanation: "Drafted from the registered invoice and verified evidence passage.",
		Limitations: "Local reference inferencer; not a live model response.",
	}, nil
}
