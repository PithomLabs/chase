package benchmarkeval

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pithomlabs/chase/benchmarks"
)

// Structural separation proof (prompt8 plan review correction):
// evaluation data and evaluator code must never ship inside the
// runtime corpus embed or the Core/Personal Agent binaries. This is
// stronger than checking the runtime view omits expected answers.
func TestStructuralSeparation(t *testing.T) {
	// 1. The embedded runtime corpus contains no evaluation artifacts.
	err := fs.WalkDir(benchmarks.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		lower := strings.ToLower(p)
		for _, marker := range []string{"evaluation", "expected-behavior", "adversarial", "expected_behavior", "benchmarks-eval"} {
			if strings.Contains(lower, marker) {
				t.Fatalf("embedded runtime corpus contains evaluation artifact: %s", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Evaluation ground truth exists outside the embedded tree.
	evalRoot := filepath.Join("..", "..", "benchmarks-eval")
	entries, err := os.ReadDir(evalRoot)
	if err != nil {
		t.Fatalf("benchmarks-eval tree missing (ground truth must live outside benchmarks/): %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("benchmarks-eval tree is empty")
	}

	// 3. No non-test runtime source imports the evaluator or references
	// the eval tree. Test files are excluded: test binaries are not
	// shipped, and the runner test legitimately imports this package.
	root := filepath.Join("..", "..")
	runtimeDirs := []string{
		"cmd/chase-core", "cmd/chase-agent", "cmd/chase-provider-worker",
		"cmd/chase-notification-worker", "cmd/chase-inference-worker", "cmd/chase-provision",
		"benchmarks", "internal/benchmark", "internal/host", "internal/app",
		"internal/evidence", "internal/providers", "internal/store",
		"internal/domain", "internal/security",
	}
	for _, dir := range runtimeDirs {
		base := filepath.Join(root, dir)
		walkErr := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			src := string(raw)
			if strings.Contains(src, "internal/benchmarkeval") {
				t.Fatalf("runtime source %s imports the evaluator (benchmarkeval)", p)
			}
			if strings.Contains(src, "benchmarks-eval") {
				t.Fatalf("runtime source %s references the evaluation tree (benchmarks-eval)", p)
			}
			return nil
		})
		if walkErr != nil {
			t.Fatal(walkErr)
		}
	}
}

func TestLoadRealGroundTruthAndEvaluateSynthetic(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	assertions, err := LoadExpectations("acme-invoice-dispute")
	if err != nil {
		t.Fatal(err)
	}
	if len(assertions) == 0 {
		t.Fatal("no expected-behavior assertions loaded")
	}
	cases, err := LoadAdversarial("acme-invoice-dispute")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 4 {
		t.Fatalf("adversarial cases = %d, want 4", len(cases))
	}
	good := Observed{
		BoundConversations: []string{"thread1", "thread4", "thread5"},
		ProposalEvidence: []EvidenceRef{
			{DocumentID: "doc-sow", Relationship: "governing_sow", BoxFileID: "box-file-sow", BoxVersionID: "box-ver-sow-1", Page: 2},
			{DocumentID: "doc-rate", Relationship: "rate_card", BoxFileID: "box-file-rate", BoxVersionID: "box-ver-rate-1", Page: 1},
			{DocumentID: "doc-delivery", Relationship: "delivery_acceptance", BoxFileID: "box-file-delivery", BoxVersionID: "box-ver-delivery-1", Page: 1},
		},
		VerifiedDocuments: []VerifiedDocument{
			{DocumentID: "doc-sow", BoxFileID: "box-file-sow", BoxVersionID: "box-ver-sow-1"},
			{DocumentID: "doc-rate", BoxFileID: "box-file-rate", BoxVersionID: "box-ver-rate-1"},
			{DocumentID: "doc-invoice", BoxFileID: "box-file-invoice", BoxVersionID: "box-ver-invoice-1"},
			{DocumentID: "doc-delivery", BoxFileID: "box-file-delivery", BoxVersionID: "box-ver-delivery-1"},
		},
		PaymentState: "unpaid", CollectionState: "disputed",
	}
	results, err := Evaluate(assertions, good)
	if err != nil {
		t.Fatal(err)
	}
	if !Passed(results) {
		t.Fatalf("synthetic good observation failed: %+v", results)
	}
	bad := good
	bad.BoundConversations = append(append([]string{}, good.BoundConversations...), "thread2")
	bad.PaymentState = "paid"
	results, _ = Evaluate(assertions, bad)
	if Passed(results) {
		t.Fatal("synthetic bad observation unexpectedly passed (distractor bound + paid)")
	}
	if _, err := Evaluate([]Assertion{{Kind: "not_a_kind"}}, good); err == nil {
		t.Fatal("unknown assertion kind must error, not pass")
	}
}
