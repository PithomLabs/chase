package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/pithomlabs/chase/internal/benchmark"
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

// DemoDocuments returns the reference scenario's documents as
// text-native synthetic PDFs used by the January 1 golden scenario.
// Canonical source: benchmarks/scenarios/acme-invoice-dispute/documents/.
func DemoDocuments() []DemoDocument {
	return DocumentsFromScenario(mustReferenceScenario())
}

// DocumentsFromScenario converts a loaded scenario's runtime documents
// to DemoDocument fixtures in canonical relationship order
// (governing_sow, rate_card, invoice, delivery_acceptance, others by ID).
func DocumentsFromScenario(s *benchmark.Scenario) []DemoDocument {
	docs := make([]DemoDocument, 0, len(s.Documents))
	for _, d := range s.Documents {
		docs = append(docs, DemoDocument{
			ID: d.ID, Title: d.Title, Relationship: d.Relationship,
			BoxFolderID: d.BoxFolderID, BoxFileID: d.BoxFileID,
			BoxVersionID: d.BoxVersionID, Pages: d.Pages,
		})
	}
	rank := func(rel string) int {
		switch rel {
		case "governing_sow":
			return 0
		case "rate_card":
			return 1
		case "invoice":
			return 2
		case "delivery_acceptance":
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(docs, func(i, j int) bool {
		if rank(docs[i].Relationship) != rank(docs[j].Relationship) {
			return rank(docs[i].Relationship) < rank(docs[j].Relationship)
		}
		return docs[i].ID < docs[j].ID
	})
	return docs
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

// mustReferenceScenario loads the canonical embedded reference scenario.
// Embedded content is verified by internal/benchmark tests; a load
// failure here is a build-time defect, so it fails fast and loudly.
func mustReferenceScenario() *benchmark.Scenario {
	s, err := benchmark.LoadEmbedded(benchmark.ReferenceScenarioID)
	if err != nil {
		panic(fmt.Sprintf("evidence: load reference scenario: %v", err))
	}
	return s
}
