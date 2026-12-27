## Outcome

**Local implementation and dry run: `LOCAL PASS`.**  
**Live provisioning/deployment: `BLOCKED` by the hard-stop rules before any live mutation.**

## What was completed

- **F-01 — genuine plan-bound Owner authorization**
  - Removed the ambient `CHASE_OWNER_AUTHORIZATION=approved` gate.
  - Added canonical SHA-256 deployment plan digest binding targets, operations, migrations, secret key names, seed actions, issued/expiry times, and manifest fingerprint.
  - Added loopback OIDC approval server with PKCE/state/nonce and Owner browser-held non-extractable ECDSA P-256 signing key.
  - Every mutation operation verifies plan drift/signature/scope/expiry and consumes a single-use marker.
  - Added prerequisite markers so `deploy` requires completed migration + staged secrets, and `seed` requires completed deploy.
- **F-02/F-06 — configuration acquisition and path safety**
  - Replaced ambient environment copying with provenance-checked acquisition adapters for Fly CLI, Neon CLI, authenticated identity agreement, and Fly Sprite connector gateway discovery.
  - Added `internal/safeio` with symlink rejection, `0700`/`0600` enforcement, atomic `O_NOFOLLOW` writes, and exclusive single-use markers.
  - Generated private keys remain only in `~/.chase/keys/`; general env files reject them.
  - Added per-key provenance validation and redacted status/errors.
- **F-04/F-05 — Fly/Sprites/Neon provisioning**
  - Verified installed flyctl v0.5.42 command contracts; corrected Sprite service registration/org flags, added binary upload via `sprites exec --file`, public worker URL handling, JSON URL discovery, multipart connector upload, and staged-secret activation flow.
  - Added Neon CLI branch/database creation, migration-owner role, scoped `read_write` runtime role, and DSN handling through protected state.
  - Unified secret staging through `chase-provision secrets` and delegated `scripts/keys-provision.sh` to it.
- **Option A completion**
  - Added trusted Google endpoint validation/no-redirect handling, pinned `gmail.googleapis.com` transport origin, 429 definite not-applied classification, dedicated Gmail-attempt sweep River queue, and additional safety tests.
  - Added live seed/provider contract code: real Box tenant-root/document upload with content hash verification, Pinecone Documents API index/upsert/query, Stripe SaaS test product/price reuse, and `host.SeedLive` without synthetic Gmail rows.
  - Added real-Core local PostgreSQL 18 headless-Chrome browser dry run covering sign-in, Gmail connect/sync, thread mapping persistence, evidence, proposal, exact approval, Option A local send, receipt, reload, and blocked state.
- **Documentation updated**
  - `docs/owner-config-guide.md` (new), `docs/plan6.3-verification.md` (new), `docs/owner-action-checklist.md`, `docs/owner-setup-checklist.md`, `docs/runbook.md`, `docs/architecture.md`, `docs/remediation-register.md`, `docs/recovery.md`, `plans/evidence/README.md`, `README.md`.

## Final local verification

Evidence: `plans/evidence/acceptance-20261227T151949Z.log`, `security-20261227T151949Z.log`, `rls-20261227T151949Z.log`, `race-db-20261227T151949Z.log`.

- `task deps:verify fmt vet build`: **PASS**
- `task test`: **PASS**
- `task test:race`: **PASS**
- `task config:test`: **PASS**
- PG18 acceptance: **113 top-level tests / 172 pass events / 0 failures / 0 skips**
- `task security:test`: **40 pass events / 0 failures**
- `task rls:test`: **30 pass events / 0 failures**
- `task test:race:db`: **PASS**
- `task corpus:verify`, `task admission:check`: **PASS**
- Local config init/validate/status: **PASS**
- Real-Core local browser dry run + blocked state: **LOCAL PASS**
- R1–R10 regression coverage preserved.

## Live discovery and blockers

Read-only discovery (`plans/evidence/live-discovery-v3.log`) found:

- Fly CLI authentication, org `isagani-mendoza-sprites-2`, existing Sprite `chase` (used only as a connector probe; preserved), and existing Box/Pinecone/Stripe/Resend connector grants.
- Neon CLI authentication and PG18 project `test`; no branch/roles/DSNs created.
- Existing unrelated Miniapp Studio projects/apps untouched.
- No model-provider connector connected.

`owner:live:preflight` (`live-preflight-v3.log`) and `owner:live:plan` (`live-plan-v3.log`) remain **BLOCKED** because these required live settings are still missing through authorized acquisition:

1. **`GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET`** — no existing Google OAuth client is discoverable through authenticated platform/connector APIs. Standard OAuth client creation requires Google Cloud Console browser interaction and secret transfer, which the zero-CLI/no-copy policy prohibits. Reported `BLOCKED`; did not ask for manual secret copying.
2. **`INFERENCE_BASE_URL`** — no OpenAI-compatible model connector grant connected. The Owner can authorize one through the Fly dashboard browser connector flow (e.g. `https://fly.io/dashboard/isagani-mendoza-sprites-2/sprites/connectors/new?type=openai&sprite=chase`); then `owner:config:init` can discover the gateway URL without credential copying.
3. **`CHASE_CLIENT_SENDER_EMAILS`** — controlled Gmail sender address(es) are an Owner business decision for corpus/case binding, not a secret.

Because required live configuration is incomplete, no valid plan digest was saved, no genuine Owner plan approval was bound, and **zero live mutations were performed**: no Neon branch/roles, no Fly apps/Sprites, no secrets staged, no deployment, no provider seeding, no OAuth/Gmail changes, no corpus delivery, and no live Gmail send. There is no live CHASE URL yet. `CHASE_GMAIL_SEND_MODE` remains `disabled`; Option A live send remains gated on local gates, live OAuth/Gmail verification, genuine deployment authorization, and final exact-payload UI approval.
