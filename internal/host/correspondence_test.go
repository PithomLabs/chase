package host

import (
	"context"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

func corrSeedReceiver(t *testing.T, gw *goldenWorld) {
	t.Helper()
	ctx := context.Background()
	if err := store.InTenantTx(ctx, gw.host.Pool, DemoTenantID, func(db store.DB) error {
		return store.UpsertGmailConnection(ctx, db, DemoTenantID, gw.host.Cfg.OwnerEmail, "ct", "v1", "connected")
	}); err != nil {
		t.Fatal(err)
	}
}

func corrAgent(t *testing.T, gw *goldenWorld) *agent.Client {
	t.Helper()
	ag, err := agent.New(agent.Config{CoreURL: gw.core.URL, TokenSource: func(context.Context) (string, error) {
		return gw.keys.agentSigner.Sign(DemoTenantID, time.Now().UTC())
	}})
	if err != nil {
		t.Fatal(err)
	}
	return ag
}

func corrRequestRun(t *testing.T, gw *goldenWorld, requestID string) string {
	t.Helper()
	sess, err := gw.host.CreateSession(context.Background(), DemoTenantID, gw.host.Cfg.OwnerEmail, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var out app.RunRequestOutput
	if code := gw.corePost(t, "/api/run-agent", sess, app.RunRequestInput{InvoiceID: DemoInvoiceID, RequestID: requestID}, &out); code != 200 || out.RunID == "" {
		t.Fatalf("run-agent code=%d out=%+v", code, out)
	}
	return out.RunID
}

// Deployed arrangement: display-name From header, verified client-role
// sender distinct from the outbound contact address. Core must derive
// dispute facts from the verified sender's messages.
func TestCorrespondencePreflightDerivesFactsFromVerifiedSender(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(ctx, `UPDATE chase_gmail_messages SET from_addr = 'Gani Mendoza <billing@acme.test>' WHERE tenant_id = $1 AND from_addr = 'billing@acme.test'`, DemoTenantID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runID := corrRequestRun(t, gw, "req-corr-display")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	var out app.AgentContextOutput
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var cerr error
		out, cerr = h.Service.AgentContext(ctx, db, DemoTenantID, runID)
		return cerr
	}); err != nil {
		t.Fatalf("AgentContext: %v", err)
	}
	if len(out.DisputeFacts) == 0 {
		t.Fatal("AgentContext returned no dispute facts for verified sender messages")
	}
	for _, f := range out.DisputeFacts {
		if f.SourceMessage == "" || f.Fact == "" {
			t.Fatalf("derived fact incomplete: %+v", f)
		}
	}
	var completed int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'correspondence.preflight' AND status = 'completed'`, runID).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed != 1 {
		t.Fatalf("correspondence.preflight completed events = %d, want 1", completed)
	}
}

// Zero eligible correspondence (only an unverified sender) must fail
// terminally at preflight: no evidence search, run never reclaimed.
func TestCorrespondencePreflightUnmatchedIsTerminal(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	h.Cfg.AgentPollTimeout = 120 * time.Millisecond
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		_, err := db.Exec(ctx, `UPDATE chase_gmail_messages SET from_addr = 'Mallory <mallory@example.com>' WHERE tenant_id = $1 AND from_addr = 'billing@acme.test'`, DemoTenantID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runID := corrRequestRun(t, gw, "req-corr-unmatched")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	if _, err := ag.ExecuteRun(ctx, assign); err == nil {
		t.Fatal("ExecuteRun with zero eligible correspondence succeeded")
	}
	var status, code string
	if err := h.Pool.QueryRow(ctx, `SELECT status, error_code FROM chase_agent_runs WHERE id = $1`, runID).Scan(&status, &code); err != nil {
		t.Fatal(err)
	}
	if status != domain.RunFailed || code != domain.BlockedClientCorrespondenceUnmatched {
		t.Fatalf("run = %s/%s, want failed/%s", status, code, domain.BlockedClientCorrespondenceUnmatched)
	}
	var blocked, searching int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'correspondence.preflight' AND status = 'blocked'`, runID).Scan(&blocked); err != nil {
		t.Fatal(err)
	}
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_agent_run_events WHERE run_id = $1 AND step = 'evidence.searching'`, runID).Scan(&searching); err != nil {
		t.Fatal(err)
	}
	if blocked != 1 || searching != 0 {
		t.Fatalf("preflight blocked=%d evidence.searching=%d, want 1/0 (no search spend)", blocked, searching)
	}
	again, err := ag.Poll(ctx)
	if err != nil || again != nil {
		t.Fatalf("poll after terminal preflight failure = %+v, %v; want nil,nil (not reclaimable)", again, err)
	}
}

// Submitted fact content is not trusted: Core replaces it with the
// recomputed facts before persisting the proposal.
func TestSubmitProposalReplacesTamperedFacts(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	corrSeedReceiver(t, gw)
	runID := corrRequestRun(t, gw, "req-corr-tamper")
	ag := corrAgent(t, gw)
	assign, err := ag.Poll(ctx)
	if err != nil || assign == nil || assign.Run == nil || assign.Run.ID != runID {
		t.Fatalf("poll assign = %+v, %v; want run %s", assign, err, runID)
	}
	var proposal domain.AgentProposal
	if err := store.InTenantTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		inv, err := store.GetInvoice(ctx, db, DemoTenantID, DemoInvoiceID)
		if err != nil {
			return err
		}
		refs, err := h.Service.SearchEvidence(ctx, db, DemoTenantID, runID, "invoice payment terms disputed hours")
		if err != nil {
			return err
		}
		proposal = domain.AgentProposal{
			RunRef:       runID,
			InvoiceRef:   DemoInvoiceID,
			BaseRevision: inv.Revision,
			DisputeFacts: []domain.DisputeFact{{
				Fact: "invented claim", SourceMessage: "msg-999", SourceThread: "bogus-thread",
			}},
			EvidenceRefs: refs,
			Subject:      "Re: INV-001",
			Body:         "We verified the governing terms against the signed SOW and delivery acceptance. The senior design rate and December hours are reconciled as documented in the attached evidence.",
			Action:       "respond_to_dispute",
			Explanation:  "test",
		}
		_, err = h.Service.SubmitProposal(ctx, db, db, DemoTenantID, runID, proposal)
		return err
	}); err != nil {
		t.Fatalf("SubmitProposal: %v", err)
	}
	var stored domain.Proposal
	if err := store.InTenantReadTx(ctx, h.Pool, DemoTenantID, func(db store.DB) error {
		var err error
		stored, err = store.GetProposalByRun(ctx, db, DemoTenantID, runID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(stored.Facts) == 0 {
		t.Fatal("stored proposal has no facts")
	}
	for _, f := range stored.Facts {
		if f.Fact == "invented claim" || f.SourceMessage == "msg-999" || f.SourceThread == "bogus-thread" {
			t.Fatalf("tampered fact persisted: %+v", f)
		}
	}
	var eligible int
	if err := h.Pool.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages WHERE tenant_id = $1 AND id = ANY($2) AND from_addr LIKE '%billing@acme.test%'`, DemoTenantID, func() []string {
		ids := make([]string, len(stored.Facts))
		for i, f := range stored.Facts {
			ids[i] = f.SourceMessage
		}
		return ids
	}()).Scan(&eligible); err != nil {
		t.Fatal(err)
	}
	if eligible != len(stored.Facts) {
		t.Fatalf("stored facts citing verified-sender messages = %d of %d", eligible, len(stored.Facts))
	}
}
