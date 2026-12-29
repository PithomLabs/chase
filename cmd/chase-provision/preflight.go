package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/ownerapproval"
	"github.com/pithomlabs/chase/internal/provisioning"
	"github.com/pithomlabs/chase/internal/safeio"
)

// journalEntry is one append-only write-ahead journal record.
// Intent entries are durably flushed BEFORE the mutation they
// describe; done entries record completion after. Prior holds the
// pre-mutation identities needed for manual rollback (secret key
// NAMES only — never values).
type journalEntry struct {
	Seq        int    `json:"seq"`
	TS         string `json:"ts"`
	PlanDigest string `json:"plan_digest"`
	Op         string `json:"op"`
	Target     string `json:"target"`
	Phase      string `json:"phase"` // intent | done
	Prior      any    `json:"prior,omitempty"`
	Result     string `json:"result,omitempty"`
}

func journalPath(dir string) string {
	return filepath.Join(dir, "state", "deployment-journal.jsonl")
}

// journalReady validates that the journal can be appended to.
// It runs BEFORE approval consumption in every mutating operation.
func journalReady(dir string) error {
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return fmt.Errorf("journal state dir: %w", err)
	}
	f, err := os.OpenFile(journalPath(dir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("journal not appendable: %w", err)
	}
	return f.Close()
}

func appendJournal(dir string, e journalEntry) error {
	if err := journalReady(dir); err != nil {
		return err
	}
	// Next sequence = existing line count + 1 (single-operator CLI;
	// entries are never edited or removed).
	seq := 1
	if raw, err := os.ReadFile(journalPath(dir)); err == nil && len(raw) > 0 {
		seq = bytes.Count(raw, []byte("\n")) + 1
	}
	e.Seq = seq
	e.TS = time.Now().UTC().Format(time.RFC3339)
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(journalPath(dir), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// mustJournalIntent appends a write-ahead intent entry. On failure
// the caller must STOP without mutating: if authorization was
// already consumed, the consumed marker is never cleared manually
// (regenerate plan/approval instead of risking replay).
func mustJournalIntent(dir, planDigest, op, target string, prior any) {
	if err := appendJournal(dir, journalEntry{PlanDigest: planDigest, Op: op, Target: target, Phase: "intent", Prior: prior}); err != nil {
		fmt.Fprintf(os.Stderr, "chase-provision: BLOCKED: durable journal intent failed for %s/%s: %v (no external mutation made; if approval was consumed it stays consumed — regenerate plan/approval, do not clear markers)\n", op, target, err)
		os.Exit(1)
	}
}

func journalDone(dir, planDigest, op, target, result string) error {
	return appendJournal(dir, journalEntry{PlanDigest: planDigest, Op: op, Target: target, Phase: "done", Result: result})
}

// mustJournalDone records a completed mutation. On failure it
// stops execution BEFORE any subsequent mutation or readiness
// marker: the completed mutation is reported as not durably
// recorded and must not be blindly retried.
func mustJournalDone(dir, planDigest, op, target, result string) {
	if err := journalDone(dir, planDigest, op, target, result); err != nil {
		fmt.Fprintf(os.Stderr, "chase-provision: BLOCKED: mutation %s/%s occurred but its journal completion was not durably recorded: %v (stop; do not blindly retry — resolve journal storage and reconcile manually)\n", op, target, err)
		os.Exit(1)
	}
}

// preflightInventory is the prior-state snapshot captured by the
// read-only preflight command and consumed by journal intents.
type preflightInventory struct {
	CapturedAt     string                    `json:"captured_at"`
	CoreMachines   []provisioning.MachineRef `json:"core_machines"`
	SpriteBinaries map[string]string         `json:"sprite_binary_sha256"`
	Neon           neonInventory             `json:"neon"`
}

type neonInventory struct {
	ProjectID         string `json:"project_id"`
	BranchID          string `json:"branch_id"`
	BranchName        string `json:"branch_name"`
	ParentID          string `json:"parent_id,omitempty"`
	RetentionSeconds  int64  `json:"history_retention_seconds"`
	PreserveUnderName string `json:"preserve_under_name"`
}

type preflightMarker struct {
	Kind        string             `json:"kind"`
	PlanDigest  string             `json:"plan_digest"`
	CompletedAt string             `json:"completed_at"`
	Inventory   preflightInventory `json:"inventory"`
}

func writePreflightMarker(dir, planDigest string, inv preflightInventory) error {
	body, err := json.MarshalIndent(preflightMarker{
		Kind: "preflight", PlanDigest: planDigest,
		CompletedAt: time.Now().UTC().Format(time.RFC3339), Inventory: inv,
	}, "", "  ")
	if err != nil {
		return err
	}
	return safeio.WriteFileAtomic(filepath.Join(dir, "state", "preflight-ready.json"), body, 0o600)
}

func loadPreflightInventory(dir string) (preflightInventory, error) {
	var doc preflightMarker
	raw, err := safeio.ReadFile(filepath.Join(dir, "state", "preflight-ready.json"), 0o600, true)
	if err != nil {
		return preflightInventory{}, err
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return preflightInventory{}, err
	}
	if doc.Kind != "preflight" {
		return preflightInventory{}, fmt.Errorf("preflight marker kind mismatch")
	}
	inv := doc.Inventory
	if len(inv.CoreMachines) == 0 {
		return preflightInventory{}, fmt.Errorf("preflight inventory has no Core machines")
	}
	if len(inv.SpriteBinaries) == 0 {
		return preflightInventory{}, fmt.Errorf("preflight inventory has no sprite binaries")
	}
	if inv.Neon.RetentionSeconds <= 0 {
		return preflightInventory{}, fmt.Errorf("preflight inventory has no positive Neon history retention")
	}
	if strings.TrimSpace(inv.Neon.BranchID) == "" || strings.TrimSpace(inv.Neon.ProjectID) == "" {
		return preflightInventory{}, fmt.Errorf("preflight inventory missing Neon identity")
	}
	return inv, nil
}

// preflightGate is the prerequisite check every mutating operation
// runs BEFORE authorizeOperation consumes approval: digest-bound
// preflight marker present with a valid inventory, and the journal
// appendable. Failing here leaves all approvals unconsumed.
func preflightGate(dir string) (ownerapproval.Plan, preflightInventory, error) {
	if err := requireStageMarker(dir, "preflight"); err != nil {
		return ownerapproval.Plan{}, preflightInventory{}, err
	}
	inv, err := loadPreflightInventory(dir)
	if err != nil {
		return ownerapproval.Plan{}, preflightInventory{}, fmt.Errorf("preflight prerequisite invalid: %w", err)
	}
	if err := journalReady(dir); err != nil {
		return ownerapproval.Plan{}, preflightInventory{}, err
	}
	plan, err := ownerapproval.LoadPlan(filepath.Join(dir, "state"))
	if err != nil {
		return ownerapproval.Plan{}, preflightInventory{}, err
	}
	return plan, inv, nil
}

// assertOpsUnconsumed verifies no per-operation consumed marker
// exists yet for the digest (preflight must run before any op).
func assertOpsUnconsumed(stateDir, planDigest string, ops []string) error {
	for _, op := range ops {
		marker := filepath.Join(stateDir, "consumed", planDigest, op+".json")
		if _, err := os.Stat(marker); err == nil {
			return fmt.Errorf("operation %q already consumed for this plan; preflight must precede all operations (regenerate plan/approval)", op)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("check consumed marker for %s: %w", op, err)
		}
	}
	return nil
}

// validatePreflightInventory proves the captured inventory
// matches the configured targets exactly: Neon branch ID and name
// must equal the configured values, every Core machine must carry
// a nonempty ID and image ref, and all four sprite binary hashes
// must be present. Runs before any journal/marker write.
func validatePreflightInventory(inv preflightInventory, wantBranchID, wantBranchName string) error {
	if inv.Neon.BranchID == "" || inv.Neon.BranchID != strings.TrimSpace(wantBranchID) {
		return fmt.Errorf("Neon branch ID mismatch: inventory %q vs configured %q", inv.Neon.BranchID, strings.TrimSpace(wantBranchID))
	}
	if inv.Neon.BranchName != strings.TrimSpace(wantBranchName) {
		return fmt.Errorf("Neon branch name mismatch: inventory %q vs configured %q", inv.Neon.BranchName, strings.TrimSpace(wantBranchName))
	}
	if inv.Neon.RetentionSeconds <= 0 {
		return fmt.Errorf("Neon history retention is not positive")
	}
	if len(inv.CoreMachines) == 0 {
		return fmt.Errorf("Core inventory has no machines")
	}
	for _, m := range inv.CoreMachines {
		if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Image) == "" {
			return fmt.Errorf("Core machine inventory incomplete (id=%q image empty=%v)", m.ID, strings.TrimSpace(m.Image) == "")
		}
	}
	for _, svc := range []string{"agent", "provider-worker", "notification-worker", "inference-worker"} {
		hash, ok := inv.SpriteBinaries[svc]
		if !ok || !sha256HexRe.MatchString(hash) {
			return fmt.Errorf("sprite binary inventory missing/invalid for %s", svc)
		}
	}
	return nil
}

var sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// parseSpriteBinaryHash extracts the sha256 hex from
// `sha256sum /home/sprite/chase` output run inside a Sprite.
func parseSpriteBinaryHash(out string) (string, error) {
	fields := strings.Fields(out)
	for _, f := range fields {
		if sha256HexRe.MatchString(f) {
			return f, nil
		}
	}
	return "", fmt.Errorf("no sha256 digest in sprite binary hash output")
}
