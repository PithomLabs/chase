package host

import (
	"testing"

	"github.com/pithomlabs/chase/internal/domain"
)

func ev(step, status string) domain.AgentRunEvent {
	return domain.AgentRunEvent{Step: step, Status: status}
}

func TestEvidenceFailureCounts(t *testing.T) {
	S := domain.StepEvidenceSearching
	V := domain.StepEvidenceVerifying
	cases := []struct {
		name       string
		events     []domain.AgentRunEvent
		wantConsec int
		wantTotal  int
	}{
		{"empty", nil, 0, 0},
		{"one failure", []domain.AgentRunEvent{ev(S, "failed")}, 1, 1},
		{"searching progress does not reset", []domain.AgentRunEvent{ev(S, "failed"), ev(S, "completed"), ev(S, "failed")}, 2, 2},
		{"failure then searching progress then failure keeps streak", []domain.AgentRunEvent{ev(S, "failed"), ev(S, "completed"), ev(V, "failed")}, 2, 2},
		{"three consecutive across steps", []domain.AgentRunEvent{ev(S, "failed"), ev(V, "failed"), ev(S, "failed")}, 3, 3},
		{"verify success resets", []domain.AgentRunEvent{ev(S, "failed"), ev(S, "failed"), ev(V, "completed"), ev(V, "failed")}, 1, 3},
		{"non-evidence ignored", []domain.AgentRunEvent{ev(domain.StepProposalDrafting, "failed"), ev(S, "failed"), ev(domain.StepGmailRetrieving, "failed")}, 1, 1},
		{"running does not reset", []domain.AgentRunEvent{ev(S, "failed"), ev(S, "running"), ev(S, "failed")}, 2, 2},
		{"flapping totals six", []domain.AgentRunEvent{
			ev(S, "failed"), ev(V, "completed"), ev(S, "failed"), ev(V, "completed"),
			ev(S, "failed"), ev(V, "completed"), ev(S, "failed"), ev(V, "completed"),
			ev(S, "failed"), ev(V, "completed"), ev(S, "failed"),
		}, 1, 6},
	}
	for _, tc := range cases {
		consec, total := evidenceFailureCounts(tc.events)
		if consec != tc.wantConsec || total != tc.wantTotal {
			t.Fatalf("%s: got (%d,%d), want (%d,%d)", tc.name, consec, total, tc.wantConsec, tc.wantTotal)
		}
	}
}
