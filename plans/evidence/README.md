# CHASE evidence index

All evidence in this directory is from the local deterministic environment
unless explicitly labelled otherwise. Local fixtures and local worker backends
are **not** live provider evidence.

## Final local acceptance transcript

- Latest: `acceptance-20261227T060821Z.log`
  - Command: `task evidence` (which runs `./scripts/test-db.sh -v -run 'TestGoldenPath|TestRole2A|TestTenantRLS|TestDashboardBlocked|TestPaymentClaim|TestStripe|TestHostBuild|TestGmailSync|TestWebhook|TestEmbeddedUI'`)
  - Result: exit 0, all selected tests PASS.
  - Contains: golden path through Role 2a long-poll → evidence search/Box verification → draft → proposal → Flow `TxApprovalAs` → Gmail effect; tenant RLS isolation; blocked UI reasons; payment-claim fail-closed; missing-evidence fail-closed; Gmail OAuth refresh/retrieval extension; Stripe/Resend local demos; signed webhook dedupe; embedded UI contract.
- Earlier `acceptance-20261227T060430Z.log` is retained (append-only evidence); it predates the final log-line/test additions and is superseded by the latest log.

## Full suite results (exact commands)

- `task test` — exit 0 (hermetic; PG-backed tests skip without `TEST_CHASE_DATABASE_URL`)
- `task test:race` — exit 0
- `task test:db` — exit 0 (disposable Docker PostgreSQL 18, all packages OK)
- `./scripts/test-db.sh -json` (same PG18 lane with JSON accounting) — **pass=36 fail=0 skip=0**, exit 0
- `task test:race:db` — exit 0 (disposable Docker PostgreSQL 18, race enabled)
- `task deps:verify fmt vet build corpus:verify` — exit 0
- `task acceptance` — exit 0
- `task live:preflight` — exit 1 / **BLOCKED** in this environment; missing owner credentials are listed in `live-preflight-v1.log` (variable names only, no values).

## Live gates NOT RUN / BLOCKED

The following require owner-held credentials, Fly/Neon infrastructure, and live provider accounts; none were fabricated or represented as passing:

- Four Fly Sprites + Core Machine provisioning and live service dispatch
- Google OIDC live login and Gmail OAuth consent
- Box, Pinecone, Stripe, Resend, and model inference live calls
- Gmail live retrieval/send proof and the December 28, 2026 end-of-day Asia/Manila Owner decision if the API v3 Gmail credential path fails
- Neon PostgreSQL 18 hosted acceptance

The live preflight lists the exact missing environment variable names. The runbook is `docs/runbook.md`.
