# Prompt 13 Plan — Draft-step tx-split, classification, observability

Source diagnosis: `plans/prompt13.md`. Architect review:
`plans/prompt13_review.md` (APPROVED WITH REQUIRED CLARIFICATIONS).
Owner decisions (Q&A, this session): transient failures get a visible
event each attempt; Neon migration-password rotation is the first live
action under the round-7 digest; two commits, digest after both.

## Established live facts (round 6, run_57a4306103d2ff5e)

- Correspondence preflight passes live (9 eligible messages, every cycle).
- Evidence search + Box verification pass live (3 verified, 8/8 cycles).
- Draft step fails deterministically every cycle, silently: no event, no
  log at Core, agent, or inference worker. Exact sub-cause unknown.
- Tx-split is approved as corrective improvement, **not** claimed as
  proven root cause.

## Step 0 — Neon migration password rotation (separate authorized action)

Exposure: migration URL printed by a failed local `psql` attempt into this
machine's session log (round-6 diagnosis). Only the migration role is
affected; runtime role untouched.

1. Source `NEON_API_KEY` (currently absent from `~/.chase/live.env`, keys
   dir, and login env). Investigation first: how provisioning obtained it
   at provision time; sanctioned config flow (`chase-config` acquire)
   writes missing values locally. If the key cannot be sourced without
   the Owner handling raw secrets in chat/terminal, STOP and surface
   options (Owner creates an API key in the Neon console and stores it
   via the local acquire prompt — value never enters chat or logs).
2. Execute rotation as the **first mutation under the signed round-7
   digest** (after both commits, before migrate): add a
   `chase-provision rotate-password` path using the existing NeonClient
   (reset role password API), value held in memory only, updating
   `CHASE_MIGRATION_DATABASE_URL` in `~/.chase/live.env` in place.
   Never printed, never argv.
3. Verify: new credential authenticates (connect + version query);
   old credential rejected. Both checks report booleans only.

## Commit 1 — Draft tx-split + retry classification + envelope

1. `handleAgentDraft` restructure (mirror `SearchEvidence`):
   - Phase 1 (short read tx): run/invoice/client, verified evidence refs,
     prompt construction inputs. Commits.
   - Phase 2 (no tx): `Inference.Draft` outside any transaction;
     empty-check (`ErrAgentEmptyDraft`) and `ValidateInferenceResponse`
     after return.
   - Same authorization (run claims, nonce consume, evidence-required
     gate) and same response shape on success.
2. Retry classification fix (review §2A, confirmed bug):
   `retryableProviderCode` gains explicit `upstream_http_4xx -> false`
   (today outer 502 makes permanent 4xx retryable) and
   `inference_invalid_response -> false`.
3. Worker envelope (review §2A): in `worker_http.go` inference handler,
   non-empty validation failures return
   `writeWorkerError(502, "inference_invalid_response")` with a safe
   message; `workerCodeMessages` entry added. No raw bodies.
4. Core classification helper for draft errors (typed code, not outer
   HTTP status alone):

   | Class | Treatment |
   |---|---|
   | `inference_empty_response`, `inference_invalid_response`, `upstream_http_4xx`, other `upstream_http_*` 4xx-family permanents | Terminal `agent_inference_failed` (empty keeps `agent_empty_draft`) |
   | `upstream_http_429`, `upstream_http_5xx`, timeout, transport, `replay_unavailable`, other | Transient (retryable via reclaim) |

  typed via `*providers.ProviderCallError.Code` /
   `*providers.ProviderHTTPError` status fallback.

## Commit 2 — Draft lifecycle events, UI diagnosis, agent logging

1. Observable lifecycle (review §2B/§2C, Owner Q1 = visible per attempt):
   - `proposal.drafting` **running** recorded at phase-1 commit.
   - Success: **completed** (short tx after inference).
   - Transient failure: failure-detail event (`status="failed"`, typed
     safe detail, no bodies/prompts/tokens) persisted in a separate
     short tx with bounded detached context; run stays active and
     reclaimable; never rendered as terminal blocked.
   - Permanent failure: guarded `FailRunIfActive` + **blocked** event
     atomically (existing `persistRunFailure`), codes
     `agent_empty_draft` / `agent_inference_failed`.
2. `domain.BlockedMessage` + JS `blockedFallbacks`: add
   `agent_inference_failed` ("Generated response could not be prepared —
   owner review required." or architect-worded equivalent in code).
3. UI (`eventsCard`): render `ev.detail` (safe typed text) under the
   step; transient `failed` pill labeled as retrying, distinct from
   terminal blocked. Dashboard blocked derivation stays keyed on run
   status/error_code only (transient events cannot mint a blocked state).
4. Agent logging (review §2D): `Run` loop logs `ExecuteRun` failures via
   `slog` with `run_id`, `stage` (context/evidence/draft/proposal from
   the existing wrap prefixes), `http_status` and typed `code` when
   available. Core `writeErr` gains a `code` field for classified agent
   errors so the agent logs the typed code, never raw provider text.
   No prompts, bodies, tokens, or raw error strings beyond stage/code.
5. Tests:
   - Classification table (Commit 1 helper + `retryableProviderCode`).
   - Tx-split: golden draft path unchanged; draft succeeds with
     inference stub while asserting inference is called with no open tx
     (stub observes via a test seam or handler-level fake conn counter).
   - Host PG: transient inference failure → `failed`-detail event
     recorded, run still active, reclaimable; permanent → run
     `failed/agent_inference_failed` + single blocked event, poll
     returns nil; empty → existing terminal test still passes.
   - Agent unit: log-field extraction (stage/status/code) from
     representative `ExecuteRun` errors; error text bodies never logged.
   - UI: `eventsCard` detail rendering covered by existing browser/
     dry-run harness where feasible, else syntax + reasoned review.

## Gates (after both commits)

- Full PG18 suite (`scripts/test-db.sh ./...`) PASS.
- Race on touched packages (app, agent, providers, host targeted).
- `gitleaks detect` clean except known adjudicated FP
  (`plans/compaction.md:76`).

## Round 7 deploy (fresh digest, Owner signature)

Generate digest → Owner signs at localhost:8099 → **rotate migration
password + verify (Step 0)** → migrate → secrets → deploy → verify →
sprite restart/start-time proof (all four) → Core healthz warm-up →
Owner Start review.

Acceptance: run reaches the Owner approval screen; or, if drafting
still fails, UI shows the typed cause at `proposal.drafting` and
Core/agent logs name the class — no silent loop. Do not approve/send
as verification.

## Out of scope

Always-on inference sprite, broad replay instrumentation, inference
provider/backend changes, runtime-role rotation, unrelated infra.
