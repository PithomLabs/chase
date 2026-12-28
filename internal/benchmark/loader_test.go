package benchmark

import (
	"os"

	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEmbeddedAcmeExactContent(t *testing.T) {
	s, err := LoadEmbedded("acme-invoice-dispute")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 14 {
		t.Fatalf("messages = %d, want 14", len(s.Messages))
	}
	if len(s.Conversations) != 5 {
		t.Fatalf("conversations = %d, want 5", len(s.Conversations))
	}
	if len(s.Documents) != 4 {
		t.Fatalf("documents = %d, want 4", len(s.Documents))
	}
	first := s.Messages[0]
	if first.ID != "msg-001" || first.Subject != "Question about invoice INV-001" ||
		first.From != "billing@acme.test" || first.To != "owner@acme-demo.test" {
		t.Fatalf("msg-001 = %+v", first)
	}
	if !strings.Contains(first.Body, "40 hours of design work") {
		t.Fatalf("msg-001 body = %q", first.Body)
	}
	last := s.Messages[13]
	if last.ID != "msg-014" || last.ConversationID != "thread5" || !strings.Contains(last.Body, "payment claim is for INV-001") {
		t.Fatalf("msg-014 = %+v", last)
	}
	byID := map[string]RuntimeDocument{}
	for _, d := range s.Documents {
		byID[d.ID] = d
	}
	sow := byID["doc-sow"]
	if sow.BoxFileID != "box-file-sow" || sow.BoxVersionID != "box-ver-sow-1" || len(sow.Pages) != 2 {
		t.Fatalf("doc-sow = %+v", sow)
	}
	if !strings.Contains(sow.Pages[1], "USD 150.00 per hour") || !strings.Contains(sow.Pages[1], "net 15 days") {
		t.Fatalf("doc-sow page 2 = %q", sow.Pages[1])
	}
	if s.LockHash == "" || len(s.LockHash) != 64 {
		t.Fatalf("lock hash = %q", s.LockHash)
	}
	// Runtime view must carry no evaluation data.
	for _, m := range s.Messages {
		if strings.Contains(m.Body, "distractor") && m.ConversationID != "thread2" {
			t.Fatalf("unexpected body leak in %s", m.ID)
		}
	}
}

// TestWriteScenarioLocks regenerates corpus.lock files when
// UPDATE_BENCHMARK_LOCK=1 (run after intentional corpus edits).
func TestWriteScenarioLocks(t *testing.T) {
	if os.Getenv("UPDATE_BENCHMARK_LOCK") == "" {
		t.Skip("set UPDATE_BENCHMARK_LOCK=1 to regenerate corpus.lock files")
	}
	roots := []string{
		filepath.Join("..", "..", "benchmarks", "scenarios", "acme-invoice-dispute"),
		filepath.Join("..", "..", "benchmarks", "templates", "minimal-scenario"),
		filepath.Join("testdata", "minimal"),
	}
	for _, root := range roots {
		hash, err := ComputeLock(os.DirFS(filepath.Dir(root)), filepath.Base(root))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "corpus.lock"), []byte(hash+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s corpus.lock %s", root, hash)
	}
}

func TestLoadMinimalTestdataScenario(t *testing.T) {
	s, err := Load(os.DirFS("testdata"), "minimal")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "minimal-scenario" || len(s.Messages) != 2 || len(s.Conversations) != 2 || len(s.Documents) != 1 {
		t.Fatalf("minimal scenario = %+v messages=%d docs=%d", s, len(s.Messages), len(s.Documents))
	}
	if s.Case.InvoiceNumber != "INV-900" {
		t.Fatalf("minimal invoice = %q, want INV-900 (generality proof)", s.Case.InvoiceNumber)
	}
}
