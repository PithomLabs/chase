# CHASE evidence index

All evidence in this directory is from the local deterministic environment
unless explicitly labelled otherwise. Local fixtures and local worker backends
are **not** live provider evidence.

## Current local acceptance transcript (Plan 6.2)

- Command: `task acceptance` (which runs `./scripts/test-db.sh -v`, i.e.
  `go test ./... -count=1 -v` against a disposable Docker PostgreSQL 18
  container).
- Result: exit 0.
  - **97 top-level tests PASS**
  - **156 total PASS events** (including subtests)
  - **0 FAIL**, **0 SKIP**
- Also verified locally:
  - `task test` — exit 0
  - `task test:race` — exit 0
  - `task test:race:db` — exit 0 (race-enabled disposable PostgreSQL 18)
  - `task security:test` — exit 0 (includes durable JTI replay, Option A
    transport, Gmail case binding/sync/UNKNOWN/reconcile tests)
  - `task rls:test` — exit 0 (includes real `Host.Build` unsafe-role rejection)
  - `task config:test` — exit 0 (manifest parser/validation and provisioning
    isolation tests)
  - `task corpus:verify` — exit 0 (`documents=4 messages=6`)
  - `task live:preflight` — exit 1 / **BLOCKED** in this environment; missing
    credentials are listed in `live-preflight-v2.log` (variable names and
    `CONFIGURED`/`MISSING`/`INVALID` only, no values).
- Covers: Owner OIDC membership/state, Google subject binding, durable token
  replay across restarts, Gmail OAuth/revocation, deterministic candidate
  binding, nonce-required sync/checkout, case-scoped retrieval, evidence
  passage/page/hash/SOW verification, Option A Authorization-header transport
  and token-refresh failure, 4xx/UNKNOWN/reconcile/restart safety, durable
  Gmail attempt sweep, API v3 Owner authorization, Flow recovery/restart,
  full-table `NOBYPASSRLS` RLS/FK matrix, runtime-role `Host.Build` rejection,
  worker mode fail-closed tests, external config/parser/provisioning tests,
  UI/CSP + local headless Chrome smoke, and the golden path.
- Historical logs (`acceptance-20261227T*.log`) are preserved as earlier
  snapshots; the counts above reflect the current Plan 6.2 tree. The prior
  Plan 6.1 record lives in `docs/plan6.1-verification.md`; Plan 6.2 verification
  is recorded in `docs/plan6.2-verification.md`.

## Live gates NOT RUN / BLOCKED

The following require Owner authorization, owner-held platform/provider
credentials, Fly/Neon infrastructure, and live accounts; none were fabricated
or represented as passing:

- Four Fly Sprites + Core Machine provisioning and live service dispatch
- Google OIDC live login and Gmail OAuth consent
- Box, Pinecone, Stripe, Resend, and model inference live calls
- Gmail live retrieval/send proof and the explicit Owner Option A/B decision
- Neon PostgreSQL 18 hosted role/migration acceptance
- Real Owner-browser acceptance against deployed Core

The live preflight lists missing environment variable names only. The runbook
is `docs/runbook.md`; Owner actions and corpus delivery are documented in
`docs/owner-action-checklist.md`, `docs/owner-setup-checklist.md`, and
`docs/demo-corpus-delivery.md`.
