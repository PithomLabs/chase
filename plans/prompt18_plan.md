# Prompt 18 Plan — Evidence Resilience: transient verification failures recover without Owner re-click

Status: PLAN ONLY. No implementation until Owner approval.
Source: `plans/prompt18.md` (architect answer). Sequencing: Meta Start
review acceptance (round 9b, pending Owner click) and prompt15 Phase B
(OpenRouter) remain ahead of live deployment of this work; the prompt17
RC-batching workflow governs its commits (autonomous implementation,
one architect inspection at the release candidate, one digest).

## Goal

A transient Box/Pinecone outage during evidence verification must not
routinely force the Owner to start a new review. The same run recovers
within bounded attempts and resumes when the provider recovers, while
deterministically disproven evidence (version/hash/passage mismatch,
unregistered document) still fails closed immediately.

## Success Criteria

- Zero verified candidates caused **only** by transient provider
  failures (429/5xx/timeout/transport/replay_unavailable) → run stays
  recoverable: typed `failed` events persisted, no terminal transition,
  same run resumes on a later claim cycle; bounded by an explicit cycle
  cap after which it terminal-blocks `evidence_check_unavailable`.
- Any permanent evidence failure with zero verified → terminal as today
  (`box_unverifiable` / `evidence_check_unavailable` per existing rules).
- Read-only provider calls (Box verify, Pinecone query) retry via
  `kernel/retry.Runner` with bounded attempts, exponential backoff,
  `Retry-After` honored, fresh Core token per attempt, overall deadline
  preserved. Mutations never enter this path.
- Repeated Box fetches of the same (tenant, file, version, hash) within
  one search execute once; per-candidate validation still runs for every
  candidate.
- Attempt diagnostics (operation, attempt, safe code, elapsed,
  retry-after) logged without bodies, prompts, documents, or credentials.
- All prompt11/12/13/16 invariants intact (see Non-Goals); full PG18 +
  race + gitleaks gates pass at the RC; live Start review passes or
  recovers visibly without an Owner re-click.

## Verified Current State (prompt18 claims checked against code)

- `ProviderClient.doReadOnly` (`internal/providers/worker_client.go`):
  max 2 attempts, fixed 250ms delay, 18s per-attempt budget, existing
  overall-deadline budget-left gate, fresh token per attempt via
  `doJSON` signing. Only Box verify + Pinecone query use it.
- `SearchEvidence` (`internal/app/service.go`): one 35s overall
  deadline; Pinecone TopK=4; candidates verified sequentially in
  `verifyCandidateForRun`, each performing its own `BoxVerify` fetch
  (metadata + ancestry + content download in `LiveBoxOps.Verify`,
  7s per HTTP call). Zero verified + ≥1 transient failure →
  `ErrEvidenceCheckUnavailable`; handler
  (`handleAgentEvidenceSearch`) terminally persists it via guarded
  `FailRunIfActive` + blocked event. ≥1 verified → success regardless
  of other candidates' failures.
- Pinecone-query branch hardcodes `Transient: true`, discarding
  `classifyEvidenceErr`'s transient bit (permanent Pinecone errors are
  misclassified as unavailable-transient today).
- Evidence handler still wraps the whole search in one `InTenantTx`
  (provider calls inside the tx; prompt11's split was deferred, only
  the draft handler was split in prompt13). Rollback discards in-tx
  events; the handler's outside-tx persistence is the durable record.
- Agent `ExecuteRun` is a single synchronous sequence
  (context → evidence → draft → proposal) over a one-shot run token:
  `runClaims` consumes the token nonce per operation call, so the agent
  cannot simply re-POST evidence search with the same token. Recovery
  today = lease expiry (120s) → reclaim with a fresh token (the
  mechanism prompt13 draft-transient already relies on).
- Studio v0.2.12: `kernel/retry.Runner(ctx, Policy, Clock, Sleeper,
  fn(attempt) (Class, retryAfter, err))` with bounded attempts,
  exponential backoff, jitter, deadline, `Retry-After` honored fully
  (never jittered down; exceeding MaxBackoff stops with
  `ErrRetryAfterExceedsCap`); `t1/durable` Runtime already initialized
  in CHASE host (`host.go`: PGStore, River resume enqueue, ClaimTTL)
  and used by the Gmail approval/send Flow via `execb.BindFlow`.
  Evidence search is not a durable flow today.
- No `Retry-After` plumbing exists: live Box/Pinecone HTTP clients
  ignore response headers; `ProviderHTTPError`/`ProviderCallError` and
  the worker envelope `{error, code}` carry no retry hint.
- No per-attempt logging in `providers` (no `slog` in worker client or
  live backends).

## Key Decisions (defaults stated; architect may override at RC review)

1. **Phase 1 recovery = reclaim-based bounded cycles (no token-model
   change).** Transient-only evidence failure: Core records a
   non-terminal `failed` event (outside tx, bounded detached context,
   mirroring prompt13's `recordDraftTransientFailure`), returns
   502 + code `evidence_check_unavailable`; run stays claimed and is
   reclaimable at lease expiry with a fresh token. After K transient
   cycles (default **K=3** recorded transient evidence failures for
   the run) the next transient failure terminal-blocks
   `evidence_check_unavailable` via guarded persistence. Rejected
   alternatives: agent inline retry (blocked by one-shot nonce);
   handler-internal whole-search retry (holds tx across retries and
   blows the 55s agent-client / 60s Core-write ceilings).
2. **Pinecone classification fix:** use `classifyEvidenceErr`'s
   transient bit (no more hardcoded `true`). Permanent Pinecone
   failures with zero verified keep terminal
   `evidence_check_unavailable` (config/account error, not evidence
   disproof — `box_unverifiable` remains reserved for document-level
   permanent failures).
3. **`kernel/retry` adoption limited to `doReadOnly`** with
   Policy{MaxAttempts: 4, InitialBackoff: 250ms, Multiplier: 2,
   MaxBackoff: 5s, JitterFraction: 0}. Deterministic delays keep tests
   exact with injected fake Clock/Sleeper; jitter is a follow-up.
   The existing 18s attempt budget and budget-left gate are preserved
   inside the Runner `fn` (attempt ctx derived per try; budget
   exhausted → Terminal class with last error). `ErrRetryAfterExceedsCap`
   maps back to the last provider error (transient preserved).
   Runner Deadline unset; `ctx` deadline (evidence 35s overall)
   remains the outer bound, checked via ctx in Runner + Sleeper.
4. **`Retry-After` plumbing (safe numeric only):** Live Box metadata/
   content and Live Pinecone HTTP paths capture `Retry-After`
   (delta-seconds or HTTP-date, clamped ≥0, malformed ignored) into
   `ProviderHTTPError.RetryAfter`; worker envelope gains omitempty
   `retry_after_ms` (integer ms) set only on 429/503 mappings; client
   decodes into `ProviderCallError.RetryAfter`. Runner receives it as
   the `retryAfter` return. No raw headers/bodies ever leave the worker.
5. **Box fetch dedup is per-`SearchEvidence`-invocation only**, keyed
   by (BoxFileID, BoxVersionID, ContentHash from the registered
   document — already validated pre-fetch). Both success and failure
   results are cached within the invocation so one outage fails that
   document's candidates once, coherently. All per-candidate local
   checks (registered, version, hash, metadata, passage) still run
   per candidate. No cross-run caching; no trust change.
6. **Diagnostics:** `slog` in `doReadOnly` per attempt
   {operation, attempt, code, elapsed_ms, retry_after_ms} and in the
   evidence handler transient path {run_id, codes summary}. Safe
   enums/numbers only.

## Work Plan

### Commit 1 — providers: kernel/retry + Retry-After plumbing

- `internal/providers/types.go`: add `RetryAfter time.Duration` to
  `ProviderHTTPError` and `ProviderCallError` (additive, omitempty
  semantics; existing constructions unaffected).
- `internal/providers/live_backends.go`: parse `Retry-After` in
  `LiveBoxOps.getJSON` + content download and `LivePineconeOps.doJSON`
  (shared small parser: delta-seconds, else HTTP-date vs now, clamp
  [0, 5m], malformed → 0). Attach to `ProviderHTTPError` on non-2xx.
- `internal/providers/worker_http.go`: envelope gains
  `RetryAfterMs int64` with json tag `retry_after_ms,omitempty`; the
  `ProviderHTTPError` mapping branch sets it from the typed error when
  >0 (429 and 503 mappings). `writeWorkerError` unchanged signature;
  add a variant or extend envelope construction at the mapping site.
- `internal/providers/worker_client.go`: client envelope decode sets
  `ProviderCallError.RetryAfter`; `doReadOnly` rewritten on
  `kernel/retry.Runner` per Decision 3 (Class from
  `isRetryableProviderErr`, retryAfter from typed error, Terminal when
  budget-left gate fails or error permanent; lastErr preserved).
  Add unexported clock/sleep/rand-source fields with production
  defaults for deterministic tests. Per-attempt `slog` diagnostics.
- Tests: policy mapping table (attempt counts, fake-sleeper delays,
  Retry-After honored even when > policy wait, cap-exceeded returns
  last error, permanent stops at attempt 1); fresh-token-per-attempt
  (existing test extended); envelope `retry_after_ms` round-trip;
  malformed/absent header → zero.

### Commit 2 — app+host: dedup, pinecone classification, transient recoverability

- `internal/app/service.go`:
  - `SearchEvidence`: wrap the per-candidate fetch in a per-invocation
    dedup cache (Decision 5): `verifyCandidateForRun` gains a fetch
    closure parameter (or a small fetcher struct) so
    `Providers.BoxVerify` executes once per key; all other candidate
    checks unchanged.
  - Pinecone branch: `Transient` from `classifyEvidenceErr`, no longer
    hardcoded.
- `internal/host/api.go` (`handleAgentEvidenceSearch`):
  - Transient-unavailable path (zero verified, all failures transient,
    or transient Pinecone failure): count prior transient evidence
    `failed` events for the run; if count < K (3), persist a
    non-terminal `failed` event (evidence step per failure stage, safe
    summary detail) via bounded detached context and return
    502 + `code=evidence_check_unavailable` (writeErrCode); **no**
    `FailRunIfActive`. If count ≥ K, terminal-persist as today.
  - Persistence failure on the transient event: log via slog, still
    return 502 transient (run state remains truthful in DB; never
    claim a recorded event that failed to persist beyond the log).
  - Permanent paths unchanged (guarded terminal, prompt13.2 semantics).
- No agent changes required (existing reclaim + structured logging
  cover it); verify `execFailureFields` surfaces
  `evidence_check_unavailable` code from the new 502 body.
- Tests:
  - Host PG: stub provider failing Box with 503 → first cycle records
    `failed` evidence event, run still active; lease-expire + reclaim
    with provider recovered → same run completes evidence and reaches
    drafting (stub inference), proposal submittable. (Mirrors
    `TestDraftTransientFailureVisibleAndRetryable` structure.)
  - Host PG: persistent 503 across K cycles → terminal
    `evidence_check_unavailable`, poll returns nil thereafter.
  - Host PG: permanent-only failures (version_mismatch on all
    candidates) still terminal immediately (existing adversarial
    coverage must stay green).
  - Dedup: counting Box stub asserts exactly 1 fetch per
    (file, version, hash) with 2+ candidates sharing a document, and
    per-candidate passage failures still isolated.
  - Pinecone permanent (stub 400) → terminal, not recoverable cycles.

### Commit 3 — diagnostics completion + durable-flow spike (test-only)

- Attempt-level slog already in Commit 1; add handler transient-path
  log line (run_id, cycle count, codes) if not covered in Commit 2.
- Phase 2 spike (no production wiring): prototype an evidence
  `tdurable` flow in tests only — steps discover → verify-sources →
  validate-passages → persist-refs as checkpoints; transient step
  failure → `ParkWait` with timer; River `EnqueueResume` redelivery;
  `MemoryStore` + one PGStore test proving park/resume across a fresh
  Runtime instance. Deliverable: spike test + a short design note
  appended to this plan (run↔workflow linkage, agent trigger shape,
  Dashboard derivation) for architect decision before any wiring.

### RC gate + deploy (after Meta acceptance + prompt15 Phase B sequencing)

- Full PG18 suite, race on touched packages, gitleaks.
- One architect inspection of the RC; one fresh digest; Owner
  signature; migrate (none expected — no schema change in Phases 1/3;
  durable spike test-only) → secrets → deploy → verify + sprite proof.
- Live acceptance: Start review passes; if Box flakes mid-run, the
  run visibly records transient failures and recovers on reclaim
  without Owner re-click (within K cycles).

## Validation Plan

- Focused units per commit (above), then `./scripts/test-db.sh ./...`,
  `go test -race` on app/agent/providers/host-targeted, gitleaks
  (known FP only).
- Recovery proof (prompt18 requirement): repeated-Box-503 stub test
  shows same-run recovery; stale-evidence tests (version/hash/passage
  mismatch, foreign-tenant, unregistered) prove fail-closed unchanged.
- Highest-risk check: reclaim-cycle test must exercise the real
  ClaimQueuedRun lease-expiry path (not a shortcut status flip), and
  the K-bound terminal test must drive real cycles via Poll/ExecuteRun.

## Risks / Open Questions

- Retry latency after transient failure is bounded by lease remainder
  (≤120s). Acceptable for resilience (invisible-to-Owner recovery);
  shortening lease globally would weaken draft headroom — not proposed.
- K-cycle counting via events is advisory under concurrent reclaim
  races; guarded terminal transition preserves correctness, worst case
  is one extra cycle. Architect may prefer a run-row attempt counter
  (schema change) — default: events-only, no migration.
- `kernel/retry` MaxBackoff is a stop condition: a legitimate
  Retry-After above 5s ends provider-level retries and relies on the
  reclaim cycle. If architect prefers clamp-and-continue, policy must
  be adapted (cap at handler layer) — flagged for RC review.
- Phase 2 durable evidence flow is spike-gated; if the spike shows
  agent-trigger/linkage awkwardness, Phase 1 reclaim model remains
  the production architecture and Phase 2 is shelved with reasons.

## Non-Goals

- No changes to Gmail send/unknown-outcome handling, draft/inference
  classification (prompt13/16), proposal approval binding, or tenant
  isolation/RLS.
- No agent run-token model change; no new cross-run evidence caching.
- No Studio repository changes; consume `kernel/retry` and
  `t1/durable` v0.2.12 as-is. No always-on sprite changes.
- No blind retries of mutations (uploads, sends) — read-only paths only.

## Phase 2 Spike Outcome (Commit 3, test-only)

Spike tests: `TestEvidenceDurableSpikeMemoryStoreParkResume` and
`TestEvidenceDurableSpikePGStoreParkResumeAcrossRestart`
(`internal/host/evidence_durable_spike_test.go`). Both pass: a
four-step definition (discover -> verify-sources ->
validate-passages -> persist-refs) parks on a timer at the transient
step (`StepOut.Park{TimerAt}`), resumes via `DueWakeups` on a fresh
Runtime (and fresh PGStore) instance, sees prior step results through
`StepCtx.Prior`, executes persist exactly once, and PGStore lookups
stay tenant-scoped.

Verified runtime behaviors that shape any production wiring:

- `Create` only records the workflow; `Resume` executes one claim
  turn. A parked workflow's claim stays in flight until ClaimTTL
  (Core default 5s) expires — `Resume` returns typed `*BusyError`
  ("attempt in flight, retry after 5s") until then; River redelivery
  absorbs this in production (spike driver retries on BusyError).
- Claims must share one K6 authority across Runtime instances per
  deployment (host already wires `KS.Idempotency()` + River
  `EnqueueResume` for the Gmail flow; evidence would reuse both).
- Long steps: Resume documents claim renewal as liveness-only, so a
  Box-verification step exceeding ClaimTTL is expected to renew
  rather than lose ownership — confirm with a slow-step spike before
  wiring.
- Permanent step-error semantics were NOT exercised: how a typed
  permanent failure should fail the workflow terminally (vs. attempt
  retries up to MaxAttempts) needs its own probe/design point.

Recommended production shape (separate decision, not implemented):
workflow id deterministic per run (`evsearch_<runID>`), kind
`evidence-search` v1, steps executed in Core over the existing
ProviderClient (no credential change). Agent integration must respect
the one-shot run-token nonce — exactly one evidence operation call
per claim cycle: `agent.evidence.start` (create-or-return-status) on
first cycle, then `agent.evidence.status` once per reclaim cycle
returning pending (parked/running; run event shows retry time from
`WaitTimer`) or refs (completed) or a terminal code (failed). A River
sweep worker (pattern: existing ops sweep workers) drives
`DueWakeups -> Resume` independent of the agent and writes the
dashboard run events on transitions. Persist step uses deterministic
evidence IDs so crash-between-insert-and-checkpoint redelivery is
idempotent. Phase 1's reclaim/K machinery remains the fallback if
this wiring is not taken.

Diagnostics completion: per-attempt provider slog (Commit 1) and
handler transient-cycle slog (Commit 2) landed with their commits;
agent stage/code logging already existed (prompt13). No further
diagnostics work outstanding for Phase 1.
