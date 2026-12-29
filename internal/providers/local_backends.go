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
// offline development. It simulates folder ancestry under a tenant root. It is
// never reported as live Box integration.
type LocalBoxOps struct {
	mu           sync.Mutex
	files        map[string]BoxVerifyResponse
	fileFolder   map[string]string
	folderParent map[string]string
}

func NewLocalBoxOps() *LocalBoxOps {
	return &LocalBoxOps{
		files:        map[string]BoxVerifyResponse{},
		fileFolder:   map[string]string{},
		folderParent: map[string]string{},
	}
}

func (b *LocalBoxOps) SetFolderParent(folderID, parentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.folderParent[folderID] = parentID
}

func (b *LocalBoxOps) PutFile(fileID, versionID, name, content string) {
	b.PutFileInFolder(fileID, versionID, "", name, content)
}

func (b *LocalBoxOps) PutFileInFolder(fileID, versionID, folderID, name, content string) {
	sum := sha256.Sum256([]byte(content))
	pageTexts := splitPageTexts(content)
	b.mu.Lock()
	defer b.mu.Unlock()
	key := fileID + "@" + versionID
	b.files[key] = BoxVerifyResponse{
		FileID: fileID, VersionID: versionID, Name: name,
		SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(content)),
		Pages: len(pageTexts), PageTexts: pageTexts, Verified: true,
	}
	b.fileFolder[key] = folderID
}

func splitPageTexts(content string) []string {
	raw := strings.Split(content, "\f")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func (b *LocalBoxOps) isDescendantLocked(folderID, rootID string) bool {
	if rootID == "" || folderID == "" {
		return false
	}
	cur := folderID
	for depth := 0; depth < 64 && cur != ""; depth++ {
		if cur == rootID {
			return true
		}
		cur = b.folderParent[cur]
	}
	return false
}

func (b *LocalBoxOps) Verify(_ context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := req.BoxFileID + "@" + req.BoxVersionID
	f, ok := b.files[key]
	if !ok {
		return BoxVerifyResponse{}, fmt.Errorf("%w: local box file not found", ErrBoxMetadataMismatch)
	}
	if !b.isDescendantLocked(b.fileFolder[key], req.TenantRootID) {
		return BoxVerifyResponse{}, fmt.Errorf("%w: local box file outside tenant root", ErrBoxOutsideRoot)
	}
	return f, nil
}

func (b *LocalBoxOps) UploadIndex(_ context.Context, req BoxUploadIndexRequest) (BoxUploadIndexResponse, error) {
	b.mu.Lock()
	allowed := b.isDescendantLocked(req.FolderID, req.TenantRootID)
	b.mu.Unlock()
	if !allowed {
		return BoxUploadIndexResponse{}, fmt.Errorf("%w: local box upload folder outside tenant root", ErrBoxOutsideRoot)
	}
	sum := sha256.Sum256([]byte(req.Content))
	fileID := "boxidx-" + hex.EncodeToString(sum[:6])
	versionID := "v1"
	b.PutFileInFolder(fileID, versionID, req.FolderID, req.Name, req.Content)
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
	if strings.TrimSpace(req.TenantID) == "" {
		return PineconeUpsertResponse{}, fmt.Errorf("pinecone: tenant_id required")
	}
	for _, rec := range req.Records {
		if rec.ID == "" || rec.DocumentID == "" || rec.BoxFileID == "" || rec.BoxVersionID == "" ||
			rec.ContentHash == "" || rec.Page < 1 || strings.TrimSpace(rec.Text) == "" {
			return PineconeUpsertResponse{}, fmt.Errorf("pinecone: record %q missing required provenance metadata", rec.ID)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := req.TenantID + "\x1f" + req.Namespace
	out := make([]VectorRecord, 0, len(req.Records))
	for _, rec := range req.Records {
		if rec.ChunkID == "" {
			rec.ChunkID = rec.ID
		}
		out = append(out, rec)
	}
	p.records[key] = append(p.records[key], out...)
	return PineconeUpsertResponse{Upserted: len(out)}, nil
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
			ID: hit.rec.ID, ChunkID: hit.rec.ChunkID, Score: hit.score, Text: hit.rec.Text,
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
	Sent []ResendMessage
	// CustomerSent records customer-send requests in order.
	CustomerSent []EmailDeliveryRequest
	byID         map[string]EmailDeliveryRequest
	// CustomerStatus, when non-zero, simulates a provider HTTP status
	// for SendCustomerEmail (409 conflict, 400 rejection, 500, ...).
	CustomerStatus int
}

func NewLocalResendOps() *LocalResendOps { return &LocalResendOps{} }

func (r *LocalResendOps) SendApprovalNeeded(_ context.Context, req ResendMessage) (ResendResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Sent = append(r.Sent, req)
	sum := sha256.Sum256([]byte(req.TenantID + "|" + req.To + "|" + req.Subject))
	return ResendResponse{ProviderID: "local-resend-" + hex.EncodeToString(sum[:6])}, nil
}

func (r *LocalResendOps) SendCustomerEmail(_ context.Context, req EmailDeliveryRequest) (EmailDeliveryResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.CustomerSent = append(r.CustomerSent, req)
	if r.byID == nil {
		r.byID = map[string]EmailDeliveryRequest{}
	}
	sum := sha256.Sum256([]byte(req.ActionID + "|" + req.PayloadDigest))
	id := "local-resend-" + hex.EncodeToString(sum[:6])
	sim := r.CustomerStatus
	if sim == 409 {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "resend_idempotency_conflict_409"}, nil
	}
	if sim == 400 || sim == 422 {
		return EmailDeliveryResponse{Outcome: EmailNotApplied, Provider: "resend", Diagnostic: "resend_rejected"}, nil
	}
	if sim >= 500 {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "resend_http_5xx"}, nil
	}
	r.byID[id] = req
	return EmailDeliveryResponse{
		Outcome: EmailApplied, Provider: "resend",
		ProviderMessageID: id, MessageID: req.MessageID,
	}, nil
}

// CustomerSends returns a copy of recorded customer-send requests.
func (r *LocalResendOps) CustomerSends() []EmailDeliveryRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]EmailDeliveryRequest, len(r.CustomerSent))
	copy(out, r.CustomerSent)
	return out
}

func (r *LocalResendOps) RetrieveCustomerEmail(_ context.Context, providerMessageID string) (EmailDeliveryResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if req, ok := r.byID[providerMessageID]; ok {
		return EmailDeliveryResponse{
			Outcome: EmailApplied, Provider: "resend",
			ProviderMessageID: providerMessageID, MessageID: req.MessageID,
			Reconciled: true,
		}, nil
	}
	// The local fake is authoritative over its own in-memory store.
	return EmailDeliveryResponse{Outcome: EmailNotApplied, Provider: "resend", ProviderMessageID: providerMessageID, Diagnostic: "local_not_found"}, nil
}

// LocalInferenceOps produces deterministic structured output for local tests.
type LocalInferenceOps struct{}

func NewLocalInferenceOps() *LocalInferenceOps { return &LocalInferenceOps{} }

func (LocalInferenceOps) Infer(_ context.Context, req InferenceRequest) (InferenceResponse, error) {
	if err := ValidateInferenceRequest(req); err != nil {
		return InferenceResponse{}, err
	}
	draft := "Thank you for raising this. We reviewed the correspondence and the verified governing evidence. "
	if len(req.Evidence) > 0 {
		draft += strings.TrimSpace(req.Evidence[0])
	} else {
		draft += "The invoice remains outstanding under the governing agreement."
	}
	out := InferenceResponse{
		Subject:     "Re: Invoice " + req.InvoiceRef,
		Body:        draft,
		Explanation: "Drafted from the registered invoice and verified evidence passage.",
		Limitations: "Local reference inferencer; not a live model response.",
	}
	if err := ValidateInferenceResponse(out); err != nil {
		return InferenceResponse{}, err
	}
	return out, nil
}
