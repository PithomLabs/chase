# CHASE runbook (local and owner-terminal)

## Local deterministic path

```sh
task deps:verify
task fmt
task vet
task build
task test
task test:race
task test:db
task test:race:db
task acceptance
task corpus:verify
task evidence
```

`task test:db` and `task test:race:db` start a disposable PostgreSQL 18 container
with the canonical Miniapp Studio digest and remove it via trap. `task test`
and `task test:race` are hermetic; PostgreSQL-backed tests skip with an explicit
`TEST_CHASE_DATABASE_URL unset` reason.

## Owner-terminal live gates

```sh
task live:preflight
```

The preflight prints only variable names. Missing credentials cause
`LIVE GATES BLOCKED/NOT RUN` and exit nonzero; it never prints secret values.
Live gates remain owner-terminal and are not satisfied by local fixtures.

Required configuration categories (see README for the complete list):
- PostgreSQL 18 connection (`CHASE_DATABASE_URL`, `CHASE_DB_MODE=neon` in the
  live environment)
- Core and component identity configuration (`CHASE_CORE_SIGNING_KEY`,
  `CHASE_CORE_SIGNING_KID`, `CHASE_CORE_PUBLIC_KEYS`, `CHASE_AGENT_PRIVATE_KEY`,
  `CHASE_AGENT_PUBLIC_KEY`, `CHASE_PROVIDER_PUBLIC_KEY`,
  `CHASE_NOTIFICATION_PUBLIC_KEY`, `CHASE_INFERENCE_PUBLIC_KEY`)
- Google OAuth/OIDC and Gmail configuration (`GOOGLE_CLIENT_ID`,
  `GOOGLE_CLIENT_SECRET`, `CHASE_GMAIL_KEY`, `CHASE_GMAIL_KEY_VERSION`,
  `CHASE_GMAIL_SEND_MODE`)
- Provider Worker credentials (`BOX_ACCESS_TOKEN`, `PINECONE_API_KEY`,
  `PINECONE_INDEX_HOST`, `STRIPE_SECRET_KEY`, `STRIPE_PRICE_ID`)
- Notification credentials (`RESEND_API_KEY`)
- Inference credentials (`INFERENCE_BASE_URL`, `INFERENCE_API_KEY`,
  `INFERENCE_MODEL`)

## Deployment/process notes

- Provision the Core Machine and four separate Sprites through the owner's
  approved deployment process; do not merge Provider and Notification Workers.
- Personal Agent Sprite must be configured always-on (sleep/autostop/suspension
  disabled for the demonstration) and must receive no provider or database
  credentials.
- Provider Worker runs Box, Pinecone, and Stripe integrations only.
- Notification Worker runs Resend only.
- Inference Worker runs the configured model only and has no database or
  provider credentials.
- Gmail authorization is separate from Google OIDC login. Gmail tokens stay in
  Core, encrypted by `internal/security.GmailVault` (AES-256-GCM, key version
  stored with ciphertext). Never place tokens in agent context, logs, banners,
  or worker environments.

## Gmail live proof decision deadline

The review's hard deadline is December 28, 2026, end of day Asia/Manila. Prove
the v0.2.12 API v3 path for both Gmail retrieval and approved sending. If the
exact Gmail OAuth credential path cannot be proven safely, stop that dependency
and obtain the Owner's explicit decision between:

- **A. Temporary bounded Core-owned Gmail transport exception** (retain
  `sdk.Flow` + `sdk.TxApproval`; no raw HTTP in handlers, no Role 2a send, no
  approval bypass), or
- **B. Reduced no-send demonstration** (Gmail retrieval, evidence-backed
  draft, exact-payload approval, no claimed real Gmail send).

Do not silently choose A or B.

## Evidence honesty

Use `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, or `NOT RUN` per gate. Local fixtures
and local worker backends never count as live provider success.
