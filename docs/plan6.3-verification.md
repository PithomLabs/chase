# Plan 6.3 local verification record

All commands were run by the coding agent in this workspace on 2026-12-27.
Repository baseline HEAD is `03f426f` (local commits only; no git remote);
Plan 6.3 changes are present in the working tree. Local fixtures, fake platform
APIs, connector gateway doubles, and local provider doubles are **LOCAL PASS**
only. No live provisioning, deployment,
OAuth consent/mutation, corpus delivery, provider mutation, Gmail send, or
Owner-browser live acceptance was performed.

## Local gate matrix

| Gate | Command | Result |
|---|---|---|
| Static/build | `task deps:verify fmt vet build` | **LOCAL PASS** |
| Hermetic tests | `task test` | **LOCAL PASS** |
| Hermetic race | `task test:race` | **LOCAL PASS** |
| Config/provisioning tests | `task config:test` | **LOCAL PASS** |
| Full PG18 acceptance | `./scripts/test-db.sh -v` | **LOCAL PASS** — 113 top-level tests, 172 pass events, 0 failures, 0 skips |
| Race PG18 suite | `task test:race:db` | **LOCAL PASS** — exit 0, no race warnings |
| Security gate | `task security:test` | **LOCAL PASS** — 40 pass events, 0 failures |
| RLS/role gate | `task rls:test` | **LOCAL PASS** — 30 pass events, 0 failures |
| Corpus metadata | `task corpus:verify` | **LOCAL PASS** — `documents=4 messages=6` |
| Admission decision | `task admission:check` | **LOCAL PASS** |
| Local config | `chase-config init/validate/status --profile local` | **LOCAL PASS** — all required local settings CONFIGURED |
| Real-Core local browser flow | `TestBrowserDryRunRealCoreFullLocalFlow` | **LOCAL PASS** — fresh sign-in, Gmail connect/sync, thread mapping persistence, evidence, proposal, exact approval, Option A send via local doubles, receipt/reload |
| Real-Core blocked browser state | `TestBrowserDryRunRealCoreBlockedState` | **LOCAL PASS** — truthful blocked state for expired Gmail authorization |
| Stub-API Chrome smoke | `TestBrowserSmokeSignInPermissionAndCaseStates` | **LOCAL PASS** |
| Live preflight | `task live:preflight` (`plans/evidence/live-preflight-v3.log`) | **BLOCKED** — names/statuses only; required live settings missing through authorized acquisition |
| Read-only live plan | `owner:live:plan` (`plans/evidence/live-plan-v3.log`) | **BLOCKED** — no plan digest saved because required live configuration is incomplete; no mutation |

## Plan 6.3 verification coverage

- **F-01 genuine plan-bound Owner authorization:** canonical SHA-256 digest
  over targets (Core app, four Sprite names, Neon project/branch), operations,
  migrations, secret key names only, seed actions, issue/expiry, and manifest
  fingerprint; OIDC + Owner-held browser ECDSA P-256 key registration and
  signature verification (private JWK rejected); single-use operation
  consumption; rejection of ambient `CHASE_OWNER_AUTHORIZATION`, agent-written
  approvals, unsigned files, wrong scope, expired approval, and changed plan.
- **F-02/F-06 acquisition/provenance/path safety:** Fly CLI auth/org/Sprite/
  connector discovery, Neon CLI auth/PG18 project discovery, authenticated
  Owner identity cross-check, connector gateway URL discovery for
  Box/Pinecone/Stripe/Resend/OpenAI-compatible model, no ambient env import,
  per-key provenance enforcement, symlink rejection, 0700/0600 permissions,
  atomic writes, exclusive markers, generated private keys only in `keys/`,
  redacted status/errors, and parser-only dotenv handling.
- **F-04/F-05 provisioning semantics:** verified flyctl v0.5.42 Sprite/secret
  command contracts; scoped Neon branch/database/migration-owner/`read_write`
  runtime role CLI contract; all-service staged secrets via stdin only;
  explicit deploy activation; migration/secrets/deploy prerequisite markers;
  no secret values in argv/logs; taskfile-only migration DSN and control-plane
  keys.
- **Option A Gmail completion (LOCAL PASS):** vaulted Core-only refresh token,
  trusted Google HTTPS endpoint validation/no redirects, pinned
  `gmail.googleapis.com` transport origin and redirect rejection, send and
  reconciliation Authorization headers, 400/401/403/404/429 definite
  not-applied classification, 5xx/transport ambiguity, missing thread ID,
  malformed success, DB-failure/recorder surfacing, durable attempt sweep on
  dedicated ops River queue, UNKNOWN→APPLIED reconciliation, restart without
  blind resend, exact payload/single-use approval, and no secret leakage.
- **Real provider seed contracts (compile/contract LOCAL PASS; live NOT RUN):**
  Box tenant-root/re-document upload through connector gateway with real
  version IDs and content SHA-256 verification; Pinecone Documents API index
  creation/upsert/query payload and provenance metadata validation; Stripe SaaS
  test product/price reuse without touching invoice payment state;
  `host.SeedLive` registers only real Box document references and no synthetic
  Gmail rows.
- **R1–R10 preserved:** all existing R1–R10 regression tests remain in the
  full acceptance/security/RLS suites and passed with zero skips.

## Live status — BLOCKED / NOT RUN

Read-only discovery in this environment found:

- Fly CLI authentication and organization `isagani-mendoza-sprites-2`
  (including existing Sprite `chase` used only as a connector probe); existing
  Fly Sprite connector grants for Box, Pinecone, Stripe, and Resend.
- Neon CLI authentication and a PG18 Neon project; a dedicated `chase`
  branch/database/roles is planned for the authorized provision operation.
- No model-provider connector connection yet.

Required live settings currently missing through authorized acquisition:

- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` — no existing authorized Google
  OAuth client is discoverable through the authenticated Fly/Neon/gcloud
  platform APIs or connectors; standard OAuth client creation requires Google
  Cloud Console browser interaction and manual secret transfer, which the
  zero-CLI/no-copy policy prohibits. Reported `BLOCKED` rather than asking the
  Owner to copy a client secret.
- `INFERENCE_BASE_URL` — no OpenAI-compatible model connector grant is
  connected; the Owner may authorize one through the Fly dashboard browser
  connector flow, after which `owner:config:init` discovers its gateway URL
  without credential copying.
- `CHASE_CLIENT_SENDER_EMAILS` — controlled sender email address(es) are an
  Owner business decision for the corpus/case binding, not a secret.

Because required live configuration is incomplete, `owner:live:plan` does not
emit a digest and no genuine Owner approval can be bound. Per the hard-stop
rules, no live mutation was performed: no Neon branch/role changes, no Fly app
or Sprite creation, no secrets staged, no deployment, no provider seeding, no
OAuth/Gmail changes, no provider calls, no corpus delivery, and no live send.
All live gates remain `BLOCKED`/`NOT RUN`. `CHASE_GMAIL_SEND_MODE` remains
`disabled`; Option A live send requires all local gates, live OAuth/Gmail
verification, deployment authorization, and final exact-payload UI approval.
