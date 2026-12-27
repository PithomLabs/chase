# Plan 6.2 local verification record

> Historical baseline for Plan 6.2 at commit `03f426f`. Plan 6.3 supersedes
> these counts and adds plan-bound approval, acquisition provenance, connector
> gateway reuse, Option A safety work, and the real-Core browser dry run; see
> `docs/plan6.3-verification.md`.

All commands were run by the coding agent in this workspace on 2026-12-27.
Local fixtures, fake platform APIs, and local provider doubles are **LOCAL PASS**
only; no live provisioning, deployment, OAuth consent, corpus delivery, provider
call, or Gmail send was performed.

| Gate | Command | Result |
|---|---|---|
| Static/build | `task deps:verify fmt vet build` | **LOCAL PASS** |
| Hermetic tests | `task test` | **LOCAL PASS** |
| Hermetic race | `task test:race` | **LOCAL PASS** |
| Config/provisioning tests | `task config:test` | **LOCAL PASS** |
| Full PG18 acceptance | `task acceptance` | **LOCAL PASS** — 97 top-level tests, 156 pass events, 0 failures, 0 skips |
| Race PG18 suite | `task test:race:db` | **LOCAL PASS** — exit 0, no race warnings |
| Security gate | `task security:test` | **LOCAL PASS** — 35 pass events, 0 failures; includes Option A transport/refresh failure, JTI replay, Gmail binding/sync/UNKNOWN/reconcile tests |
| RLS/role gate | `task rls:test` | **LOCAL PASS** — 30 pass events, 0 failures; includes `Host.Build` unsafe runtime role rejection and 25-table RLS/FK matrix |
| Corpus metadata | `task corpus:verify` | **LOCAL PASS** — `documents=4 messages=6` |
| Admission decision | `task admission:check` | **LOCAL PASS** |
| Local Chrome smoke | `TestBrowserSmokeSignInPermissionAndCaseStates` | **LOCAL PASS** |
| Live preflight | `task live:preflight` | **BLOCKED / NOT RUN** — setting names plus `CONFIGURED`/`MISSING`/`INVALID` only |

## Implemented Plan 6.2 coverage verified locally

- R1 candidate-specific distractor-safe Gmail binding and negation guard.
- R2 mandatory stable Google `sub` binding for Gmail OAuth callback.
- R3 explicit nonce / `Idempotency-Key` for Gmail sync and Stripe checkout
  with no time-based logical-key fallback.
- R4 recorder errors surfaced and durable `EffectID` persistence on
  unknown/failed Gmail actions.
- R5 durable `chase_gmail_send_attempts` guard and Core sweep on the existing
  ops River client promoting stale pending provider attempts to UNKNOWN.
- R6 corrected `rls:test` selection and real `Host.Build` rejection tests for
  superuser/BYPASSRLS/table-owner runtime roles with separate migration DSN.
- R7 worker mode fail-closed behavior (no silent local default).
- R8 Google revocation on Gmail disconnect with bounded timeout and audit.
- R9 bounded `BindApproval` context.
- R10 refreshed evidence index and live-preflight names-only log; corrected
  remediation-register test references.
- Option A bounded Core-owned Gmail OAuth transport with vaulted token refresh,
  `Authorization: Bearer` injection via isolated pinned-origin transport,
  authenticated send and reconcile, token-refresh failure handling, and
  duplicate-prevention/UNKNOWN/reconcile/recovery coverage.
- Unified agent-managed external configuration (`config/chase-config.json`,
  `~/.chase/{live,local}.env`, `~/.chase/keys/`), safe parser/validator,
  service-partitioned rendering, and approval-gated provisioning Taskfile
  targets.

## Remaining Owner/live gates — BLOCKED / NOT RUN

- Explicit Owner authorization of the consolidated read-only live plan.
- Fly/Neon provisioning and deployment, real OAuth/Gmail consent, provider
  credentials/connections, controlled corpus delivery, live adversarial checks,
  Owner-browser acceptance, top-up/final rehearsal, and Option A exact-payload
  live send approval.
- Gmail live send stays disabled until all Option A gates pass; Option B
  remains an explicit Owner decision, not an automatic fallback.
- If implementation verification had not reached satisfactory completion within
  24 hours of implementation start, the escalation checkpoint requires stopping
  and reporting blockers/paths to the Owner rather than silently deferring.
