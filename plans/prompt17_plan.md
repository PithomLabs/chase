# Prompt 17 Plan — Architectural & Workflow Simplification (CHASE-side only)

Status: PLAN ONLY. No implementation until a later explicit approval.
Owner decisions: audit + prioritized recommendations (no first-slice
implementation design beyond the resumable-ops sketch below); CHASE-side
only (Studio changes are recommendations, not designed work);
approval simplification = workflow batching + code-level resumable
operations.

## Audit findings (evidence-grounded)

CHASE-custom generic infrastructure (approx. LOC, non-test):

| Surface | CHASE code | Studio equivalent (v0.2.12) | Verdict |
|---|---|---|---|
| Agent long-poll client, lease/backoff | `internal/agent` (~349) + store claim/lease | `runtime/agent` is an Eino LLM tool-dispatch runtime — wrong shape by design | **Keep CHASE client.** Role 2a is deliberately deterministic (no model/tools/credentials in agent); Studio agent runtime contradicts that boundary. Non-goal. |
| Retry delays / attempt budgets | agent `backoff`, provider nested budgets (`worker_client`) | `kernel/retry.Policy` (Validate/Delay/Delays/Sleep) | Adopt candidate for delay policy only; CHASE keeps attempt loops, fresh-token-per-attempt, and budget nesting. |
| Effect-time spend budgets | broker budget row seeded; flow binding via execb | `runtime/fx` BudgetChecker + broker mapping (`execb.BindBudgets`) | Audit wiring; adopt if not already bound (likely already via host bundle). |
| Idempotency | `request_id` run keys, Gmail send `act_` keys, proposal digest binding | `kernel/idempotency`, `kernel/journal` | Evaluate for proposal/send paths; CHASE keys already carry business semantics (invoice-scoped, outcome-unknown states) — adopt primitives only where they fit without weakening fail-closed states. |
| Approval digest / provisioning ops | `internal/ownerapproval` (~1,069) + `cmd/chase-approve` + `cmd/chase-provision` (~1,370) + `internal/provisioning` (~837) | none equivalent (Studio `operator` is unrelated) | Keep, but simplify operation: resumable ops + RC batching (below). Promotion candidate for Studio operator tooling (P2). |
| Worker error envelope / classification | `providers` worker_codeMessages, typed codes (prompt11/13/16) | `fx` dispatch/providerkit patterns exist | Standardize internally; promotion candidate (P2). |
| Timeout hierarchy | scattered literals across 6 layers (prompt16) | none | Centralize in CHASE (P0-3). |

Workflow pain observed in rounds 6–9 (evidence): per-commit architect
inspection gates, one consumed-operation-per-digest rule forcing a fresh
digest + signature after a transient deploy failure (round 9 → 9b,
Sprite `stopping` 409), approval server spin-up per round. Code changes
themselves were never the bottleneck; ceremony around them was.

## Prioritized recommendations

### P0 — immediate, small, delivery-first (after Meta acceptance unless noted)

1. **Release-candidate batching (workflow-only, immediate).**
   Intermediate commits/tests run locally without digest or inspection
   gates. One RC = frozen HEAD + full gates (PG18, race, gitleaks).
   Architect inspects RC once; one fresh digest binds RC + complete
   live-operation scope; Owner signature once. Regenerate only if RC
   or material scope changes. Exact-payload approval for
   customer-facing sends unchanged.
2. **Resumable provisioning operations (code, next deploy-tooling slot).**
   Design corrected per architect review (`plans/prompt17_review.md`):
   today `RequireApprovedOperation()` calls `ConsumeApproval()`, an
   exclusive one-time marker, so any partial deploy burns the operation
   (round 9 → 9b). Replacement state machine per (digest, operation):
   `unused → in_progress → completed`, persisted in existing state dir.
   - Non-mutating preflight (Fly authentication, binary builds) runs
     **before** consuming the deploy operation — today consumption
     happens first, so even preflight failure burns it.
   - Resume (`in_progress` re-entry) allowed only for the same signed
     digest, same deployment scope, same source/artifact hashes, and
     an unexpired approval. Scope cannot expand: the journal only ever
     records subset completion of the originally approved service list.
   - Reconcile uncertain remote outcomes before repeating any external
     mutation (verify sprite binary/service state; never blindly
     repeat an upload/restart whose outcome is unknown).
   - Concurrent resume attempts prevented (exclusive state lock).
   - A `completed` deployment cannot be replayed.
   - `provision`, `migrate`, `secrets`, and `seed` remain one-shot and
     unchanged.
   Tests: state-machine unit tests (unused/in_progress/completed,
   expired, hash/scope mismatch, concurrent resume); fake-runner
   provisioning test simulating mid-deploy failure (Sprite 409) then
   successful resume under the same digest; preflight-failure test
   proving the operation is not consumed; consumed-op regression for
   migrate/secrets unchanged.
3. **Single-source timeout hierarchy (code, small).**
   One CHASE-owned budget definition (provider 30s < worker write 40s <
   Core→worker 45s < agent→Core 55s < Core write 60s < lease 120s)
   referenced by all six call sites instead of scattered literals, so
   future tuning cannot drift layers out of order. No behavior change.

### P1 — adopt Studio primitives where they fit (spike-gated, after demo)

4. **`kernel/retry` delay policy adoption spike** for agent backoff and
   provider attempt sleeps. Gate: spike must preserve fresh-token-per-
   attempt, nested budgets, and typed classification; otherwise keep.
5. **Budget wiring audit**: confirm `execb.BindBudgets` is actually
   bound in the host bundle; if absent, wire it (broker row already
   seeded) — no new CHASE budget machinery.
6. **`kernel/idempotency`/`journal` evaluation** for proposal submit
   and Gmail send paths. Gate: must preserve `gmail_outcome_unknown`
   fail-closed semantics and exact-payload approval binding.

### P2 — promotion candidates for Studio (recommendations only, no design)

7. Lease-claim long-poll worker pattern (claim → bounded execute → typed
   terminal reporting) as a Studio runtime/agent-adjacent primitive.
8. Digest-bound multi-operation provisioning with resumable journal —
   if P0-2 proves out in CHASE, propose generalizing into Studio
   operator/provisioning tooling.
9. Typed worker error-envelope + classification conventions from
   prompt11/13/16 as an `fx`/providerkit standard.

## Explicit non-goals

- No Miniapp Studio repo changes designed or required by this plan;
  CHASE consumes v0.2.12 libraries as-is.
- No adoption of `runtime/agent` (Eino tool-dispatch) for Role 2a.
- No weakening of security invariants: tenant isolation/RLS, evidence
  provenance, fail-closed evidence, exact-payload Owner approval,
  digest binding, zero-CLI credential handling.
- No framework redesign, no new abstraction layers without a spike
  proving fit, no always-on/infrastructure changes, no provider or
  model changes (prompt15 Phase B sequence unaffected).
- No approval for live mutations from this plan; every deploy still
  needs its RC-bound digest + Owner signature.

## Sequencing vs demo milestone

Meta Start review acceptance (round 9b) and prompt15 Phase B
(OpenRouter) come first — ahead of code-level prompt17 work
(architect review, `plans/prompt17_review.md`). P0-1 (workflow/RC
batching) can apply immediately at no cost. P0-2/P0-3 land in the next
tooling slot after the golden path passes. P1 spikes are post-demo.
P2 is backlog for Studio maintainers.

Outcome handling when the pending Start review lands (pre-applied per
the approved sequencing):

- Reaches approval screen → Phase A passes; prompt15 Phase B
  (OpenRouter swap) is next, still ahead of prompt17 code work.
- Drafting blocks with a typed class → diagnose from events/logs as
  usual; no digest ceremony changes until the fix RC.
- Evidence `replay_unavailable` terminal → fresh Start review (new
  run); the P1 token-consume issue stays deferred per prompt16 review.

## Risks / open questions for architect review

- Resumable deploy journaling must not become a scope-expansion loophole:
  journal entries only attest completion of already-approved services
  under the same digest; any scope change still needs a fresh digest.
- `kernel/retry` Policy semantics (classes, caps, sleeper injection) may
  not express CHASE nested attempt budgets; spike decides, keep-custom
  is an acceptable outcome.
- Version pin: sibling Studio source (0.2.12) vs module cache — verify
  against the exact `v0.2.12` modules in `go.mod` before any adoption.
