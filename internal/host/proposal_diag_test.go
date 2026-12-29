package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

func TestProposalErrorClass(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"invalid", domain.ErrInvalidProposal, "invalid_proposal"},
		{"wrapped invalid", fmt.Errorf("validate: %w", domain.ErrInvalidProposal), "invalid_proposal"},
		{"no sow", domain.ErrNoGoverningSOW, "no_governing_sow"},
		{"ambiguous sow", domain.ErrAmbiguousGoverningSOW, "ambiguous_governing_sow"},
		{"unverified", domain.ErrUnverifiedEvidence, "unverified_evidence"},
		{"unverifiable", app.ErrEvidenceUnverifiable, "evidence_unverifiable"},
		{"check unavailable", app.ErrEvidenceCheckUnavailable, "evidence_check_unavailable"},
		{"correspondence unmatched", app.ErrClientCorrespondenceUnmatched, "client_correspondence_unmatched"},
		{"run not active", app.ErrRunNotActive, "run_not_active"},
		{"not found", store.ErrNotFound, "not_found"},
		{"other", errors.New("boom"), "unclassified"},
	}
	for _, tc := range cases {
		if got := proposalErrorClass(tc.err); got != tc.want {
			t.Fatalf("%s: class = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestProposalErrorDetail(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "chase_proposals_run_idx"}
	staged := &app.ProposalStageError{Stage: "persist_proposal", Err: pgErr}
	detail := proposalErrorDetail(staged)
	for _, want := range []string{"stage=persist_proposal", "sqlstate=23505", "constraint=chase_proposals_run_idx"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail %q missing %q", detail, want)
		}
	}
	if got := proposalErrorClass(staged); got != "unclassified" {
		t.Fatalf("raw pg error class = %q, want unclassified (stage carries the diagnosis)", got)
	}
	race := &app.ProposalStageError{Stage: "persist_proposal", Err: app.ErrProposalRace}
	if got := proposalErrorClass(race); got != "proposal_race" {
		t.Fatalf("race class = %q, want proposal_race", got)
	}
	if got := proposalErrorDetail(errors.New("boom")); got != "stage=unknown" {
		t.Fatalf("unstaged detail = %q, want stage=unknown", got)
	}
}

func TestCanonicalPreparedMatches(t *testing.T) {
	existing := domain.Proposal{
		Subject: "S", Body: "B", Action: "reply", BaseRevision: 3, InvoiceID: "inv-1",
		EvidenceRefs: []domain.EvidenceRef{{ID: "ev1"}, {ID: "ev2"}},
	}
	prep := func() *app.PreparedProposal {
		return &app.PreparedProposal{Proposal: domain.Proposal{
			Subject: "S", Body: "B", Action: "reply", BaseRevision: 3, InvoiceID: "inv-1",
			EvidenceRefs: []domain.EvidenceRef{{ID: "ev2"}, {ID: "ev1"}},
		}}
	}
	if !app.CanonicalPreparedMatches(existing, prep()) {
		t.Fatal("same canonical payload (order-insensitive evidence) must match")
	}
	p2 := prep()
	p2.Proposal.Body = "different"
	if app.CanonicalPreparedMatches(existing, p2) {
		t.Fatal("different body must not match")
	}
	p3 := prep()
	p3.Proposal.BaseRevision = 4
	if app.CanonicalPreparedMatches(existing, p3) {
		t.Fatal("different base revision must not match")
	}
	p4 := prep()
	p4.Proposal.EvidenceRefs = []domain.EvidenceRef{{ID: "ev1"}}
	if app.CanonicalPreparedMatches(existing, p4) {
		t.Fatal("different evidence set must not match")
	}
}

func TestProposalFailureCounts(t *testing.T) {
	ev := func(status, detail string) domain.AgentRunEvent {
		return domain.AgentRunEvent{Step: domain.StepProposalDrafting, Status: status, Detail: detail}
	}
	fail := ev("failed", "proposal submission failed: stage=persist_proposal")
	cases := []struct {
		name   string
		events []domain.AgentRunEvent
		want   int
	}{
		{"empty", nil, 0},
		{"one", []domain.AgentRunEvent{fail}, 1},
		{"three consecutive", []domain.AgentRunEvent{fail, fail, fail}, 3},
		{"completed resets", []domain.AgentRunEvent{fail, fail, ev("completed", "draft ready"), fail}, 1},
		{"other failed ignored", []domain.AgentRunEvent{ev("failed", "unrelated detail"), fail}, 1},
		{"other step ignored", []domain.AgentRunEvent{{Step: domain.StepEvidenceSearching, Status: "failed", Detail: "proposal submission failed: x"}}, 0},
	}
	for _, tc := range cases {
		if got := proposalFailureCounts(tc.events); got != tc.want {
			t.Fatalf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}
