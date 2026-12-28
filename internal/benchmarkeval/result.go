package benchmarkeval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RunnerVersion identifies the benchmark runner/evaluator build whose
// normalized output shape the result digest commits to.
const RunnerVersion = "benchmark-runner/1"

// RegistryVersion derives from the sorted assertion-kind registry so
// any registry change produces a new version automatically.
func RegistryVersion() string {
	kinds := make([]string, 0, len(KnownKinds))
	for k := range KnownKinds {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	sum := sha256.Sum256([]byte(strings.Join(kinds, "\n")))
	return "assertions-" + hex.EncodeToString(sum[:])[:12]
}

// StableFields is the positive allowlist of snapshot fields included
// in the deterministic result digest. Anything not classified stable
// or volatile fails normalization closed.
var StableFields = map[string]bool{
	"scenario_id":         true,
	"scenario_revision":   true,
	"content_digest":      true,
	"runner_version":      true,
	"registry_version":    true,
	"execution_mode":      true,
	"provider_mode":       true,
	"assertions":          true,
	"bound_conversations": true,
	"evidence":            true,
	"retrieval_ranking":   true,
	"payment_state":       true,
	"collection_state":    true,
	"blocked_reason":      true,
}

// VolatileFields are explicitly excluded from the digest (durations,
// wall-clock timestamps, generated IDs). They remain available in
// evidence logs as operational measurements.
var VolatileFields = map[string]bool{
	"duration_ms":          true,
	"executed_at":          true,
	"created_at":           true,
	"updated_at":           true,
	"run_id":               true,
	"approval_id":          true,
	"proposal_id":          true,
	"evidence_ids":         true,
	"provider_message_ids": true,
	"database_ids":         true,
}

// ClassifyField reports "stable", "volatile", or "unknown" for a
// snapshot field name.
func ClassifyField(name string) string {
	switch {
	case StableFields[name]:
		return "stable"
	case VolatileFields[name]:
		return "volatile"
	default:
		return "unknown"
	}
}

// BuildSnapshot assembles the classification-tagged result snapshot
// for one benchmark execution from its observed outcome. Volatile
// caller-supplied fields are recorded for transparency but excluded
// from the digest.
func BuildSnapshot(scenarioID string, revision int, contentDigest string, results []Result, obs Observed, volatile map[string]any) map[string]any {
	assertions := make([]any, 0, len(results))
	for _, r := range results {
		assertions = append(assertions, map[string]any{"kind": r.Kind, "passed": r.Passed})
	}
	// bound_conversations is a set: membership is meaningful, order
	// is not. Go sort here is the canonicalization authority;
	// NormalizeSnapshot rejects duplicates fail-closed.
	bound := append([]string(nil), obs.BoundConversations...)
	sort.Strings(bound)
	evidence := make([]any, 0, len(obs.ProposalEvidence))
	ranking := make([]any, 0, len(obs.ProposalEvidence))
	for _, ref := range obs.ProposalEvidence {
		evidence = append(evidence, map[string]any{
			"document_id": ref.DocumentID, "box_file_id": ref.BoxFileID,
			"box_version_id": ref.BoxVersionID, "content_hash": ref.ContentHash,
			"page": ref.Page, "section": ref.Section,
		})
		ranking = append(ranking, fmt.Sprintf("%s/p%d/%s", ref.DocumentID, ref.Page, ref.Section))
	}
	snapshot := map[string]any{
		"scenario_id":         scenarioID,
		"scenario_revision":   revision,
		"content_digest":      contentDigest,
		"runner_version":      RunnerVersion,
		"registry_version":    RegistryVersion(),
		"execution_mode":      "deterministic-local",
		"provider_mode":       "local-fakes",
		"assertions":          assertions,
		"bound_conversations": bound,
		"evidence":            evidence,
		"retrieval_ranking":   ranking,
		"payment_state":       obs.PaymentState,
		"collection_state":    obs.CollectionState,
		"blocked_reason":      obs.BlockedReason,
	}
	for k, v := range volatile {
		snapshot[k] = v
	}
	return snapshot
}

// NormalizeSnapshot validates field classification and returns the
// deterministic result digest over stable fields only. Unclassified
// fields fail closed; volatile fields never affect the digest.
func NormalizeSnapshot(snapshot map[string]any) (string, error) {
	filtered := make(map[string]any, len(snapshot))
	var unclassified []string
	for k, v := range snapshot {
		switch ClassifyField(k) {
		case "stable":
			filtered[k] = v
		case "volatile":
			// excluded by construction
		default:
			unclassified = append(unclassified, k)
		}
	}
	if len(unclassified) > 0 {
		sort.Strings(unclassified)
		return "", fmt.Errorf("benchmarkeval: unclassified snapshot fields %v must be explicitly classified stable or volatile", unclassified)
	}
	if rawBound, ok := filtered["bound_conversations"]; ok {
		if bound, ok := rawBound.([]string); ok {
			seen := make(map[string]bool, len(bound))
			for _, id := range bound {
				if seen[id] {
					return "", fmt.Errorf("benchmarkeval: duplicate bound conversation %q; bound_conversations is a set and duplicates are not canonical", id)
				}
				seen[id] = true
			}
		} else if boundAny, ok := rawBound.([]any); ok {
			seen := make(map[string]bool, len(boundAny))
			for _, v := range boundAny {
				id, _ := v.(string)
				if seen[id] {
					return "", fmt.Errorf("benchmarkeval: duplicate bound conversation %q; bound_conversations is a set and duplicates are not canonical", id)
				}
				seen[id] = true
			}
		}
	}
	raw, err := json.Marshal(filtered)
	if err != nil {
		return "", fmt.Errorf("benchmarkeval: marshal normalized result: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
