# Prompt 13 — Draft step fails silently every cycle (round 6 live diagnosis)

Status: DIAGNOSIS COMPLETE, fix scope proposed, awaiting architect/Owner direction.
Round 6 code (prompt12) is deployed and pushed (`9e553ce`).

## What happened live (run_57a4306103d2ff5e, 2026-12-28 23:33–23:39 PST)

Owner clicked Start review. The run produced 92 events over 8 reclaim
cycles (~60s apart, lease expiry), then terminally failed
`evidence_check_unavailable` on cycle 9 when one Pinecone query hit
`replay_unavailable` (persisted correctly by the prompt11 handler).

Per cycle, from `chase_agent_run_events`:

- `gmail.retrieving` completed (9 messages)
- `correspondence.preflight` completed (**9 eligible messages**) — prompt12
  Commit A works live; the round-5 identity blocker is gone.
- `evidence.searching` completed (4 candidates)
- `evidence.verifying` completed (3 verified) — evidence path healthy
  8/8 cycles (prompt11 tx-split + budgets working).
- Then silence for ~55s until the next reclaim. No draft/proposal event
  was ever recorded.

## Root cause (structural, confirmed by code + logs)

The step after verification is the agent's draft call
(`POST /internal/agent/draft`). It fails **every cycle**, deterministically,
and no layer logs it:

- Core `handleAgentDraft` returns the error via `writeErr` with no slog
  and no run event (only `inference_empty_response` persists terminal).
- Agent `Run` loop discards `ExecuteRun` errors silently (sprite logs show
  startup lines only).
- Inference worker server logs nothing per request.

Corroborating signals (not proof of the exact sub-cause):

- Inference sprite wakes/hibernates on cycle cadence with ~30s activity
  per call — consistent with the live backend's 20s HTTP timeout being
  consumed (OpenAI-compatible `POST {INFERENCE_BASE_URL}/chat/completions`
  in `LiveInferenceOps.Infer`, `liveClient` timeout 20s), or with token
  consume latency on a cold sprite.
- Token nonce rows show `agent.draft` consumed every cycle but almost no
  `infer` consumes retained (rows are cleaned on expiry; weak evidence).
- Draft handler still calls inference **inside** `InTenantReadTx`
  (connection held across the whole external call), unlike the evidence
  path which prompt11 split out of its transaction. Pool is 8; held-conn
  pressure during a ≤30s call is a plausible contributor to the
  intermittent `replay_unavailable` class seen on evidence too.

Exact sub-cause (downstream timeout vs HTTP error vs consume failure) is
unknowable from current logs — that invisibility is itself the defect to
fix first.

## Proposed fix scope (prompt13 implementation, needs approval)

1. **Draft tx-split (root cause class fix):** read run/invoice/client/
   evidence/messages in a short tx, commit, then call inference outside
   any transaction (mirror `SearchEvidence`). Validate response after.
2. **Draft diagnosability:** classify `Inference.Draft` errors
   (ProviderCallError code / ProviderHTTPError status) at Core; slog
   `{run_id, code, status}` (no secrets/prompt content); record a
   `proposal.drafting` event carrying the typed detail on failure.
3. **Terminal semantics for permanents only:** empty draft already
   terminal (`agent_empty_draft`). Add terminal `agent_inference_failed`
   for permanent classes (upstream 4xx, invalid response); keep
   transient classes (timeout/5xx/replay_unavailable) reclaimable but
   now visible via (2). Architect to confirm class list.
4. **Agent observability:** `Run` loop logs `ExecuteRun` failures
   (run id + error) so sprite logs name the failing step immediately.
5. Tests: tx-split equivalence (golden path), draft failure classification
   + event persistence (transient stays active/visible; permanent
   terminals), agent log line unit coverage where feasible.

Explicitly out of scope unless architect directs: replay-consume
instrumentation and always-on sprites (deferred P1 from prompt12),
inference backend/provider changes.

## Acceptance

Fresh digest round (prompt12 flow), deploy, Owner Start review reaches
the approval screen; if draft still fails, the UINow shows the typed
cause at `proposal.drafting` and sprite/Core logs name it.
