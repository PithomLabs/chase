package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/runtime/fx"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

type recordingExecDB struct {
	execs int
}

func (d *recordingExecDB) Query(context.Context, string, ...any) (store.Rows, error) {
	return nil, nil
}
func (d *recordingExecDB) QueryRow(context.Context, string, ...any) store.Row { return nil }
func (d *recordingExecDB) Exec(context.Context, string, ...any) (int64, error) {
	d.execs++
	return 1, nil
}

func newEvidenceServiceForTest(t *testing.T) (*Service, map[string]domain.Document) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := security.NewCoreTokenIssuer(priv, "test-core")
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := security.NewCoreTokenVerifier(map[string]ed25519.PublicKey{"test-core": pub})
	if err != nil {
		t.Fatal(err)
	}
	box := providers.NewLocalBoxOps()
	docs := map[string]domain.Document{}
	for _, d := range evidence.DemoDocuments() {
		box.PutFileInFolder(d.BoxFileID, d.BoxVersionID, d.BoxFolderID, d.Title, d.Text())
		docs[d.ID] = domain.Document{
			ID: d.ID, TenantID: "tenant-a", ClientID: "client-1",
			Relationship: d.Relationship, BoxFolderID: d.BoxFolderID,
			BoxFileID: d.BoxFileID, BoxVersionID: d.BoxVersionID,
			ContentHash: d.ContentHash(), Verified: true, PageCount: len(d.Pages),
		}
	}
	providerSrv := httptest.NewServer((&providers.ProviderServer{
		Tokens: verifier, Replay: providers.AllowAllReplay{}, Box: box, Pinecone: providers.NewLocalPineconeOps(),
	}).Handler())
	t.Cleanup(providerSrv.Close)
	conn, err := fx.NewConn(&http.Client{Timeout: 5 * time.Second}, providerSrv.URL, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	client := providers.NewProviderClient(conn,
		func(ctx context.Context, tenant, operation string) (string, error) {
			return issuer.Sign(security.CoreTokenClaims{
				Audience: providers.ProviderAudience, Subject: security.ComponentProvider,
				Tenant: tenant, Operations: []string{operation},
				ExpiresAt: time.Now().Add(time.Minute).Unix(),
			})
		})
	return &Service{Providers: client, GmailSendEnabled: true}, docs
}

func TestVerifyEvidenceRejectsTampering(t *testing.T) {
	svc, docs := newEvidenceServiceForTest(t)
	ctx := context.Background()
	db := &recordingExecDB{}
	sow := evidence.DemoDocuments()[0]
	page := sow.Pages[1]
	genuine := providers.PineconeCandidate{
		ID: "c1", ChunkID: "c1", Score: 0.9, Text: page,
		DocumentID: sow.ID, BoxFileID: sow.BoxFileID, BoxVersionID: sow.BoxVersionID,
		ContentHash: sow.ContentHash(), Page: 2, Section: "3. PAYMENT TERMS",
	}
	ref, ok, err := svc.verifyCandidate(ctx, db, "tenant-a", "box-folder-acme", docs, genuine)
	if err != nil || !ok || !strings.HasPrefix(ref.ID, "ev_") || !ref.Verified {
		t.Fatalf("genuine candidate rejected: ref=%+v ok=%v err=%v", ref, ok, err)
	}
	cases := []struct {
		name string
		mut  func(*providers.PineconeCandidate, map[string]domain.Document)
	}{
		{"fabricated passage", func(c *providers.PineconeCandidate, _ map[string]domain.Document) {
			c.Text = "Clause that does not exist in the document."
		}},
		{"wrong page", func(c *providers.PineconeCandidate, _ map[string]domain.Document) { c.Page = 1 }},
		{"wrong section", func(c *providers.PineconeCandidate, _ map[string]domain.Document) { c.Section = "99. Not a section" }},
		{"wrong content hash", func(c *providers.PineconeCandidate, _ map[string]domain.Document) { c.ContentHash = "deadbeef" }},
		{"wrong Box version", func(c *providers.PineconeCandidate, _ map[string]domain.Document) { c.BoxVersionID = "box-ver-wrong" }},
		{"unknown document", func(c *providers.PineconeCandidate, _ map[string]domain.Document) { c.DocumentID = "doc-unknown" }},
		{"cross-tenant document", func(c *providers.PineconeCandidate, m map[string]domain.Document) {
			d := m[sow.ID]
			d.TenantID = "tenant-b"
			m[sow.ID] = d
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cand := genuine
			dmap := make(map[string]domain.Document, len(docs))
			for k, v := range docs {
				dmap[k] = v
			}
			tc.mut(&cand, dmap)
			if _, ok, err := svc.verifyCandidate(ctx, db, "tenant-a", "box-folder-acme", dmap, cand); err != nil || ok {
				t.Fatalf("tampered candidate accepted: ok=%v err=%v", ok, err)
			}
		})
	}
}

func TestVerifyEvidenceRequiresTenantRoot(t *testing.T) {
	svc, docs := newEvidenceServiceForTest(t)
	ctx := context.Background()
	db := &recordingExecDB{}
	sow := evidence.DemoDocuments()[0]
	cand := providers.PineconeCandidate{
		ID: "c1", ChunkID: "c1", Text: sow.Pages[1],
		DocumentID: sow.ID, BoxFileID: sow.BoxFileID, BoxVersionID: sow.BoxVersionID,
		ContentHash: sow.ContentHash(), Page: 2, Section: "3. PAYMENT TERMS",
	}
	if _, ok, err := svc.verifyCandidate(ctx, db, "tenant-a", "", docs, cand); err != nil || ok {
		t.Fatalf("candidate without tenant root accepted: ok=%v err=%v", ok, err)
	}
}
