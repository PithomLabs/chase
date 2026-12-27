# CHASE runbook (coding-agent operations)

This runbook is for the **coding agent**. The Owner is browser/chat-only and
must never run CLI commands, edit `.env` files, or paste credentials. Owner
actions are listed in `docs/owner-action-checklist.md`,
`docs/owner-setup-checklist.md`, and `docs/owner-config-guide.md`.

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
task admission:check
```

`task test:db` and `task test:race:db` start a disposable PostgreSQL 18
container with the canonical Miniapp Studio digest and remove it via trap.
`task test` and `task test:race` are hermetic. Flow sweep/restart and
reconciliation recovery tests are documented in `docs/recovery.md`. The local
headless-Chrome browser dry run (`TestBrowserDryRunRealCoreFullLocalFlow` and
`TestBrowserDryRunRealCoreBlockedState`) exercises the real Core HTTP server
against PostgreSQL 18 with local OAuth/provider doubles; it is `LOCAL PASS`
only. `TestBrowserSmokeSignInPermissionAndCaseStates` remains the stub-API DOM
smoke.

## Unified configuration (coding agent only)

Configuration is an agent-managed external bundle under `~/.chase/`:

- `~/.chase/live.env` and `~/.chase/local.env` (mode `0600`; directory `0700`);
- generated Ed25519 key files under `~/.chase/keys/` (mode `0600`), outside the
  general env file;
- `~/.chase/state/` provenance, saved deployment plan, Owner public key, signed
  approval, single-use operation markers, and approval audit;
- versioned non-secret manifest `config/chase-config.json` in the repository,
  defining each key once with profile, required/optional status, secret
  classification, format validation, destinations, and acquisition source.

The parser never `source`/`eval`s shell code, rejects duplicate/unknown keys,
format errors, conflicting inherited environment variables, symlinks, and wrong
permissions, and never prints values. Per-service rendering keeps credential
scopes isolated: Core, Personal Agent, Provider Worker, Notification Worker,
Inference Worker, and Taskfile-only control-plane settings each receive only
their manifest-allowed keys. `CHASE_MIGRATION_DATABASE_URL` is taskfile-only;
Core runs with `CHASE_DATABASE_URL` and `CHASE_SKIP_STARTUP_MIGRATIONS=true`
after the separate authorized migration step. Generated private keys live only
in `keys/`.

Acquisition is explicit and provenance-checked: Fly/Neon CLI discovery,
existing Fly Sprite connector gateway URLs (Box/Pinecone/Stripe/Resend),
generated defaults/keys, and approved protected stores. Ambient environment
variables are never imported as configuration. Every non-empty key needs a
matching provenance source or validation fails closed.

Tasks:

```sh
task owner:config:init        # agent-managed read-only discovery + protected config refresh
task owner:config:validate    # names + CONFIGURED/MISSING/INVALID only
task owner:config:status
task owner:local:configure    # local profile only; no live secrets
task owner:local:status
task owner:local:verify       # static + hermetic + PG18 + race/browser gates
task owner:live:plan          # read-only plan: digest, targets, ops, migrations, secret key names, seed actions, expiry
task owner:live:approve       # OIDC + Owner-held browser key approval page for the saved plan
task owner:live:provision     # requires genuine Owner-signed plan approval
task owner:live:migrate       # migration-owner DSN only; requires approval
task owner:live:secrets       # stage all service secrets via stdin; requires approval
task owner:live:deploy        # upload binaries, activate staged Core secrets, register services; requires approval
task owner:live:seed          # Box real PDFs/Pinecone index+upsert/Stripe test price/Neon live rows; requires approval
task owner:live:verify        # read-only health/config checks (LIVE PASS/BLOCKED)
task owner:live:status
task owner:full-setup         # read-only plan, then STOPS for genuine Owner approval
```

The old ambient `CHASE_OWNER_AUTHORIZATION=approved` gate has been removed.
`owner:live:plan` saves the canonical plan under `~/.chase/state/live-plan.json`;
the Owner approves that exact digest through `owner:live:approve`. Every
mutation command recomputes the current plan, rejects drift/expiry/wrong scope,
and atomically consumes one single-use marker per operation. Unsigned or
invalidly signed agent-written approval files and ambient environment variables
are rejected. The OIDC + browser-key trust boundary and same-UID filesystem
caveat are documented in `docs/owner-config-guide.md`.

### Fly secret staging/activation sequence

`owner:live:secrets` stages Core secrets with `fly secrets import --stage` and
delivers each Sprite's own minimal env file through `fly sprites exec --stdin`
into `/home/sprite/.chase/service.env` (`umask 077`). It stages every service
and stops on any failure; it does not activate partially staged secrets.
`owner:live:deploy` requires the `migrations-ready` and `secrets-staged`
plan-bound markers, uploads the four Linux binaries with
`fly sprites exec --file`, registers each Sprite service, and runs
`fly deploy --remote-only --yes` for Core, which applies the staged Core
secrets; it then writes the `deploy-ready` marker required by `seed`. `scripts/keys-provision.sh` delegates to the same `chase-provision
secrets` staging path so there is one staging/activation contract.

### Fly/Neon/provider notes

- Fly Sprite commands were verified against installed flyctl v0.5.42:
  `sprites create --org --skip-console [--no-auto-idle]`,
  `sprites exec --org -s <sprite> [--stdin] [--file src:dest] -- ...`,
  `sprites services register [--org] [--port] --cmd ... <sprite> <service>`,
  `sprites url --org <sprite> --json`, `sprites config update --url-auth public`,
  `secrets import --app <app> --stage`, and `secrets deploy --app <app>`.
- Provider Worker, Notification Worker, and Inference Worker Sprites expose
  their authenticated `/healthz` and worker endpoints on service `http` port
  8080 with public Sprite URL auth so Core can reach them; all requests still
  require Core-issued Ed25519 operation-scoped tokens with durable replay
  protection. The Personal Agent Sprite has no inbound HTTP service and is
  created with `--no-auto-idle` for always-on demo polling.
- Neon provisioning uses the authenticated Neon CLI: reuse/create branch
  `chase` from the project primary branch, create the `chase` database owned by
  `chase_migration_owner`, create `chase_runtime_app` with scoped
  `--access read_write` (not superuser/BYPASSRLS, not table owner), fetch DSNs
  directly into protected config, and verify runtime-role safety in
  `Host.Build`/`MigrateOnly`.
- Box seeding creates/reuses a real tenant root folder and uploads the four
  deterministic synthetic PDFs through the provider Sprite connector gateway,
  verifies each Box content SHA-256, stores real file/version IDs in Neon, and
  upserts Documents API records into Pinecone namespace `<prefix><tenant>`.
  Pinecone index creation uses the connector gateway with a document schema
  (`text` embedded + full-text search) and verifies query results. Stripe
  provisioning creates/reuses the CHASE SaaS test product and $29/month price
  without touching invoice payment state. Resend uses the existing connector
  gateway for approval-needed notifications to the Owner recipient. No
  synthetic Gmail rows are ever inserted.

## Option A Gmail transport

`CHASE_GMAIL_SEND_MODE=disabled` is the default and refuses approval.
Option A is the selected implementation target and uses the bounded Core-owned
Gmail OAuth transport: Core decrypts the vaulted refresh token in memory,
exchanges it for a short-lived access token at the validated HTTPS Google token
endpoint (no redirects), injects `Authorization: Bearer` only through the
isolated Gmail send/reconcile adapter (pinned origin, no redirects, bounded
time/body), and preserves Flow + `TxApprovalAs` + EffectID + durable attempt
records + receipt evidence. 400/401/403/404/429 are definite not-applied;
5xx/transport/malformed/missing thread ID are ambiguous UNKNOWN, reconciled
without blind resend, and swept by the Core ops River job on its dedicated
queue. Live send stays disabled until Option A passes local tests, live
environment and Gmail credentials are verified, deployment is authorized, and
the Owner approves the exact customer-facing message in CHASE UI. Option B
remains a truthful fallback only if Option A fails its readiness gates, never
an automatic switch.

## Live gates and evidence honesty

Use `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, or `NOT RUN` per gate. Local fixtures
and local worker backends never count as live provider success. Never equate
configured/staged secrets with a working provider connection. No live
deployment, migration, secret push, seeding, OAuth mutation, Gmail send, Stripe
checkout, Resend send, corpus delivery, or external mutation occurs before
explicit genuine Owner plan approval and all required credentials are securely
configured.

If a required credential cannot be obtained through an existing authorized
connector, browser OAuth, authenticated platform API, or protected credential
source, stop before live mutation and report the exact `BLOCKED` setting names
and missing acquisition path. Never ask the Owner to copy values or edit files.

If implementation verification has not reached satisfactory completion within
24 hours of implementation start, stop and report remaining blockers and
realistic paths to the Owner; do not silently defer defects or weaken critical
security/evidence/send-safety gates.
