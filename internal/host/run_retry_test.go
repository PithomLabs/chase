package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

// runRetryPost is corePost without t.Fatal so it is safe from goroutines.
func runRetryPost(gw *goldenWorld, sess string, in app.RunRequestInput) (int, app.RunRequestOutput, error) {
	var out app.RunRequestOutput
	raw, _ := json.Marshal(in)
	req, err := http.NewRequest(http.MethodPost, gw.core.URL+"/api/run-agent", bytes.NewReader(raw))
	if err != nil {
		return 0, out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: webauth.CookieName, Value: sess})
	var csrf string
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT values->>'csrf' FROM chase_sessions WHERE token_hash = $1`,
		store.HashOAuthToken(sess)).Scan(&csrf); err == nil && csrf != "" {
		req.Header.Set("X-Chase-CSRF", csrf)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, out, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusOK && len(body) > 0 {
		_ = json.Unmarshal(body, &out)
	}
	return resp.StatusCode, out, nil
}

func runRetrySession(t *testing.T, gw *goldenWorld) string {
	t.Helper()
	sess, err := gw.host.CreateSession(context.Background(), DemoTenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return sess
}

func countAgentRuns(t *testing.T, gw *goldenWorld) int {
	t.Helper()
	var n int
	if err := gw.host.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM chase_agent_runs WHERE tenant_id = $1`, DemoTenantID).Scan(&n); err != nil {
		t.Fatalf("count runs: %v", err)
	}
	return n
}

func TestRunAgentMissingRequestIDRejected(t *testing.T) {
	gw := newGoldenWorld(t)
	sess := runRetrySession(t, gw)

	status, _, err := runRetryPost(gw, sess, app.RunRequestInput{InvoiceID: DemoInvoiceID})
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if status != http.StatusBadRequest {
		t.Fatalf("missing request_id status = %d, want 400", status)
	}
	if n := countAgentRuns(t, gw); n != 0 {
		t.Fatalf("runs created = %d, want 0", n)
	}

	status, _, err = runRetryPost(gw, sess, app.RunRequestInput{InvoiceID: "  ", RequestID: "req-blank-invoice"})
	if err != nil {
		t.Fatalf("post blank invoice: %v", err)
	}
	if status != http.StatusBadRequest {
		t.Fatalf("blank invoice_id status = %d, want 400", status)
	}
	if n := countAgentRuns(t, gw); n != 0 {
		t.Fatalf("runs created after blank invoice = %d, want 0", n)
	}
}

func TestRunAgentSameRequestIDTwiceOneRun(t *testing.T) {
	gw := newGoldenWorld(t)
	sess := runRetrySession(t, gw)

	in := app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-same-1"}
	s1, out1, err := runRetryPost(gw, sess, in)
	if err != nil || s1 != http.StatusOK {
		t.Fatalf("first post = %d err=%v out=%+v", s1, err, out1)
	}
	s2, out2, err := runRetryPost(gw, sess, in)
	if err != nil || s2 != http.StatusOK {
		t.Fatalf("second post = %d err=%v out=%+v", s2, err, out2)
	}
	if out1.RunID == "" || out1.RunID != out2.RunID {
		t.Fatalf("same request_id run ids = %q vs %q, want equal", out1.RunID, out2.RunID)
	}
	if n := countAgentRuns(t, gw); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
}

func TestRunAgentConcurrentFreshNoncesConverge(t *testing.T) {
	gw := newGoldenWorld(t)
	sess := runRetrySession(t, gw)

	const n = 4
	statuses := make([]int, n)
	outs := make([]app.RunRequestOutput, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i], outs[i], errs[i] = runRetryPost(gw, sess, app.RunRequestInput{
				InvoiceID: DemoInvoiceID,
				RequestID: fmt.Sprintf("req-concurrent-%d", i),
			})
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if errs[i] != nil || statuses[i] != http.StatusOK {
			t.Fatalf("concurrent post %d = %d err=%v", i, statuses[i], errs[i])
		}
		if outs[i].RunID != outs[0].RunID {
			t.Fatalf("concurrent run ids diverge: %q vs %q", outs[i].RunID, outs[0].RunID)
		}
	}
	if got := countAgentRuns(t, gw); got != 1 {
		t.Fatalf("runs after concurrent fresh nonces = %d, want 1 active run", got)
	}
}

func TestRunAgentFreshNonceAfterFailedRunCreatesNewRun(t *testing.T) {
	gw := newGoldenWorld(t)
	sess := runRetrySession(t, gw)
	ctx := context.Background()

	s1, out1, err := runRetryPost(gw, sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-first"})
	if err != nil || s1 != http.StatusOK || out1.RunID == "" {
		t.Fatalf("first post = %d err=%v out=%+v", s1, err, out1)
	}
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		_, ferr := store.FailRun(ctx, db, DemoTenantID, out1.RunID, domain.BlockedBoxUnverifiable)
		return ferr
	}); err != nil {
		t.Fatalf("FailRun: %v", err)
	}

	s2, out2, err := runRetryPost(gw, sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: "req-retry"})
	if err != nil || s2 != http.StatusOK {
		t.Fatalf("retry post = %d err=%v out=%+v", s2, err, out2)
	}
	if out2.RunID == "" || out2.RunID == out1.RunID {
		t.Fatalf("retry run id = %q, want new distinct from %q", out2.RunID, out1.RunID)
	}
	if n := countAgentRuns(t, gw); n != 2 {
		t.Fatalf("runs = %d, want 2 (failed + retry)", n)
	}
}
