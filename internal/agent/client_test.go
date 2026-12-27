package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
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
