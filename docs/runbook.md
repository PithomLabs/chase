# CHASE runbook (coding-agent operations)

This runbook is for the **coding agent**. The Owner is browser/chat-only and must never run CLI commands or paste credentials. Owner actions are listed in `docs/owner-setup-checklist.md` and `docs/owner-action-checklist.md`.

## Local deterministic path (coding agent)

```sh
task deps:verify fmt vet build
task test
task test:race
task test:db
task test:race:db
task acceptance
task security:test
task rls:test
task corpus:verify
```

`task test:db` and `task test:race:db` start a disposable PostgreSQL 18 container
with the canonical Miniapp Studio digest and remove it via trap. `task test`
and `task test:race` are hermetic; PostgreSQL-backed tests skip with an explicit
`TEST_CHASE_DATABASE_URL unset` reason. Flow sweep/restart recovery tests and
their local-only limits are recorded in `docs/recovery.md`.

## Coding-agent live preparation

The coding agent runs the preflight and reports only setting names with
`CONFIGURED`, `MISSING`, or `INVALID`; values are never printed:

```sh
task live:preflight
```

Identity setup is agent-run and zero-Owner-CLI:

- `task keys:provision` generates Core/Agent Ed25519 identities into a private
  temp directory and installs them through the authenticated Fly CLI/API.
  Values are never printed or logged.
- If the coding agent lacks Fly authentication, it may launch the
  browser-mediated `task owner:fly-auth` flow. If the coding agent has no
  display for browser login, the Owner supplies `FLY_API_TOKEN` through the
  platform-provided secret channel (Fly dashboard + agent-runner environment or
  secret input); the coding agent reads the env var only and never prints it.
- Workers hold only Core public verification keys. They do not need private
  identity keys; they consume Core-issued tokens with durable JTI replay checks.

Owner setup uses the browser/dashboard steps in
`docs/owner-setup-checklist.md`; no Owner terminal step exists.

## Deployment/process notes

- Provision the Core Machine and four separate Sprites through the approved
  deployment process; do not merge Provider and Notification Workers.
- Personal Agent Sprite must be always-on (sleep/autostop/suspension disabled
  for the demonstration) and receives no provider or database credentials.
- Provider Worker runs Box, Pinecone, and Stripe integrations only.
- Notification Worker runs Resend only.
- Inference Worker runs the configured model only and has no database or
  provider credentials.
- Gmail authorization is separate from Google OIDC login. Gmail tokens stay in
  Core, encrypted by `internal/security.GmailVault` (AES-256-GCM, key version
  stored with ciphertext). Never place tokens in agent context, logs, banners,
  or worker environments.
- Core runtime uses `CHASE_DATABASE_URL` with a NOBYPASSRLS, non-table-owner
  role; migrations use separate `CHASE_MIGRATION_DATABASE_URL` owner role.

## Gmail live proof decision deadline

The review's hard deadline is December 28, 2026, end of day Asia/Manila.
Gmail Option A/B is an Owner chat decision. Live Gmail send stays disabled
(`CHASE_GMAIL_SEND_MODE=disabled`) until the Owner explicitly chooses between:

- **A. Temporary bounded Core-owned Gmail transport exception** (retain
  `sdk.Flow` + `sdk.TxApproval`; no raw HTTP in handlers, no Role 2a send, no
  approval bypass; requires the bounded transport implementation before live
  send), or
- **B. Reduced no-send demonstration** (Gmail retrieval, evidence-backed
  draft, exact-payload approval, no claimed real Gmail send).

Do not silently choose A or B.

## Evidence honesty

Use `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, or `NOT RUN` per gate. Local fixtures
and local worker backends never count as live provider success. The coding
agent records evidence; the Owner only reviews browser states and makes
explicit product decisions.
