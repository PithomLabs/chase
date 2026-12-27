# CHASE runbook (coding-agent operations)

This runbook is for the **coding agent**. The Owner is browser/chat-only and
must never run CLI commands, edit `.env` files, or paste credentials. Owner
actions are listed in `docs/owner-action-checklist.md` and
`docs/owner-setup-checklist.md`.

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
task config:test
task corpus:verify
```

`task test:db` and `task test:race:db` start a disposable PostgreSQL 18
container with the canonical Miniapp Studio digest and remove it via trap.
`task test` and `task test:race` are hermetic. Flow sweep/restart and
reconciliation recovery tests are documented in `docs/recovery.md`.

## Unified configuration (coding agent only)

Configuration is an agent-managed external bundle under `~/.chase/`:

- `~/.chase/live.env` and `~/.chase/local.env` (mode `0600`; directory `0700`);
- generated Ed25519 key files under `~/.chase/keys/` (mode `0600`), outside the
  general env file;
- versioned non-secret manifest `config/chase-config.json` in the repository,
  defining each key once with profile, required/optional status, secret
  classification, format validation, destinations, and acquisition source.

The parser never `source`/`eval`s shell code, rejects duplicate/unknown keys,
format errors, and conflicting inherited environment variables, and never
prints values. Per-service rendering keeps credential scopes isolated: Core,
Personal Agent, Provider Worker, Notification Worker, Inference Worker, and
Taskfile-only control-plane settings each receive only their manifest-allowed
keys.

Tasks:

```sh
task owner:config:init        # agent-managed init/population from authorized sources
task owner:config:validate    # names + CONFIGURED/MISSING/INVALID only
task owner:config:status
task owner:local:configure    # local profile only; no live secrets
task owner:local:verify
task owner:live:plan          # read-only plan (names/targets; no mutations)
task owner:live:provision     # requires CHASE_OWNER_AUTHORIZATION=approved
task owner:live:migrate       # migration-owner DSN only; requires authorization
task owner:live:secrets       # per-service stdin delivery; requires authorization
task owner:live:deploy        # Core Machine + four isolated Sprites; requires authorization
task owner:live:seed          # Box-verified / Pinecone seed; requires authorization
task owner:live:verify
task owner:live:status
task owner:full-setup         # validate + read-only plan, then STOPS for Owner authorization
```

Provisioning credentials (`FLY_API_TOKEN`, `NEON_API_KEY`) are taskfile-only
and never deploy to runtime services. If browser authorization is unavoidable,
use the supported browser flow; if automation cannot obtain a credential,
report `BLOCKED` rather than asking the Owner to copy values. The coding agent
may initialize configuration and discover existing credentials in parallel
with implementation; Owner does not manually populate files.

## Option A Gmail transport

`CHASE_GMAIL_SEND_MODE=disabled` is the default and refuses approval.
Option A is the implementation target and uses the bounded Core-owned Gmail
OAuth transport: Core decrypts the vaulted refresh token in memory, exchanges
it for a short-lived access token, injects `Authorization: Bearer` only
through the isolated Gmail send/reconcile adapter (pinned origin, no redirects,
bounded time/body), and preserves Flow + `TxApprovalAs` + receipt evidence.
Live send stays disabled until Option A passes local tests, live environment
and Gmail credentials are verified, deployment is authorized, and the Owner
approves the exact customer-facing message in CHASE UI. Option B remains the
explicit fallback decision.

## Live gates and evidence honesty

Use `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, or `NOT RUN` per gate. Local fixtures
and local worker backends never count as live provider success. Never equate
configured/staged secrets with a working provider connection. No live
deployment, migration, secret push, seeding, OAuth mutation, Gmail send, Stripe
checkout, Resend send, corpus delivery, or external mutation occurs before
explicit Owner authorization after reviewing the read-only plan.

If implementation verification has not reached satisfactory completion within
24 hours of implementation start, stop and report remaining blockers and
realistic paths to the Owner; do not silently defer defects or weaken critical
security/evidence/send-safety gates.
