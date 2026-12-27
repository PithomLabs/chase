package evidence

import (
	"strings"
	"testing"
)

func TestBuildAndExtractTextNativePDF(t *testing.T) {
	pages := []string{"First page line one\nFirst page line two", "Second page with clause 3.2"}
	raw := BuildPDF("demo", pages)
	got, err := ExtractPages(raw)
	if err != nil {
		t.Fatalf("ExtractPages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("pages = %d, want 2", len(got))
	}
	for i, want := range pages {
		if strings.TrimSpace(got[i]) != want {
			t.Fatalf("page %d = %q, want %q", i+1, got[i], want)
		}
	}
	if _, err := ExtractPages([]byte("not a pdf")); err == nil {
		t.Fatal("non-PDF accepted")
	}
}

func TestDemoCorpusStableAndPageAware(t *testing.T) {
	docs := DemoDocuments()
	if len(docs) != 4 {
		t.Fatalf("demo documents = %d, want 4", len(docs))
	}
	for _, d := range docs {
		if d.ContentHash() == "" || d.BoxFileID == "" || d.BoxVersionID == "" {
			t.Fatalf("incomplete demo doc: %+v", d)
		}
		chunks := DemoChunks(d)
		if len(chunks) == 0 {
			t.Fatalf("%s produced no chunks", d.ID)
		}
		for i, c := range chunks {
			if c.ContentHash != d.ContentHash() || c.Page < 1 || c.DocumentID != d.ID || c.BoxFileID != d.BoxFileID {
				t.Fatalf("%s chunk %d missing metadata: %+v", d.ID, i, c)
			}
		}
	}
}
