# CHASE Plan 6.2 — Zero-CLI Configuration, Provisioning, and Option A Readiness

## Status

Draft implementation plan for Owner review. **No implementation has been performed in this planning step.** This plan implements the requirements in `plans/prompt_config.md` and closes the findings in `plans/adv_review_prompt6.2.md`.

Baseline at planning time: `fbb36d1` (`docs: include owner planning files`) with `plans/adv_review_prompt6.2.md`, `plans/prompt_config.md`, and `plans/roadmap.md` present as Owner planning inputs.

## 1. Objective

Make the January 1 live demonstration an Owner-browser/chat experience backed by a single coding-agent Taskfile orchestration:

1. **Option A is the implementation target.** Implement and locally prove the bounded Core-owned Gmail send transport, while keeping live Gmail sending disabled (`CHASE_GMAIL_SEND_MODE=disabled`) until the transport passes local tests and the Owner explicitly authorizes live send. Option B remains a truthful, zero-additional-work fallback.
2. **External configuration outside the repository** (`~/.chase/live.env` and `~/.chase/local.env`) is the only input bundle. Secrets are never committed, logged, placed in command arguments, or pasted into chat/terminal.
3. **A versioned non-secret manifest** defines every key once, its validation rules, secret classification, and the exact service(s) allowed to receive it.
4. **One Taskfile orchestration interface** validates, plans, provisions, migrates, distributes per-service secrets, deploys, seeds authorized provider resources, and verifies for both `local` and `live` profiles.
5. **No unrestricted `full-setup` deploy command.** Every external mutation is preceded by a read-only plan and explicit Owner authorization.
6. **Fix the confirmed review defects R1–R10** before relying on live Option A configuration.

## 2. Owner decisions assumed by this plan (confirm or amend)

The following defaults follow the consolidated recommendation in `plans/prompt_config.md` and are recorded here so implementation can proceed without hidden assumptions:

- **Option A target:** Yes; implement bounded Core-owned Gmail send transport now. Live send remains gated until tests pass and the Owner explicitly approves it in chat/UI.
- **Owner configuration input:** Hybrid secure population. `owner:config:init` gathers values from already-authorized platform/connector sources where available and writes protected external files without printing values. Credentials that cannot be retrieved automatically must come from the Owner's browser/dashboard/password-manager flow or the protected external env file — never from chat or a terminal command.
- **External config location:** `~/.chase/live.env` and `~/.chase/local.env`, both mode `0600`; directory mode `0700`. An override path variable (`CHASE_CONFIG_DIR`) may be used for tests only.
- **Manifest format:** Versioned non-secret `config/chase-config.json` in the repo (JSON avoids adding a YAML dependency and permits strict parsing/validation). Each key appears once with destinations, required/optional status, secret flag, validation rule, and source category.
- **Approval gates:** Read-only validate/status/plan first; one explicit Owner chat approval authorizes the proposed infrastructure batch (Neon roles/migrations, Fly secrets, deploy, authorized seeding); Google/Gmail OAuth consent, corpus delivery, and final exact-payload approval remain separate human gates.
- **R1 binding policy:** Fail-closed auto-binding. Candidate-specific trusted sender allowlist plus an unambiguous candidate-specific signal; never count the bare word “invoice”; negated/unrelated mentions stay unbound; ambiguous threads remain excluded until one-time Owner confirmation or explicit trusted mapping.
- **R3 nonce policy:** Require explicit `sync_id` / `checkout_id` (or equivalent idempotency key); reject missing nonce with a clear `400`; remove all `time.Now()` logical-key fallbacks. The browser UI always supplies a fresh nonce per intentional action.
- **Deployment topology:** Core runs as a Fly Machine; Personal Agent, Provider Worker, Notification Worker, and Inference Worker run as four separate Sprites with isolated secret scopes (Agent always-on for the demo; no runtime worker receives database or cross-role provider credentials).
- **Scope includes R8–R10** (Google grant revocation on disconnect, bounded `BindApproval` context, corrected `rls:test` regex, refreshed committed evidence/register).
- **F1 and Miniapp Studio remain untouched.**

If any default above is wrong, amend this plan before implementation begins.

## 3. Workstreams and order

### Phase 0 — Baseline and design confirmations

- Confirm working tree contains no implementation changes from this plan yet.
- Confirm current source contracts for configuration keys against `internal/host/config.go`, worker mains, `scripts/live-preflight.sh`, `internal/security`, and `internal/providers`; do not copy stale key lists from documentation.
- Confirm whether the coding-agent environment already has usable Fly authentication, Neon API access, and existing Sprites/F1 connector grants for Box/Pinecone/Stripe/Resend/model inference. Record availability by **name only**, never values.
- Confirm which resources already exist (Fly org/apps, Neon project/branch, Google OAuth client, Box folder/docs, Pinecone index, Stripe product/webhooks, Resend domain, model provider). Reuse existing authorized connections instead of asking the Owner to re-enter credentials.

### Phase 1 — Close review defects R1–R10

#### R1 — Distractor-safe Gmail thread binding

Files: `internal/host/gmail.go`, `internal/app/service.go`, `internal/store/gmail_bindings.go`, config/manifest wiring, tests.

- Replace global `anyExtra` matching with candidate-specific sender allowlists. Candidate sources are the candidate client's `ContactEmail` and explicitly configured per-client/trusted sender configuration; do not allow a sender from one client to authorize every candidate.
- Score candidates only on candidate-specific signals:
  - exact invoice number token match (subject preferred, body allowed only without negation/“unrelated”/“do not confuse” context);
  - exact client-name match;
  - explicit trusted thread mapping (config/DB) if present.
- Never treat bare `invoice` as a candidate-specific signal.
- Require a unique strict winner with a clear margin/positive evidence; otherwise leave the thread unbound and visible for one-time Owner confirmation via existing `/api/gmail/bind-thread`.
- Support explicit non-secret trusted mapping config for known demo corpus threads where needed; otherwise the Owner confirms edge threads once in the UI.
- Tests:
  - trusted-sender logo/distractor thread mentioning “unrelated to invoice INV-001” stays unbound;
  - two clients sharing a configured sender do not cross-bind;
  - empty sender list leaves threads unbound;
  - mixed-sender threads resolve only on candidate-specific evidence;
  - explicit trusted mapping and one-time Owner confirmation persist and are reused;
  - distractor threads remain excluded from `AgentContext`, draft context, and dashboard.

#### R2 — Require stable Google subject on Gmail connection

Files: `internal/host/auth.go`, `internal/host/seed.go`/live provisioning, tests.

- Require the Owner membership `google_sub` to be present and equal to the verified Google ID token subject during Gmail callback; do not accept email equality alone when `google_sub` is empty.
- First OIDC login binds `google_sub` as today; a pre-provisioned live membership must have a stable subject configured or be bound through browser OIDC before Gmail connect.
- Tests: mismatched subject with same email rejected; unset membership subject rejected; Owner OIDC-bound subject succeeds; no Gmail connection row is written on rejection.

#### R3 — Retry-convergent sync and checkout nonces

Files: `internal/host/api.go`, `internal/app/app.go`, `internal/host/ui/app.js`, tests.

- Require explicit nonce from UI/API:
  - `/api/gmail/sync` requires `sync_id` (or documented `Idempotency-Key` header); missing/empty returns `400`.
  - `/api/stripe/checkout` requires `checkout_id` (or same header contract); missing/empty returns `400`.
- Remove `time.Now()` / random server fallback from command `LogicalKey` closures; logical keys are deterministic from supplied nonce.
- UI generates a fresh nonce on each intentional Sync/checkout click and reuses the same nonce only for a retry of that request.
- Tests:
  - same nonce retried returns cached result without refetching/creating duplicate;
  - fresh nonce after new messages fetches them;
  - missing nonce returns `400`;
  - direct command invocation with empty nonce refuses rather than generating random logical identity;
  - Stripe same-nonce convergence and fresh checkout behavior.

#### R4 — Surface Gmail outcome persistence failures and preserve EffectID

Files: `internal/providers/gmail.go`, `internal/host/gmail.go`, `internal/app/flow_tx.go`, `internal/store`, tests.

- Extend recorder contracts to accept the framework `sdk.EffectID`:
  - `UnknownRecorder(ctx, req, detail, effectID) error`
  - `NotAppliedRecorder(ctx, req, detail, effectID) error`
- Persist `effect_id` on UNKNOWN and FAILED external actions, along with audit/run events.
- Return/log recorder failures explicitly; never discard persistence errors with `_ = store.InTenantTx(...)`. If outcome persistence fails, return an error that prevents silent pending “Running” state and emit a failure audit where possible.
- Add transactional/idempotent update helpers and fault-injection tests:
  - DB failure while recording UNKNOWN/FAILED is surfaced and does not leave UI silently Running;
  - UNKNOWN and FAILED actions retain `effect_id`;
  - success path still writes complete receipt/audit;
  - no automatic resend after unknown/failed outcome.

#### R5 — Persist framework-level post-call UNKNOWN

Files: `internal/providers/gmail.go`, `internal/host/gmail.go`, `internal/host/host.go`, recovery/sweep code, migration if needed, tests.

- Close the gap where `fx` returns an unknown outcome after `GmailSendCapability.Call` already succeeded (for example a post-call send-permit/budget failure).
- Implement a durable Core-owned effect attempt/outcome guard:
  - record the effect identity and provider attempt/result evidence at the send capability boundary in a durable table/row (including `effect_id`, provider IDs when returned, and failure detail);
  - Flow’s success transaction clears/confirms the action as `applied` only through the existing hardened `recordGmailResultTx`;
  - a Core recovery sweep/guard detects a recorded provider attempt whose Flow receipt never completed and marks the external action `unknown` with effect ID and evidence, blocking retry and updating the UI.
- Preserve the API v3 Flow subset (`sdk.Wait` → `sdk.TxApprovalAs` → `sdk.Effect` → `sdk.TxAs`) and do not add raw HTTP/effects in handlers.
- Tests:
  - simulate a framework post-call failure via the existing test seam/hook and assert action becomes `unknown`, retains `effect_id`, and blocks automatic resend;
  - prove the sweep/guard reconciles a stuck pending attempt after restart;
  - normal success path still clears the attempt and produces one receipt.

#### R6 — Real Host.Build runtime-role tests and `rls:test` fix

Files: `Taskfile.yml`, `internal/host/plan6_test.go` or new runtime role test file, `internal/store/role_check.go`, tests.

- Fix `task rls:test` `-run` regex to include the exact runtime-role test name(s).
- Add real `Host.Build` startup-rejection tests using separate migration DSN and runtime DSNs for:
  - superuser runtime role;
  - `BYPASSRLS` runtime role;
  - `NOBYPASSRLS` role that owns a CHASE table.
- Verify success path with `NOBYPASSRLS` non-owner non-superuser role and separate migration owner.
- Include role inheritance/membership behavior if relevant (`rolinherit`/inherited privileges) in the role check or document why not applicable.
- Ensure tests run under `task rls:test` and full `task acceptance`.

#### R7 — Worker modes fail closed

Files: `cmd/chase-provider-worker/main.go`, `cmd/chase-notification-worker/main.go`, `cmd/chase-inference-worker/main.go`, `Taskfile.yml`, tests/docs.

- Remove silent default to `local` when `CHASE_*_MODE` is unset in deployed binaries. Require an explicit mode; unknown/empty mode exits non-zero with a clear error.
- Update Taskfile local worker targets to set `CHASE_*_MODE=local` explicitly; live targets require `live`.
- Add startup/config tests (or small testable mode parser) proving missing mode fails closed and local mode requires explicit opt-in only in local/test configuration.
- Update preflight to require live modes for live profile.

#### R8 — Google grant revocation on Gmail disconnect

Files: `internal/host/auth.go`, config, tests.

- Add configurable Google revocation endpoint (default Google OAuth revoke URL); on Owner disconnect, decrypt refresh token in Core memory, call revocation endpoint with bounded timeout, never log token or include it in URLs/exceptions, clear local ciphertext/status regardless, and audit success/failure without secret values.
- Add local HTTP test server proving revocation call receives the token only via request body/header as supported, local state is revoked, and no token appears in responses/logs/audits.

#### R9 — Bounded context in `BindApproval`

Files: `internal/app/flow.go`, tests.

- Replace `context.Background()` in `BindApproval` with a bounded timeout context (or carry the SDK context if available); ensure DB reads cancel and return a clear failure rather than hanging indefinitely.
- Add a test/verification for cancellation/timeout behavior or bounded-context usage.

#### R10 — Refresh stale committed evidence and register

Files: `plans/evidence/README.md`, `plans/evidence/` new logs, `docs/remediation-register.md`, `docs/plan6.1-verification.md`, `Taskfile.yml` if needed.

- Correct `docs/remediation-register.md` test-name reference (`TestServiceTokenReplayIsDurableAndOperationScoped` → actual replay tests).
- Regenerate/update `plans/evidence/README.md` and evidence logs with current committed test counts and live-preflight output (names only, never values), distinguishing stale historical logs from current results.
- Update Taskfile evidence capture if needed so future counts are reproducible.
- Ensure no secret values or credential files are committed.

### Phase 2 — Option A bounded Core-owned Gmail send transport

Files: `internal/providers/gmail.go`, `internal/host/gmail.go`, `internal/host/host.go`, `internal/security/gmail_vault.go`/credential helpers if needed, tests.

- Implement a bounded Core-only credential provider for the approved Gmail send effect:
  - decrypt the Core-vaulted refresh token for the tenant;
  - exchange it for a short-lived access token through the configured Google token endpoint, with bounded timeout and token refresh/error handling;
  - inject `Authorization: Bearer <access_token>` into Gmail send requests (and authenticated Gmail reconcile read requests);
  - never expose tokens to Role 2a, workers, logs, prompts, browser responses, or evidence.
- Keep transport isolated at the Core capability/connection boundary; preserve `sdk.Flow` + `sdk.TxApprovalAs` + `sdk.Effect` + receipt path; no raw HTTP in handlers and no bypass of exact-payload approval.
- Fail closed:
  - `CHASE_GMAIL_SEND_MODE=disabled` continues to refuse approval;
  - `option-a` requires Gmail vault key + Google OAuth client/token config and Core-held refresh token; preflight/startup report missing required configuration without values;
  - token refresh 400/401/403 marks connection expired/unauthorized and returns typed failure; no silent fallback to unauthenticated calls.
- Local/test behavior: local mode keeps deterministic local Gmail double, with tests proving auth header behavior when configured; no live external send in tests.
- Tests:
  - send request carries `Authorization: Bearer` header from mocked OAuth token exchange;
  - reconcile request carries Authorization;
  - token refresh success, refresh failure/revoked token behavior;
  - 4xx remains not-applied, malformed/missing fields UNKNOWN, reconcile-applied transition and receipt/effect ID;
  - duplicate approval/replay never sends twice;
  - secrets never appear in errors, logs, audit, UI, or DB evidence;
  - disabled mode blocks approval and shows truthful UI state;
  - Option A live send still requires explicit Owner decision/approval; no live send performed in implementation verification.

### Phase 3 — External configuration bundle and manifest

Files: new `config/chase-config.json`, new `cmd/chase-config` (or `internal/ownerconfig` + command), `scripts/owner-config.sh` if needed, Taskfile targets, tests, docs.

#### Configuration schema

- Versioned manifest entries contain:
  - key name (unique; duplicate manifest keys rejected);
  - profile (`local`, `live`, or both);
  - required/optional;
  - secret boolean;
  - validation rule (base64/hex key length, URL/HTTPS, email, enum, non-empty, UUID/identifier shape, DSN shape without printing value);
  - allowed destination services (`core`, `agent`, `provider-worker`, `notification-worker`, `inference-worker`, `taskfile-only`);
  - source (`generated`, `platform-api`, `connector`, `oauth`, `owner-env`);
  - runtime vs taskfile-only classification.
- Taskfile-only/control-plane values (`FLY_API_TOKEN`, `NEON_API_KEY`, org/project/app identifiers) are never routed to runtime services.
- Gmail refresh token is never part of the general env bundle; it is obtained through OAuth and stored in Core's vault.
- Generated Ed25519 private keys remain out of env files and continue through the existing keygen/provisioning path; public keys may be written to service-specific secret/config inputs by the orchestrator.
- Derive actual key names from current source/worker contracts; include corpus sender names as non-secret/config inputs where needed.

#### External files

- Default directory: `~/.chase/` (override only for tests via a documented env variable).
- `live.env` and `local.env`: flat dotenv syntax, no service-section comments, no duplicate names, no `source`/`eval` parsing, mode check requiring `0600` (directory `0700`), never written into repo or generated evidence.
- Parser rules:
  - reject duplicate keys, unknown keys not in manifest, malformed quoting, invalid values, missing required keys;
  - detect conflicts between external env values and inherited process environment; do not silently prefer stale inherited credentials;
  - output only `CONFIGURED` / `MISSING` / `INVALID` per setting name, never values.

#### Taskfile targets

Canonical interface (coding-agent operations only; Owner never runs them):

- `owner:config:init` — initialize external config directory/files with safe permissions; gather values from already-authorized platform/connector sources where available; never print values; report only names/statuses; do not overwrite existing values without explicit confirmation.
- `owner:config:validate` — validate chosen profile (`local|live`) against manifest/formats/file permissions/conflicts.
- `owner:config:status` — report per-setting `CONFIGURED` / `MISSING` / `INVALID` and service readiness, no values.
- `owner:local:configure` — configure local PG18/local fixture profile and scoped local environment; never load live secrets into local processes.
- `owner:local:verify` — run local static/hermetic/PG18/browser smoke gates (may delegate to existing `test`/`acceptance`/`verify` targets).
- `owner:live:plan` — read-only plan of target services, setting names, proposed provisioning/migration/deploy/seed actions, and missing prerequisites; writes no remote mutations.
- `owner:live:provision` — provision/verify Neon roles and Fly apps/resources via authorized APIs/CLI where available; no secrets in argv/logs.
- `owner:live:migrate` — apply migrations using `CHASE_MIGRATION_DATABASE_URL` only (separate migration owner), never runtime role.
- `owner:live:secrets` — emit per-service minimal streams to `fly secrets import --stage` via stdin; reject routes not allowed by manifest; no whole-env import.
- `owner:live:deploy` — deploy Core Machine + four isolated workers/Sprites after approved plan; verify health/identity/separation.
- `owner:live:seed` — seed authorized Box folder/documents and Pinecone tenant namespace/chunks via live provider paths; never fabricate Gmail rows.
- `owner:live:verify` — live health/config/identity/provider/golden-path/adversarial checks; record truthful `LIVE PASS` / `BLOCKED` / `NOT RUN` per gate.
- `owner:live:status` — consolidated readiness report (names/status only).
- `owner:live:rollback` — best-effort rollback to previous known-good deploy/staged secrets where supported; documents limitations.
- `owner:full-setup` — **gated orchestration**: runs validate/status/plan and stops for explicit Owner authorization; only after authorization invokes approved provision/migrate/secrets/deploy/seed sequence. It must refuse external mutations without the approval gate.

- Do not add a root-level Taskfile dotenv loading directive; load configuration only inside scoped tasks/commands.
- Taskfile local worker targets explicitly set local mode; live targets require live mode.

#### Tests

- Parser/validator unit tests using temp directories/fixture files:
  - valid local/live profiles;
  - duplicate keys, unknown keys, missing required, malformed values, bad permissions;
  - inherited environment conflict;
  - secret values never appear in stdout/stderr/errors/logs;
  - manifest route allowlist and per-service rendering;
  - `local` profile never receives live-only/control-plane credentials;
  - `owner:live:plan` makes zero mutating calls.
- Fake Fly/Neon API/CLI tests:
  - per-service stdin payloads contain only allowed keys;
  - no values in argv/output;
  - plan/approval gate refuses mutations before authorization;
  - migration uses migration DSN, never runtime DSN;
  - failed provisioning/secrets step surfaces error and stops downstream deploy.
- Preflight consistency tests: manifest required/format rules align with `scripts/live-preflight.sh` and actual runtime config parsing.

### Phase 4 — Provisioning automation

Files: new provisioning package/command(s) under `internal/provisioning` or `cmd/chase-provision`, Taskfile scripts, tests, docs.

- **Platform auth discovery:**
  - resolve existing Fly CLI context, then `FLY_API_TOKEN` from approved agent/secret environment, otherwise explicit blocked/browser-mediated flow; never require Owner chat/terminal token entry;
  - resolve Neon control-plane auth only from approved agent environment/secret storage; never deploy control-plane credential to runtime services;
  - detect existing Sprites/F1 connector grants for Box/Pinecone/Stripe/Resend/model and reuse them when accessible; report names/access status only.
- **Neon:**
  - verify/create migration-owner and runtime `NOBYPASSRLS` non-owner roles (and database/branch if authorized) via Neon management API;
  - retrieve connection strings directly into protected memory/external config without printing;
  - record role/database verification result; fallback to Owner browser if API auth unavailable, marked `BLOCKED` honestly.
- **Fly:**
  - add deployment assets in repo: container definition and per-service config (no secrets committed); app/org names from manifest/live config; Core Machine plus four separated Sprites;
  - create/verify apps, push per-service secrets via stdin (`--stage`), then deploy only after approval gate; Personal Agent always-on with no provider/DB credentials; workers retain isolated credentials;
  - evaluate actual Fly/Sprites API/CLI behavior during implementation; do not fabricate unsupported commands; unsupported automation is documented as Owner browser/CLI-by-agent fallback and marked `NOT RUN`/`BLOCKED`.
- **Migrations:**
  - add a migration-only command/path that runs framework + CHASE migrations using only `CHASE_MIGRATION_DATABASE_URL`, without starting runtime or requiring runtime role to own tables;
  - verify Core startup afterward with runtime role check.
- **Provider seeding:**
  - add authorized live seed path for four Box documents/folder and Pinecone chunks/namespace metadata using existing provider APIs/connectors; verify exact Box file/version/content hash and tenant namespace; do not use synthetic Gmail writes;
  - Gmail corpus remains Owner-browser delivery, retrieved and verified through Core after delivery.
- **Verification hooks:** health/ready probes, worker identity/secret-scope checks, migration/role checks, provider access checks; no provider “configured” status is equated with working live connection until verified.

### Phase 5 — Owner docs and checklists

Files: `docs/owner-action-checklist.md`, `docs/owner-setup-checklist.md`, `docs/runbook.md`, `README.md`, `docs/architecture.md`, `docs/remediation-register.md`, `docs/recovery.md`/verification note, `plans/evidence/` as authorized.

- Rewrite `docs/owner-action-checklist.md` to:
  - explain the external config bundle and Taskfile orchestration are coding-agent operations; Owner never enters commands/credentials;
  - list only genuine human actions: authorize Google OAuth/Gmail consent, authorize platform access if no existing connection exists, approve deployment after plan, deliver controlled Gmail corpus in browser, approve the exact customer-facing message;
  - remove per-dashboard infrastructure setup instructions wherever automation covers them; retain browser steps only for items that genuinely require Owner browser authorization.
- Update `docs/owner-setup-checklist.md` with secure config source/browser steps and Option A/Option B truthfulness.
- Update runbook/README/architecture with configuration manifest/service isolation/approval gates/Option A transport and truthful `LOCAL PASS` / `LIVE PASS` / `BLOCKED` / `NOT RUN` labels.
- Update docs lint test so Owner-facing docs contain no CLI instructions and no request to paste secrets in chat.

### Phase 6 — Local verification before any live action

Run all coding-agent gates and add new tests to Taskfile:

1. `task deps:verify fmt vet build`
2. `task test`
3. `task test:race`
4. `task test:db`
5. `task test:race:db`
6. `task acceptance`
7. `task security:test`
8. `task rls:test` (fixed regex, includes real `Host.Build` role tests)
9. `task corpus:verify`
10. New config/provisioning/parser/secret-isolation/approval-gate tests (included in `task test`/`acceptance` and dedicated targets where appropriate)
11. Local headless-Chrome browser smoke (existing plus UI changes)
12. Docs lint/zero-CLI tests
13. Successful local Option A tests with mocked OAuth/Gmail transport; confirm disabled mode blocks live approval; verify no secrets in outputs/audits/logs
14. Capture clean current evidence and update `plans/evidence/README.md` with exact counts/commands; never commit values.

Implementation is not complete until all local gates pass with truthful evidence and no secret leakage.

## 4. Live execution gates (after implementation, only with Owner authorization)

1. Owner confirms Option A target and reviews this plan; coding agent runs `owner:config:validate`/`status`/`live:plan` (read-only, names only).
2. Owner explicitly authorizes the proposed infrastructure batch in chat. Coding agent runs approved provisioning/migrations/secrets/deploy/seed tasks; records `LIVE PASS`/`BLOCKED` per gate.
3. Owner completes browser-only Google OAuth/OIDC consent and Gmail connect; coding agent verifies Core health, identity, runtime role checks, worker separation, and real OAuth/retrieval readiness.
4. Owner delivers the 14-message/5-thread corpus through the Gmail browser UI after coding-agent confirmation; coding agent retrieves via Core, verifies real IDs/threads/timestamps/case scoping (distractors excluded), and records evidence. No synthetic Gmail rows.
5. Coding agent verifies Box/Pinecone evidence chain, inference/notification/Stripe test-mode flows, and the four adversarial cases live as authorized.
6. If Option A is live:
   - verify Gmail send transport with vault-backed Authorization injection and exact-payload approval;
   - Owner approves one exact message in CHASE UI for the controlled recipient;
   - verify exactly one send, receipt/audit, UNKNOWN/reconcile behavior, and no duplicate.
   - If Option A fails local/live proof, fall back to Option B truthfully (sending disabled, no fake receipt).
7. Owner performs browser acceptance checklist; coding agent records `LIVE PASS` only for verified behaviors; all remaining live gates remain `BLOCKED`/`NOT RUN` with exact missing prerequisites.
8. No live deployment, migration, secret push, seeding, OAuth mutation, Gmail send, Stripe checkout, Resend send, corpus delivery, or external mutation occurs before Owner authorization.

## 5. Risks and explicit non-goals

- **Security:** plaintext external env files are protected by permissions but not encrypted at rest; prefer OS credential storage/encrypted export and never expose secrets to runtime services that do not need them.
- **Framework boundary:** never modify Miniapp Studio or bypass API v3 Flow/Approval/Effect/RLS boundaries; any Option A transport is isolated and documented as bounded Core-owned exception for the demo.
- **Automation limits:** Fly Sprites/Neon APIs availability and existing connector grants must be verified against live environment; if an API capability is unavailable, record blocked and use documented Owner browser/manual authorization rather than fabricating success.
- **Human gates:** Google OAuth/Gmail consent and final customer-facing approval cannot be automated away. Corpus delivery remains a browser action under the demo rules.
- **F1/Studio:** no changes to F1 or Miniapp Studio.
- **No live action in this planning/implementation task:** all live phases above happen only after implementation gates and explicit Owner authorization.

## 6. Immediate implementation sequence after approval

1. Confirm defaults/open questions in Section 2 with Owner.
2. Implement Phase 1 (R1–R10) with regression tests; run static/hermetic/PG18 gates.
3. Implement Phase 2 Option A transport and local mock proof; keep live send disabled.
4. Implement Phase 3 config manifest/parser/validator and Taskfile profile targets with secret-isolation tests.
5. Implement Phase 4 provisioning/migration/seeding/deploy automation and deployment assets; verify with fake APIs and local integration where possible.
6. Update Phase 5 docs/checklists/evidence and run full Phase 6 verification.
7. Only then request Owner approval for live configuration/deployment/corpus/final send rehearsal.
