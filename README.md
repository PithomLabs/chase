# CHASE

**Get paid. Without chasing.**

CHASE is a Go-native Miniapp built on **Miniapp Studio v0.2.12** under module
path `github.com/pithomlabs/chase`.

The January 1 demonstration is one coherent business transaction: a client
disputes invoice INV-001; CHASE resolves the single governing SOW, finds and
verifies the controlling evidence in Box through Pinecone discovery, drafts a
contextual response through the constrained Inference Worker, obtains the
Owner's exact-payload approval in a durable API v3 Flow, and records the
approved Gmail send. Stripe and Resend are separate supporting demonstrations.

## Governing status

- G-01 (Miniapp Studio stale-`PENDING` ownership) is fixed in published
  Miniapp Studio v0.2.12. This repository does not modify Miniapp Studio.
- CHASE is a Go-native API v3 Miniapp: it uses `sdk.Command`, `sdk.Job`,
  `sdk.Flow`, `sdk.Approval`, `sdk.TxApproval`, `sdk.Effect`, and typed
  `sdk.Capability`/`sdk.ReadCapability` contracts. It does not try to enable
  writes in declarative MiniappSpec v1.
- Role 2a (Personal Agent) proposes only; Role 2b (CHASE Core) owns authority,
  validation, state, and execution.
- Provider, Notification, and Inference Workers are constrained infrastructure
  with separate credential boundaries.
- F1 (operator session issuance) is not part of CHASE and remains untouched.

## Layout

- `cmd/chase-core/` — Core HTTP server, API v3 host, single-screen UI
- `cmd/chase-agent/` — Role 2a Personal Agent long-poll client
- `cmd/chase-provider-worker/` — Box / Pinecone / Stripe constrained worker
- `cmd/chase-notification-worker/` — Resend-only notification worker
- `cmd/chase-inference-worker/` — model-only inference worker
- `cmd/chase-config/` — agent-managed external config init/validate/status/render/plan
- `cmd/chase-provision/` — gated Fly/Neon provisioning and live operations helpers
- `cmd/chase-keygen/` — 0600 Ed25519 identity generator for Core/Agent
- `internal/domain/` — pure business vocabulary and rules
- `internal/store/` — PostgreSQL schema, migrations, RLS, repository
- `internal/app/` — Miniapp Studio API v3 registration and approval Flow
- `internal/host/` — Core composition, HTTP API, sessions, seed
- `internal/providers/` — ordinary Go provider extensions and worker contracts
- `internal/security/` — Gmail token vault and Core/Agent Ed25519 service tokens
- `internal/ownerconfig/` — versioned config manifest parser/validator/service renderer
- `internal/provisioning/` — Fly/Neon provisioning helpers (secrets via stdin only)
- `internal/evidence/` — deterministic PDF extraction and demo corpus
- `internal/agent/` — Role 2a long-poll and proposal runner
- `docs/` — instruction discovery, architecture record, corpus notes

## Taskfile-first commands (coding-agent operations)

```sh
task deps:verify     # module identity + go mod verify
task fmt
task vet
task build
task test            # hermetic unit tests
task test:race      # hermetic race tests
task test:db        # full suite on disposable Docker PostgreSQL 18
task test:race:db   # full race suite on disposable Docker PostgreSQL 18
task acceptance      # golden path + RLS + blocked reasons + webhooks
task evidence        # capture local acceptance evidence under plans/evidence/
task corpus:verify   # deterministic corpus metadata
task config:test     # external config/provisioning isolation tests
task live:preflight  # CONFIGURED/MISSING/INVALID setting names only (never prints values)
task keys:provision  # agent-run Core/Agent Ed25519 provisioning (never prints keys)
task owner:fly-auth  # browser-mediated Fly auth fallback initiated by coding agent
task owner:config:init      # agent-managed external config population
task owner:config:validate  # live config validation (names/status only)
task owner:live:plan        # read-only provisioning/deployment plan
task owner:full-setup       # validate + plan, then stop for Owner authorization
```

External live/local configuration lives outside the repository at
`~/.chase/live.env` and `~/.chase/local.env` (0600), managed by the coding
agent from authorized platform/connector/OAuth sources; generated identities
live in `~/.chase/keys/`. The versioned non-secret manifest is
`config/chase-config.json`. The Owner never edits `.env`, runs terminal
commands, or copies credentials. `owner:full-setup` and all live mutation tasks
require explicit Owner authorization after the read-only plan.

The UI has a local headless-Chrome smoke test (`TestBrowserSmokeSignInPermissionAndCaseStates`)
using the environment's existing Chrome binary; if unavailable it skips with a
truthful `NOT RUN` reason. The final live Owner-browser acceptance checklist is
in `docs/owner-setup-checklist.md`.

Local database tests require Docker and use the canonical PostgreSQL 18 image
digest. Live Fly/Neon/provider gates require owner-held credentials and are
never satisfied by local fixtures.

## Environment (names only; never commit values)

Core: `CHASE_DATABASE_URL`, `CHASE_MIGRATION_DATABASE_URL`, `CHASE_DB_MODE=local|neon`,
`CHASE_CORE_SIGNING_KEY`, `CHASE_CORE_SIGNING_KID`,
`CHASE_CORE_PUBLIC_KEYS`, `CHASE_AGENT_PUBLIC_KEY`,
`CHASE_PROVIDER_PUBLIC_KEY`, `CHASE_NOTIFICATION_PUBLIC_KEY`,
`CHASE_INFERENCE_PUBLIC_KEY`, `CHASE_OWNER_GOOGLE_SUB`, `CHASE_CLIENT_SENDER_EMAILS`,
`CHASE_GMAIL_SEND_MODE=disabled|option-a|local`,
`CHASE_TENANT_ID`, `CHASE_OWNER_EMAIL`, `CHASE_HTTP_ADDR`,
`CHASE_PROVIDER_WORKER_URL`, `CHASE_NOTIFICATION_WORKER_URL`,
`CHASE_INFERENCE_WORKER_URL`, `CHASE_GMAIL_BASE_URL`, `CHASE_GMAIL_KEY`,
`CHASE_GMAIL_KEY_VERSION`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`,
`GOOGLE_ISSUER`, `GOOGLE_AUTH_URL`, `GOOGLE_TOKEN_URL`,
`GOOGLE_TOKENINFO_URL`, `CHASE_OIDC_REDIRECT_URL`,
`CHASE_GMAIL_REDIRECT_URL`.

Workers: `CHASE_CORE_PUBLIC_KEYS`, `CHASE_CORE_URL`, `CHASE_AGENT_PRIVATE_KEY`,
`CHASE_HTTP_ADDR`, `CHASE_PROVIDER_MODE=local|live`,
`CHASE_NOTIFICATION_MODE=local|live`, `CHASE_INFERENCE_MODE=local|live`,
`CHASE_OWNER_EMAIL`, `BOX_ACCESS_TOKEN`, `PINECONE_API_KEY`,
`PINECONE_INDEX_HOST`, `PINECONE_NAMESPACE_PREFIX`, `STRIPE_SECRET_KEY`,
`STRIPE_PRICE_ID`, `RESEND_API_KEY`, `RESEND_FROM`, `INFERENCE_BASE_URL`,
`INFERENCE_API_KEY`, `INFERENCE_MODEL`.

Webhooks: `STRIPE_WEBHOOK_SECRET`, `RESEND_WEBHOOK_SECRET`.

## Known limits

- The Owner is browser/chat-only; Taskfile commands are coding-agent operations. No Owner CLI or secret entry is required.
- Live Fly/Neon/OIDC/Box/Pinecone/Stripe/Resend/Gmail paths are NOT RUN in
  the sandbox without owner credentials; provisioning and deployment targets
  fail closed without authorized platform access and explicit approval.
- Option A bounded Core-owned Gmail OAuth transport is implemented and locally
  tested; live send remains disabled until all four Owner/live gates pass.
- Gmail send is wired through the API v3 `sdk.Flow` + `sdk.TxApprovalAs` +
  `sdk.Effect` path. Option A uses the isolated bounded Core-owned Gmail OAuth
  transport adapter because Miniapp Studio's generic `fx.Conn` intentionally
  rejects caller-supplied Authorization headers. Gmail retrieval remains a
  Core-owned extension (`internal/host/gmail.go`). Option B is an explicit
  fallback decision, not an automatic switch.
- The local worker backends are explicitly labelled local reference fixtures;
  they are never reported as live provider success.
- The published t1 v0.2.12 module contains a test-only import of the retired root
  `store` package; `go mod tidy -e` is used to resolve the module graph without
  modifying Miniapp Studio.
- Local Flow recovery evidence and limitations are recorded in `docs/recovery.md`;
  live Fly/Neon recovery, deployment, corpus delivery, and provider verification
  remain `BLOCKED`/`NOT RUN` until Owner authorization.
