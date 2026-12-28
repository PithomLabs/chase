package benchmarkeval

import "testing"

func sampleSnapshot() map[string]any {
	obs := Observed{
		BoundConversations: []string{"thread1"},
		ProposalEvidence: []EvidenceRef{
			{DocumentID: "doc-sow", Relationship: "governing_sow", BoxFileID: "box-file-sow", BoxVersionID: "box-ver-sow-1", ContentHash: "abc", Page: 2, Section: "3. PAYMENT TERMS"},
		},
		PaymentState: "unpaid", CollectionState: "disputed",
	}
	return BuildSnapshot("acme-invoice-dispute", 1, "digest-1",
		[]Result{{Kind: "evidence_cited", Passed: true}}, obs,
		map[string]any{"duration_ms": 42, "run_id": "run-1", "executed_at": "2026-12-28T00:00:00Z"})
}

func TestNormalizeSnapshotClassification(t *testing.T) {
	a := sampleSnapshot()
	d1, err := NormalizeSnapshot(a)
	if err != nil {
		t.Fatal(err)
	}
	// Identical snapshot -> identical digest (repeated verification).
	d1b, err := NormalizeSnapshot(sampleSnapshot())
	if err != nil || d1b != d1 {
		t.Fatalf("identical snapshots diverged: %s vs %s (%v)", d1, d1b, err)
	}
	// Volatile-only changes do not affect the digest.
	b := sampleSnapshot()
	b["duration_ms"] = 99999
	b["run_id"] = "run-2"
	b["executed_at"] = "2999-01-01T00:00:00Z"
	db, err := NormalizeSnapshot(b)
	if err != nil || db != d1 {
		t.Fatalf("volatile change altered digest: %s vs %s (%v)", d1, db, err)
	}
	// Stable change alters the digest (deliberate jitter detection).
	c := sampleSnapshot()
	c["blocked_reason"] = "governing_sow_ambiguous"
	dc, err := NormalizeSnapshot(c)
	if err != nil || dc == d1 {
		t.Fatalf("stable change not detected: %s (%v)", dc, err)
	}
	// Unclassified field fails closed.
	d := sampleSnapshot()
	d["mystery_field"] = "x"
	if _, err := NormalizeSnapshot(d); err == nil {
		t.Fatal("unclassified field must fail normalization")
	}
	// Registry version is stable across calls and kinds-sensitive.
	if RegistryVersion() != RegistryVersion() || RegistryVersion() == "" {
		t.Fatal("registry version unstable")
	}
}

func TestNormalizeSnapshotRejectsDuplicateBoundConversations(t *testing.T) {
	snap := sampleSnapshot()
	snap["bound_conversations"] = []string{"thread1", "thread1"}
	if _, err := NormalizeSnapshot(snap); err == nil {
		t.Fatal("duplicate bound_conversations accepted, want fail-closed rejection")
	}
	snap["bound_conversations"] = []string{"thread1", "thread2"}
	if _, err := NormalizeSnapshot(snap); err != nil {
		t.Fatalf("distinct bound_conversations rejected: %v", err)
	}
}
