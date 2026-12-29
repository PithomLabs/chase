# Prompt21 plan — durable stage-skip, replay-authority diagnosis, Gmail threading

Status: AGREED via prompt21 → prompt21_review → prompt21.1 (stage-skip chosen) →
prompt21.2 (diagnostics-first) → prompt21.3 (direct probe approved).
Owner approval to execute this plan requested; each live deploy still needs its
own Owner-signed digest. No golden-path run until the consolidated candidate.

## Established facts (recon done)

- Run `run_5f363df861f8a502` cycled every ~4 min; each `pinecone.query` failed
  after ~17s with `replay_unavailable` (worker consume-retry window) until the
  evidence bounds terminally exhausted it (2026-12-29T14:49Z). Bounds work.
- Agent `Run()` retries ANY `ExecuteRun` error by reclaiming the same run;
  completed stages are not resumable. Proposal errors beyond the handled set
  (incl. `domain.ErrInvalidProposal`) never terminalize → silent loop.
- `handleAgentProposal` logs nothing: the live first post-draft failure is
  currently unobservable from Core logs. Agent Sprite slog is not reachable
  from this shell.
- Proposal per-run uniqueness EXISTS in DB: `chase_proposals_run_idx`
  UNIQUE(tenant_id, run_id). Concurrent duplicate submit → unhandled 23505.
- Evidence search runs Pinecone/Box calls inside `InTenantTx` on the same
  8-connection pool (`DBMaxConns=8`, hardcoded) the consume endpoint uses.
  Pool starvation unproven for a single run; tx-across-calls is a real defect.
- Gmail: BOTH "Delivery accepted" messages are persisted (25 rows total).
  `msg-011` (12:07:48Z) bound to client-acme/inv-acme-001; `msg-012`
  (12:07:51Z) unbound. Each stored with thread_id == its own message ID.
  Gmail fetch parses `threadId` verbatim (`providers/gmail.go` Get) and sync
  copies it without fallback — so Gmail returned distinct thread IDs: the
  corpus sends were not threaded. `ListRecent` also has no pagination
  (25-message window) and aborts the whole sync on any single Get failure.
- Live case facts correct: INV-001 disputed/unpaid, wire/logo separate,
  3 of 4 evidence candidates verified, 1 stale Box version discarded.

## Sequence

### Step 1 — finish read-only recon (no deploy)
- Owner browser glance: in Gmail UI, do msg-011/msg-012 appear in ONE thread or
  two? (Confirms Gmail-side threading; stored values already strongly imply two.)
- Done already: DB ID/thread/binding comparison; tx-boundary inspection.

### Step 2 — diagnostics-only mini-release (behavior unchanged)
Instrumentation, safe fields only (never tokens/bodies/subjects):
- Core consume endpoint: structured log per call — operation, outcome class
  (fresh/replayed/mismatch/error), pool-acquire wait ms, tx duration ms, HTTP
  status. (Pool-acquire timing needs measuring around `InTenantTx` acquisition.)
- Worker `HTTPReplayChecker`: per-attempt outcome class (transport kind /
  HTTP status class), elapsed, attempt count — returned in typed diag, logged
  by worker handlers. No response-body logging.
- Proposal handler: structured log on every failure — run_id, error class
  (typed sentinel name), HTTP status. No payload/body logging.
- Focused tests: log-shape/unit tests where feasible; existing suites green.
- Deploy under its own Owner-signed digest (preflight→migrate(none)→secrets→
  deploy→verify). No stage-skip, no Gmail changes, no terminalization changes.

### Step 3 — direct Worker→Core probe (non-mutating)
- Mint token for replay-safe `pinecone.query` (tenant, run binding empty),
  call the REAL provider-worker HTTP path with `HTTPReplayChecker.Check`
  (throwaway probe program, deleted after; signing key from live.env, never
  printed). Harmless query. Receipt creation is expected/allowed.
- Assert: no run/proposal/email/business mutation. Correlate worker+Core traces.
- Probe fails → STOP: fix consume/network path from traces; no real run.
- Probe succeeds → isolated consume health proven only. Then ONE Owner
  Start review (never Approve) to observe integrated evidence-search path;
  traces distinguish tx/pool contention from other causes. No retry loops.

### Step 4 — consolidated correction release
- Consume root-cause fix (per Step-3 evidence; replay protection NOT weakened).
- Move external provider calls outside long-lived DB transactions in evidence
  search (read tx → provider calls on shared deadline → short write tx),
  preserving evidence/persistence guarantees and transient-failure recording.
- Stage-skip recovery in agent `ExecuteRun`, driven by PERSISTED results:
  - Evidence: reuse per-run persisted refs (re-verified at proposal submit,
    existing behavior); skip re-search when verified refs for this run exist.
  - Draft: recompute via composer from persisted inputs (byte-identical);
    proposal readback is the durable draft proof.
  - Proposal: read-after-ambiguous via `GetProposalByRun`; catch 23505 race →
    re-read existing, verify same submission (digest/payload match) else
    fail closed. Never duplicate proposal/approval.
- Terminalize ALL permanent proposal/run failure classes visibly
  (`ErrInvalidProposal` and every other non-transient class);
  transient stage failures stay stage-local, bounded (existing evidence
  bounds + agent retry only for transient classes).
- Gmail threading fix (prompt21.4 qualifications): chain threadId at send for
  same-conversation corpus messages going forward. Do NOT auto-merge existing
  threads on subject+sender+adjacent timestamps alone — regroup only with
  authoritative evidence (corpus delivery records / threading metadata),
  otherwise Owner one-time dashboard link; preserve original Gmail thread IDs.
  Also: paginate `ListRecent` beyond 25; per-message Get failures skip-one
  BUT remain retry-eligible — record failed message IDs and retry them; never
  advance a watermark/complete marker in a way that permanently loses a
  skipped message.
- Local gates: composer/evidence/replay suites, host targeted + draft/golden
  subsets, store PG tests, race, vet. NO full PG18 suite (release-boundary
  rule from earlier architect direction unless infra changes).

### Step 5 — signed golden-path release + acceptance
- Fresh digest at final HEAD → architect review → Owner signature →
  preflight→migrate→secrets→deploy→verify.
- Owner manual acceptance: Start review → Needs your approval (one persisted
  proposal, exact payload) → Approve & Send → delivered email + Completed.
- Only then record the Hackmas video (Playwright single-take per video plan).

## Guardrails (all steps)
- No credentials in chat/logs/repo/argv. No tokens/bodies/subjects in logs.
- UNKNOWN sends never blind-resend; send path unchanged this plan.
- No commits between digest generation and signature/deploy completion.
- Fail-closed evidence; replay protection never weakened or disabled.
- Fix only demonstrated defects; no checkpoint tables/workflow framework.
