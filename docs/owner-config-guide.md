# CHASE Owner Configuration Guide (zero-CLI, agent-managed)

This guide explains how CHASE configuration, credentials, deployment
authorization, and the live browser experience work. The Owner never runs
terminal commands, never edits `.env` files, and never copies or pastes
credentials. The coding agent performs all Taskfile operations and manages the
protected external configuration.

## 1. External configuration architecture

All sensitive state lives outside the repository under `~/.chase/`:

- `live.env` — agent-managed live runtime/control values (mode `0600`).
- `local.env` — agent-managed local-only values (mode `0600`); never loads
  live credentials.
- `keys/` — generated Ed25519 Core/Agent identity files (mode `0600`), kept
  outside the general env files.
- `state/` — provenance, saved deployment plan, Owner public key, signed
  approvals, single-use operation markers, and approval audit (mode `0600`).

The directory is mode `0700`; symlinks, wrong permissions, duplicate keys,
unknown keys, malformed values, and inherited-environment conflicts are
rejected. Writes use same-directory temporary files with `O_EXCL|O_NOFOLLOW`
and atomic rename. Secret values are never printed in status, errors, logs,
evidence, or command arguments. The versioned manifest
`config/chase-config.json` defines every variable once with profile
applicability, required/optional status, secret classification, format rule,
destination service allowlist, and acquisition source.

## 2. How configuration is acquired

`owner:config:init` runs `cmd/chase-config init --profile live|local` and:

1. Creates/refreshes the protected directory structure and generated
   Core/Agent/Gmail keys (private keys stay in `keys/`, never `live.env`).
2. Discovers authenticated Fly state (`fly auth whoami`, organizations, existing
   CHASE apps/sprites) and Neon state (`neon me`, PG18 project, branch,
   endpoint host) using the existing authenticated CLI contexts. The Owner
   identity is accepted only when the authenticated Fly/Neon account emails
   agree.
3. Reuses existing Fly Sprite connector grants for Box, Pinecone, Stripe,
   Resend, and (when connected) an OpenAI-compatible model connector by
   reading the gateway URLs from `fly sprites connectors list`. No provider API
   keys are copied into CHASE; the Sprites call the connector gateway inside
   Fly's trusted `sprite.internal` network and the gateway attaches provider
   credentials. The default OpenAI-compatible model identifier is
   `gpt-4o-mini` unless overridden by an authorized connector/configuration.
4. Derives the Core Fly URL and OAuth redirect URIs from the approved app name.
5. Records per-key acquisition provenance in `state/provenance-live.json`. A
   value present in `live.env` without declared provenance is discarded and
   reported `BLOCKED`; ambient process environment values are never imported.
6. Reports `CONFIGURED` / `MISSING` / `INVALID` names only. Missing credentials
   that require a browser/manual secret transfer are reported `BLOCKED`
   instead of asking the Owner to copy values.

Values populated after the initial discovery by authorized operations:

- Neon branch/database/role provisioning writes runtime and migration DSNs plus
  branch metadata into the protected live configuration using Neon CLI; the
  migration-owner DSN is taskfile-only and never sent to Core or workers. Core
  receives only the runtime `NOBYPASSRLS` DSN and `CHASE_SKIP_STARTUP_MIGRATIONS=true`;
  migration is a separate authorized operation.
- Fly Sprite provisioning records the actual worker URLs and core URL.
- Provider seeding creates/reuses the Stripe SaaS test product/price and Box
  tenant root, recording their IDs with connector provenance.
- Box demo PDFs are uploaded through the provider Sprite connector gateway;
  the four real Box file/version IDs and PDF-byte SHA-256 hashes are written to
  Neon and Pinecone. No synthetic Gmail rows are ever inserted.

## 3. What remains a genuine Owner browser/chat action

- **Google OAuth/Gmail consent (browser):** sign in to CHASE with the
  authorized Owner Google account and use Connect Gmail. Gmail requires its own
  Google OAuth consent; the Google Workspace connector is unavailable.
- **Google OAuth client prerequisite:** if no existing authorized platform
  integration can supply a Google OAuth client for the required redirect URIs
  and Gmail scopes, live deployment stops `BLOCKED`. The Owner is not asked to
  copy a client secret into chat or a file.
- **Model provider connector (browser, only if missing):** Box/Pinecone/Stripe/
  Resend connectors already exist in this environment and are reused. No model
  connector is currently connected; authorize an OpenAI-compatible model
  connector through the Fly dashboard connector browser flow if instructed by
  the coding agent.
- **Controlled sender identity (chat/browser business decision):** confirm the
  controlled Gmail sender address(es) for `CHASE_CLIENT_SENDER_EMAILS`; this is
  not a secret.
- **Deployment authorization (browser approval page):** review the saved
  read-only plan and approve with the Owner-held browser key.
- **Controlled corpus delivery (Gmail browser UI):** send the 14 prepared
  messages / 5 threads per `docs/demo-corpus-delivery.md` when the coding agent
  confirms readiness.
- **Final exact-payload approval (CHASE browser UI):** approve the exact
  recipient, subject, body, evidence, and digest once. Option A live send stays
  disabled until all preceding gates pass.

## 4. Taskfile orchestration (coding agent only)

- Local: `owner:local:configure`, `owner:local:status`, `owner:local:verify`.
- Configuration: `owner:config:init`, `owner:config:validate`,
  `owner:config:status`, `config:test`.
- Live plan/approval: `owner:live:plan`, `owner:live:approve`.
- Live mutations: `owner:live:provision`, `owner:live:migrate`,
  `owner:live:secrets`, `owner:live:deploy`, `owner:live:seed` — each verifies
  the saved plan digest and Owner-signed approval before acting.
- Read-only live checks: `owner:live:verify`, `owner:live:status`,
  `owner:live:rollback` (best-effort status only; no destructive rollback).
- `owner:full-setup` generates the read-only plan digest and stops for genuine
  Owner approval before any external mutation.
- `keys:provision` delegates to the unified staged-secret path; it requires
  genuine plan approval and never prints values.

## 5. Deployment authorization trust model

`owner:live:plan` writes a canonical deployment plan containing targets (Core
app, four Sprite names, Neon project/branch), operations, migration file list,
secret **key names only**, authorized seed actions, issue/expiry timestamps,
and the manifest fingerprint, then computes a deterministic SHA-256 digest.

`owner:live:approve` starts a loopback OIDC approval server. The Owner signs in
with the authorized Google account (OIDC PKCE/state/nonce, restricted to the
configured Owner email/subject), receives a one-time approval challenge, and a
non-extractable ECDSA P-256 key is generated in the browser page. The Owner
registers the public JWK (private JWK components are rejected) and signs the
exact approval payload displayed on the page. The signed approval and public
key are stored in `~/.chase/state/`.

Every mutation command (`provision`, `migrate`, `secrets`, `deploy`, `seed`)
recomputes the current plan digest from live configuration, verifies the saved
plan is unchanged, verifies the Owner's signature against the registered public
key, checks operation scope and expiry, and atomically consumes a single-use
marker per operation. Replays, expired approvals, changed plans, ambient
environment variables, and unsigned/agent-written approval files are rejected.

Trust boundary note: the approval server is a local loopback service run by the
coding agent; the private signing key is generated non-extractable inside the
Owner's browser page and its public key can be registered only after a fresh
OIDC login restricted to the configured Owner account. There is no external
trusted ChatGPT/platform approval integration available in this environment,
and same-UID filesystem access on the coding-agent host cannot be made
adversarial-agent-proof without an OS/hardware-backed passkey boundary. This is
reported transparently; genuine live approval has not been requested or
fabricated, and live deployment remains stopped while required configuration
is incomplete.

No copy of credentials is requested from the Owner at any point.

## 6. Current environment status

- Read-only discovery succeeded for Fly CLI auth, Neon CLI auth, and existing
  Fly Sprite connector grants for Box, Pinecone, Stripe, and Resend.
- Local dry run, secure config/provenance tests, Option A local transport, and
  the real-Core local PostgreSQL 18 headless-Chrome flow are recorded in
  `docs/plan6.3-verification.md`.
- Live provisioning, deployment, Google OAuth/Gmail, provider live calls,
  corpus delivery, and final send remain `BLOCKED`/`NOT RUN` until the missing
  required settings are acquired through an authorized mechanism and genuine
  Owner plan approval is completed. Status output never contains values.
