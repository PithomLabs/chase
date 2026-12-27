## chatgpt

EXECUTE: CHASE PLAN 6.2 — INDEPENDENT SCOPED ADVERSARIAL CODE REVIEW

ROLE
Act as an independent senior security engineer and Go systems reviewer. Adversarially review the completed CHASE Plan 6.2 implementation.

OBJECTIVE
Determine whether:
1. R1–R10 and previously identified defects are genuinely fixed.
2. Option A Gmail sending is correctly implemented and safe.
3. Unified local/live configuration is secure and operational.
4. The zero-CLI Owner requirement is actually enforced.
5. Infrastructure provisioning and deployment are reliable.
6. CHASE is ready for an authorized live rehearsal.

This is READ-ONLY. Do not implement fixes.

REPOSITORY
/home/chaschel/Documents/go/chase

REVIEW BASELINE
Plan 6.2 implementation commit:
7455ac2 — feat: implement plan 6.2 option A transport and zero-CLI configuration

Documentation commit:
03f426f — docs: include plan 6.2 owner planning files

Prior review:
adv_review_prompt6.2.md

1. ESTABLISH ACTUAL REPOSITORY STATE

Inspect:
- Current HEAD and commit ancestry.
- Whether 7455ac2 and 03f426f are present and their exact parents.
- Actual working-tree status.
- Complete implementation diff from the previous baseline.
- Any subsequent changes.
- Current Taskfile targets and actual implementation.
- Current evidence and documentation.

The implementation report says the changes are committed locally and the working tree is clean. Verify this independently. Distinguish local commits from commits pushed to a remote repository.

Preserve all Owner-provided untracked files.

Do not modify:
- Source code.
- Tests.
- Taskfiles.
- Scripts.
- Configuration.
- Documentation.
- plans/ files.
- Miniapp Studio.
- F1.

Do not perform live deployment, provider mutations, OAuth changes, Gmail sends, Stripe checkout, Resend sends, or corpus delivery.

Never print, copy, or expose credentials, private keys, DSNs, OAuth tokens, or secret values.

2. PRIORITY A — OPTION A GMAIL SEND TRANSPORT

This is the highest-impact new implementation area.

Trace the complete production send path:

Owner OAuth consent
→ Core encrypted Gmail credential vault
→ refresh-token decryption
→ Google OAuth token exchange
→ short-lived access token
→ pinned-origin Gmail transport
→ authenticated Gmail send
→ Flow/Effect outcome
→ durable external-action state
→ receipt and audit
→ reconciliation.

Verify:

A. Credential custody
- Only Core can decrypt and access the Gmail refresh token.
- Neither Role 2a nor any worker receives Gmail credentials.
- Refresh tokens and access tokens never enter agent prompts, logs, audit records, error messages, UI responses, or generated evidence.
- Token refresh and expiry handling are correct.
- Concurrent refresh requests cannot corrupt credential state.
- Revoked or expired authorization fails closed.

B. Transport isolation
- The GmailTransport has a fixed, trusted HTTPS origin.
- Request URLs cannot be influenced by agents, proposals, tenant input, or untrusted provider responses.
- Redirects cannot forward Authorization headers to an untrusted origin.
- No SSRF or arbitrary HTTP destination is possible.
- Send and reconciliation requests both authenticate correctly.
- The transport enforces expected methods, paths, content types, and request/response bounds.
- The token endpoint is also constrained to the intended Google endpoint.
- TLS verification remains enabled.

C. Effect and approval integrity
- The actual implementation preserves sdk.Flow, sdk.TxApprovalAs, sdk.Effect, and durable receipt handling.
- No handler or agent can bypass the approval path.
- Authorization is bound to the exact recipient, subject, body, tenant, invoice, evidence revision, and payload digest.
- A changed payload invalidates the previous approval.
- Approval is single-use.
- A retry cannot send twice.
- The provider request is generated from the exact approved payload.

D. Failure and recovery
Inspect the complete behavior for:
- Token refresh failure.
- Gmail 400/401/403.
- Rate limiting.
- Provider 5xx.
- Connection failure before transmission.
- Connection failure after provider application.
- Malformed success response.
- Missing message ID or thread ID.
- Lost provider response.
- Database failure after provider application.
- Framework post-call permit/budget failure.
- Core restart during send.
- Restart during reconciliation.

Verify that:
- Definite not-applied outcomes do not become permanent UNKNOWN.
- Ambiguous outcomes never trigger blind resend.
- UNKNOWN retains the actual EffectID.
- chase_gmail_send_attempts records enough information for durable recovery.
- The existing Core ops River sweep detects incomplete Flow receipts.
- Sweep execution is idempotent and safe under concurrency.
- Authoritative reconciliation can transition UNKNOWN to APPLIED.
- Complete receipt, audit, run event, and provider identifiers are persisted.
- Persistence failures never silently leave the dashboard in Running.

REQUIRED TESTS

Inspect tests for:
- Authorization header on send.
- Authorization header on reconciliation.
- OAuth token exchange and refresh.
- Invalid/revoked token.
- Pinned-origin rejection.
- Redirect rejection.
- No secret leakage.
- Definite failure versus UNKNOWN.
- Post-call framework failure.
- EffectID persistence.
- Database fault injection.
- Crash/restart recovery.
- Duplicate-send prevention.
- Exact approval payload enforcement.

A successful mocked OAuth/Gmail test is LOCAL PASS, not LIVE PASS.

3. PRIORITY B — ZERO-CLI CONFIGURATION ARCHITECTURE

Inspect:
- config/chase-config.json
- cmd/chase-config
- internal/ownerconfig
- ~/.chase/live.env handling
- ~/.chase/local.env handling
- ~/.chase/keys handling
- scripts/owner-config.sh, if present
- all owner:* Taskfile targets.

The governing requirement is:

THE OWNER NEVER RUNS TERMINAL COMMANDS AND NEVER MANUALLY TYPES, PASTES, OR TRANSFERS CREDENTIALS, PRIVATE KEYS, PASSWORDS, TOKENS, OR DSNs.

Taskfile operations are executed by the coding agent. They are not commands for the Owner to execute.

A. External configuration files

Verify:
- Files are outside the repository.
- Directory permissions are 0700.
- Environment files are 0600.
- Generated private-key files are separately protected.
- Atomic creation and updates prevent partial writes.
- Symlinks, unsafe file ownership, permission changes, and path traversal are handled safely.
- Configuration is never committed or copied into evidence.
- Local and live configurations cannot accidentally contaminate each other.
- No root-level Taskfile dotenv directive loads all live credentials globally.

B. Dotenv parser and manifest

Verify the parser:
- Does not source or eval the file as shell code.
- Rejects duplicate keys.
- Rejects unknown keys.
- Rejects malformed quoting and invalid formats.
- Detects conflicting inherited environment variables.
- Does not silently prefer stale process credentials.
- Does not print values in errors or diagnostics.
- Enforces the manifest's exact service allowlists.

Check that config/chase-config.json accurately describes the actual Go runtime and worker contracts.

Every variable must have:
- One authoritative definition.
- Profile applicability.
- Required/optional status.
- Secret classification.
- Validation rule.
- Source category.
- Destination service allowlist.
- Runtime versus Taskfile-only classification.

C. Secret isolation

Verify that:
- FLY_API_TOKEN and NEON_API_KEY never enter runtime service environments.
- Core signing keys are Core-only.
- Agent private identity is Agent-only.
- Box/Pinecone/Stripe credentials are Provider Worker-only.
- Resend credentials are Notification Worker-only.
- Inference credentials are Inference Worker-only.
- Gmail refresh tokens are obtained through OAuth and stored in Core's encrypted vault, not the generic environment bundle.
- No whole-environment import is possible.
- Public verification keys go only to services that need them.
- Local profile cannot receive live-only/control-plane credentials.

D. Critical Owner-experience requirement

The files are described as agent-managed.

Determine how they are actually populated.

Do not accept a design that tells the Owner:
- Create the files manually.
- Edit placeholder values.
- Copy DSNs from Neon.
- Copy tokens from Fly.
- Copy API keys from provider dashboards.
- Paste credentials into chat or a Taskfile prompt.

The implementation must retrieve values from existing authorized integrations, OAuth, platform APIs, or approved secure credential sources wherever possible.

If an essential credential cannot be obtained without a new authorization, the system must expose a genuine browser authorization flow or report BLOCKED.

A plaintext .env file with 0600 permissions is not encryption. Evaluate whether secret material at rest is appropriately protected and whether the implementation has an OS-backed or encrypted storage option.

Do not confuse generating a template with successfully configuring a service.

4. PRIORITY C — TASKFILE ORCHESTRATION

Review each implemented target:

- owner:config:init
- owner:config:validate
- owner:config:status
- owner:local:configure
- owner:local:verify
- owner:live:plan
- owner:live:provision
- owner:live:migrate
- owner:live:secrets
- owner:live:deploy
- owner:live:seed
- owner:live:verify
- owner:live:status
- owner:live:rollback
- owner:full-setup
- config:test

Verify each target's actual behavior, dependencies, exit codes, error handling, and secret isolation.

Confirm:
- Local and live profiles share one configuration contract.
- Local uses PG18 and explicit local fixture mode.
- Live requires explicit live configuration and live worker modes.
- Missing or invalid mode fails closed.
- Existing process environment conflicts are detected.
- Failed upstream operations stop downstream deployment tasks.
- Secret distribution is service-specific.
- Migration uses CHASE_MIGRATION_DATABASE_URL only.
- Runtime Core uses CHASE_DATABASE_URL only.
- No live mutation occurs during a read-only plan.
- No deployment or secret push happens without explicit Owner authorization.

CRITICAL AUTHORIZATION REVIEW

The implementation uses CHASE_OWNER_AUTHORIZATION=approved as part of its mutation gate.

Determine whether this is merely a freely settable environment variable or whether it represents genuine, explicit, authenticated Owner authorization.

A stale boolean environment variable must not be sufficient evidence of human approval.

Require authorization to be:
- Bound to the exact read-only plan and its digest.
- Bound to the intended resources and operations.
- Explicitly granted by the Owner.
- Time-limited.
- Single-use or safely idempotent.
- Rejected if the plan changes after approval.

Test that arbitrary task environment variables, stale approvals, and a changed plan cannot authorize new external mutations.

The Owner must not be asked to run a command to set the authorization variable.

5. PRIORITY D — FLY, NEON, AND PROVIDER PROVISIONING

Fly:
- Verify actual app and service creation.
- Verify the distinction between Fly Machines and Sprites.
- Verify the Core Machine and four separate Sprite services.
- Verify Core and each worker have isolated secret scopes.
- Verify the Personal Agent remains always-on for the demo.
- Verify staged secrets become active only through the intended deployment.
- Verify rollback behavior.
- Verify all provisioning calls and command syntax against supported Fly behavior.
- Verify authentication works without asking the Owner to execute fly auth login or paste a token.

Neon:
- Verify management API authentication and resource selection.
- Verify migration-owner and runtime NOBYPASSRLS non-owner roles.
- Verify creation or reuse of the correct PG18 database/branch.
- Verify credentials are retrieved and handled without disclosure.
- Verify migration-owner credentials never reach runtime services.
- Verify Host.Build rejects unsafe runtime roles.

Providers:
- Verify existing Box, Pinecone, Stripe, Resend, and model-provider connector grants are discovered and reused where supported.
- Verify the actual worker runtimes can access the grants.
- Verify unavailable grants are reported honestly.
- Verify provider seeding uses real Box and Pinecone operations only after authorization.
- Never fabricate Gmail rows or identifiers.

Do not assume a Fly or Neon capability exists simply because a wrapper function was implemented. Check the actual API contract and behavior.

6. PRIORITY E — RECHECK R1–R10

Independently verify every previous defect.

R1 — Candidate-specific, distractor-safe Gmail thread binding.
Test trusted senders discussing unrelated projects, generic invoice language, negation, multiple clients sharing senders, and ambiguous matches.

R2 — Gmail OAuth must require a present, matching stable Google sub.
Test same verified email with a different sub and an unset membership sub.

R3 — Gmail sync and Stripe checkout must require explicit idempotency keys.
Same key means same operation; fresh key means new operation; missing key returns 400.

R4 — Gmail UNKNOWN/FAILED recording must preserve EffectID and surface persistence errors.
Inject database failures.

R5 — Framework-level post-call UNKNOWN must be durably recorded and recoverable by the existing Core sweep.
Test crashes between provider application and Flow receipt persistence.

R6 — rls:test must run real Host.Build startup rejection tests for superuser, BYPASSRLS, and table-owner roles.

R7 — All live worker modes must fail closed if unset or invalid. Local mode must be explicit.

R8 — Gmail disconnect must revoke the Google grant using the supported revocation protocol, with bounded timeout and no token leakage.

R9 — BindApproval must use bounded/cancellable context rather than unbounded context.Background.

R10 — Evidence logs, README counts, and remediation references must reflect the current implementation accurately.

Also check previous original findings and NEW-01 through NEW-10 for regressions.

7. PRIORITY F — LOCAL VERIFICATION

Independently execute and verify these Taskfile targets in the coding-agent environment:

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
- Headless Chrome browser smoke

The reported results are:

- Acceptance: 97 top-level tests / 156 pass events / zero failures / zero skips.
- Security: 35 pass events.
- RLS: 30 pass events.
- Configuration tests: PASS.
- Race database suite: PASS.
- Browser smoke: PASS.

Independently reconcile these against the actual logs and test execution.

Inspect whether tests cover actual HTTP, API v3, database, worker, OAuth, provisioning, and browser boundaries or merely helper implementations.

Do not count skipped tests or mocks as proof of live behavior.

8. PRIORITY G — BROWSER EXPERIENCE

Evaluate the product using:

MAXIMAL ENGINE, MINIMAL INTERFACE.

Verify a real user can understand:
- Which mailbox is connected.
- Which client and invoice CHASE identified.
- What correspondence CHASE found.
- What evidence supports its conclusion.
- What CHASE recommends and why.
- What requires Owner approval.
- Whether the workflow is completed or blocked.

Check:
- Fresh browser sign-in.
- Permission and reconnect states.
- Gmail connect/sync.
- Thread confirmation.
- Case context.
- Evidence presentation.
- Exact proposed email and digest.
- Approval controls.
- Refresh and restart recovery.
- Responsive design and accessibility.
- Error and blocked-state clarity.
- HTML escaping and secret protection.

Do not expose implementation concepts such as Sprites, API v3, JTI, RLS, or provider-worker topology to judges or normal customers.

9. FINDING CLASSIFICATION

Severity:
- P0: Critical trust, tenant-isolation, credential, or unauthorized-effect failure.
- P1: Golden-path or major security blocker.
- P2: Material reliability, recovery, provisioning, or UX defect.
- P3: Lower-impact maintenance or documentation issue.

Confidence:
- CONFIRMED
- HIGH
- POTENTIAL

Status:
- VERIFIED FIXED LOCALLY
- PARTIAL
- FAIL
- BLOCKED
- NOT RUN
- NOT APPLICABLE

For every finding provide:
1. ID, severity, confidence.
2. Exact file and line.
3. Violated invariant.
4. Concrete failure or attack sequence.
5. Reproduction evidence.
6. Why tests missed it.
7. Minimal remediation.
8. Demo impact.
9. Whether coding-agent or Owner action is needed.

Do not invent findings. Distinguish genuine defects from merely theoretical improvements.

10. REQUIRED FINAL REPORT

A. Executive verdict:
- READY FOR AUTHORIZED LIVE REHEARSAL
- CONDITIONALLY READY
- NOT READY

B. Repository identity:
- Current HEAD and commit history.
- Actual changed files.
- Working-tree status.
- Whether commits are local or remotely pushed.
- Confirmation that Miniapp Studio, F1, and governing plans were preserved.

C. Option A security verdict:
- OAuth vault custody.
- Token refresh.
- Pinned transport.
- Authorization injection.
- Approval integrity.
- UNKNOWN/reconciliation.
- EffectID and receipt completeness.
- Duplicate-send prevention.

D. Zero-CLI verdict:
- External configuration safety.
- Manifest and parser correctness.
- Local/live isolation.
- Per-service secret partitioning.
- Key provisioning.
- Fly/Neon automation.
- Approval-gate integrity.
- Actual absence of Owner terminal and credential-copying requirements.

E. R1–R10 closure matrix.

F. New adversarial findings.

G. Taskfile target audit.

H. Local verification matrix.

I. Demo-readiness matrix:

Include:
- Owner browser sign-in.
- Configuration validation.
- Neon migration/runtime-role separation.
- Fly Machine and Sprite topology.
- Gmail OAuth/retrieval.
- Case binding and distractor exclusion.
- Box/Pinecone evidence.
- Option A authenticated send.
- Effect reconciliation.
- Durable recovery.
- Four mandatory adversarial cases.
- Browser acceptance.
- Final live rehearsal.

J. Minimal remaining work, grouped into:
- Coding-agent actions.
- Owner browser/chat authorizations.
- Live verification.
- Final rehearsal.

K. Direct conclusions:
1. Can the coding agent configure the complete local and live environments without Owner terminal work?
2. Does any step still require the Owner to manually enter, paste, or transfer a credential?
3. Can Option A perform a real authenticated Gmail send using Core-vaulted credentials?
4. Can an ambiguous send survive crash/restart without blind resend?
5. Is service credential separation actually enforced?
6. Can the Owner authorize a deployment through a genuine, plan-bound approval rather than a freely settable environment variable?
7. What prevents the January 1 live demo from running today?

FINAL CONSTRAINTS

This is a READ-ONLY review.

No source changes, no deployment, no live secret provisioning, no OAuth changes, no real Gmail send, no external provider mutation, no corpus delivery, and no Owner terminal work.

The Owner's zero-CLI rule is absolute. Taskfile operations are performed by the coding agent.

Do not treat Option A as ready merely because the configuration flag exists or local mocks pass.

FINAL OBJECTIVE

Determine whether Plan 6.2 actually delivers:

- A secure, Core-owned, real Gmail send path.
- Unified local/live configuration.
- Fully automated, zero-CLI Owner provisioning.
- Isolated service credentials.
- Reliable deployment and recovery.
- A simple, trustworthy CHASE experience for judges and freelancers.

Review the implementation as an adversary. Prove what works, expose what does not, and give an evidence-backed readiness verdict.


## deepseek

# CHASE Plan 6.2 — Scoped Adversarial Re-Review Prompt

## Mission

Verify the Plan 6.2 implementation at commits `7455ac2` (implementation) and `03f426f` (docs), and assess January 1 demo readiness.

The implementation claims:
- All R1–R10 review findings from `plans/adv_review_prompt6.2.md` are fixed.
- Option A bounded Core-owned Gmail transport is implemented and locally proven.
- Zero-CLI unified configuration automation (`~/.chase/{live,local}.env`, manifest, Taskfile orchestration, per-service `fly secrets import`) is complete.
- Provisioning automation for Fly/Neon/provider with Owner-approval gate is complete.
- `task acceptance` — **97 top-level / 156 pass events / 0 fail / 0 skip**
- `task config:test`, `task security:test` (35 events), `task rls:test` (30 events) all pass.

**Verify independently. Do not trust the counts, the `LOCAL PASS` labels, or the claim that all findings are fixed without reading the source and the tests.**

This is a **review-only** assignment. Do not implement, refactor, modify source, tests, docs, `plans/`, dependencies, Taskfile, or `~/.chase/*`. Do not modify Miniapp Studio or F1.

## Establish reviewed implementation

1. Verify exact commits: `git log --oneline fbb36d1..HEAD`. Confirm one implementation commit + one docs commit; record the full commit messages.
2. Verify `git status` — working tree clean, no untracked files except Owner planning files in `plans/`.
3. Verify Miniapp Studio worktree still clean at `b7908b1142733347ea29c09eb0617a000a412ba3`; F1 untouched.
4. `go mod verify` — record exit code. Note any new dependencies.
5. Verify `plans/` governance files byte-identical to prior state.
6. Check `~/.chase/` directory state — record what exists (filenames only, permissions, no values).
7. Compute diff size vs `fbb36d1` to gauge scope.

## Verify each R1–R10 fix — source and test

For each finding, read the source, read the test, and **confirm the test actually exercises the boundary** — not just a helper, not just a mock, not tautological.

### R1 — Distractor-safe Gmail binding
- Open `internal/host/gmail.go` (`matchCaseThread` or replacement) and `internal/app/service.go`.
- Verify:
  - No global `anyExtra` shortcut that lets a configured sender authorize every candidate.
  - Bare word "invoice" is **not** a candidate-specific signal (grep for `"invoice"` in matcher).
  - Negation/"unrelated"/"do not confuse" context guard exists.
  - Unique strict winner with margin — not "first candidate with score > 0."
  - Ambiguous threads stay unbound and go to one-time Owner confirmation.
- **Reproduction test:** The prior review reproduced a failing case with a trusted sender and a logo-project thread saying "unrelated to invoice INV-001." Read the new test. Does it assert this exact case stays unbound? Or does the test just use distinct senders (which was already the prior baseline)?
- Check: two clients sharing one sender; empty sender list; mixed-sender threads.

### R2 — Google `sub` on Gmail connect
- Open `internal/host/auth.go` `handleGmailCallback`.
- Verify: `if m.GoogleSub != "" && m.GoogleSub != id.Subject` is **gone**. The check must be `m.GoogleSub == "" || m.GoogleSub != id.Subject → reject`.
- **Read the test.** Does it construct an unset-`google_sub` membership + mismatched-subject token and prove 403/redirect-rejection? Or does it only test a pre-bound membership with mismatched subject?

### R3 — Nonce enforcement
- Open `internal/host/api.go` `handleGmailSync`, `handleStripeCheckout`.
- Verify: **missing** nonce returns **400**, not server-side random fallback. Grep for `time.Now()` in any `LogicalKey` closure — it must be gone.
- **Read the test.** Does it POST `{}` (empty body) to `/api/gmail/sync` and assert `400`? Does it assert zero DB writes / zero command executions on missing nonce? Does it also prove same-nonce retry converges and fresh-nonce fetches new mail at the **HTTP** level (not just direct command invocation)?

### R4 — Outcome persistence errors + EffectID
- Open `internal/providers/gmail.go` (recorders), `internal/host/gmail.go` (`recordGmailUnknown`, `recordGmailNotApplied`), `internal/app/flow_tx.go`.
- Verify:
  - Recorders return `error` (not `_ =` discard).
  - Persist `effect_id` on UNKNOWN and FAILED — grep for the column write.
  - **Fault-injection test:** what happens when the DB write fails mid-record? Does the test prove the UI doesn't silently stay "Running"? Or does it only test the happy path?

### R5 — Post-call UNKNOWN via sweep
- Find the new `chase_gmail_send_attempts` table (migration) and the sweep addition.
- Verify:
  - The send capability records an attempt row **before** the provider call (or immediately after with the EffectID).
  - The sweep checks for attempts whose Flow receipt never completed and marks external action `unknown`.
  - **Race safety:** what if the Flow completes between the sweep's read and its UPDATE? Does the sweep have a fencing/digest check to avoid overwriting a completed action?
  - **Restart safety:** does the attempt row survive Core restart? Is the sweep re-run on startup?
- **Read the test.** Does it inject a **framework post-call failure** (e.g., permit commit failure after a successful `Cap.Call`), or does it just manually insert an attempt row? The prior review explicitly named "framework post-call UNKNOWN outside the Gmail adapter's recorder" as the gap — the test must actually exercise `fx` returning unknown after `Call` returned success.
- **Where does the sweep run?** Verify it's added to the existing ops River client (per the plan), not a new worker. Confirm registration in `host.Build`.

### R6 — `rls:test` regex + real `Host.Build` tests
- Open `Taskfile.yml` — check the `-run` regex now matches actual test names. Run `task rls:test` — should include the runtime-role test in the output.
- Open the runtime-role test. Does it call `Host.Build` (or `host.New(...)` returning an error) with a superuser DSN and assert startup refusal? Or does it still call `store.VerifyRuntimeRole` directly?
- Verify the test covers all three: superuser, `BYPASSRLS`, table-owner.
- Verify the success path uses `NOBYPASSRLS` non-owner non-superuser role with separate migration owner.

### R7 — Worker modes fail closed
- Open `cmd/chase-provider-worker/main.go`, notification, inference.
- Verify: no default to `"local"` when `CHASE_*_MODE` unset. Empty/unknown mode → exit non-zero.
- Verify Taskfile local targets explicitly set `CHASE_*_MODE=local`; live targets require `live`.
- **Test:** is there a test that starts the worker binary with no mode and asserts non-zero exit? Or does it just test a mode parser helper?

### R8 — Google revocation on disconnect
- Open `internal/host/auth.go` `handleGmailDisconnect`.
- Verify:
  - Calls Google revocation endpoint with bounded timeout.
  - Token passed in request body (Google's documented contract) — not in URL query.
  - Token not logged, not in audit, not in error messages.
  - Local custody cleared regardless of revocation outcome.
- **Test:** local HTTP test server asserts the revocation call receives the token and that no token appears in any response/log/audit. Does the test read back the audit record and grep for the token string?

### R9 — Bounded `BindApproval` context
- Open `internal/app/flow.go` `BindApproval`.
- Verify: `context.Background()` is gone. A bounded timeout context (or SDK-provided context) is used. Grep for `context.Background()` in `flow.go` — should only appear in genuinely non-cancellable paths (if any).
- Test: does a test prove cancellation/timeout behavior, or just "it compiles"?

### R10 — Refreshed evidence
- Verify `plans/evidence/README.md` reports the new counts (97/156) matching `task acceptance` output.
- Verify `docs/remediation-register.md` test-name reference is fixed.
- Verify no committed evidence file contains secret values — grep `plans/evidence/*.log` for patterns like `Bearer `, `sk_`, `xoxb`, long base64 strings, `password=`, `token=`.
- Note: check that the newly-added evidence log does not leak `.env` content.

## Verify Option A transport (Phase 2)

- Open `internal/providers/gmail.go` — verify the send path reads the vault refresh token, exchanges for an access token via Google's token endpoint (bounded timeout, pinned origin — not arbitrary URL), injects `Authorization: Bearer <token>` on the actual Gmail send HTTP request.
- Verify the reconcile read path also carries the Authorization header.
- **Startup fail-closed:** if `CHASE_GMAIL_SEND_MODE=option-a` but Gmail vault key or Google OAuth client config missing → host refuses to start with a clear error. Test must prove this.
- **`disabled` mode:** approval still refused (prior test `TestGmailSendDisabledBlocksApproval` should still pass). Verify.
- **Token refresh failure handling:** 400/401/403 from Google → typed error → `not_applied`/`unknown` classification per R4 rules. Test must cover.
- **Secret hygiene:** grep source for `token` / `Bearer` / `access_token` in `fmt.Errorf`, `log.`, audit insert paths. Any value leak in error messages is a finding.
- **The "pinned-origin" claim** in the report — verify the Gmail transport actually uses Google's endpoint constant, not a configurable URL from request data. Grep for `https://` in the transport file.
- **Test:** does `TestGmailSendCarriesAuthorizationHeader` (or equivalent) actually mock Google's token exchange endpoint and assert the Authorization header on the outbound Gmail send request? Verify it doesn't just assert on the transport helper.

## Verify zero-CLI configuration automation (Phase 3)

- Open `config/chase-config.json` — verify:
  - versioned, one entry per key, no duplicates
  - per-key: destinations, secret bool, format rule, source category
  - **`FLY_API_TOKEN`, `NEON_API_KEY`, org/project IDs must be `taskfile-only` — never `core` or any worker.**
  - **Gmail refresh token must NOT be in the manifest** (it goes through OAuth → vault).
  - **Core signing private key should NOT be in the `.env` file** per the plan's Phase 3 statement — verify how Core signing key actually reaches Fly (`keys:provision` path, not `.env`).
- Open `internal/ownerconfig` or `cmd/chase-config`:
  - parser rejects duplicate keys, unknown keys, malformed quoting, invalid values, missing required, bad permissions
  - **does not `source`/`eval` the file** — parse-only
  - permission check requires 0600 (file) / 0700 (dir)
  - **conflict detection:** inherited env var vs .env value — does it fail or silently prefer one?
  - **no value disclosure:** grep the parser/validator output for `fmt.Printf`, `log.Printf` of values. Only `CONFIGURED` / `MISSING` / `INVALID` + key name should ever print.
- Open `Taskfile.yml` — verify:
  - `owner:full-setup` is **read-only plan then stop** — does it actually stop, or does it proceed? Grep for the approval gate.
  - `owner:live:secrets` uses `fly secrets import` via **stdin**, not argv. Grep for the invocation pattern; argv-based `fly secrets set KEY=VALUE` would put values in `ps`.
  - `owner:live:migrate` uses `CHASE_MIGRATION_DATABASE_URL` only — verify runtime DSN is not used for migrations.
  - `owner:live:deploy` refuses to proceed without `CHASE_OWNER_AUTHORIZATION=approved`.
- **Critical gate:** Open the provisioning/setup code. Find where `CHASE_OWNER_AUTHORIZATION` is checked. Is it checked on **every** mutating target (provision, migrate, secrets, deploy, seed), or only one? Can it be bypassed by calling the underlying command directly, or by setting the env var to any non-empty value?
- **Test:** is there a test that proves `owner:live:secrets` writes to stdin (not argv), that the `.env` file values never appear in output, and that the approval gate blocks mutations without the env var?

## Verify provisioning automation (Phase 4)

- Open `cmd/chase-provision` / `internal/provisioning`.
- Verify:
  - Fly auth discovery order: existing CLI context → `FLY_API_TOKEN` env → browser-mediated path.
  - Neon auth from approved env only (never `CHASE_DATABASE_URL` — that's runtime).
  - **No secrets in argv or output** — grep for the invocation of `fly` or `neonctl` (if any) — arguments must not include secret values.
  - **Migration command** uses only migration DSN; verify the code refuses if only runtime DSN is set.
- **Approval gate enforcement:** does `owner:live:provision` / `deploy` / `seed` / `secrets` refuse to act when `CHASE_OWNER_AUTHORIZATION` is unset or not equal to `"approved"`? Read the check. Is it a hard check, or advisory?
- **Test:** fake Fly/Neon API test — does it prove the per-service `fly secrets import` stream contains only allowed keys (per manifest destinations), no values in logs, and the gate blocks without authorization?

## Verify Owner docs (Phase 5)

- Grep `docs/owner-action-checklist.md`, `docs/owner-setup-checklist.md`, `docs/runbook.md`, `README.md` for forbidden patterns: `owner-terminal`, `Owner runs task`, `run the following command`, `paste the`, `export CHASE_`, `you must set in your terminal`, `copy the token into`.
- Verify `docs/owner-action-checklist.md` retains the **variable → source → destination → acquisition** table (per the plan). Check that the "acquisition" column doesn't accidentally include a value-copy instruction that violates zero-CLI.
- Verify Owner actions are genuinely browser-only: OAuth consent, Gmail connect, corpus delivery, deployment authorization, final approval.
- Verify no request to paste secrets into chat.
- Verify `docs/owner-setup-checklist.md` distinguishes Option A vs Option B truthfully.

## New-attack-surface review — focus areas

This delta adds substantial new code. Look specifically for:

1. **`.env` file reading race or path traversal** — can an attacker point the config path at another file? Is the `CHASE_CONFIG_DIR` override validated?
2. **Secret leakage in error paths** — if `.env` parsing fails on a malformed value, does the error message include the value? If a `fly secrets import` fails, does the stderr include a key value? Read the error handling in `ownerconfig` and `provisioning`.
3. **`chase_gmail_send_attempts` table** — does it have tenant FKs and RLS? Is it subject to the same isolation as other tenant tables? Does the sweep scope by tenant correctly?
4. **Option A token cache** — is the access token cached, and if so, is the cache scoped per tenant, invalidated on disconnect, and bounded in lifetime? Or is it re-exchanged per request (safer but slower)?
5. **Owner approval gate bypass** — can a CI/script caller set `CHASE_OWNER_AUTHORIZATION=approved` themselves? Is the gate meaningful (should the value be derived from an Owner-signed token, or is env var the expected contract)? Per plan, env var is the documented gate; verify it's checked consistently and can't be skipped by calling a lower-level command.
6. **`fly secrets import` behavior** — does it stage, or immediately overwrite? If it overwrites immediately, is there a rollback path? The plan says `--stage`; verify `--stage` is actually used.
7. **Gmail revocation** — does the revocation call happen *before* or *after* clearing local custody? If after and it fails, does local custody still get cleared (or is the state stuck)?
8. **Worker mode fail-closed vs existing local tests** — did removing the `local` default break any existing tests that previously relied on the default? Did Taskfile updates catch them all?
9. **Bounded `BindApproval` context** — if the timeout is too short for slow Postgres, does the Flow error out or retry? Does it fail closed or silently continue?
10. **New schema (`chase_gmail_send_attempts`, any new migrations)** — is there a migration 000004 or 000003 append? Is it applied via the migration-owner role path? Does `TestFullTenantRLSMatrix` include the new tables?

## Test quality audit — verify the claimed boundaries

For the ten most load-bearing tests in the delta, verify:

1. `TestGmailSendCarriesAuthorizationHeader` (or equivalent) — does it mock the Google token endpoint and assert Authorization on the outbound Gmail call?
2. R1 distractor test — does it actually reproduce the prior failing case (trusted sender + logo distractor)?
3. R2 unset-google_sub test — does it construct the exact prior-failing condition?
4. R3 missing-nonce HTTP test — does it POST `{}` and assert 400?
5. R4 recorder fault-injection — does it inject a DB write failure mid-record?
6. R5 post-call UNKNOWN — does it exercise `fx` returning unknown after `Call` returns success?
7. R6 `Host.Build` role test — does it actually start (or refuse to start) the host, or call the helper?
8. R7 worker mode test — does it start the process, or call a parser?
9. Config parser secret-redaction test — does it assert no secret value appears in stdout/stderr?
10. Provisioning approval-gate test — does it prove mutations are refused without authorization?

For any test that only exercises a helper function rather than the boundary, downgrade the corresponding `LOCAL PASS` to "test observed, boundary not exercised."

## New defect hunt

Focus on the delta since `fbb36d1`. Specifically check:

1. **Did removing `anyExtra` break legitimate trusted-sender auto-binding for the demo corpus?** Trace the actual corpus sender allowlist config through the new code path.
2. **Does the config manifest have every key the runtime actually requires?** Cross-check against `internal/host/config.go`, worker mains, `scripts/live-preflight.sh`. Missing key from manifest = preflight says CONFIGURED but runtime fails.
3. **Does `owner:config:init` write the manifest skeleton with placeholder values, or does it try to fetch from somewhere?** If fetch, from where? Is that safe?
4. **Does the new `cmd/chase-config` share code with the runtime config loader?** If they diverge, `.env` validation might pass but runtime might fail.
5. **Are there any new `time.Now()` / `rand` / `time.Now().Unix()` calls in logical keys, nonces, or idempotency identity?** Grep broadly.
6. **Did the Option A transport use a hardcoded Google URL or a config-driven one?** If config-driven, could an attacker point the token exchange at a malicious server?
7. **Does the new provisioning code shell out to `fly` / `neon` with any user-controlled input in argv?** Command injection risk if any key value flows into an argument.
8. **Are the Owner approval gates consistently named and checked?** If one path checks `CHASE_OWNER_AUTHORIZATION=approved` and another checks `true` or just non-empty, inconsistency is a bug.
9. **Does the sweep for post-call UNKNOWN interact correctly with the `flow_tx.go` `recordGmailResultTx` path?** What happens if the sweep runs at the same moment as the Flow's success handler? Race between `unknown` and `applied` — which wins? Is that safe?
10. **Is there a test for the Option A startup fail-closed case** (option-a mode set but vault key missing)?

## Demo-readiness assessment

For January 1 to be achievable, verify:

1. **Option A transport works locally** — read the send test; does it actually assert Authorization header and typed handling of token refresh failure and 4xx/unknown?
2. **Zero-CLI config path works** — verify `owner:config:validate` and `owner:config:status` don't print values and do emit `CONFIGURED`/`MISSING`/`INVALID`.
3. **Approval gate is honest** — `CHASE_OWNER_AUTHORIZATION=approved` is required for mutations. Can the Owner (via chat) tell the coding agent to set it, and does the coding agent's Taskfile refuse without it? (The answer should be: Owner types "approved" in chat, coding agent sets the env var for the Taskfile run. Verify this is the flow, and no ambient default is set.)
4. **All R-fixes verified** — anything that fails a prior test is a regression.
5. **Live gates remain honestly BLOCKED** — verify `task live:preflight` still reports only `CONFIGURED`/`MISSING`/`INVALID`; verify no live operation was performed.

State clearly:

- **Blocks demo today** — coding-agent fixes still needed.
- **Owner action required** — Option A/B, browser OAuth, dashboard config, corpus delivery, deployment authorization, final approval.
- **Not blocking** — post-Jan-1 work.

## Output structure

### A. Executive verdict
- **Remediation integrity** — of 10 R-fixes + Option A + zero-CLI config, how many verified / partial / not fixed?
- **P0 correctness** — PASS / CONDITIONAL / FAIL
- **Demo readiness** — READY / CONDITIONAL / NOT READY
- **New defects introduced** — count, severity

### B. Per-fix verification table
| Fix | Claimed | Verified? | Notes |

### C. New or remaining defects
Same format as prior review: ID, severity, confidence, location, attack sequence, minimum remediation.

### D. Test quality audit
Ten load-bearing tests — exercised boundary or helper-only.

### E. Demo readiness gap list
1. **Blocks demo today**
2. **Owner action required**
3. **Not blocking**

### F. Recommended next steps (ordered)
Numbered, in priority order.

### G. Review limitations
What could not be verified — live OAuth, Fly, Neon, real providers, real browser DOM if unavailable.

## Strict review-only restrictions

- Do not edit any CHASE source, tests, docs, Taskfile, or `plans/`.
- Do not modify Miniapp Studio or F1.
- Do not create commits, branches, or tags.
- Do not add dependencies or change module versions.
- Do not deploy, provision, or mutate live infrastructure.
- Do not send real emails or trigger external business actions.
- Do not read or print `~/.chase/*` values — permission and structure inspection only.
- Do not expose secrets in the report.
- Do not fix any finding while reviewing.
- Do not accept `LOCAL PASS` or test counts without independent verification.
- Do not accept `BLOCKED` without confirming the correct Owner-decision gate blocks it.

## Final instruction

The implementation claims 97 top-level tests, 156 pass events, all R1–R10 fixed, Option A transport implemented, zero-CLI config automation complete, and honest approval gates. **Verify these claims adversarially.**

The most valuable findings you can produce:

1. **Fixes that are only cosmetic** — the source looks fixed but the boundary still has a gap (test calls helper; nonce check bypassable; approval gate advisory; secret leak in error path; sweep race).
2. **Regressions from the R-fixes** — did R1's stricter binding break the demo corpus sender config? Did R7's fail-closed mode break local tests? Did R3's nonce requirement break the UI?
3. **New attack surfaces** — `.env` parsing, secret distribution via `fly secrets import`, Owner approval gate, Option A token exchange, sweep race.
4. **Hidden Option A complexity** — even if Option A transport is implemented, is it genuinely exercised by a test that proves Authorization header, token refresh failure handling, and reconcile path? Or is it "implemented but not verified"?
5. **The 97/156 count** — run `task acceptance` yourself. Are the counts real? Are any skips hidden? Are any `LOCAL PASS` labels unsupported by test assertion?

**Be skeptical of the count. Be skeptical that R5's sweep actually catches post-call UNKNOWN. Be skeptical that the Owner approval gate can't be bypassed. Be skeptical that `.env` secrets never appear in error output. Be skeptical that Option A's Authorization header is actually injected and tested.**

Cite file paths, line ranges, and exact reproduction sequences. No vague concerns. If a fix is partial, say exactly what's missing. If a test is helper-only, say so explicitly and downgrade the verdict.


## consolidated

I consolidated the new review instructions with the previous Plan 6.2 review prompt. I retained the deeper R1–R10 regression tests, Option A transport scrutiny, configuration security, and provisioning checks.

One important correction: `CHASE_OWNER_AUTHORIZATION=approved`**&#x20;alone must not be accepted as proof of Owner authorization.** The review must establish whether approval is genuine, explicit, plan-bound, and enforced on every mutation path.

## **Copy-ready prompt**

```plaintext
EXECUTE: CHASE PLAN 6.2 — FINAL INDEPENDENT ADVERSARIAL REVIEW

ROLE
Act as an independent senior security engineer, Go systems reviewer, and infrastructure automation reviewer.

MISSION
Independently review the completed CHASE Plan 6.2 implementation and determine whether it is secure, correct, genuinely zero-CLI, and ready for the January 1, 2027 live demonstration.

The primary objectives are:
1. Verify closure of R1–R10.
2. Verify the real Core-owned Option A Gmail send transport.
3. Verify unified local/live configuration and secure secret distribution.
4. Verify Fly/Neon provisioning and deployment automation.
5. Verify genuine Owner authorization gates.
6. Assess the actual experience for judges and freelancers.

This is a READ-ONLY review. Do not implement fixes.

REPOSITORY
/home/chaschel/Documents/go/chase

EXPECTED IMPLEMENTATION
7455ac2 — feat: implement plan 6.2 option A transport and zero-CLI configuration
03f426f — docs: include plan 6.2 owner planning files

PREVIOUS BASELINE
fbb36d1

PREVIOUS ADVERSARIAL REVIEW
plans/adv_review_prompt6.2.md

1. ESTABLISH ACTUAL REPOSITORY STATE

Verify:
- Current HEAD and complete commit ancestry.
- Exact presence and parentage of 7455ac2 and 03f426f.
- All commits and changes since fbb36d1.
- Full implementation diff and documentation diff.
- Working-tree and untracked-file status.
- go.mod/go.sum changes and go mod verify.
- Changes to plans/ and whether they match the explicitly intended Owner planning/evidence changes.
- Miniapp Studio remains clean at b7908b1142733347ea29c09eb0617a000a412ba3.
- F1 remains untouched.

Report whether commits are local or actually pushed to the remote.

Inspect ~/.chase/ only for filenames, directory structure, file ownership, and permissions. NEVER read or print the contents of live.env, local.env, private-key files, or other secret material.

Preserve all Owner files.

2. PRIORITY A — OPTION A GMAIL SEND TRANSPORT

Trace the entire real send path:

Owner OAuth consent
→ Core encrypted Gmail vault
→ refresh-token decryption
→ Google token exchange
→ authenticated GmailTransport
→ Gmail send/reconciliation
→ Flow/Effect outcome
→ durable action/attempt state
→ receipt and audit.

Verify:

A. Credential custody
- Only Core can decrypt and access the Gmail refresh token.
- Role 2a and workers never receive Gmail credentials.
- Access and refresh tokens never enter prompts, logs, errors, audit records, UI responses, or generated evidence.
- Refresh and expiry handling are correct.
- Concurrent refresh is safe.
- Revoked credentials fail closed.
- Disconnect invalidates cached access tokens.

B. Transport security
- Gmail origin is fixed and trusted.
- Token exchange endpoint is fixed and trusted.
- No user-controlled URL can redirect authenticated requests.
- Redirects cannot forward Authorization headers to untrusted origins.
- HTTPS and certificate verification are enforced.
- Methods, paths, content types, and body sizes are bounded.
- Both send and reconciliation requests authenticate.
- No SSRF or arbitrary HTTP destination is possible.

C. Approval and business-effect integrity
- Actual path uses sdk.Flow, sdk.TxApprovalAs, sdk.Effect, and durable receipts.
- Exact recipient, subject, body, tenant, invoice, evidence revision, and digest are bound to the approval.
- Changed payload invalidates prior approval.
- Approval is single-use.
- Retries cannot send twice.
- No alternate handler or agent path bypasses approval.

D. Failure and recovery
Test token-refresh failure, 400/401/403, rate limits, 5xx, transport errors, malformed success, missing message/thread IDs, lost responses, database persistence failure, framework post-call failure, Core restart, and reconciliation restart.

Verify:
- Definite not-applied outcomes are not incorrectly recorded UNKNOWN.
- Ambiguous outcomes never cause blind retries.
- UNKNOWN and FAILED preserve EffectID.
- chase_gmail_send_attempts records sufficient durable state.
- The existing Core ops River sweep detects attempts without completed Flow receipts.
- Sweep and Flow success transactions are race-safe.
- Authoritative reconciliation can transition UNKNOWN to APPLIED.
- Complete receipt, audit, and run-event persistence is guaranteed or explicitly fails closed.

Specifically test a framework failure occurring AFTER the Gmail capability successfully calls the provider. A manually inserted attempt row is not sufficient proof of R5.

E. Startup gating
- disabled mode refuses sending.
- option-a mode fails startup if required vault or Google configuration is missing.
- OAuth scopes are appropriate for the selected sending mode.

A local mocked Authorization-header test is LOCAL PASS, not LIVE PASS.

3. PRIORITY B — R1–R10 CLOSURE

Independently verify every fix.

R1 — Distractor-safe binding:
Candidate-specific sender allowlists, no global sender shortcut, no generic "invoice" signal, negation/unrelated-context handling, strict unique winner, ambiguous threads excluded.

Reproduce the previous trusted-sender logo-project distractor exactly. Also test shared senders, mixed senders, and multiple candidates.

R2 — Google subject:
Gmail callback rejects missing membership google_sub and mismatched verified Google sub, even where the email matches.

R3 — Nonce convergence:
Gmail sync and Stripe checkout require explicit idempotency identity. Missing nonce returns 400. Same nonce converges; fresh nonce creates a new intentional operation. Test actual HTTP boundaries, not just direct command invocation.

R4 — Outcome persistence:
UNKNOWN and FAILED recorders preserve EffectID, return errors, and never silently discard database failures. Inject persistence failures.

R5 — Framework post-call UNKNOWN:
Durable attempt records, recovery sweep, EffectID, race safety, restart recovery, and actual framework post-call failure test.

R6 — Runtime DB role:
rls:test invokes the actual Host.Build startup test. Test superuser, BYPASSRLS, table-owner, and valid NOBYPASSRLS non-owner configurations using separate migration/runtime DSNs.

R7 — Worker modes:
Unset or invalid modes fail closed. Local mode is explicit. Verify actual worker startup behavior, not just a helper.

R8 — Google revocation:
Disconnect calls the documented revocation endpoint with bounded timeout, passes the token using the correct request-body contract, clears local custody even if revocation fails, and never leaks token values.

R9 — BindApproval:
No unbounded context.Background. Verify cancellation and timeout behavior.

R10 — Evidence:
Test counts and log references are current and reproducible. No secrets appear in committed evidence. Historical logs are clearly identified.

For each finding, read both the implementation and its regression test. Confirm that the test exercises the actual boundary.

4. PRIORITY C — EXTERNAL CONFIGURATION AND ZERO-CLI

Inspect:
- config/chase-config.json
- cmd/chase-config
- internal/ownerconfig
- ~/.chase/ structure and permissions only
- Taskfile.yml
- cmd/chase-provision
- internal/provisioning
- scripts/keys-provision.sh
- scripts/live-preflight.sh
- deployment assets.

A. Configuration manifest
Verify:
- Versioned manifest.
- Exactly one definition per variable.
- Accurate runtime contracts.
- Profile and required/optional classification.
- Secret classification.
- Validation rules.
- Exact destination allowlists.
- Source classification.
- Runtime versus Taskfile-only distinction.

Specifically:
- FLY_API_TOKEN and NEON_API_KEY must never reach runtime services.
- Gmail refresh token must not be in the generic .env bundle.
- Generated private keys must remain outside the .env files.
- Core, Agent, Provider, Notification, and Inference credentials must be isolated.
- Local profile must not receive live/control-plane secrets.

Cross-check manifest completeness against actual Core and worker configuration code. A key missing from the manifest must not produce a false CONFIGURED result.

B. External files
Verify:
- ~/.chase/live.env and ~/.chase/local.env remain outside the repository.
- Directory mode 0700; environment file mode 0600.
- Generated key files are separately protected.
- Atomic writes, safe ownership, symlink/path traversal protection.
- No accidental copies into repository, logs, build context, or evidence.
- No global Taskfile dotenv loading.
- Local/live values never silently override each other.

C. Parser
Verify:
- No source or eval.
- Duplicate, unknown, malformed, invalid, and missing values rejected.
- Inherited environment conflicts detected.
- Secret values excluded from stdout, stderr, errors, logs, and reports.
- Values cannot escape their authorized service partitions.
- Permission failures are enforced, not merely reported.

Test using temporary dummy configuration files, not the real ~/.chase secret files.

D. Honest zero-CLI
The Owner must NEVER be asked to:
- Create or edit .env manually.
- Execute terminal or Taskfile commands.
- Copy or paste tokens, API keys, private keys, passwords, or DSNs.
- Manually transfer credentials between providers.

Determine how owner:config:init actually populates its files.

It must distinguish:
- Automatically retrieved values.
- OAuth or existing connector authorization.
- Generated identities.
- Values unavailable without further human authorization.

If a credential cannot be obtained through an authorized secure mechanism, report BLOCKED. Do not treat a generated placeholder template as completed configuration.

A plaintext .env file with restrictive permissions is not encrypted. Assess protection at rest and the availability of OS-backed or encrypted credential storage.

5. PRIORITY D — TASKFILE ORCHESTRATION AND APPROVAL GATES

Review every target:

owner:config:init
owner:config:validate
owner:config:status
owner:local:configure
owner:local:verify
owner:live:plan
owner:live:provision
owner:live:migrate
owner:live:secrets
owner:live:deploy
owner:live:seed
owner:live:verify
owner:live:status
owner:live:rollback
owner:full-setup
config:test

Verify:
- Each task's real behavior, dependencies, error handling, and exit codes.
- Local uses PG18 and explicit local fixture mode.
- Live requires explicit live worker modes.
- Failed prerequisites stop downstream operations.
- Migration uses only CHASE_MIGRATION_DATABASE_URL.
- Runtime uses CHASE_DATABASE_URL.
- Secrets are delivered through service-specific, minimal inputs.
- fly secrets import uses stdin rather than secret-bearing argv.
- Dry-run/live-plan performs zero remote mutations.
- Deployment, seed, and secret changes are individually covered by authorization checks.
- Rollback behavior is accurately documented and safe.

CRITICAL: OWNER APPROVAL AUTHENTICITY

The implementation uses CHASE_OWNER_AUTHORIZATION=approved.

Do not automatically accept this variable as proof of Owner authorization.

Determine whether it is:
- Merely a freely settable process environment variable.
- An operational acknowledgement after actual chat authorization.
- Or part of a stronger authenticated, plan-bound approval mechanism.

Test direct invocation of every underlying mutation command.

Verify whether approval is bound to:
- Exact plan digest.
- Target services and resources.
- Specific proposed mutations.
- Expiry.
- Single-use or safe idempotency.

A stale approval or changed plan must not authorize new mutations.

A coding agent setting its own environment variable is not independently authenticated Owner approval. If this is the actual trust model, report the limitation and severity accurately.

The Owner must not be asked to execute commands to set approval variables.

6. PRIORITY E — FLY, NEON, AND PROVIDER PROVISIONING

Fly:
- Validate actual Fly API/CLI behavior and supported operations.
- Verify app and service creation.
- Verify Core Machine plus four isolated Sprites.
- Verify per-service secret scopes.
- Verify Agent remains always-on.
- Verify only authorized settings reach each service.
- Inspect staging and activation behavior.
- Verify rollback.
- Verify authentication without Owner terminal work or token copying.

Neon:
- Verify management API authentication.
- Verify role/database/branch creation or reuse.
- Verify migration-owner/runtime-role separation.
- Verify retrieved connection information is protected.
- Verify migration commands cannot fall back to runtime DSN.
- Verify actual Host.Build role rejection.

Providers:
- Verify reuse of existing Box, Pinecone, Stripe, Resend, and model connector grants where supported.
- Verify worker runtimes can actually access these grants.
- Verify Box/Pinecone seeding is real and authorized.
- Do not fabricate Gmail rows or IDs.
- Do not equate credential presence with provider connectivity.

Never assume an API or Fly/Sprites capability exists because a wrapper was written. Verify the actual supported contract.

7. PRIORITY F — NEW ATTACK SURFACES

Specifically investigate:

- Config path traversal and unsafe CHASE_CONFIG_DIR overrides.
- Symlink replacement and file-write races.
- Secret leaks through parser and provisioning errors.
- fly secrets import behavior and staging semantics.
- Argument injection through user-controlled resource names.
- Approval gate bypass through direct commands or ambient environment variables.
- R5 sweep race against completed Flow success.
- chase_gmail_send_attempts tenant FKs and forced RLS.
- Option A token cache tenant scope, expiry, and disconnect invalidation.
- Google revocation ordering and local custody clearing.
- Worker local-mode defaults and live fail-closed behavior.
- Inherited database privileges.
- Missing or stale runtime manifest keys.
- Duplicate or time-generated idempotency identities.

Do not report theoretical concerns without a credible failure mechanism.

8. PRIORITY G — USER EXPERIENCE

Assess the actual browser application against:

MAXIMAL ENGINE, MINIMAL INTERFACE.

Verify the user can understand:
- Which mailbox is connected.
- Which client and invoice were identified.
- What correspondence was found.
- What evidence supports the recommendation.
- What CHASE proposes.
- What requires approval.
- Whether the workflow is complete or blocked.

Test fresh-browser sign-in, connect/sync, case binding, evidence display, exact proposal, approval, reconnect, refresh, and recovery.

Check responsive layout, accessibility, HTML escaping, useful errors, and ordinary business language.

Do not expose infrastructure terms such as Sprites, API v3, JTI, RLS, or worker topology to judges or customers.

9. PRIORITY H — INDEPENDENT LOCAL VERIFICATION

Run and reconcile actual results for:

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

Run the existing headless Chrome browser smoke.

Reported results:
- Acceptance: 97 top-level / 156 pass events / zero failures / zero skips.
- Security: 35 pass events.
- RLS: 30 pass events.
- Configuration tests: PASS.
- Browser smoke: PASS.

Inspect actual logs, skip behavior, test selection, database role, fixtures, and boundary assertions.

For the ten most load-bearing tests, determine whether they exercise:
1. Gmail Authorization header after actual mocked OAuth exchange.
2. Exact prior trusted-sender distractor.
3. Unset google_sub plus same-email/different-sub rejection.
4. Empty-body nonce rejection through HTTP.
5. Recorder database failure.
6. Framework post-call UNKNOWN after successful capability call.
7. Actual Host.Build startup rejection.
8. Actual worker binary failing without explicit mode.
9. Config parser secret redaction.
10. Real provisioning gate preventing mutations.

Downgrade a LOCAL PASS if its test only exercises a helper or tautological assertion.

10. OUTPUT AND FINDING CLASSIFICATION

Severity:
P0 — critical credential, tenant-isolation, evidence-forgery, or unauthorized-effect defect.
P1 — golden-path or major security blocker.
P2 — material reliability, recovery, provisioning, or UX defect.
P3 — lower-impact maintenance/documentation issue.

Confidence:
CONFIRMED / HIGH / POTENTIAL.

Status:
VERIFIED FIXED LOCALLY / PARTIAL / FAIL / BLOCKED / NOT RUN / NOT APPLICABLE.

Every finding must contain:
- ID, severity, confidence.
- Exact source locations.
- Violated invariant.
- Concrete failure/exploit sequence.
- Reproduction evidence.
- Why existing tests missed it.
- Minimal remediation.
- January 1 demo impact.
- Responsible party.

11. REQUIRED FINAL REPORT

A. Executive verdict:
READY FOR AUTHORIZED LIVE REHEARSAL / CONDITIONALLY READY / NOT READY.

B. Repository identity:
Current HEAD, commits, diff scope, working tree, remote push status, and protected repository status.

C. R1–R10 closure matrix.

D. Option A security assessment:
OAuth custody, token refresh, pinned transport, Authorization, approval, UNKNOWN, R5 recovery, receipts, duplicate prevention.

E. Zero-CLI assessment:
External config, manifest, parser, local/live isolation, key provisioning, secret distribution, provisioning authentication, and Owner workflow.

F. Approval-gate assessment:
Is Owner authorization genuine and plan-bound, or merely a freely settable environment flag?

G. Taskfile and provisioning audit.

H. New adversarial defects and regression findings.

I. Test quality and independent verification matrix.

J. Demo-readiness matrix.

K. Owner intervention:
List only actual browser/chat authorizations and consequential business decisions. Confirm whether any credential copying or terminal work remains.

L. Shortest ordered route to January 1:
Separate coding-agent fixes, Owner authorizations, live verification, and final rehearsal.

M. Direct answers:
1. Can local and live environments be configured through the same Taskfile contract?
2. Can the coding agent populate all required configuration without manual Owner credential transfer?
3. Does Option A perform a genuinely authenticated Gmail send?
4. Is reconciliation safe after framework failure and restart?
5. Are Fly/Neon credentials isolated from runtime services?
6. Can an ambient CHASE_OWNER_AUTHORIZATION variable bypass human approval?
7. Is deployment authorization bound to the exact approved plan?
8. Does zero-CLI hold throughout the actual implementation?
9. Is the UI ready for judges and real freelancers?
10. What concretely prevents the live demonstration today?

12. STRICT REVIEW-ONLY RESTRICTIONS

- Do not modify source, tests, Taskfiles, scripts, docs, plans, or dependencies.
- Do not create commits, branches, or tags.
- Do not modify Miniapp Studio or F1.
- Do not provision or deploy live infrastructure.
- Do not perform OAuth mutations, Gmail sends, Stripe checkout, Resend sends, or corpus delivery.
- Do not read or print ~/.chase/* secret values.
- Do not expose secrets in reports.
- Do not fix any finding while reviewing.
- Do not accept reported test counts or LOCAL PASS labels without independent verification.

FINAL INSTRUCTION

Be skeptical of:
- The claim that all R1–R10 fixes are complete.
- The real Option A Authorization header and OAuth refresh behavior.
- R5 post-call UNKNOWN recovery and sweep races.
- The authenticity and scope of Owner approval.
- The claim that zero-CLI eliminates manual credential transfer.
- Fly and Neon provisioning API assumptions.
- Manifest completeness and service-secret isolation.
- The 97/156 acceptance count.

Review the actual code and tests as an adversary, not as the implementation author.

Prove what works, expose what does not, and give an evidence-backed verdict on whether CHASE is ready for an authorized live rehearsal.
```

**The most important additions over the earlier review are the exact R1–R10 reproduction requirements, R5 race-safety testing, full configuration/provisioning threat model, and scrutiny of the Owner authorization gate.**