I’m in Plan mode, so I can only refine the plan and discuss it here; I cannot implement or modify repository files until you switch agents.

## Consolidated Plan 6.3

Baseline confirmed: `03f426f` (working tree only has untracked `plans/prompt6.3.md`, `plans/adv_review_prompt6.3.md`, `plans/prompt7.md`); `~/.chase` does not exist; Fly CLI `v0.5.42` is installed; R1–R10 and the 97-test local PG18 suite are already verified.

### Phase 1 — Close deployment blockers before any live action

**F-01: Genuine plan-bound Owner authorization**
- Replace `CHASE_OWNER_AUTHORIZATION=approved` entirely.
- Build a canonical deployment plan containing:
  - resource targets/apps/sprite names;
  - operations (`provision`, `migrate`, `secrets`, `deploy`, `seed`);
  - migration version/set;
  - secret **key names** only;
  - authorized seed actions;
  - plan issue time and expiry;
  - single-use nonce.
- Compute a deterministic SHA-256 digest over the canonical plan.
- Require a verified Owner authorization artifact bound to that digest, scope, and expiry; reject replays, expired approvals, and plan changes.
- Protect every mutation path; no lower-level subcommand may bypass the verifier.
- Introduce a trusted `OwnerAuthorizationVerifier` boundary. A file or env var written by the coding agent will never satisfy it.
- **Required design choice:** trusted Owner approval must come from either:
  1. an existing trusted platform/ChatGPT/OpenCode approval integration that independently verifies the Owner’s approval, or
  2. an Owner browser approval flow using OIDC login plus an Owner-held WebAuthn/passkey or browser-held signing key that the coding agent cannot mint.
- If no such mechanism can be made available, implement the fail-closed approval framework and stop before live mutation, reporting **BLOCKED** exactly as required. Do not substitute another ambient variable or agent-written approval file.

**F-02/F-06: Real configuration acquisition and path safety**
- Replace generic ambient-env copying in `owner:config:init` with explicit acquisition adapters per manifest source:
  - authenticated Fly context (`fly auth`, org/app discovery);
  - Neon management API/CLI authorization;
  - existing authorized connector grants (Box/Pinecone/Stripe/Resend/model) discovered and reused;
  - OAuth/browser-authorized flows;
  - approved protected credential sources;
  - generated keys through the existing secure keygen path.
- Do not mark a key `CONFIGURED` merely because it exists in an env file or ambient environment. Record acquisition provenance and verify the declared source; values obtained through an unauthorized/wrong source remain `MISSING`/`BLOCKED`.
- Never ask the Owner to create/edit/populate `~/.chase` files or copy values.
- Enforce:
  - `~/.chase` directory `0700`, files `0600`;
  - atomic writes with safe temp files and rename;
  - symlink rejection for directory, env files, key files, and state files (`Lstat`/`O_NOFOLLOW`-safe open);
  - duplicate/unknown/invalid value rejection;
  - inherited environment conflict rejection;
  - no secret values in logs, errors, argv, reports, or evidence;
  - strict local/live separation;
  - generated private keys never placed in general env files;
  - `FLY_API_TOKEN`/`NEON_API_KEY` taskfile-only, never routed to Core/workers.

**F-04/F-05: Verify and fix Fly/Sprites semantics**
- Verify actual flyctl `v0.5.42` syntax for Sprite create/exec/service registration/port configuration, Core deployment, and secret import/activation.
- Correct argument ordering/flags in provisioning wrappers (including Sprite positional arguments and service registration), then add fake-CLI contract tests plus live verification when authorized.
- Unify staging/activation across:
  - `keys-provision.sh`;
  - `provisioning.ImportSecrets`;
  - `owner:live:secrets`;
  - `owner:live:deploy`.
- Choose one tested sequence: stage every service’s secrets first; stop on any failure; only then explicitly activate/deploy; never deploy with incomplete or partially activated secrets.

**R1–R10**
- Keep all existing fixes and regression tests passing after the above changes.

### Phase 2 — Complete Option A verification and safety

Option A is already selected; do not ask again.

- Trace and verify:
  - Core vault → refresh-token decryption → fixed trusted Google HTTPS token endpoint → short-lived token → pinned `GmailTransport` → `Authorization: Bearer` on send and reconcile.
  - Only Core sees Gmail credentials; Role 2a and all workers never receive them.
  - Reject redirects, non-HTTPS live origins, path escapes; bound request/response size and timeout.
  - Preserve `sdk.Flow` → `sdk.TxApprovalAs` → `sdk.Effect` → durable receipt.
  - Disconnect revokes token and clears local custody even if revocation fails.
- Expand tests for:
  - 400/401/403 and rate-limit classification;
  - 5xx/transport ambiguity;
  - malformed success/missing identifiers;
  - lost response;
  - DB failure after provider success;
  - framework post-call UNKNOWN at integration level (hard-crash path, not only unit recorder simulation);
  - sweep/reconcile race convergence;
  - Core restart;
  - duplicate-send prevention;
  - changed approval payload;
  - secret non-disclosure.
- Live send remains disabled until local gates pass, live Google OAuth is connected and verified, deployment is authorized, and the Owner approves the exact message in CHASE UI.

### Phase 3 — External configuration

Keep the `~/.chase/` structure (`live.env`, `local.env`, `keys/`, `state/`) and versioned `config/chase-config.json`, but make it genuinely agent-managed and acquisition-driven as above.

- Add explicit per-key provenance and destination enforcement.
- Perform connector/dashboard/provider discovery where supported; if a credential cannot be acquired through supported automation/OAuth/connector/platform API, report exact **BLOCKED** reason rather than assigning manual work to the Owner.
- Preserve service isolation:
  - Core only: runtime DSN, Google OAuth config, Core signing identity, Gmail vault key;
  - Agent: Core URL, Agent identity, verification keys;
  - Provider Worker: Box, Pinecone, Stripe;
  - Notification Worker: Resend only;
  - Inference Worker: model only;
  - taskfile-only: Fly/Neon management credentials and deployment state.

### Phase 4 — Local dry run before live provisioning

Run all Taskfile gates from the coding-agent environment:

```sh
task owner:config:init --profile local
task owner:config:validate --profile local
task owner:config:status --profile local
task owner:local:configure
task owner:local:verify
task deps:verify fmt vet build
task test
task test:race
task config:test
task acceptance
task test:race:db
task security:test
task rls:test
task corpus:verify
task admission:check
```

Also:
- retain/no skips in required acceptance lanes;
- verify secret isolation and no credential leaks;
- verify runtime-role rejection through `Host.Build`;
- verify R5 through framework failure/sweep/recovery paths;
- run the full local golden path through Role 2a agent, approval digest, send via local doubles, receipt/audit, restart, and four adversarial cases;
- add a real local Core + PostgreSQL 18 + local OAuth/provider doubles end-to-end headless-Chrome test covering fresh sign-in, Owner authorization, Gmail connect/sync, thread mapping, evidence, proposal, approval, blocked/error states, refresh/recovery — not just the current stub-API browser smoke.
- Capture accurate local evidence; do not deploy live if any required local security/acceptance/Option A test fails.

### Phase 5 — Live configuration and provisioning

Only after local gates pass and genuine Owner authorization is verified:

1. Produce read-only consolidated live plan with canonical digest, targets, operations, secret key names, migrations, seed actions, expiry.
2. Obtain genuine trusted Owner authorization bound to that digest.
3. Discover and reuse existing authorized Fly/Neon/provider resources.
4. Neon: verify/provision PG18 database/branch; separate migration-owner and runtime `NOBYPASSRLS` non-owner roles; write DSNs directly into protected external state; migrate with migration DSN only; verify Core startup role check.
5. Fly: provision/reuse Core Machine and four isolated Sprites; always-on Personal Agent; stage all service-specific secrets then activate; verify commands/images/ports/health/network/restart/credential boundaries; stop downstream steps on failure, preserve resources, report changes, no destructive rollback without authorization.
6. Providers: discover/reuse existing Box/Pinecone/Stripe test/Resend/model connections; verify actual connectivity; verify Box tenant root/versions/hashes/ancestry, Pinecone namespace/metadata, Stripe SaaS-only mapping (never Acme invoice payment state), Resend template/trusted recipient, bounded model output; no synthetic Gmail rows.

### Phase 6 — Owner browser experience and final rehearsal

- Provide actual CHASE URL after deployed Core is healthy.
- Owner-only browser steps remain: Google OAuth/OIDC consent, Gmail connect/consent, browser UI review, final exact-payload approval, controlled corpus delivery; no Owner CLI or manual config.
- UI remains normal business language with Ready/Running/Needs approval/Completed/Blocked states and no infrastructure terms.
- Final live rehearsal verifies real Google login, Gmail connect/retrieval/repeated sync, case binding, distractor exclusion, Box/Pinecone evidence, Inference draft, exact digest, approved send once, receipt/audit, restart/recovery, and four adversarial cases.
- Report truthful `LOCAL PASS` / `LIVE PASS` / `BLOCKED` / `NOT RUN` labels and update:
  - `docs/owner-action-checklist.md`
  - `docs/owner-config-guide.md`
  - `docs/owner-setup-checklist.md`
  - `docs/runbook.md`
  - `docs/architecture.md`
  - `docs/plan6.3-verification.md`
  - `docs/remediation-register.md`
  - `plans/evidence/README.md`

## Two clarifications needed before commissioning implementation

1. **Trusted Owner authorization mechanism:** What trusted mechanism is available for Owner approval? Specifically:
   - Is there an existing platform/ChatGPT/OpenCode approval capability the coding agent can verify independently, or
   - Should I plan a browser approval flow with OIDC login + WebAuthn/passkey or Owner-held browser signing key, and where would the Owner reach that page (localhost on coding-agent host, or a hosted service)?
   - If neither exists, the plan must fail closed at live provisioning and report **BLOCKED** after completing local dry-run work.

2. **Existing authorized credentials/connectors:** Which of these currently exist and can be reused without any credential copying: authenticated Fly CLI context, Neon CLI/API auth, existing Fly Sprites/F1 connector grants for Box/Pinecone/Stripe/Resend/model, and Google Cloud OAuth access? If some are absent, I will plan them as browser-only Owner authorization steps or **BLOCKED** where no supported mechanism exists.

Switch out of Plan mode if you want this implemented; no files were changed in this planning step.