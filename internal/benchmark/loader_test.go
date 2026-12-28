package benchmark

import (
	"os"

	"gopkg.in/yaml.v3"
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
		filepath.Join("..", "..", "benchmarks", "scenarios", "inv900-missing-governing"),
		filepath.Join("..", "..", "benchmarks", "templates", "minimal-scenario"),
		filepath.Join("testdata", "minimal"),
	}
	for _, root := range roots {
		hash, err := ComputeLock(os.DirFS(filepath.Dir(root)), filepath.Base(root))
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			ID       string `yaml:"id"`
			Revision int    `yaml:"revision"`
		}
		rawMeta, err := os.ReadFile(filepath.Join(root, "scenario.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(rawMeta, &meta); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "corpus.lock"), []byte(FormatLock(meta.ID, meta.Revision, hash)), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s corpus.lock %s rev=%d digest=%s", root, meta.ID, meta.Revision, hash)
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

func copyMinimalScenario(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := filepath.Glob(filepath.Join("testdata", "minimal", "**", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	_ = entries
	srcRoot := "testdata/minimal"
	err = filepath.Walk(srcRoot, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(srcRoot, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestScenarioRevisionIntegrity(t *testing.T) {
	// Same revision, changed contents -> lock mismatch (fail closed).
	dir := copyMinimalScenario(t)
	corpus := filepath.Join(dir, "correspondence", "msg-001.md")
	raw, err := os.ReadFile(corpus)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corpus, append(raw, []byte("tampered\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(os.DirFS(filepath.Dir(dir)), filepath.Base(dir)); err == nil {
		t.Fatal("changed contents under same revision must be rejected")
	}

	// New revision with changed contents + regenerated lock -> loads
	// with the new identity; repeated loads are identical.
	dir2 := copyMinimalScenario(t)
	scenarioPath := filepath.Join(dir2, "scenario.yaml")
	sraw, err := os.ReadFile(scenarioPath)
	if err != nil {
		t.Fatal(err)
	}
	sraw = []byte(strings.Replace(string(sraw), "revision: 1", "revision: 2", 1))
	if err := os.WriteFile(scenarioPath, sraw, 0o644); err != nil {
		t.Fatal(err)
	}
	digest, err := ComputeLock(os.DirFS(filepath.Dir(dir2)), filepath.Base(dir2))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "corpus.lock"), []byte(FormatLock("minimal-scenario", 2, digest)), 0o644); err != nil {
		t.Fatal(err)
	}
	s1, err := Load(os.DirFS(filepath.Dir(dir2)), filepath.Base(dir2))
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Load(os.DirFS(filepath.Dir(dir2)), filepath.Base(dir2))
	if err != nil {
		t.Fatal(err)
	}
	if s1.ID != "minimal-scenario" || s1.Revision != 2 || s1.LockHash != digest || s2.LockHash != s1.LockHash {
		t.Fatalf("identity unstable: %+v vs %+v", s1, s2)
	}

	// Corrupted lock fails closed.
	if err := os.WriteFile(filepath.Join(dir2, "corpus.lock"), []byte("not: [valid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(os.DirFS(filepath.Dir(dir2)), filepath.Base(dir2)); err == nil {
		t.Fatal("corrupted lock must fail closed")
	}
	// Missing lock fails closed.
	if err := os.Remove(filepath.Join(dir2, "corpus.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(os.DirFS(filepath.Dir(dir2)), filepath.Base(dir2)); err == nil {
		t.Fatal("missing lock must fail closed")
	}
}
