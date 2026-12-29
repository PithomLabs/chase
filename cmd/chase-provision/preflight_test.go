package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pithomlabs/chase/internal/provisioning"
)

func testInventory() preflightInventory {
	return preflightInventory{
		CapturedAt:   "2026-12-29T00:00:00Z",
		CoreMachines: []provisioning.MachineRef{{ID: "m1", Image: "registry/flyio/app:old"}},
		SpriteBinaries: map[string]string{
			"agent": strings.Repeat("a", 64),
		},
		Neon: neonInventory{
			ProjectID: "proj-1", BranchID: "br-1", BranchName: "chase",
			RetentionSeconds: 86400, PreserveUnderName: "chase-pre-restore-deadbeef",
		},
	}
}

func TestJournalAppendSequencesAndPersists(t *testing.T) {
	dir := t.TempDir()
	if err := appendJournal(dir, journalEntry{PlanDigest: "d1", Op: "migrate", Target: "database", Phase: "intent", Prior: map[string]any{"x": 1}}); err != nil {
		t.Fatal(err)
	}
	if err := appendJournal(dir, journalEntry{PlanDigest: "d1", Op: "migrate", Target: "database", Phase: "done", Result: "applied"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(journalPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("journal lines = %d, want 2", len(lines))
	}
	var first, second journalEntry
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if first.Seq != 1 || second.Seq != 2 || first.Phase != "intent" || second.Phase != "done" {
		t.Fatalf("entries = %+v / %+v", first, second)
	}
	if journalReady(dir) != nil {
		t.Fatal("journalReady on existing journal failed")
	}
}

func TestPreflightGateAndMarkerValidation(t *testing.T) {
	dir := t.TempDir()
	// No marker: gate must fail (and this check runs before any
	// approval consumption in the real command paths).
	if _, _, err := preflightGate(dir); err == nil {
		t.Fatal("preflightGate without marker accepted")
	}
	// Invalid inventory (zero retention) is rejected at load.
	bad := testInventory()
	bad.Neon.RetentionSeconds = 0
	if err := writePreflightMarker(dir, "digest-1", bad); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPreflightInventory(dir); err == nil {
		t.Fatal("zero-retention inventory accepted")
	}
	// Digest mismatch: gate's stage-marker check rejects.
	good := testInventory()
	if err := writePreflightMarker(dir, "digest-OTHER", good); err != nil {
		t.Fatal(err)
	}
	// requireStageMarker compares against the saved plan digest;
	// without a saved plan the gate fails closed either way.
	if _, _, err := preflightGate(dir); err == nil {
		t.Fatal("preflightGate with mismatched/absent plan accepted")
	}
}

func TestAssertOpsUnconsumed(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if err := assertOpsUnconsumed(state, "digest-1", []string{"migrate", "secrets", "deploy"}); err != nil {
		t.Fatalf("fresh state rejected: %v", err)
	}
	markerDir := filepath.Join(state, "consumed", "digest-1")
	if err := os.MkdirAll(markerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(markerDir, "migrate.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := assertOpsUnconsumed(state, "digest-1", []string{"migrate", "secrets", "deploy"}); err == nil {
		t.Fatal("consumed migrate marker accepted by preflight check")
	}
}

func TestParseSpriteBinaryHash(t *testing.T) {
	out := strings.Repeat("b", 64) + "  /home/sprite/chase\n"
	h, err := parseSpriteBinaryHash(out)
	if err != nil || h != strings.Repeat("b", 64) {
		t.Fatalf("hash = %q, %v", h, err)
	}
	if _, err := parseSpriteBinaryHash("no digest here"); err == nil {
		t.Fatal("missing digest accepted")
	}
}
