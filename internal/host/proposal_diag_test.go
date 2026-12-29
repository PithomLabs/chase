package host

import (
	"errors"
	"fmt"
	"testing"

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
