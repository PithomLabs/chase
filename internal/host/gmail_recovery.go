package host

import (
	"context"
	"time"

	"github.com/riverqueue/river"
)

const gmailAttemptSweepQueue = "gmail-attempt-sweep"

type gmailAttemptSweepArgs struct{}

func (gmailAttemptSweepArgs) Kind() string { return "chase.gmail-attempt-sweep" }

// gmailAttemptSweepWorker runs on the existing Core ops River client (no new
// process or service). It promotes provider attempts that never received a
// Flow receipt to UNKNOWN.
type gmailAttemptSweepWorker struct {
	river.WorkerDefaults[gmailAttemptSweepArgs]
	h *Host
}

func (w *gmailAttemptSweepWorker) Work(ctx context.Context, _ *river.Job[gmailAttemptSweepArgs]) error {
	if w.h == nil {
		return nil
	}
	_, err := w.h.SweepStaleGmailAttempts(ctx, time.Now().UTC().Add(-15*time.Second))
	return err
}
