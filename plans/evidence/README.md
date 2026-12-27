# CHASE evidence index

All evidence in this directory is from the local deterministic environment
unless explicitly labelled otherwise. Local fixtures, fake Fly/Neon APIs,
connector gateway doubles, and local worker/provider backends are **not** live
provider evidence.

## Current local acceptance transcript (Plan 6.3)

- Command: `./scripts/test-db.sh -v` (equivalent to `task acceptance` against a
  disposable Docker PostgreSQL 18 container).
- Result: exit 0.
  - **113 top-level tests PASS**
  - **172 total PASS events** (including subtests)
  - **0 FAIL**, **0 SKIP**
- Also verified locally:
  - `task deps:verify fmt vet build` — exit 0
  - `task test` — exit 0
  - `task test:race` — exit 0
  - `task test:race:db` — exit 0 (race-enabled disposable PostgreSQL 18)
  - `task config:test` — exit 0
  - `task security:test` — exit 0 (40 pass events, 0 failures; includes
    plan-bound approval, Option A transport/classification/endpoint safety,
    durable JTI replay, Gmail binding/sync/UNKNOWN/reconcile tests)
  - `task rls:test` — exit 0 (30 pass events, 0 failures; includes real
    `Host.Build` unsafe runtime-role rejection)
  - `task corpus:verify` — exit 0 (`documents=4 messages=6`)
  - `task admission:check` — exit 0
  - Local config: `chase-config init/validate/status --profile local` — exit 0
  - Real-Core local browser flow:
    `TestBrowserDryRunRealCoreFullLocalFlow` and
    `TestBrowserDryRunRealCoreBlockedState` — PASS on real local Core + PG18
    with local OAuth/provider doubles
  - Stub-API Chrome smoke: `TestBrowserSmokeSignInPermissionAndCaseStates` —
    PASS
- Covers Plan 6.3 additions: canonical plan digest and Owner-held-key
  signature verification/single-use consumption; ambient env rejection and
  plan-drift rejection; symlink-safe protected file I/O; acquisition
  provenance and connector gateway discovery; Fly/Neon CLI command contracts;
  scoped Neon branch/database/roles; connector gateway mode for
  Box/Pinecone/Stripe/Resend/inference with no credential headers; Pinecone
  Documents API payload/metadata validation; Option A 429 not-applied,
  trusted Google endpoint/no-redirect, pinned Gmail origin; migration/secret
  staging markers; real-Core browser sign-in/connect/sync/thread mapping/
  evidence/proposal/approval/send/receipt/reload and blocked Gmail state.
- Historical logs (earlier timestamps) are preserved as snapshots; the counts
  above reflect the current Plan 6.3 tree. Plan 6.2 baseline record lives in
  `docs/plan6.2-verification.md`; Plan 6.3 verification is recorded in
  `docs/plan6.3-verification.md`.

## Live discovery and gates — BLOCKED / NOT RUN

Read-only discovery (`live-discovery-v3.log`, values and secrets never
printed):

- Fly CLI authentication and org `isagani-mendoza-sprites-2` discovered;
  existing Sprite `chase` used only as a read-only connector probe; existing
  Fly Sprite connector grants for Box, Pinecone, Stripe, and Resend discovered.
- Neon CLI authentication and PG18 project `test` discovered; dedicated
  `chase` branch/database/roles were not created.
- Existing unrelated Miniapp Studio projects/apps were not modified.
- Required live configuration remains incomplete via authorized acquisition:
  Google OAuth client credentials (`GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET`),
  model connector settings (`INFERENCE_BASE_URL`), and controlled sender
  email(s) (`CHASE_CLIENT_SENDER_EMAILS`). `live-preflight-v3.log` and
  `live-plan-v3.log` record names/statuses only; no plan digest was saved and
  no live mutation was performed.
- Live gates **BLOCKED / NOT RUN**: Neon branch/roles/migration; Fly Core app
  and four Sprite provisioning; staged secrets/deploy; Box/Pinecone/Stripe/
  Resend/Inference live calls; Google OIDC/Gmail OAuth consent and live
  retrieval; Gmail live send; real Owner-browser acceptance. Option A remains
  the selected target, `CHASE_GMAIL_SEND_MODE=disabled`, and no live send may
  occur without all local gates, live OAuth/readiness verification, genuine
  Owner plan approval, and final exact-payload UI approval.

The live preflight lists setting names and `CONFIGURED`/`MISSING`/`INVALID`
only. The runbook is `docs/runbook.md`; Owner browser actions, configuration
architecture, and corpus delivery are documented in
`docs/owner-action-checklist.md`, `docs/owner-setup-checklist.md`,
`docs/owner-config-guide.md`, and `docs/demo-corpus-delivery.md`.
