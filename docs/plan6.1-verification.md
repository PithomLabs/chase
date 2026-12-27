# Plan 6.1 local verification record

All commands below were run by the coding agent in this workspace on
2026-12-27. Local fixtures and local worker doubles are labelled **LOCAL PASS**
only; live provisioning/deployment/provider actions were not performed and
remain **BLOCKED / NOT RUN**.

| Gate | Command | Result |
|---|---|---|
| Module/static/build | `task deps:verify fmt vet build` | **LOCAL PASS** (`all modules verified`, clean gofmt, vet/build exit 0) |
| Hermetic tests | `task test` | **LOCAL PASS** |
| Hermetic race tests | `task test:race` | **LOCAL PASS** |
| Full PG18 acceptance | `task acceptance` (`./scripts/test-db.sh -v`) | **LOCAL PASS** — 81 top-level tests, 133 pass events, 0 failures, 0 skips |
| Race PG18 suite | `task test:race:db` (`./scripts/test-db.sh -race`) | **LOCAL PASS** — exit 0, no race warnings |
| Security gate | `task security:test` | **LOCAL PASS** — 19 pass events, 0 failures |
| RLS/role gate | `task rls:test` | **LOCAL PASS** — 27 pass events, 0 failures |
| Corpus metadata | `task corpus:verify` | **LOCAL PASS** — `documents=4 messages=6` |
| Admission decision | `task admission:check` | **LOCAL PASS** (documented N/A for standalone host) |
| Local browser smoke | `TestBrowserSmokeSignInPermissionAndCaseStates` (included in `task test` / `task acceptance`) | **LOCAL PASS** — headless local Chrome verified 401 sign-in, 403 permission, ready case, unbound-thread confirmation UI, and escaping |
| Live configuration preflight | `task live:preflight` | **BLOCKED / NOT RUN** — 0 CONFIGURED, 37 MISSING, 0 INVALID; setting names only, no values printed |

## Notes

- The acceptance log includes the new tests for NEW-01..NEW-10, local Chrome
  browser smoke, preflight format/no-secret validation, keygen permissions,
  Gmail case binding/nonce sync, draft evidence boundary, SOW hash mismatch,
  durable replay across worker restart, 4xx/UNKNOWN/reconcile Flow behavior,
  mid-reconcile restart, periodic sweep registration, stuck-workflow redrive,
  failed-enqueue error propagation, pending-Flow restart recovery, and runtime
  role separation.
- Full local logs were captured outside the repository at
  `/tmp/opencode/task-acceptance-final.log`,
  `/tmp/opencode/task-race-db-final.log`,
  `/tmp/opencode/task-security-final.log`,
  `/tmp/opencode/task-rls-final.log`, and
  `/tmp/opencode/live-preflight-current.log`.
- Owner-browser acceptance, Fly/Neon deployment, Google OAuth/Gmail consent,
  Box/Pinecone/Stripe test/Resend/model live calls, corpus delivery, and final
  exact-payload approval remain Owner gates. Gmail Option A/B remains the
  Owner's decision, and `CHASE_GMAIL_SEND_MODE` stays `disabled` until then.
