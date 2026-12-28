// Package agent implements CHASE's Role 2a Personal Agent long-poll worker.
// It holds no database or provider credentials and can only call Core's
// run-scoped agent endpoints.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

type Config struct {
	CoreURL     string
	PollToken   string
	TokenSource func(context.Context) (string, error)
	HTTPClient  *http.Client
	MaxBackoff  time.Duration
}

type Client struct {
	cfg Config
}

func New(cfg Config) (*Client, error) {
	cfg.CoreURL = strings.TrimRight(strings.TrimSpace(cfg.CoreURL), "/")
	if cfg.CoreURL == "" || (strings.TrimSpace(cfg.PollToken) == "" && cfg.TokenSource == nil) {
		return nil, fmt.Errorf("agent: CoreURL and PollToken or TokenSource required")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 45 * time.Second}
	}
	if cfg.MaxBackoff <= 0 || cfg.MaxBackoff > 5*time.Second {
		cfg.MaxBackoff = 5 * time.Second
	}
	return &Client{cfg: cfg}, nil
}

type PollResponse struct {
	Run   *domain.AgentRun `json:"run"`
	Token string           `json:"token"`
}

// coreHTTPError is the typed form of a non-2xx Core response. It
// carries only the endpoint path, HTTP status, and safe typed code —
// never the response body — so failures can be logged structurally.
type coreHTTPError struct {
	path   string
	status int
	code   string
}

func (e *coreHTTPError) Error() string {
	if e.code != "" {
		return fmt.Sprintf("chase core %s: HTTP %d (%s)", e.path, e.status, e.code)
	}
	return fmt.Sprintf("chase core %s: HTTP %d", e.path, e.status)
}

func (c *Client) post(ctx context.Context, path, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.CoreURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var doc struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(raw, &doc)
		return &coreHTTPError{path: path, status: resp.StatusCode, code: doc.Code}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("chase core %s decode: %w", path, err)
		}
	}
	return nil
}

// Poll performs one bounded long-poll. A nil run means the Core's poll window
// expired with no queued work; callers immediately reconnect.
func (c *Client) Poll(ctx context.Context) (*PollResponse, error) {
	token := c.cfg.PollToken
	if c.cfg.TokenSource != nil {
		var err error
		token, err = c.cfg.TokenSource(ctx)
		if err != nil {
			return nil, fmt.Errorf("agent poll token: %w", err)
		}
	}
	var out PollResponse
	if err := c.post(ctx, "/internal/agent/poll", token, map[string]any{}, &out); err != nil {
		return nil, err
	}
	if out.Run == nil {
		return nil, nil
	}
	if out.Token == "" {
		return nil, fmt.Errorf("agent: Core returned a run without a run token")
	}
	return &out, nil
}

type ExecutionResult struct {
	RunID    string
	Proposal app.AgentProposalResponse
}

// ExecuteRun performs the bounded Role 2a sequence for one assignment:
// context read -> evidence search -> Core-mediated draft -> proposal submit.
func (c *Client) ExecuteRun(ctx context.Context, assignment *PollResponse) (ExecutionResult, error) {
	var zero ExecutionResult
	if assignment == nil || assignment.Run == nil {
		return zero, fmt.Errorf("agent: nil assignment")
	}
	token := assignment.Token
	runID := assignment.Run.ID

	var caseCtx app.AgentContextOutput
	if err := c.post(ctx, "/internal/agent/context", token, map[string]any{}, &caseCtx); err != nil {
		return zero, fmt.Errorf("context: %w", err)
	}
	query := deriveQuery(caseCtx)
	var search app.EvidenceSearchOutput
	if err := c.post(ctx, "/internal/agent/evidence/search", token,
		app.EvidenceSearchInput{Query: query}, &search); err != nil {
		return zero, fmt.Errorf("evidence search: %w", err)
	}
	if len(search.Candidates) == 0 {
		return zero, fmt.Errorf("evidence search: no verified candidates")
	}
	var draft providers.InferenceResponse
	evidenceIDs := make([]string, 0, len(search.Candidates))
	for _, ref := range search.Candidates {
		evidenceIDs = append(evidenceIDs, ref.ID)
	}
	if err := c.post(ctx, "/internal/agent/draft", token,
		app.AgentDraftInput{Query: query, EvidenceIDs: evidenceIDs}, &draft); err != nil {
		return zero, fmt.Errorf("draft: %w", err)
	}
	proposal, err := buildProposal(caseCtx, search.Candidates, draft, runID)
	if err != nil {
		// Permanent agent-side failures are reported to Core as
		// terminal so the run blocks deterministically instead of
		// reclaim-looping with no visible cause. Reporting is
		// best-effort: the original error is always returned.
		code := ""
		switch {
		case errors.Is(err, errNoClientFacts):
			code = "no_client_facts"
		case errors.Is(err, errEmptyDraft):
			code = "empty_draft"
		}
		if code != "" {
			_ = c.post(ctx, "/internal/agent/runs/fail", token, map[string]any{"code": code}, nil)
		}
		return zero, err
	}
	var submitted app.AgentProposalResponse
	if err := c.post(ctx, "/internal/agent/proposal", token, proposal, &submitted); err != nil {
		return zero, fmt.Errorf("proposal: %w", err)
	}
	return ExecutionResult{RunID: runID, Proposal: submitted}, nil
}

func deriveQuery(c app.AgentContextOutput) string {
	var parts []string
	for i, m := range c.Messages {
		if i >= 3 {
			break
		}
		if strings.TrimSpace(m.Subject) != "" {
			parts = append(parts, m.Subject)
		}
		if strings.TrimSpace(m.Snippet) != "" {
			parts = append(parts, m.Snippet)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("invoice %s payment terms", c.Invoice.Number)
	}
	return strings.Join(parts, " ")
}

// Permanent proposal-assembly failures. ExecuteRun reports these to
// Core as terminal (Commit B); they must never silently re-poll.
var (
	errNoClientFacts = fmt.Errorf("agent: no client dispute correspondence found")
	errEmptyDraft    = fmt.Errorf("agent: inference returned empty draft")
)

func buildProposal(c app.AgentContextOutput, evidenceRefs []domain.EvidenceRef, draft providers.InferenceResponse, runID string) (domain.AgentProposal, error) {
	if strings.TrimSpace(draft.Subject) == "" || strings.TrimSpace(draft.Body) == "" {
		return domain.AgentProposal{}, errEmptyDraft
	}
	// Facts are Core-derived from verified client correspondence in the
	// context response; the agent submits them verbatim (Core recomputes
	// and replaces them at submission regardless).
	facts := c.DisputeFacts
	if len(facts) > 4 {
		facts = facts[:4]
	}
	if len(facts) == 0 {
		return domain.AgentProposal{}, errNoClientFacts
	}
	return domain.AgentProposal{
		RunRef:       runID,
		InvoiceRef:   c.Invoice.ID,
		BaseRevision: c.Invoice.Revision,
		DisputeFacts: facts,
		EvidenceRefs: evidenceRefs,
		Subject:      draft.Subject,
		Body:         draft.Body,
		Action:       "respond_to_dispute",
		Explanation:  draft.Explanation,
		Limitations:  draft.Limitations,
	}, nil
}

func backoff(attempt int, max time.Duration) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	d := 250 * time.Millisecond
	for i := 0; i < attempt && d < max; i++ {
		d *= 2
	}
	if d > max {
		d = max
	}
	// deterministic-enough jitter for real worker; tests can inject clock/rand in
	// their own harness.
	jitter := time.Duration(rand.Int63n(int64(d/4 + 1)))
	return d/4 + jitter
}

// Run is the always-on long-poll loop. It immediately reconnects after a
// no-work poll, and uses bounded exponential backoff with jitter on failure.
// It never updates Core run state directly.
// execFailureFields extracts safe structured log fields from an
// ExecuteRun failure: the pipeline stage (from ExecuteRun's wrap
// prefixes), the typed Core error code, and the HTTP status. It never
// returns raw error text, provider bodies, prompts, or tokens.
func execFailureFields(err error) (stage, code string, status int) {
	stage = "unknown"
	msg := err.Error()
	for _, prefix := range []string{"context", "evidence search", "draft", "proposal"} {
		if strings.HasPrefix(msg, prefix+":") {
			stage = prefix
			break
		}
	}
	switch {
	case errors.Is(err, errNoClientFacts):
		stage = "proposal"
	case errors.Is(err, errEmptyDraft):
		stage = "draft"
	}
	var ce *coreHTTPError
	if errors.As(err, &ce) {
		code = ce.code
		status = ce.status
	}
	if code == "" {
		code = "unclassified"
	}
	return stage, code, status
}

func (c *Client) Run(ctx context.Context) error {
	attempt := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		assignment, err := c.Poll(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				if ctx.Err() != nil {
					return ctx.Err()
				}
			}
			attempt++
			timer := time.NewTimer(backoff(attempt, c.cfg.MaxBackoff))
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			continue
		}
		if assignment == nil {
			// Explicit no-work response: reconnect immediately.
			attempt = 0
			continue
		}
		_, execErr := c.ExecuteRun(ctx, assignment)
		if execErr != nil {
			stage, code, status := execFailureFields(execErr)
			runID := ""
			if assignment.Run != nil {
				runID = assignment.Run.ID
			}
			slog.Warn("agent run execution failed", "run_id", runID, "stage", stage, "code", code, "http_status", status)
			attempt++
			timer := time.NewTimer(backoff(attempt, c.cfg.MaxBackoff))
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			continue
		}
		attempt = 0
	}
}
