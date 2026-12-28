package agent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

func TestBackoffIsBounded(t *testing.T) {
	max := 5 * time.Second
	for attempt := 0; attempt < 20; attempt++ {
		got := backoff(attempt, max)
		if got <= 0 || got > max {
			t.Fatalf("backoff(%d) = %v, want within (0,%v]", attempt, got, max)
		}
	}
}

func TestRunReconnectsImmediatelyAfterNoWork(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		polls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"run":null}`))
	}))
	defer srv.Close()
	client, err := New(Config{CoreURL: srv.URL, PollToken: "test-token", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for polls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if polls.Load() < 2 {
		t.Fatalf("polls = %d, want immediate reconnect after no-work", polls.Load())
	}
}

// buildProposal must classify permanent assembly failures with the
// sentinels ExecuteRun reports to Core as terminal.
func TestBuildProposalPermanents(t *testing.T) {
	ctx := app.AgentContextOutput{RunID: "run-1"}
	draft := providers.InferenceResponse{Subject: "Re: INV-001", Body: "Verified body."}

	if _, err := buildProposal(ctx, nil, draft, "run-1"); !errors.Is(err, errNoClientFacts) {
		t.Fatalf("no facts err = %v, want errNoClientFacts", err)
	}
	ctx.DisputeFacts = []domain.DisputeFact{{Fact: "f", SourceMessage: "m1", SourceThread: "th1"}}
	if _, err := buildProposal(ctx, nil, providers.InferenceResponse{}, "run-1"); !errors.Is(err, errEmptyDraft) {
		t.Fatalf("empty draft err = %v, want errEmptyDraft", err)
	}
	// Facts are capped defensively at four even if a peer over-sends.
	for i := 0; i < 6; i++ {
		ctx.DisputeFacts = append(ctx.DisputeFacts, domain.DisputeFact{Fact: "f", SourceMessage: "mx", SourceThread: "th"})
	}
	p, err := buildProposal(ctx, nil, draft, "run-1")
	if err != nil {
		t.Fatalf("buildProposal: %v", err)
	}
	if len(p.DisputeFacts) != 4 {
		t.Fatalf("facts capped at %d, want 4", len(p.DisputeFacts))
	}
}
