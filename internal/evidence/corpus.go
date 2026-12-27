package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/pithomlabs/chase/internal/providers"
)

// DemoDocument is one synthetic Acme Studio source document.
type DemoDocument struct {
	ID           string
	Title        string
	Relationship string
	BoxFolderID  string
	BoxFileID    string
	BoxVersionID string
	Pages        []string
}

func (d DemoDocument) Text() string { return strings.Join(d.Pages, "\n\f\n") }

func (d DemoDocument) ContentHash() string {
	sum := sha256.Sum256([]byte(d.Text()))
	return hex.EncodeToString(sum[:])
}

// DemoDocuments returns the four text-native synthetic PDFs used by the
// January 1 golden scenario. They are intentionally synthetic domain fixtures.
func DemoDocuments() []DemoDocument {
	return []DemoDocument{
		{
			ID: "doc-sow", Title: "Acme Studio Governing SOW", Relationship: "governing_sow",
			BoxFolderID: "box-folder-acme", BoxFileID: "box-file-sow", BoxVersionID: "box-ver-sow-1",
			Pages: []string{
				"ACME STUDIO MASTER SERVICES AGREEMENT\nStatement of Work\nThis synthetic demonstration SOW covers design services for Acme Studio.",
				"3. PAYMENT TERMS\nThe governing payment terms are net 15 days from invoice receipt. Client shall identify any disputed invoice in writing. A disputed invoice remains unpaid until the parties resolve the dispute. The agreed rate for senior design is USD 150.00 per hour. Supporting rate card, invoice, and delivery acceptance documents are not separate governing agreements.",
			},
		},
		{
			ID: "doc-rate", Title: "Acme Studio Rate Card", Relationship: "rate_card",
			BoxFolderID: "box-folder-acme", BoxFileID: "box-file-rate", BoxVersionID: "box-ver-rate-1",
			Pages: []string{
				"ACME STUDIO RATE CARD (SUPPORTING DOCUMENT)\nSenior Design: USD 150.00 per hour.\nSupport Design: USD 95.00 per hour.\nThis rate card supports the single governing SOW; it is not an independent governing agreement.",
			},
		},
		{
			ID: "doc-invoice", Title: "Invoice INV-001", Relationship: "invoice",
			BoxFolderID: "box-folder-acme", BoxFileID: "box-file-invoice", BoxVersionID: "box-ver-invoice-1",
			Pages: []string{
				"INVOICE INV-001\nClient: Acme Studio\nService: 40 hours senior design at USD 150.00 per hour.\nAmount: USD 6,000.00\nDue date: 2026-12-20",
			},
		},
		{
			ID: "doc-delivery", Title: "Delivery Acceptance", Relationship: "delivery_acceptance",
			BoxFolderID: "box-folder-acme", BoxFileID: "box-file-delivery", BoxVersionID: "box-ver-delivery-1",
			Pages: []string{
				"DELIVERY ACCEPTANCE\nAcme Studio accepts the 40 hours of senior design delivered in December 2026.",
			},
		},
	}
}

// DemoChunks deterministically splits SOW pages into page/section-aware chunks.
func DemoChunks(doc DemoDocument) []providers.VectorRecord {
	var out []providers.VectorRecord
	hash := doc.ContentHash()
	for pageIdx, page := range doc.Pages {
		section := sectionName(page)
		text := strings.TrimSpace(page)
		if text == "" {
			continue
		}
		out = append(out, providers.VectorRecord{
			ID:           fmt.Sprintf("%s-p%d-c0", doc.ID, pageIdx+1),
			ChunkID:      fmt.Sprintf("%s:p%d:c0", doc.ID, pageIdx+1),
			Text:         text,
			DocumentID:   doc.ID,
			BoxFileID:    doc.BoxFileID,
			BoxVersionID: doc.BoxVersionID,
			ContentHash:  hash,
			Page:         pageIdx + 1,
			Section:      section,
			ChunkIndex:   0,
		})
	}
	return out
}

func sectionName(page string) string {
	lines := strings.Split(strings.TrimSpace(page), "\n")
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		if len(l) <= 80 {
			return l
		}
		return ""
	}
	return ""
}

// DemoMessages returns a small, coherent synthetic Gmail correspondence
// fixture across four threads. Live corpus seeding uses real Gmail delivery.
type DemoMessage struct {
	ID         string
	ThreadID   string
	From       string
	To         string
	Subject    string
	Snippet    string
	Body       string
	ReceivedAt string
}

func DemoMessages() []DemoMessage {
	return []DemoMessage{
		{ID: "msg-001", ThreadID: "thread-001", From: "billing@acme.test", To: "owner@acme-demo.test",
			Subject: "Question about invoice INV-001", Snippet: "We have a question about the design invoice.",
			Body:       "Hi, we received invoice INV-001 for 40 hours of design. We want to confirm the rate before paying.",
			ReceivedAt: "2026-12-18T10:00:00Z"},
		{ID: "msg-002", ThreadID: "thread-001", From: "owner@acme-demo.test", To: "billing@acme.test",
			Subject: "Re: Question about invoice INV-001", Snippet: "The agreed senior design rate is in the signed SOW.",
			Body:       "The governing SOW and rate card are in your Box folder. The senior design rate is USD 150 per hour.",
			ReceivedAt: "2026-12-18T11:20:00Z"},
		{ID: "msg-003", ThreadID: "thread-001", From: "billing@acme.test", To: "owner@acme-demo.test",
			Subject: "Re: Question about invoice INV-001", Snippet: "We dispute the number of hours.",
			Body:       "We dispute the hours: we thought the delivery was 30 hours, not 40 hours. Please send the delivery acceptance and SOW clause.",
			ReceivedAt: "2026-12-19T09:10:00Z"},
		{ID: "msg-004", ThreadID: "thread-001", From: "billing@acme.test", To: "owner@acme-demo.test",
			Subject: "Re: Question about invoice INV-001", Snippet: "We also have a separate question about the new logo.",
			Body:       "Separately, could you send a quote for a new logo for our spring campaign?",
			ReceivedAt: "2026-12-19T09:15:00Z"},
		{ID: "msg-005", ThreadID: "thread-002", From: "accounting@acme.test", To: "owner@acme-demo.test",
			Subject: "Wire confirmation", Snippet: "A payment was sent for another invoice.",
			Body:       "Our accounting team sent a wire for PO-2025-44. Please do not confuse it with INV-001.",
			ReceivedAt: "2026-12-19T12:00:00Z"},
		{ID: "msg-006", ThreadID: "thread-003", From: "billing@acme.test", To: "owner@acme-demo.test",
			Subject: "Re: Delivery accepted", Snippet: "Acme Studio accepted the December design delivery.",
			Body:       "Acme Studio accepted the December design delivery on December 16. We are still reviewing the invoice hours.",
			ReceivedAt: "2026-12-20T08:30:00Z"},
	}
}
