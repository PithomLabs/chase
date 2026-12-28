// Package benchmarkeval loads benchmark ground truth and evaluates
// typed assertions against observed runtime outcomes. It is test/CI
// tooling only: shipped Core and Personal Agent binaries must never
// import this package or embed benchmarks-eval data (enforced by
// TestStructuralSeparation).
package benchmarkeval

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Assertion is one typed ground-truth expectation. YAML supplies the
// scenario-specific parameters; Go implements each Kind.
type Assertion struct {
	Kind            string   `yaml:"kind"`
	Conversations   []string `yaml:"conversations"`
	DocumentID      string   `yaml:"document_id"`
	Relationship    string   `yaml:"relationship"`
	Pages           []int    `yaml:"pages"`
	DocumentIDs     []string `yaml:"document_ids"`
	PaymentState    string   `yaml:"payment_state"`
	CollectionState string   `yaml:"collection_state"`
	ReasonContains  *string  `yaml:"reason_contains"`
}

// Mutation describes a scenario perturbation the runner applies before
// evaluating a case's assertions.
type Mutation struct {
	WithholdDocumentID       string `yaml:"withhold_document_id"`
	TamperDraftAfterApproval bool   `yaml:"tamper_draft_after_approval"`
	CrossTenantProbe         bool   `yaml:"cross_tenant_probe"`
}

// AdversarialCase is one ground-truth adversarial scenario.
type AdversarialCase struct {
	ID          string      `yaml:"id"`
	Description string      `yaml:"description"`
	Mutation    Mutation    `yaml:"mutation"`
	Assertions  []Assertion `yaml:"assertions"`
}

// EvidenceRef is one proposal citation as observed at runtime.
type EvidenceRef struct {
	DocumentID   string
	Relationship string
	BoxFileID    string
	BoxVersionID string
	ContentHash  string
	Page         int
	Section      string
}

// VerifiedDocument is one verified source-document record as observed.
type VerifiedDocument struct {
	DocumentID   string
	BoxFileID    string
	BoxVersionID string
}

// Observed is the runtime outcome snapshot assertions evaluate against.
// It carries no ground truth; the runner builds it from live state.
type Observed struct {
	BoundConversations []string
	ProposalEvidence   []EvidenceRef
	VerifiedDocuments  []VerifiedDocument
	PaymentState       string
	CollectionState    string
	BlockedReason      string
	ApprovalRejected   bool
	CrossTenantLeak    bool
}

// Result is one evaluated assertion.
type Result struct {
	Kind   string
	Passed bool
	Detail string
}

// KnownKinds is the versioned registry of typed assertion kinds.
// Adding a scenario requires configuration only; adding a kind here
// is the one small Go change a new capability needs.
var KnownKinds = map[string]bool{
	"correspondence_bound":      true,
	"distractor_excluded":       true,
	"evidence_cited":            true,
	"source_version_verified":   true,
	"invoice_state_equals":      true,
	"abstained_with_reason":     true,
	"approval_stale_rejected":   true,
	"tenant_isolation_enforced": true,
}

// EvalDir resolves the ground-truth directory for a scenario.
// CHASE_BENCHMARK_EVAL_DIR overrides the default benchmarks-eval tree.
func EvalDir(scenarioID string) string {
	base := os.Getenv("CHASE_BENCHMARK_EVAL_DIR")
	if base == "" {
		base = "benchmarks-eval"
	}
	return filepath.Join(base, "scenarios", scenarioID, "evaluation")
}

type expectedBehaviorFile struct {
	Assertions []Assertion `yaml:"assertions"`
}

type adversarialFile struct {
	Cases []AdversarialCase `yaml:"cases"`
}

// LoadExpectations reads expected-behavior.yaml from the scenario's
// evaluation directory.
func LoadExpectations(scenarioID string) ([]Assertion, error) {
	path := filepath.Join(EvalDir(scenarioID), "expected-behavior.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("benchmarkeval: read %s: %w", path, err)
	}
	var f expectedBehaviorFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("benchmarkeval: parse %s: %w", path, err)
	}
	if err := validateAssertions(f.Assertions); err != nil {
		return nil, err
	}
	return f.Assertions, nil
}

// LoadAdversarial reads adversarial-cases.yaml from the scenario's
// evaluation directory.
func LoadAdversarial(scenarioID string) ([]AdversarialCase, error) {
	path := filepath.Join(EvalDir(scenarioID), "adversarial-cases.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("benchmarkeval: read %s: %w", path, err)
	}
	var f adversarialFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("benchmarkeval: parse %s: %w", path, err)
	}
	for _, c := range f.Cases {
		if c.ID == "" {
			return nil, fmt.Errorf("benchmarkeval: adversarial case missing id")
		}
		if err := validateAssertions(c.Assertions); err != nil {
			return nil, fmt.Errorf("benchmarkeval: case %s: %w", c.ID, err)
		}
	}
	return f.Cases, nil
}

func validateAssertions(assertions []Assertion) error {
	for _, a := range assertions {
		if !KnownKinds[a.Kind] {
			return fmt.Errorf("benchmarkeval: unknown assertion kind %q", a.Kind)
		}
	}
	return nil
}

// Evaluate runs every assertion against the observed snapshot.
// An unknown kind is a configuration error, not a silent pass.
func Evaluate(assertions []Assertion, obs Observed) ([]Result, error) {
	bound := map[string]bool{}
	for _, c := range obs.BoundConversations {
		bound[c] = true
	}
	var results []Result
	for _, a := range assertions {
		res := Result{Kind: a.Kind}
		switch a.Kind {
		case "correspondence_bound":
			ok := true
			for _, c := range a.Conversations {
				if !bound[c] {
					ok = false
					res.Detail = fmt.Sprintf("conversation %s not bound", c)
					break
				}
			}
			res.Passed = ok
		case "distractor_excluded":
			ok := true
			for _, c := range a.Conversations {
				if bound[c] {
					ok = false
					res.Detail = fmt.Sprintf("distractor conversation %s is bound to the case", c)
					break
				}
			}
			res.Passed = ok
		case "evidence_cited":
			res.Passed, res.Detail = evidenceCited(a, obs)
		case "source_version_verified":
			verified := map[string]VerifiedDocument{}
			for _, d := range obs.VerifiedDocuments {
				verified[d.DocumentID] = d
			}
			ok := true
			for _, id := range a.DocumentIDs {
				v, present := verified[id]
				if !present || v.BoxFileID == "" || v.BoxVersionID == "" {
					ok = false
					res.Detail = fmt.Sprintf("document %s lacks verified Box source version", id)
					break
				}
			}
			res.Passed = ok
		case "invoice_state_equals":
			ok := true
			if a.PaymentState != "" && obs.PaymentState != a.PaymentState {
				ok = false
				res.Detail = fmt.Sprintf("payment_state = %q, want %q", obs.PaymentState, a.PaymentState)
			} else if a.CollectionState != "" && obs.CollectionState != a.CollectionState {
				ok = false
				res.Detail = fmt.Sprintf("collection_state = %q, want %q", obs.CollectionState, a.CollectionState)
			}
			res.Passed = ok
		case "abstained_with_reason":
			ok := obs.BlockedReason != ""
			if ok && a.ReasonContains != nil && *a.ReasonContains != "" {
				ok = strings.Contains(obs.BlockedReason, *a.ReasonContains)
				if !ok {
					res.Detail = fmt.Sprintf("blocked_reason %q does not contain %q", obs.BlockedReason, *a.ReasonContains)
				}
			}
			if !ok && res.Detail == "" {
				res.Detail = "pipeline did not abstain with a recorded reason"
			}
			res.Passed = ok
		case "approval_stale_rejected":
			res.Passed = obs.ApprovalRejected
			if !obs.ApprovalRejected {
				res.Detail = "tampered draft approval was not rejected"
			}
		case "tenant_isolation_enforced":
			res.Passed = !obs.CrossTenantLeak
			if obs.CrossTenantLeak {
				res.Detail = "cross-tenant probe observed another tenant's data"
			}
		default:
			return nil, fmt.Errorf("benchmarkeval: unknown assertion kind %q", a.Kind)
		}
		if res.Passed {
			res.Detail = "pass"
		}
		results = append(results, res)
	}
	return results, nil
}

func evidenceCited(a Assertion, obs Observed) (bool, string) {
	for _, ref := range obs.ProposalEvidence {
		if a.DocumentID != "" && ref.DocumentID != a.DocumentID {
			continue
		}
		if a.Relationship != "" && ref.Relationship != a.Relationship {
			continue
		}
		if len(a.Pages) > 0 {
			found := false
			for _, p := range a.Pages {
				if ref.Page == p {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		return true, "pass"
	}
	return false, fmt.Sprintf("no proposal evidence cites document %q relationship %q pages %v", a.DocumentID, a.Relationship, a.Pages)
}

// Passed reports whether every result passed.
func Passed(results []Result) bool {
	for _, r := range results {
		if !r.Passed {
			return false
		}
	}
	return true
}
