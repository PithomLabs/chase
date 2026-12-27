# CHASE evidence index

All evidence in this directory is from the local deterministic environment
unless explicitly labelled otherwise.
Local fixtures and local worker backends
are **not** live provider evidence.

## Final local acceptance transcript

- Latest: `acceptance-20261227T101320Z.log`
  - Command: `task evidence` (which runs `./scripts/test-db.sh -v`, i.e.
    `go test ./... -count=1 -v` against a disposable Docker PostgreSQL 18
    container)
  - Result: exit 0.
**57 top-level tests PASS**, **100 total PASS events**
    (including subtests), **0 FAIL**, **0 SKIP**.
- Covers: Owner OIDC membership/state tests, Core-issued token and
    cross-component attacks, Gmail OAuth identity/disconnect, case-scoped
    retrieval, evidence passage/page/hash verification, live adapter
    contract tests, API v3 Owner authorization, durable Flow sweep/resume
    wiring, Flow UNKNOWN persistence, worker/webhook contracts, full
    22-table `NOBYPASSRLS` RLS/FK matrix, UI/CSP tests, and the golden path.
- Older logs (`acceptance-20261227T060430Z.log`,
    `acceptance-20261227T060821Z.log`) are preserved append-only historical
    runs and are superseded by the latest log.

## Exact full-suite commands and results

- `task test` — exit 0 (hermetic; PostgreSQL-backed tests skip without
  `TEST_CHASE_DATABASE_URL`)
- `task test:race` — exit 0
- `task test:db` — exit 0 (disposable Docker PostgreSQL 18, all packages OK)
- `./scripts/test-db.sh -json` — exit 0; **pass=100 events (57 top-level +
  43 subtests), fail=0, skip=0**
- `task test:race:db` — exit 0 (disposable Docker PostgreSQL 18, race enabled)
- `task deps:verify fmt vet build corpus:verify` — exit 0
- `task acceptance` — exit 0 (complete PG18 suite)
- `task live:preflight` — exit 1 / **BLOCKED** in this environment; missing
  owner credentials are listed in `live-preflight-v2.log` (variable names only,
  no values).

The test-count reconciliation requested by the review: earlier reports mixed
top-level tests with Go test events (including subtests). The current PG18
run reports both explicitly: **57 top-level tests** and **100 pass events**
including subtests.

## Live gates NOT RUN / BLOCKED

The following require owner-held credentials, Fly/Neon infrastructure, and
live provider accounts; none were fabricated or represented as passing:

- Four Fly Sprites + Core Machine provisioning and live service dispatch
- Google OIDC live login and Gmail OAuth consent
- Box, Pinecone, Stripe, Resend, and model inference live calls
- Gmail live retrieval/send proof and the December 28, 2026 end-of-day
  Asia/Manila Owner Option A/B decision
- Neon PostgreSQL 18 hosted acceptance
- Real browser DOM/E2E test (no browser automation dependency in this
  environment); UI HTTP/CSP/static tests and CSP-enforced browser delivery
  remain required live verification

The live preflight lists the exact missing environment variable names.
The
runbook is `docs/runbook.md`; Owner browser steps and the corpus delivery
packet are `docs/owner-setup-checklist.md` and
`docs/demo-corpus-delivery.md`.
