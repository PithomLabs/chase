## chatgpt

The attached review establishes that the local implementation is substantially complete: all R1–R10 fixes were independently verified locally, and the 97-test / 156-pass-event acceptance result was reproduced. However, the environment has not been provisioned, `~/.chase/` does not exist, the Owner authorization mechanism is not genuine, and configuration acquisition is incomplete. Option A is locally implemented but has not been tested against live Google.&#x20;

adv_review_prompt6.3.md

adv_review_prompt6.3.md

adv_review_prompt6.3.md



The prompt below directs the coding agent to **dry-run locally, fix the remaining blockers, prepare secure configuration, then provision and deploy the real CHASE environment to Fly so you can test it in your browser.** It treats your request as authorization for the intended deployment, but not for sending a real customer-facing email without your final approval.

## **Copy-ready implementation prompt**

```plaintext
EXECUTE: CHASE PLAN 6.3 — LOCAL DRY RUN, ZERO-CLI CONFIGURATION,
OPTION A COMPLETION, AND LIVE FLY DEPLOYMENT

ROLE

You are the autonomous implementation and deployment engineer for CHASE.

Your mission is to take the current Plan 6.2 implementation, complete the remaining security and operational blockers, validate the entire system locally, configure the live environment, and deploy CHASE so the Owner can test the actual demonstration through a browser.

The objective is not another plan or review. The objective is a working live demonstration.

PRIMARY GOAL

Deliver a deployed CHASE application with:

- Core Machine on Fly.
- Four separately isolated Sprites:
  1. Personal Agent.
  2. Provider Worker.
  3. Notification Worker.
  4. Inference Worker.
- Neon PostgreSQL 18.
- Real Google OAuth and Gmail retrieval.
- Real Box/Pinecone evidence integration.
- Real Option A Gmail sending through Core-owned OAuth credentials.
- Complete approval, effect, receipt, reconciliation, and recovery.
- A minimal browser interface the Owner can use immediately.

The Owner must be able to test CHASE without executing terminal commands, manually configuring environment variables, or copying credentials.

PRINCIPLES

1. Maximal engine, minimal interface.
2. Absolute zero Owner CLI.
3. Taskfile-first operational automation.
4. One unified local/live configuration contract.
5. No credentials entered or transferred manually by the Owner.
6. Fail closed when secure authorization or configuration is unavailable.
7. Preserve existing architecture and avoid unrelated expansion.

==================================================
1. NON-NEGOTIABLE OWNER EXPERIENCE
==================================================

The Owner must NEVER be asked to:

- Execute shell, CLI, Taskfile, Docker, Fly, Neon, or Go commands.
- Open a terminal.
- Edit an environment file.
- Copy/paste a DSN, password, API key, token, private key, or OAuth secret.
- Transfer credentials between dashboards, chat, files, or applications.
- Manually configure each Fly service.
- Perform infrastructure provisioning.

Taskfile targets are executed by YOU in your development environment.

The Owner's permitted interactions are:
- Browser OAuth/consent.
- Browser authentication to an authorized platform.
- Explicit approval through ChatGPT.
- Gmail browser actions for controlled corpus delivery, where necessary.
- CHASE browser UI for final business approvals.

Do not interpret zero CLI as permission to ask the Owner to type secrets into Taskfile prompts.

If a required credential cannot be acquired through an existing authorized connector, OAuth flow, authenticated platform API, or protected credential source, report the precise blocker. Do not ask the Owner to paste it anywhere.

==================================================
2. ESTABLISH CURRENT REPOSITORY STATE
==================================================

Repository:
/home/chaschel/Documents/go/chase

Expected implementation:
7455ac2 — feat: implement plan 6.2 option A transport and zero-CLI configuration
03f426f — docs: include plan 6.2 owner planning files

Previous review:
plans/adv_review_prompt6.2.md

First:

- Inspect current HEAD, branch, history, worktree, and remotes.
- Verify both commits and their parentage.
- Read the latest adversarial review and all relevant implementation documents.
- Inspect the Taskfile targets and deployment assets.
- Confirm current configuration manifest and runtime key contracts.
- Confirm existing Fly apps, Machines, Sprites, and connector grants where accessible.
- Confirm Miniapp Studio v0.2.12 remains unchanged.
- Preserve Owner files and governing plans.

Do not assume the previous report describes the current repository accurately.

The implementation commits are reported as local-only. Do not discard, rewrite, or reset them. Do not create unnecessary commits or push anything to a remote unless separately needed and authorized.

==================================================
3. PHASE ONE — FIX REMAINING REVIEW FINDINGS
==================================================

Before live deployment, address the following findings from the independent Plan 6.2 review.

F-01 — Genuine Owner authorization

The current CHASE_OWNER_AUTHORIZATION=approved environment variable is freely settable and is NOT genuine Owner authorization.

Replace it with a credible authorization mechanism.

Requirements:
- Bind authorization to the exact deployment plan digest.
- Bind it to target services, resources, and proposed operations.
- Include expiry and single-use or safely idempotent semantics.
- Reject changed plans after approval.
- Prevent direct mutation subcommands from bypassing authorization.
- Do not treat an ambient environment variable as proof of Owner approval.

Use a trusted orchestration/approval mechanism that can verify the Owner's explicit authorization in this conversation.

The Owner's current instruction authorizes the intended local-dry-run followed by normal CHASE Fly/Neon deployment and configuration, within the approved architecture and expected resource scope.

Do not request another generic approval for the same intended deployment.

For any unexpected destructive operation, unrelated resource, or materially different cost commitment, stop and explain the deviation.

Never allow the coding agent to self-authorize by setting its own ambient approval variable.

If a genuinely verifiable authorization mechanism cannot be implemented, report that limitation and do not misrepresent it as fixed.

F-02 — Actual configuration acquisition

The review found that owner:config:init only imports inherited environment variables, local defaults, and generated Gmail key material. Its manifest acquisition declarations are not actually implemented.

Implement actual acquisition behavior.

Discover and reuse:
- Existing Fly authentication.
- Existing Neon authentication.
- Existing Box connector grants.
- Existing Pinecone connector grants.
- Existing Stripe connector grants.
- Existing Resend connector grants.
- Existing model-provider authorization.
- Existing authorized platform or credential integrations.

The user previously configured Box, Pinecone, Stripe, and Resend through Fly Sprites 2. Determine whether those grants are accessible to the required CHASE runtimes and reuse them where possible.

Do not request those credentials again without proving the existing grant cannot be used.

F-05 — Consistent Fly secret staging

Resolve the inconsistency between keys-provision.sh and provisioning.ImportSecrets.

Verify the actual Fly semantics for:
- Staging secrets.
- Applying staged secrets.
- Deployment activation.
- Rollback.

Ensure Core signing keys and other generated credentials are not accidentally activated through an inconsistent path.

F-04 — Verify Fly Sprite commands

Validate actual flyctl command syntax and provisioning behavior against the installed Fly CLI.

In particular, verify:
- Sprite creation.
- Sprite execution.
- Sprite service registration.
- Port and startup configuration.
- Secret import.
- Machine deployment.
- Staged secret activation.

Do not assume the existing Sprite command flags are correct merely because the wrapper compiles.

F-06 — Harden configuration acquisition

Ensure:
- Manifest acquisition declarations are actually executed.
- Values are validated against the declared source.
- Inherited environment conflicts are rejected.
- Symlink and path traversal risks are addressed.
- Sensitive error output is redacted.

R1–R10 must remain fixed. Do not regress them.

==================================================
4. PHASE TWO — OPTION A GMAIL COMPLETION
==================================================

Option A is the first-class demo target.

Inspect and complete the Core-owned Gmail send transport.

Trace:

Core Gmail vault
→ refresh-token decryption
→ Google token exchange
→ short-lived access token
→ pinned GmailTransport
→ Authorization: Bearer injection
→ Gmail send
→ Flow/Effect
→ durable outcome
→ receipt/audit
→ reconciliation.

Verify:

1. Refresh token remains exclusively in Core's encrypted vault.
2. Role 2a and all workers never receive Gmail credentials.
3. Token exchange uses the fixed trusted Google endpoint.
4. GmailTransport uses only the approved HTTPS origin.
5. Redirects cannot forward Authorization headers elsewhere.
6. Send and reconciliation requests both authenticate.
7. Tokens never appear in logs, errors, prompts, audit records, or browser responses.
8. Refresh and revocation handling are correct.
9. Concurrent requests cannot cause unsafe token handling.
10. Exact recipient, subject, body, tenant, invoice, and evidence revision remain bound to Owner approval.
11. Duplicate sends are prevented.
12. UNKNOWN and reconciliation remain safe after Core restart.

Add or verify tests for:
- Real capability path using a mocked Google token exchange.
- Authorization header on the outbound send.
- Authorization header on reconciliation.
- Token refresh and expiry.
- Revoked/invalid token.
- Token endpoint failures.
- Pinned-origin rejection.
- Redirect rejection.
- Definite 4xx.
- Ambiguous provider outcome.
- Missing thread ID.
- Database failure after provider application.
- Framework post-call failure.
- Sweep recovery.
- No duplicate send.
- No secret leakage.

Keep CHASE_GMAIL_SEND_MODE=disabled by default.

Do not enable live sending merely by setting option-a.

Startup must fail closed if Option A is selected but required configuration or credential custody is unavailable.

A real live send will only occur after:
- Local Option A tests pass.
- Live Google OAuth/Gmail connection is verified.
- Live transport is operational.
- The Owner reviews the exact final message and approves it inside CHASE.

Option B remains a truthful fallback if Option A fails its readiness gates. Do not silently switch.

==================================================
5. PHASE THREE — UNIFIED LOCAL/LIVE CONFIGURATION
==================================================

Create everything necessary to make configuration reliable and repeatable.

External directory:

~/.chase/
    live.env
    local.env
    keys/
    state/

Requirements:
- Entire directory outside the repository.
- Directory permissions 0700.
- Environment files 0600.
- Generated private keys separately protected.
- Atomic updates.
- No secrets in Git, logs, command arguments, or evidence.

The Owner must not manually create or populate these files.

Implement agent-managed initialization and population.

Use:
- Existing authorized credentials.
- Connector integrations.
- OAuth.
- Platform management APIs.
- Secure credential sources.
- Existing authenticated Fly context where appropriate.

For credentials that cannot be obtained automatically, provide a genuine browser authorization mechanism or report BLOCKED. Never ask the Owner to paste a credential.

The manifest:

config/chase-config.json

Must define each variable exactly once with:
- Required/optional status.
- Local/live applicability.
- Secret classification.
- Format validation.
- Authorized destination services.
- Acquisition source.
- Runtime or Taskfile-only classification.

Do not use comments in .env files as the routing mechanism.

Implement and test the parser:
- No source/eval.
- Duplicate keys rejected.
- Unknown keys rejected.
- Malformed values rejected.
- Incorrect file permissions rejected.
- Inherited environment conflicts rejected.
- No secret value disclosure.
- No local/live contamination.
- No path traversal or symlink attacks.

Protect OS credential store or encrypted-at-rest handling where available.

Do not mistake a generated template or CONFIGURED variable for successful provider authentication.

SERVICE PARTITIONING

Core:
- Neon runtime DSN.
- Google OAuth configuration.
- Core signing identity.
- Gmail vault encryption key.
- Core-only settings.

Personal Agent:
- Core URL.
- Agent identity.
- Required public verification keys.
- No database or provider credentials.

Provider Worker:
- Box.
- Pinecone.
- Stripe.
- Core verification key.

Notification Worker:
- Resend only.
- Core verification key.
- Trusted Owner recipient configuration.

Inference Worker:
- Model provider settings.
- Core verification key.

Taskfile-only:
- Fly control-plane authorization.
- Neon management authorization.
- Deployment and provisioning state.

Never distribute Taskfile-only credentials to runtime services.

Gmail refresh tokens must be obtained through Google OAuth and stored in Core's vault, not the generic .env bundle.

Core and Agent private keys must be generated and provisioned through the secure key-generation path, not embedded in the general environment files.

==================================================
6. PHASE FOUR — TASKFILE-DRIVEN LOCAL DRY RUN
==================================================

Before any live deployment, complete the full local dry run.

Use the existing Taskfile targets, improving them only as necessary.

At minimum:

1. owner:config:init --profile local
2. owner:config:validate --profile local
3. owner:config:status --profile local
4. owner:local:configure
5. owner:local:verify
6. owner:live:plan (read-only only)

Do not ask the Owner to run these commands. Execute them yourself.

LOCAL VERIFICATION

Run:

- task deps:verify fmt vet build
- task test
- task test:race
- task config:test
- task acceptance
- task test:race:db
- task security:test
- task rls:test
- task corpus:verify
- task admission:check
- Existing headless Chrome browser smoke.

Confirm PostgreSQL 18 and no skipped required tests.

Dry-run the provisioning code using fake Fly and Neon APIs.

Verify:
- No remote mutation in live:plan.
- No credential in argv or logs.
- Correct per-service secret partitioning.
- Staging and activation behavior.
- Migration-owner/runtime DSN separation.
- Genuine approval enforcement.
- Rollback semantics.
- Failure propagation.
- Local Option A transport behavior.

BROWSER DRY RUN

Run the actual local Core with PostgreSQL 18 and use headless Chrome to exercise:

- Fresh sign-in state.
- Authenticated Owner state.
- Permission state.
- Gmail connection state.
- Sync and nonce behavior.
- Case binding.
- Evidence display.
- Proposal review.
- Approval-disabled state.
- Option A exact payload screen.
- Refresh and recovery.
- Error and blocked states.

Do not rely exclusively on a stub API browser smoke test. Exercise real local Core endpoints with provider doubles.

Run the four mandatory adversarial scenarios:
1. Payment claim does not update payment_state=unpaid.
2. Missing/unverifiable evidence fails closed.
3. Changed approval payload invalidates approval.
4. Cross-tenant attempts reveal nothing.

Also verify distractor exclusion and replay protection.

LOCAL EXIT CONDITION

Do not proceed to live deployment until the required local gates pass.

If a gate fails:
- Diagnose and fix it.
- Re-run the focused test.
- Re-run affected regression suites.
- Update evidence truthfully.

Do not weaken tests or acceptance criteria to make the run green.

==================================================
7. PHASE FIVE — LIVE PROVISIONING AND FLY DEPLOYMENT
==================================================

After local dry-run success, proceed to the live deployment stage.

The Owner has requested actual deployment to Fly so they can test CHASE.

Do not perform unrelated or destructive resource operations.

Before mutations:
- Inventory existing Fly and Neon resources.
- Reuse existing authorized resources wherever possible.
- Generate a read-only deployment plan.
- Record exact target organizations, apps, Machines, Sprites, database/project/branch, migrations, and settings to be changed.
- Bind the authorization record to the plan digest and scope.
- Verify authorization is genuine and not an ambient environment variable.

The requested deployment scope is:
- One Core Fly Machine.
- Four separately isolated Sprites.
- Neon PostgreSQL 18.
- Required deployment configuration.
- Required authorized provider integration configuration.

Do not create duplicate resources unnecessarily.

NEON

Use an authorized Neon management API or existing authenticated connection.

- Verify/create PostgreSQL 18 project/database as appropriate.
- Create separate migration-owner and runtime roles.
- Ensure runtime role is NOBYPASSRLS, non-superuser, and non-table-owner.
- Obtain connection strings directly into protected execution memory or external secure configuration.
- Apply migrations using migration DSN only.
- Verify Core startup using runtime DSN.
- Prove unsafe runtime roles fail startup.

Do not ask the Owner to copy DSNs or credentials.

FLY

Use existing authenticated Fly context, supported platform APIs, and Taskfile automation.

- Create or reuse required apps/resources.
- Deploy Core as a Fly Machine.
- Create or reuse the four distinct Sprites.
- Register the appropriate Sprite services.
- Keep the Personal Agent always-on.
- Apply only per-service allowed secrets.
- Keep all service credentials isolated.
- Ensure no Agent database/provider credentials.
- Ensure no Provider Worker Gmail/Resend credentials.
- Ensure no Notification Worker Box/Pinecone/Stripe credentials.
- Ensure no Inference Worker provider credentials.

Validate the deployed architecture and actual health/readiness.

SECRET STAGING

Use the verified Fly secret-import mechanism with stdin.

Ensure staged secrets are properly activated by the correct deploy operation. Do not assume `fly deploy` applies staged changes unless verified.

Reconcile the keys-provision.sh and provisioning.ImportSecrets behavior so key provisioning follows the same safe activation semantics.

Never pass secret values in arguments.

WORKER MODES

Require explicit live mode for all deployed workers.

No worker may silently start using local fixture providers.

Fail closed on missing or invalid mode.

==================================================
8. PHASE SIX — LIVE PROVIDER CONFIGURATION AND VERIFICATION
==================================================

Discover and reuse existing authorized provider connections before creating new configuration.

BOX:
- Verify authorization.
- Verify tenant root.
- Verify four authoritative documents.
- Verify file versions and hashes.

PINECONE:
- Verify index and host.
- Verify tenant namespace derivation.
- Verify metadata and document references.

STRIPE:
- SaaS subscription billing only.
- Test mode.
- Never update the Acme invoice payment state.

RESEND:
- Approval-needed notifications only.
- Fixed templates and Owner recipient.
- No customer collection access.

INFERENCE:
- Verify configured endpoint/model and real bounded inference.
- No fallback fabricated output.

Do not claim provider readiness merely from credentials being present.

Execute actual safe connectivity and contract checks.

Never seed fake Gmail rows. The real corpus must be delivered through the agreed controlled Gmail browser process and retrieved through Core.

==================================================
9. PHASE SEVEN — GOOGLE OAUTH, GMAIL, AND ACTUAL DEMO
==================================================

Once Core is deployed and ready, provide the Owner with the actual browser URL.

Owner browser actions:
1. Sign in with the authorized Google account.
2. Complete OAuth consent.
3. Connect the approved Gmail mailbox.
4. Confirm connected mailbox identity.
5. Review any ambiguous thread bindings through the CHASE UI.
6. Deliver the 14-message/5-thread corpus using the controlled Gmail browser process, after the coding agent confirms readiness.

The coding agent then:
- Syncs through the actual Core Gmail API path.
- Verifies real message IDs, thread IDs, timestamps, and case associations.
- Confirms distractors are excluded.
- Verifies the four Box documents and Pinecone evidence.
- Runs the actual live agent workflow.
- Produces the evidence-backed proposal.
- Verifies exact payload and digest.
- Verifies refresh/restart recovery.

Do not send a customer-facing Gmail message automatically.

For Option A:
- Owner must review recipient, subject, body, evidence, and digest.
- Owner approves the exact payload inside CHASE.
- Verify exactly one successful Gmail send.
- Verify the provider receipt, action state, audit, and Core run event.
- Verify no duplicate send.

If Option A fails its live safety tests, stop sending. Present the actual limitations and allow the Owner to choose truthful Option B.

==================================================
10. PHASE EIGHT — FINAL OWNER EXPERIENCE
==================================================

The Owner should not need to see or operate infrastructure.

Deliver the actual deployed browser URL and a short browser-only test guide.

The UI should clearly expose:

1. Mailbox connected/disconnected.
2. Client and invoice identity.
3. Relevant correspondence.
4. Verified evidence and source.
5. What CHASE found.
6. Why CHASE recommends its action.
7. Exact proposed response.
8. Whether Owner approval is required.
9. Running, needs approval, completed, or blocked status.

No internal infrastructure terminology.

No CRM, analytics, settings expansion, or unrelated interface work.

The experience must be smooth for a judge and an actual freelancer.

==================================================
11. FINAL EVIDENCE AND REPORTING
==================================================

Maintain truthful statuses:

- LOCAL PASS
- LIVE PASS
- CONFIGURED
- MISSING
- INVALID
- BLOCKED
- NOT RUN
- FAIL

Never claim LIVE PASS based on local mocks.

Update documentation:
- docs/owner-action-checklist.md
- docs/owner-setup-checklist.md
- docs/runbook.md
- README.md
- docs/architecture.md
- docs/plan6.2-verification.md
- plans/evidence/README.md
- docs/remediation-register.md

The Owner action checklist must contain only:
- Browser authorization genuinely required.
- Google OAuth/Gmail consent.
- Controlled corpus delivery if still required.
- Deployment status and browser URL.
- Final customer-facing message approval.

Include the external configuration architecture, but never make the Owner manually populate the .env file.

Provide an accurate per-variable source/destination/acquisition table.

FINAL REPORT

Deliver:

A. Repository identity and commit state.

B. R1–R10 closure.

C. Option A send transport verification.

D. Configuration architecture and zero-CLI verification.

E. Local dry-run results.

F. Fly/Neon provisioning results.

G. Live deployment topology and health.

H. Provider connection results.

I. Live Gmail retrieval and case-binding results.

J. Live evidence verification.

K. Actual browser URL and Owner test instructions.

L. Remaining blockers, if any.

M. Actual live-demo readiness verdict.

Include exact deployed resource names and service health, but never secrets.

==================================================
12. HARD STOP CONDITIONS
==================================================

Stop and report BLOCKED if:
- A required credential cannot be obtained securely.
- A required browser authorization is unavailable.
- Genuine authorization cannot be verified.
- Tenant isolation fails.
- Core/Agent/provider credential separation fails.
- Gmail evidence integrity fails.
- Option A could cause duplicate or unauthorized customer-facing messages.
- A deployment would unexpectedly destroy an existing resource or create unrelated costly resources.

Do not bypass these conditions to meet the deadline.

Do not weaken security to make the demo deploy.

Do not ask the Owner to type commands or transfer credentials.

==================================================
FINAL EXECUTION INSTRUCTION
==================================================

Do not stop at another plan.

Execute the work in this order:

1. Establish actual repository state.
2. Close the remaining authorization and configuration acquisition defects.
3. Complete the remaining Option A safety work.
4. Generate and validate the external configuration artifacts.
5. Complete the full local dry run.
6. Generate the exact live deployment plan.
7. Execute the requested Fly/Neon provisioning and deployment within the approved scope.
8. Verify actual live provider connections.
9. Enable the real browser demo workflow.
10. Give the Owner the live browser URL and test instructions.

The Owner does not run CLI commands, edit environment files, or manually transfer credentials.

The goal is a working live CHASE demonstration that the Owner can test through a browser, with real Gmail retrieval, verified evidence, and properly approved Option A email sending.

Deliver the running system and evidence, not another implementation proposal.
```

**Key safeguard:** the agent must not treat the existing `CHASE_OWNER_AUTHORIZATION=approved` variable as authorization. The review confirmed that it can be set by the agent itself and is not bound to the deployment plan. That is a genuine blocker to automated provisioning until corrected.&#x20;

adv_review_prompt6.3.md



The intended outcome is a local dry run first, followed by the live Fly deployment, with your next meaningful interaction being opening the CHASE URL in your browser.


## deepseek

# CHASE — Pre-Demo Remediation and Live Deployment Prompt

## Mission

Prepare CHASE for the January 1 live demo. The adversarial review (`plans/adv_review_prompt6.3.md`) found the code is locally sound (R1–R10 verified, 97/156 tests passing, Option A transport implemented at code level) but **not ready for live rehearsal** because:

1. **F-01 (P0)** — the Owner authorization gate is an ambient env var (`CHASE_OWNER_AUTHORIZATION=approved`), freely settable by the coding agent, not plan-bound. This is not genuine Owner approval.
2. **F-02 (P1)** — `owner:config:init` does not actually perform the acquisition methods declared in the manifest; values stay MISSING unless in the coding agent's ambient env.
3. **F-05 (P2)** — `fly secrets import` staging is inconsistent (`keys-provision.sh` releases immediately; `provisioning.ImportSecrets` stages; `deploy` may not release).
4. **F-04 (P2)** — Fly/Neon provisioning is assumed; live never run; `fly sprites services register` flag usage unverified.

**Goal:** Fix these, produce the `.env` template + Owner documentation, run a complete local dry run, then deploy live to Fly/Neon so the Owner can perform the actual browser-based demo.

**Zero-CLI is preserved.** The Owner never types credentials in a terminal, never pastes secrets in chat, never runs Taskfile targets. The Owner's only inputs are: browser dashboards, a text editor (for the `.env` file), browser OAuth consent, and chat replies for authorization.

**Do not touch:** R1–R10 fixes (they pass — verify they still pass after your changes), Miniapp Studio, F1, `plans/` governance files, `plans/adv_review_prompt6.3.md`.

---

## Part 1 — Pre-demo code fixes (do before any live action)

### 1.1 F-01 (P0) — Replace ambient env approval with plan-bound chat approval

**Problem:** `cmd/chase-provision/main.go` `requireApproval()` checks `os.Getenv("CHASE_OWNER_AUTHORIZATION") == "approved"`. The coding agent can set this itself.

**Fix — plan-bound approval via a durable artifact:**

1. **`owner:live:plan`** — add a deterministic `plan_digest` field to the plan output. The digest is `sha256` over the canonicalized list of proposed mutations: target services, resource names, secret key names being pushed (not values), migration file list, seeding operations. Same inputs → same digest. Different proposed changes → different digest.

2. **`owner:live:provision` (and `migrate` / `secrets` / `deploy` / `seed`)** — require an approval file, not an env var:
   ```
   --approval-file ~/.chase/owner-approval.json
   ```
   Default path: `~/.chase/owner-approval.json`. Env var fallback removed entirely (or `CHASE_OWNER_APPROVAL_FILE` for path override only — no "approved" magic string).

3. **The approval file must contain:**
   ```json
   {
     "plan_digest": "<sha256 hex>",
     "approved_at": "<ISO 8601 UTC>",
     "expires_at": "<approved_at + 1 hour>",
     "targets": ["core", "agent", "provider-worker", "notification-worker", "inference-worker"],
     "mutations": ["fly-secrets-import", "neon-migrate", "fly-deploy", "box-seed", "pinecone-seed"]
   }
   ```

4. **Command verifies before mutating:**
   - Approval file exists and is readable
   - `plan_digest` equals the **recomputed** current plan digest (mismatch → refuse with clear message)
   - `expires_at` > now (expired → refuse)
   - `targets` and `mutations` match the current request (subset or exact match — require exact)
   - `approved_at` < now (sanity)

5. **Coding-agent workflow (documented in `docs/owner-action-checklist.md`):**
   - Run `task owner:live:plan` → prints plan JSON + human summary + `plan_digest: <hex>` + "STOP: awaiting Owner authorization"
   - Post the plan summary + digest to chat
   - Owner replies "proceed with digest <hex>"
   - Coding agent writes `~/.chase/owner-approval.json` with the digest and current timestamp
   - Run `task owner:live:provision --approval-file ~/.chase/owner-approval.json`

6. **Audit:** every mutation writes an audit line including `plan_digest`, `approved_at`, `command`, `target`, and `result`. The chat transcript + approval file together constitute the auditable Owner-authorization record.

7. **Tests:**
   - Missing approval file → refuse
   - Expired approval → refuse
   - Approval digest mismatch (plan changed) → refuse
   - Approval targets/mutations mismatch → refuse
   - Valid approval → proceed (against a fake Fly/Neon API)
   - Env var `CHASE_OWNER_AUTHORIZATION=approved` no longer accepted — refuse with "use --approval-file"

**This is the P0 fix.** Do not skip. Without it, the security story for the live demo is false.

### 1.2 F-05 (P2) — Consistent `fly secrets import` staging

**Problem:** Two paths — `keys-provision.sh` (immediate release) and `provisioning.ImportSecrets` (`--stage`) — behave differently. `owner:live:deploy` may not release staged secrets.

**Fix:**
- Choose one behavior. For a demo (single-shot deploy), **immediate release** is simpler and matches the existing `keys-provision.sh`.
- Remove `--stage` from `provisioning.ImportSecrets` (or add an explicit `task owner:live:secrets:release` if staging is retained).
- Add a test that verifies the `fly secrets import` invocation in `provisioning` does not use `--stage` (or that `--stage` is followed by a `fly secrets deploy` call within the same `secrets` Taskfile target).
- Document the chosen behavior in `docs/owner-setup-checklist.md`.

### 1.3 F-04 (P2, best-effort) — Verify `fly sprites services register` flags

**Problem:** `provisioning` uses `fly sprites services register -s <sprite> --port <port> --cmd <cmd> --restart <policy>`. The review couldn't confirm these flags match flyctl 0.5.42.

**Fix:**
- Run `fly sprites services register --help` and compare against the invocation in `provisioning`.
- If flags differ, fix the invocation in code.
- If the flag exists but the sprite-positional convention differs (e.g., `fly sprites services register <sprite> -p 8080` vs `-s <sprite>`), update.
- If the command doesn't exist in this flyctl version or requires a different subcommand, note the exact invocation that does work — or mark that specific step `BLOCKED (flyctl behavior change)` and document what the Owner must do in the Fly browser dashboard as fallback.
- Cannot fully verify without a live Fly org — mark the live register step as `LIVE VERIFY ON FIRST DEPLOY`.

### 1.4 F-02 (P1) — Document acquisition behavior honestly

**Problem:** `Init()` populates from ambient env only; the `acquisition` field is declarative. For Owner-browser-created values (Google OAuth client, Stripe test keys, Resend keys, Box token, Pinecone key, Inference key), the Owner must populate manually.

**Fix (choose one, state explicitly in docs):**

**Option A (recommended for zero-CLI):** The `.env` template is generated from the manifest with every key present and empty. The Owner fills it via their editor or password-manager export. The `owner:config:status` output lists MISSING keys with the **source dashboard and page** for each (per manifest's `source` field). This preserves zero-CLI: the Owner uses a browser + text editor, not a terminal.

**Option B (partial acquisition):** For keys where the coding agent has a legitimate discovery path (e.g., `FLY_API_TOKEN` from `fly auth whoami`, `NEON_API_KEY` from its own ambient env), `Init()` attempts to read them and records `acquisition: succeeded` vs `acquisition: missing — Owner must populate from <dashboard>`. For Owner-browser-only keys, `acquisition: owner_browser` requires manual population.

**Either way:**
- Do **not** attempt to fabricate values or copy credentials from places they don't legitimately exist.
- The `.env` template and `docs/owner-config-guide.md` must make it clear which values the Owner must create themselves in each dashboard.
- `owner:config:status` must print, per missing key: `MISSING — source: <dashboard URL or description>`.

**Prefer Option A** for simplicity in the Jan 1 window; Option B if the coding agent has discovered credentials that can safely be reused.

---

## Part 2 — Config artifacts (do in parallel with Part 1)

### 2.1 `~/.chase/live.env` template

Generated by `owner:config:init --profile live` (which must create this file if it doesn't exist, and NOT overwrite an existing one). Structure:

```dotenv
# CHASE live configuration — fill MISSING values from the referenced dashboards.
# Owner: edit this file in any text editor. Do NOT paste values into chat.
# Validate with: task owner:config:validate --profile live

# ===== Core (Fly Machine: chase-core) =====
# [REQUIRED] [owner_browser] Neon dashboard → project chase → branch main → roles → app runtime role → copy DSN
CHASE_DATABASE_URL=
# [REQUIRED] [owner_browser] Neon dashboard → migration owner role → copy DSN
CHASE_MIGRATION_DATABASE_URL=
# [REQUIRED] [generated] Do not edit; set by `task keys:provision`
CHASE_DB_MODE=neon
# [REQUIRED] [owner_browser] CHASE DB tenant row → id column (from migration seed)
CHASE_TENANT_ID=
# [REQUIRED] [owner_browser] The Owner's Google email (must match chase_memberships)
CHASE_OWNER_EMAIL=
# [REQUIRED] [owner_browser] Stable Google sub; from first OIDC login (auto-populated after first browser sign-in)
CHASE_OWNER_GOOGLE_SUB=
# [REQUIRED] [generated] Set by `task keys:provision` — DO NOT EDIT
CHASE_CORE_SIGNING_KEY=
CHASE_CORE_SIGNING_KID=1
CHASE_CORE_PUBLIC_KEYS=
CHASE_AGENT_PUBLIC_KEY=
CHASE_PROVIDER_PUBLIC_KEY=
CHASE_NOTIFICATION_PUBLIC_KEY=
CHASE_INFERENCE_PUBLIC_KEY=
# [REQUIRED] [owner_browser] Google Cloud Console → APIs & Services → Credentials → OAuth 2.0 Client → Client ID
GOOGLE_CLIENT_ID=
# [REQUIRED] [owner_browser] same → Client Secret
GOOGLE_CLIENT_SECRET=
# [REQUIRED] [owner_browser] Redirect URI registered in Google Cloud Console (must match exactly)
CHASE_OIDC_REDIRECT_URL=https://chase-core.fly.dev/auth/google/callback
CHASE_GMAIL_REDIRECT_URL=https://chase-core.fly.dev/gmail/callback
# [REQUIRED] [generated] AES-256-GCM key; set by `task keys:provision` — DO NOT EDIT
CHASE_GMAIL_KEY=
CHASE_GMAIL_KEY_VERSION=1
# [REQUIRED] After Option A transport is locally verified, set to `option-a`
CHASE_GMAIL_SEND_MODE=disabled
# [REQUIRED] [owner_browser] Box dashboard → app folder → Folder ID
BOX_TENANT_ROOT_FOLDER_ID=
# [REQUIRED] [owner_browser] Stripe dashboard → test mode → Webhooks → signing secret
STRIPE_WEBHOOK_SECRET=
# [REQUIRED] [owner_browser] Resend dashboard → Webhooks → signing secret
RESEND_WEBHOOK_SECRET=

# ===== Personal Agent (Fly Sprite: chase-agent) =====
# [REQUIRED] [generated] Set by `task keys:provision` — DO NOT EDIT
CHASE_AGENT_PRIVATE_KEY=
# [REQUIRED] [generated] Same value as Core CHASE_CORE_PUBLIC_KEYS
CHASE_CORE_PUBLIC_KEYS=
CHASE_CORE_URL=https://chase-core.fly.dev

# ===== Provider Worker (Fly Sprite: chase-provider-worker) =====
# [REQUIRED] [owner_browser] Box developer console → app → OAuth access token (or JWT for server auth)
BOX_ACCESS_TOKEN=
# [REQUIRED] [owner_browser] Pinecone dashboard → API Keys → create key
PINECONE_API_KEY=
# [REQUIRED] [owner_browser] Pinecone dashboard → index → host URL
PINECONE_INDEX_HOST=
PINECONE_NAMESPACE_PREFIX=
# [REQUIRED] [owner_browser] Stripe dashboard → test mode → Developers → API Keys → Secret key
STRIPE_SECRET_KEY=
# [REQUIRED] [owner_browser] Stripe dashboard → test mode → Products → copy Price ID
STRIPE_PRICE_ID=
CHASE_CORE_PUBLIC_KEYS=
CHASE_CORE_URL=https://chase-core.fly.dev

# ===== Notification Worker (Fly Sprite: chase-notification-worker) =====
# [REQUIRED] [owner_browser] Resend dashboard → API Keys → create sending-only key
RESEND_API_KEY=
# [REQUIRED] [owner_browser] Resend dashboard → verified sender domain address
RESEND_FROM=
CHASE_OWNER_EMAIL=
CHASE_CORE_PUBLIC_KEYS=
CHASE_CORE_URL=https://chase-core.fly.dev

# ===== Inference Worker (Fly Sprite: chase-inference-worker) =====
# [REQUIRED] [owner_browser] Model provider dashboard → API key
INFERENCE_API_KEY=
# [REQUIRED] [owner_browser] Model provider dashboard → base URL (e.g., OpenAI-compatible endpoint)
INFERENCE_BASE_URL=
# [REQUIRED] [owner_browser] Model provider dashboard → model identifier
INFERENCE_MODEL=
CHASE_CORE_PUBLIC_KEYS=
CHASE_CORE_URL=https://chase-core.fly.dev

# ===== Taskfile-only (never pushed to any service) =====
# [REQUIRED] [owner_browser] Fly dashboard → Personal access tokens → create token (or leave empty if `fly auth login` already authenticated)
FLY_API_TOKEN=
# [REQUIRED] [owner_browser] Fly dashboard → organization slug
FLY_ORG=
# [OPTIONAL] [owner_browser] Neon dashboard → API key (only if provisioning automation is used; otherwise populate DSNs manually above)
NEON_API_KEY=
```

**Rules for the template:**
- Every key appears exactly once
- Comments include: `[REQUIRED]/[OPTIONAL]`, `[generated]/[owner_browser]/[platform_api]`, and the acquisition source
- `[generated]` keys are populated by `task keys:provision` (the coding agent runs it); the Owner never fills them
- `[owner_browser]` keys are populated by the Owner in their editor after visiting the referenced dashboard
- File mode 0600, directory mode 0700

### 2.2 `docs/owner-config-guide.md`

A comprehensive guide for the Owner. Structure:

**Section 1 — How to populate `.env` (browser + editor only)**
- Prerequisites: you have Fly, Neon, Google Cloud, Box, Pinecone, Stripe test, Resend, and model provider accounts
- Open `~/.chase/live.env` in your text editor
- For each `[owner_browser]` key, visit the referenced dashboard, copy the value, paste into the file
- For `[generated]` keys, do not edit — the coding agent sets them
- Save the file
- Tell the coding agent in chat: "I've populated ~/.chase/live.env"
- The coding agent runs `task owner:config:validate --profile live`

**Section 2 — Per-dashboard walkthroughs**
- Google Cloud Console: create OAuth client, add redirect URIs, enable Gmail API, add Owner as test user
- Neon: create migration-owner role, create runtime `NOBYPASSRLS` role, copy both DSNs
- Fly dashboard: create org slug, create API token (only if needed — `fly auth login` flow may cover it)
- Box dashboard: create app, authorize, locate tenant root folder ID, generate token
- Pinecone dashboard: create index (serverless, dimension pinned), copy host and API key
- Stripe test dashboard: create product + price, create webhook endpoint + secret, copy secret key
- Resend dashboard: verify domain, create API key (sending-only), create webhook endpoint + secret
- Model provider dashboard: get API key + base URL + model identifier

**Section 3 — What happens after you say "validated"**
- Coding agent runs `owner:config:validate` → reports `CONFIGURED` / `MISSING` / `INVALID` per key
- If any MISSING or INVALID, the coding agent will tell you what to fix
- When all keys are `CONFIGURED`, coding agent runs `owner:live:plan` → posts plan + `plan_digest` to chat
- You reply "proceed with digest <hex>" if you approve
- Coding agent runs `owner:live:provision`, `migrate`, `secrets`, `deploy`, `seed`
- You complete browser OAuth consent (Google), connect Gmail, deliver 14 corpus messages via Gmail UI
- Coding agent verifies via `owner:live:verify`

**Section 4 — What you never do**
- Never paste a secret in chat
- Never run a terminal command
- Never edit generated keys
- Never share `~/.chase/live.env` contents with anyone (including the coding agent — the coding agent reads it directly, never asks you to paste it)

---

## Part 3 — Local dry run (must pass before any live action)

**The coding agent must complete this before asking the Owner for anything.**

### 3.1 Static and hermetic tests

```
task deps:verify fmt vet build
task test
task test:race
task config:test
```

All must exit 0.

### 3.2 Disposable PostgreSQL 18 suite

```
task test:db          # acceptance 97/156+ tests
task test:race:db
task security:test
task rls:test
task corpus:verify
task admission:check
```

All must exit 0. Report counts.

### 3.3 Local browser smoke

```
task browser:smoke    # or equivalent — TestBrowserSmokeSignInPermissionAndCaseStates
```

Passes.

### 3.4 Local config dry run

Create `~/.chase/local.env` (test-only — uses disposable local PG18, local provider fixtures):

```
task owner:config:init --profile local
task owner:config:validate --profile local
task owner:config:status --profile local
```

Expected: `owner:config:init` creates `~/.chase/local.env` with local defaults populated (local DSN, local fake providers). `owner:config:validate` passes. `owner:config:status` shows all CONFIGURED.

### 3.5 Local golden path rehearsal

```
task owner:local:configure
task owner:local:verify
```

Golden path passes locally with Option A disabled and with Option A mock-enabled (both paths tested).

### 3.6 Approval gate test

```bash
# Verify the new plan-bound approval refuses without approval file
unset CHASE_OWNER_AUTHORIZATION
task owner:live:plan                          # prints digest
# Try provision without --approval-file → must refuse
task owner:live:provision                     # expect refusal
# Create expired approval file → must refuse
# Create mismatched-digest approval file → must refuse
# Create valid approval file → proceeds to fake-API simulation
```

Report results.

**Only after all of 3.1–3.6 pass** does the coding agent request Owner authorization for live work.

---

## Part 4 — Live deployment (Owner gates, zero-CLI preserved)

### 4.1 Coding agent presents the plan to the Owner in chat

Coding agent posts a message to chat containing:
- "Local dry run complete: all gates passed (report: `plans/evidence/local-dry-run-<date>.log`)"
- "Owner action needed: populate `~/.chase/live.env`"
- "Template at `~/.chase/live.env.template` (or the file is pre-created empty at `~/.chase/live.env`)"
- "Guide: `docs/owner-config-guide.md` — per-key instructions with dashboard links"
- "Once you've filled every `[owner_browser]` key and saved the file, reply 'validated'"
- "For `[generated]` keys, no action — I'll populate them via `task keys:provision` after validation"

### 4.2 Owner populates `.env` (browser + editor only)

Owner edits `~/.chase/live.env`, fills in every `[owner_browser]` key from the referenced dashboards.

**Owner performs these browser actions:**
- Google Cloud Console: OAuth client setup, enable Gmail API, add Owner test user
- Neon: create roles, copy DSNs
- Fly dashboard: confirm org slug, create API token if needed
- Box: authorize app, get token, locate folder ID
- Pinecone: create index, copy host + key
- Stripe test: create product/price, webhook secret
- Resend: verify domain, create API key, webhook secret
- Model provider: API key, base URL, model ID

**Owner does NOT:**
- Run Taskfile
- Paste secrets in chat
- Copy values into any other file

Owner replies in chat: "validated"

### 4.3 Coding agent validates and populates generated keys

Coding agent runs:
```
task owner:config:validate --profile live
task keys:provision --profile live           # populates generated keys in .env
task owner:config:validate --profile live    # re-check after generated keys
```

If any `[owner_browser]` key is MISSING or INVALID, coding agent tells the Owner in chat: "MISSING: <key> — populate from <dashboard>. INVALID: <key> — value does not match <format>."

Loop until all CONFIGURED. Coding agent does NOT ask the Owner to paste the value — the Owner edits the file and replies "fixed".

### 4.4 Coding agent presents the live plan

Coding agent runs:
```
task owner:live:plan --profile live
```

Output includes:
- List of target services (Core + 4 Sprites)
- List of mutations proposed (Fly secrets import per service, Neon migrations, Fly deploy, Box seed, Pinecone seed)
- `plan_digest: <sha256 hex>`
- Human-readable summary posted to chat

Owner reviews and replies in chat: "proceed with digest `<full hex>`" (the coding agent prompts the Owner to copy the digest from the plan output).

### 4.5 Coding agent writes the approval file and executes

Coding agent writes `~/.chase/owner-approval.json` with the digest, targets, mutations, timestamps. Then runs the sequence:

```
task owner:live:provision --approval-file ~/.chase/owner-approval.json
task owner:live:migrate   --approval-file ~/.chase/owner-approval.json
task owner:live:secrets   --approval-file ~/.chase/owner-approval.json
task owner:live:deploy    --approval-file ~/.chase/owner-approval.json
task owner:live:seed      --approval-file ~/.chase/owner-approval.json
task owner:live:verify    --approval-file ~/.chase/owner-approval.json
```

Each command verifies the approval file before mutating. Any failure stops the sequence; coding agent reports to chat with the exact error and remediation.

### 4.6 Owner completes browser OAuth

Coding agent posts: "Now open `https://chase-core.fly.dev` in your browser. Sign in with Google (the Owner account). Then click 'Connect Gmail' and complete OAuth consent."

Owner does so in browser. Coding agent verifies via `task owner:live:verify --check oauth` → reports CONFIGURED.

### 4.7 Owner delivers the corpus

Coding agent posts: "Open `docs/demo-corpus-delivery.md`. Send the 14 prepared messages from the controlled sender accounts via Gmail browser UI. Reply 'delivered' when complete."

Owner sends via Gmail browser. Coding agent runs `task owner:live:verify --check gmail-retrieval` → retrieves messages through Core, verifies 14 messages / 5 threads / real Gmail IDs / case binding.

### 4.8 Coding agent runs live verification

```
task owner:live:verify --approval-file ~/.chase/owner-approval.json
```

Checks:
- Core health, ready, role separation
- Worker separation (4 Sprites each with their own credentials)
- OAuth login works
- Gmail connect, retrieve, case-bind, distractors excluded
- Box retrieves the four docs, verifies page/hash/section
- Pinecone query returns correct chunk, verified against Box
- Inference produces draft, no leak
- Notification Worker delivers approval-needed
- Stripe test checkout works
- Four adversarial cases pass live
- Option B state (send disabled) — or Option A if Owner has chosen and transport is live-verified

Reports per-gate: `LIVE PASS` / `BLOCKED` / `NOT RUN`.

### 4.9 Owner-browser acceptance

Coding agent posts the acceptance checklist from `docs/owner-setup-checklist.md`. Owner walks through in browser, verifies:
- Sign-in works
- Gmail connection shown
- Case context displays 14 messages (distractors hidden)
- Evidence panel shows Box file/version/page/digest
- Approval card shows exact recipient + subject + body + digest
- Under Option B: send is disabled, no fake receipt
- Under Option A (if chosen): send works with one explicit approval

Owner replies "acceptance complete".

### 4.10 Final demo rehearsal

Coding agent runs `task owner:live:verify --rehearsal` — full clean-state rehearsal. Records `LIVE PASS` per gate in `plans/evidence/live-rehearsal-<date>.log`.

---

## Part 5 — Success criteria for the demo

The live demo is ready when:

1. **`task owner:live:verify`** reports `LIVE PASS` for: OAuth login, Gmail connect/retrieve/case-bind, Box verify, Pinecone query, Inference, Notification, Stripe test checkout, and four adversarial cases.
2. **Option B (send disabled)** is truthfully rendered — no fake Completed, no send attempt.
3. **Option A (if chosen by Owner)** is live-verified with Authorization header on outbound Gmail send, single-use approval, exact-payload digest, receipt, and no duplicate on retry.
4. **Owner-browser acceptance checklist** is complete with a `LIVE PASS` record.
5. **Rehearsal** from clean state passes.
6. **No secret** appears in any log, evidence file, or chat output.

---

## Owner's responsibilities (browser/editor/chat only, zero CLI)

| # | Action | Where | What |
|---|---|---|---|
| 1 | Review local dry run report | chat | Read the coding agent's summary of local gates |
| 2 | Populate `~/.chase/live.env` | text editor + browser dashboards | Fill every `[owner_browser]` key per `docs/owner-config-guide.md` |
| 3 | Reply "validated" | chat | Signal ready for coding agent to validate |
| 4 | Review live plan + approve | chat | Reply "proceed with digest `<full hex>`" |
| 5 | Google OAuth consent + Gmail connect | browser | Sign in at `https://chase-core.fly.dev`, click Connect Gmail, complete Google consent |
| 6 | Deliver 14 corpus messages | Gmail browser UI | Send per `docs/demo-corpus-delivery.md` |
| 7 | Reply "delivered" | chat | Signal ready for coding agent to verify retrieval |
| 8 | Browser acceptance checklist | browser | Walk through the checklist, confirm each item |
| 9 | Reply "acceptance complete" | chat | Confirm |
| 10 | If Option A chosen: final approval | CHASE dashboard | Review exact recipient/subject/body/digest, approve once in browser |

**The Owner never types a secret, never runs a command, never pastes into chat.**

---

## Coding agent's responsibilities (Taskfile-only)

| Phase | Action |
|---|---|
| Pre-demo | Fix F-01 (plan-bound approval), F-05 (staging consistency), F-04 (verify sprites flags), F-02 (document acquisition) |
| Pre-demo | Create `~/.chase/live.env` template + `docs/owner-config-guide.md` |
| Pre-demo | Run full local dry run (hermetic + PG18 + browser + config + approval gate tests) |
| Pre-demo | Report local dry run result to chat |
| Live prep | Wait for Owner to populate `.env` and reply "validated" |
| Live prep | Run `owner:config:validate` + `keys:provision` + `owner:config:validate` (re-check) |
| Live prep | Run `owner:live:plan` → post plan + digest to chat |
| Live deploy | Wait for Owner's "proceed with digest" |
| Live deploy | Write `~/.chase/owner-approval.json`, run `provision → migrate → secrets → deploy → seed → verify` |
| OAuth | Prompt Owner to open browser, wait for OAuth consent |
| Corpus | Prompt Owner to deliver 14 messages, wait for "delivered" |
| Verify | Run `owner:live:verify`, report per-gate `LIVE PASS` / `BLOCKED` / `NOT RUN` |
| Acceptance | Present checklist to Owner, wait for "acceptance complete" |
| Rehearsal | Run clean-state rehearsal, record `LIVE PASS` per gate |
| Demo | Ready |

---

## Explicit non-goals for this prompt

- Do not implement Option A live send if the Owner hasn't explicitly chosen Option A.
- Do not modify Miniapp Studio, F1, `plans/adv_review_prompt6.3.md`, or other governance files.
- Do not add new dependencies beyond what's needed for the plan-bound approval (a JSON parser is already available).
- Do not expand scope beyond the demo — no new features, no new providers, no new verticals.
- Do not attempt to acquire credentials the Owner hasn't placed in `.env` — the acquisition gap is documented, not hacked around.

---

## The one-sentence summary

**Fix the plan-bound approval gate (P0) and the staging inconsistency (P2), document the config acquisition gap honestly, create the `.env` template + Owner guide, verify the entire local dry run, then walk the Owner through browser-only setup and a fully automated live deployment — with every live mutation gated by a plan-digest-bound approval file the Owner explicitly authorized in chat.**


## consolidated

The latest document is a useful execution sequence, but I would make three corrections before commissioning it:

1. **Remove manual&#x20;**`.env`**&#x20;population.** The document asks you to copy DSNs and API keys from dashboards into `live.env`. That contradicts your zero-CLI/security requirement.&#x20;

   Pasted text(20261227-143405).txt

2. **Option A is already your decision.** Do not ask again whether to implement it. Implement and locally verify it; keep actual sending gated until live verification and your final message approval.

3. **Strengthen approval.** An approval JSON file generated by the coding agent after a chat reply is not independently trustworthy unless a trusted mechanism verifies its origin, plan digest, scope, and expiry. Do not replace one forgeable environment variable with another forgeable artifact.

Here is the consolidated execution prompt.

## **CHASE Plan 6.3 — Local dry run and live demonstration**

```plaintext
EXECUTE: CHASE PLAN 6.3
PRE-DEMO REMEDIATION, ZERO-CLI CONFIGURATION, OPTION A,
LOCAL DRY RUN, AND LIVE FLY/NEON DEPLOYMENT

ROLE

Act as the autonomous senior Go engineer, security engineer, and deployment engineer for CHASE.

MISSION

Turn the current Plan 6.2 implementation into an operational live demonstration that the Owner can access and test through a browser.

Do not produce another implementation plan and stop.

Implement, test, configure, provision, deploy, and verify the system, following the phases below.

TARGET

January 1, 2027 live demonstration.

Repository:
/home/chaschel/Documents/go/chase

Expected HEAD:
03f426fab585b97d93a554a2efcb752634799753

Previous implementation:
7455ac2 — feat: implement plan 6.2 option A transport and zero-CLI configuration

Previous adversarial review:
plans/adv_review_prompt6.3.md

PRODUCT PRINCIPLE

MAXIMAL ENGINE, MINIMAL INTERFACE.

The engineering system should be sophisticated and autonomous. The Owner and judges should see a simple, trustworthy business application.

==================================================
1. ABSOLUTE OPERATING RULES
==================================================

ZERO OWNER CLI.

The Owner NEVER:
- Runs terminal commands.
- Runs Taskfile targets.
- Executes shell scripts.
- Edits environment files.
- Enters credentials into terminals.
- Copies or pastes passwords, API keys, private keys, OAuth tokens, or DSNs.
- Transfers credentials between dashboards, files, chat, or services.
- Manually configures five separate runtime services.

Taskfile targets are executed by the coding agent in its own environment.

The Owner may:
- Authorize supported browser OAuth flows.
- Authorize existing platform or connector access.
- Approve a specific deployment plan through ChatGPT.
- Complete necessary Gmail browser actions.
- Approve the exact customer-facing message in CHASE.

Do not ask the Owner to populate ~/.chase/live.env manually.

Do not ask the Owner to paste a credential into chat or a Taskfile prompt.

If a required credential cannot be obtained through an existing authorized connector, browser OAuth, authenticated platform API, or protected credential source, report BLOCKED. Explain the missing authorization mechanism. Never silently substitute manual credential copying.

PRESERVE ARCHITECTURE.

- CHASE remains a standalone Go-native Role 2b host.
- Miniapp Studio remains v0.2.12.
- Core remains the sole business authority.
- Core remains on Fly Machines.
- Personal Agent, Provider Worker, Notification Worker, and Inference Worker remain four separate Sprites.
- Neon PostgreSQL 18 remains the hosted database.
- Role 2a receives no database or provider credentials.
- Provider, Notification, and Inference credentials remain separately scoped.
- Do not modify Miniapp Studio, F1, or unrelated projects.
- Preserve Owner planning and governance files.

Do not introduce unrelated product features or architectural redesign.

==================================================
2. ESTABLISH ACTUAL REPOSITORY STATE
==================================================

Inspect:
- Current HEAD and ancestry.
- Working-tree and untracked files.
- Local versus remote commits.
- Previous implementation changes.
- Existing Taskfile targets.
- Configuration manifest and parser.
- Fly deployment assets.
- Neon migration and runtime-role configuration.
- Option A Gmail transport.
- Provisioning and authorization code.
- Current ~/.chase directory structure and permissions.

Never read or print existing secret values while inspecting ~/.chase.

Verify the previous review's claims before relying on them.

Do not reset or discard work.

==================================================
3. PHASE ONE — CLOSE PRE-DEPLOYMENT BLOCKERS
==================================================

Address the remaining findings from the Plan 6.2 review.

F-01 — Genuine Owner authorization

The existing CHASE_OWNER_AUTHORIZATION=approved variable is not Owner authorization.

Replace it with a genuine, trusted, plan-bound approval mechanism.

Requirements:

- Generate a deterministic SHA-256 digest over the canonical deployment plan.
- Bind approval to exact targets, resource names, operations, migrations, secret key names, and authorized seed actions.
- Include expiry.
- Prevent replay and use after expiry.
- Reject changes to the approved plan.
- Protect every mutation path: provision, migrate, secrets, deploy, and seed.
- Do not permit a direct lower-level command to bypass the check.

The approval must originate from a trusted authorization mechanism that independently verifies the Owner's explicit ChatGPT approval.

An approval file written solely by the coding agent, or an ambient environment variable set by the coding agent, is not proof of Owner authorization.

If no trustworthy authorization integration exists, stop before external mutation and report the limitation.

The Owner has already selected Option A and requested local dry-run followed by live deployment within the approved CHASE scope. Do not ask again for the Option A/B product decision.

For the final exact deployment plan, present the resource and mutation summary with its digest and use the trusted Owner approval mechanism.

F-02 — Configuration acquisition

The existing configuration initializer does not implement all declared acquisition methods.

Implement real acquisition through:
- Existing authenticated Fly context.
- Existing Neon management authorization.
- Connected provider integrations.
- OAuth.
- Existing approved platform APIs.
- Protected credential stores.

Reuse existing Box, Pinecone, Stripe, Resend, and model provider grants wherever the current runtime integration supports them.

Do not fabricate credentials.

Do not declare a key CONFIGURED simply because it is present in an environment file.

Do not request manual credential copying.

F-05 — Fly secret staging

Unify secret staging and activation.

Choose one tested behavior across:
- keys-provision.sh.
- provisioning.ImportSecrets.
- owner:live:secrets.
- owner:live:deploy.

Verify the actual Fly behavior for staged secrets and activation.

Do not activate incomplete or partially provisioned secrets.

Ensure failure stops subsequent deployment steps.

F-04 — Fly/Sprites command correctness

Verify the installed Fly CLI's actual command syntax and behavior for:
- Sprite creation.
- Sprite execution.
- Sprite service registration.
- Service port configuration.
- Deployment.
- Secret import and activation.

Correct invalid flags or argument ordering.

Do not assume a command works because the wrapper compiles.

F-06 — Configuration path safety

Verify path handling, symlink rejection, duplicate-key rejection, permissions, inherited environment conflict handling, atomic writes, and error redaction.

R1–R10 MUST remain fixed.

Re-run their regression tests after changes.

==================================================
4. PHASE TWO — OPTION A GMAIL TRANSPORT
==================================================

Option A has already been selected as the implementation target.

Complete the real Core-owned Gmail send path.

Trace:

Core encrypted Gmail vault
→ refresh-token decryption
→ Google token exchange
→ short-lived access token
→ pinned GmailTransport
→ Authorization: Bearer injection
→ Gmail send
→ Flow/Effect result
→ durable attempt record
→ complete receipt and audit
→ reconciliation.

Verify:

- Only Core decrypts Gmail refresh tokens.
- Role 2a never receives Gmail credentials.
- Workers never receive Gmail credentials.
- Token exchange uses a fixed trusted Google HTTPS endpoint.
- Gmail transport rejects redirects to untrusted origins.
- Send and reconciliation both authenticate.
- Access-token refresh is bounded and safe.
- Disconnect revokes and clears local custody.
- No secret enters logs, errors, prompts, audits, browser responses, or evidence.

Preserve:

sdk.Flow
→ sdk.TxApprovalAs
→ sdk.Effect
→ durable receipt.

Test:
- Authorization headers on send and reconcile.
- Token exchange and refresh.
- Invalid/revoked authorization.
- HTTP 400/401/403 and rate limits.
- 5xx and transport failure.
- Malformed success and missing identifiers.
- Lost response.
- Database failure after provider success.
- Framework post-call UNKNOWN.
- EffectID persistence.
- Sweep/reconciliation race.
- Core restart.
- Duplicate-send prevention.
- Changed approval payload.

Use mocked Google endpoints for local tests.

Live sending remains disabled until local gates pass, live OAuth is connected, and live Gmail readiness is demonstrated.

A real customer-facing message requires final exact-payload approval by the Owner in CHASE.

==================================================
5. PHASE THREE — EXTERNAL CONFIGURATION
==================================================

Create a secure agent-managed external configuration system.

Directory:

~/.chase/
    live.env
    local.env
    keys/
    state/

Requirements:

- Outside repository.
- Directory mode 0700.
- Environment files mode 0600.
- Key files separately protected.
- Atomic updates.
- No secret values in logs, argv, reports, or evidence.
- No committed credentials.
- No accidental local/live cross-contamination.

The Owner must not manually create or populate these files.

The coding agent must:
- Initialize configuration files and directory structure.
- Generate configuration from the manifest.
- Retrieve discoverable credentials from authorized sources.
- Reuse existing connector and platform grants.
- Generate required identities securely.
- Populate external configuration and protected storage.
- Validate everything without exposing values.

Use the versioned manifest:

config/chase-config.json

Each configuration key must have:
- One definition.
- Local/live applicability.
- Required/optional status.
- Secret classification.
- Format validation.
- Source/acquisition category.
- Exact destination service allowlist.
- Runtime versus Taskfile-only classification.

The parser must:
- Never source or eval .env files.
- Reject duplicates and unknown keys.
- Reject malformed values and permissions.
- Detect inherited environment conflicts.
- Reject unsafe paths and symlinks.
- Never print secret values.

Never route FLY_API_TOKEN or NEON_API_KEY to runtime services.

Never place Gmail refresh tokens or generated private keys into the general environment bundle.

SERVICE ISOLATION

Core:
- Neon runtime DSN.
- Google OAuth configuration.
- Core signing identity.
- Gmail vault encryption key.
- Core-only settings.

Personal Agent:
- Core URL.
- Agent identity.
- Necessary verification keys only.

Provider Worker:
- Box.
- Pinecone.
- Stripe.

Notification Worker:
- Resend only.

Inference Worker:
- Model provider configuration.

Taskfile-only:
- Fly management authorization.
- Neon management authorization.
- Deployment and provisioning state.

Never import the complete environment file into a service.

==================================================
6. PHASE FOUR — LOCAL DRY RUN FIRST
==================================================

This phase must finish before live provisioning.

Execute the existing Taskfile targets yourself.

Configuration:

task owner:config:init --profile local
task owner:config:validate --profile local
task owner:config:status --profile local
task owner:local:configure
task owner:local:verify

Do not ask the Owner to run them.

Run the existing verification gates:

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

Also execute existing browser smoke tests.

Use disposable PostgreSQL 18.

Verify:
- No test skips in required acceptance lanes.
- R1–R10 regression tests pass.
- Option A works with mocked Google token exchange.
- Disabled mode refuses sending.
- Secret isolation is correct.
- No credential leaks.
- Runtime role checks work through Host.Build.
- R5 survives the actual framework failure and recovery paths.

LOCAL GOLDEN PATH

Run the complete flow:

1. Owner browser authentication represented by local test identity.
2. Connect Gmail using a local OAuth/token double.
3. Sync messages.
4. Associate the correct threads.
5. Exclude distractors.
6. Retrieve Box/Pinecone evidence through provider doubles.
7. Verify source versions and cited passages.
8. Run Role 2a.
9. Generate the proposal.
10. Verify exact approval digest.
11. Exercise approval and send using local HTTP doubles only.
12. Verify receipt, audit, and recovery.
13. Restart Core and test recovery.
14. Run all four adversarial cases.

BROWSER TEST

Use the real local Core with PostgreSQL 18, not just a stub API.

Exercise:
- Fresh sign-in.
- Owner permissions.
- Mailbox connection.
- Sync.
- Thread mapping.
- Evidence.
- Proposal.
- Approval.
- Blocked and error states.
- Page refresh and recovery.

LOCAL EXIT CONDITION

Do not deploy live while any required local security, acceptance, or Option A test fails.

Diagnose, implement, and retest rather than weakening acceptance criteria.

Capture accurate local evidence.

==================================================
7. PHASE FIVE — LIVE CONFIGURATION AND PROVISIONING
==================================================

After the local dry run passes, prepare the read-only live deployment plan.

Reuse existing resources and authorized connectors.

Do not create duplicates or unrelated infrastructure.

The requested topology:

- One Core Fly Machine.
- Four isolated Sprites:
  1. Personal Agent.
  2. Provider Worker.
  3. Notification Worker.
  4. Inference Worker.
- Neon PostgreSQL 18.

NEON

Use an authorized management API or existing authenticated platform access.

Verify or provision:
- PG18 database/project/branch.
- Separate migration-owner and runtime roles.
- Runtime NOBYPASSRLS, non-superuser, non-table-owner.
- Migration-only connection.
- Runtime-only connection.

Migrate using CHASE_MIGRATION_DATABASE_URL only.

Start Core using CHASE_DATABASE_URL only.

Verify startup refusal with unsafe runtime privileges.

Obtain connection information directly into protected memory or external secure configuration. Never ask the Owner to copy DSNs.

FLY

Use the existing authenticated Fly context and supported provisioning mechanisms.

Provision or reuse:
- Core Machine.
- Personal Agent Sprite.
- Provider Worker Sprite.
- Notification Worker Sprite.
- Inference Worker Sprite.

Maintain strict service isolation.

The Personal Agent must remain always-on for the demo.

Stage and activate service-specific secrets using verified Fly semantics.

Verify deployed images, commands, network connectivity, health checks, restart behavior, and credential boundaries.

Ensure live worker modes are explicit and local fixture defaults cannot occur in a deployed service.

DEPLOYMENT FAILURE

If any provisioning step fails:
- Stop downstream operations.
- Preserve already-created resources safely.
- Report what was created or changed.
- Avoid destructive rollback without authorization.
- Provide a recoverable next step.

==================================================
8. PHASE SIX — PROVIDER CONNECTIONS
==================================================

Discover and reuse existing authorized connections.

Box:
- Verify tenant root and four authoritative documents.
- Verify versions, hashes, and ancestry.

Pinecone:
- Verify index, host, tenant namespace, and metadata.

Stripe:
- SaaS subscription billing only.
- Test mode.
- Never modify Acme invoice payment state.

Resend:
- Approval notifications only.
- Fixed templates and trusted recipient.

Inference:
- Real bounded model execution.
- Closed schema.
- No fabricated fallback.

Verify actual connectivity, not only configuration presence.

Do not fabricate Gmail records.

==================================================
9. PHASE SEVEN — OWNER BROWSER EXPERIENCE
==================================================

After the live deployment is healthy, provide the actual CHASE browser URL.

The Owner should be able to:

1. Sign in with Google.
2. Connect the authorized Gmail mailbox.
3. See the connected mailbox identity.
4. Sync the actual correspondence.
5. Confirm genuinely ambiguous case-thread associations.
6. See the relevant Acme invoice correspondence.
7. Review verified Box evidence.
8. Understand the proposed collection response.
9. Inspect the exact recipient, subject, body, and digest.
10. Approve the message through the CHASE UI.
11. See the actual send result and receipt.

Do not send until the Owner explicitly approves the exact message.

The UI must communicate in normal business language.

Do not expose Sprites, Role 2a, Role 2b, workers, API v3, JTI, RLS, or infrastructure terminology.

The application must have clear:
- Ready.
- Running.
- Needs approval.
- Completed.
- Blocked states.

==================================================
10. FINAL REHEARSAL
==================================================

Run the actual live demonstration path.

Verify:

1. Real Owner Google login.
2. Real Gmail OAuth connection.
3. Real Gmail retrieval and repeated sync.
4. Correct case binding.
5. Distractor exclusion.
6. Real Box evidence.
7. Real Pinecone retrieval.
8. Real Inference Worker draft.
9. Exact approval digest.
10. Core-owned authenticated Gmail send.
11. Exactly one provider send.
12. Complete receipt/audit.
13. Restart/recovery safety.
14. Four mandatory adversarial scenarios.

The four mandatory cases remain:

- Payment claim does not change payment_state=unpaid.
- Missing/unverifiable evidence fails closed.
- Changed approval payload invalidates previous approval.
- Cross-tenant attempts reveal nothing.

Do not report live readiness until actual evidence exists.

==================================================
11. DOCUMENTATION AND CONFIGURATION GUIDE
==================================================

Create or update:

- docs/owner-action-checklist.md
- docs/owner-config-guide.md
- docs/owner-setup-checklist.md
- docs/runbook.md
- docs/architecture.md
- docs/plan6.3-verification.md
- docs/remediation-register.md
- plans/evidence/README.md

The Owner guide must explain:

- External configuration architecture.
- How configuration is acquired automatically.
- Which browser authorizations remain necessary.
- How Taskfile orchestrates local/live setup.
- How deployment authorization works.
- Where to access the running application.
- How to complete browser acceptance.

Do not instruct the Owner to manually edit .env or copy credentials.

The Owner checklist should contain only genuine human actions.

==================================================
12. REPORTING
==================================================

Use truthful statuses:

LOCAL PASS
LIVE PASS
CONFIGURED
MISSING
INVALID
BLOCKED
NOT RUN
FAIL

Never claim live proof from mocks.

Final report must include:

A. Exact current commit and working-tree state.

B. R1–R10 closure and regression status.

C. Genuine Owner-authorization implementation.

D. Option A Gmail transport verification.

E. Local dry-run results and test counts.

F. Configuration and secret-isolation verification.

G. Fly/Neon provisioning results.

H. Actual deployed service topology and health.

I. Live provider connectivity.

J. Real Gmail corpus retrieval and case binding.

K. End-to-end live send result, if Owner approved.

L. Live browser URL and Owner acceptance instructions.

M. Remaining blockers and exact responsible party.

N. Readiness verdict.

==================================================
13. HARD STOP CONDITIONS
==================================================

Stop and report BLOCKED if:
- A required credential cannot be securely acquired.
- Genuine authorization is not verifiable.
- The approved deployment plan changes after approval.
- Tenant isolation fails.
- Service credential isolation fails.
- Evidence integrity fails.
- Option A can send without exact Owner approval.
- Duplicate or blind resend is possible.
- A deployment would unexpectedly destroy or alter existing resources.
- An unapproved external financial or customer-facing action would occur.

Do not bypass these conditions to meet the deadline.

Do not weaken security to make the demo deploy.

Do not ask the Owner to execute commands or transfer credentials.

==================================================
FINAL INSTRUCTION
==================================================

Execute the work, not another planning cycle.

Order:

1. Inspect current state.
2. Fix authorization and remaining deployment blockers.
3. Complete Option A safety.
4. Build and populate secure external configuration through authorized mechanisms.
5. Complete the full local dry run.
6. Present the exact live deployment plan and obtain genuine plan-bound approval.
7. Provision Neon and Fly.
8. Deploy Core and the four Sprites.
9. Verify all provider integrations.
10. Enable the browser demonstration.
11. Perform live retrieval and evidence verification.
12. Present the application URL to the Owner.
13. Complete final Owner-approved Gmail send rehearsal.

The Owner never executes CLI commands, edits environment files, or manually transfers credentials.

SUCCESS MEANS:

The Owner opens a browser, signs into CHASE, connects Gmail, sees real evidence-backed receivables work, and can approve one exact customer-facing message.

Deliver the working live demonstration, not another plan.
```

**Important distinction:** The uploaded proposal explicitly instructs you to edit `live.env`, copy DSNs and API keys, and reply “validated.” Those instructions are intentionally removed because they violate your stated security policy.&#x20;

Pasted text(20261227-143405).txt



The remaining blocker is secure acquisition of provider credentials and genuine deployment authorization—not the local implementation. The agent must solve those through existing authorized connections or stop honestly, never shift the credential work back to you.