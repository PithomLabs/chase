## deepseek

## Triage — what the review actually tells us

The adversarial review is accurate on all confirmed findings. It is not noisy. The five buckets:

**Bucket 1 — Demo-blocking security (must fix before any live deploy):**
- P0-01 OIDC doesn't check membership → any Google account gets a tenant session
- P0-02 shared `CHASE_SERVICE_TOKEN_SECRET` → any worker can forge any token

**Bucket 2 — Demo-blocking correctness (must fix before demo):**
- P1-03 evidence passage/page/SOW hash not verified against Box — the "evidence-backed collections" story collapses if this is broken
- P1-04 live Box/Pinecone tenant invariants missing — the cross-tenant denial is a judge test
- P1-06 Stripe bypasses API v3 — the sponsor demo claims "governed Stripe" but there is no governed Stripe op
- P1-07 live corpus doesn't exist — 4 docs / 6 messages / 3 threads, need 12–18 / 4–6 threads
- P1-08 UNKNOWN outcome never surfaces — but on happy path only

**Bucket 3 — Demo-blocking depending on Gmail decision:**
- P1-01 Gmail send no auth header
- P1-02 Gmail OAuth callback binds arbitrary mailbox

These two *collapse* under Option B (no real send) and *must be fixed* under Option A (real send).

**Bucket 4 — Demo-risky, recoverable in the 3-day window:**
- P1-05 Flow recovery topology (happy path works; crash/restart/expiry doesn't)
- P2-02 Gmail read not wired into agent context

**Bucket 5 — Post-Jan-1 (do not touch now):**
- P2-01, P2-03, P2-04, P2-05, P2-06, P2-08, all P3

---

## The one decision that changes scope: Gmail Option A vs. Option B

This is **yours to make** — the review correctly refuses to decide it. Here's the fork:

| | Option A (real send) | Option B (no real send) |
|---|---|---|
| Demo credibility | **Strong** — "the agent sent the approved email through the freelancer's Gmail" | **Weak** — "the agent prepared the email; the send is deferred" |
| Fixes required | P1-01 + P1-02 + P1-08 | None of these |
| Framework exception | Requires documented temporary Core-owned Gmail transport adapter with post-demo migration | None |
| Risk to Jan 1 | Higher — three more fixes + one flow decision | Lower |
| Sponsor integration claim | Gmail is *load-bearing* | Gmail is *retrieval-only* |

**My recommendation: Option A.** The whole pitch is "get paid" — a demo where the agent doesn't actually send the approved email loses the trust beat. The temporary exception is bounded, documented, and has a clear migration path. The alternative (Option B) ships a demo that a judge can reasonably ask "why didn't it just send?"

**If you choose Option A, the coding agent fixes P1-01 and P1-02 as part of the same critical path.**

---

## Instructions to the coding agent (zero-CLI compliant)

The zero-CLI rule means: the coding agent runs every Taskfile command, every script, every deploy. You never type a secret, never paste a token, never run `fly secrets set`. Your interactions are **browser-only** and **chat-approval-only**.

**Order of work — strictly sequential:**

**Phase 1 — security fixes (P0, ~4 hours):**
1. **P0-01** — OIDC callback: after token verification, look up the verified email in `chase_memberships` for the configured tenant; fail closed for unknown email. Add nonce + PKCE + browser-bound state cookie. Add a test: uninvited Google email returns 403.
2. **P0-02** — Replace shared secret with per-service credentials: separate `CHASE_CORE_TOKEN_KEY`, `CHASE_PROVIDER_TOKEN_KEY`, `CHASE_NOTIFICATION_TOKEN_KEY`, `CHASE_INFERENCE_TOKEN_KEY`, `CHASE_AGENT_TOKEN_KEY`. Add `issuer`, `audience`, `operation`, `tenant` claims. Remove `CHASE_SERVICE_TOKEN_SECRET` from every binary. Add negative test: Inference Worker key cannot mint a Provider Worker token.

**Phase 2 — Gmail path (only if Option A, ~6 hours):**
3. **P1-02** — Gmail OAuth callback: verify the returned mailbox identity matches the session Owner identity before writing the connection. Single connection per tenant. Add test: mismatched mailbox rejected.
4. **P1-01** — Wire the Gmail capability to the vault access token through the approved framework credential binding (or, if Option A's temporary transport is chosen, a tightly bounded Core-owned adapter with a written migration commitment). Add test: send request carries `Authorization: Bearer <token>`.

**Phase 3 — evidence verification (P1-03, P1-04, ~8 hours):**
5. **P1-03** — Verify passage/page/section against the exact Box source content; require non-empty matching content hash; compare SOW `BoxVerify.SHA256` to the registered hash; require tenant document ownership. Add adversarial tests: fabricated passage, wrong page, hash mismatch.
6. **P1-04** — Live Box verify: require tenant root folder ID in the request, verify file is a descendant of the registered root before download. Live Pinecone: derive namespace from authenticated tenant, preserve page/section/chunk metadata, filter by tenant, reject malformed JSON.

**Phase 4 — API v3 governance for the sponsor demo (P1-06, ~3 hours):**
7. Register Stripe checkout as a real API v3 Command with a permission; route dashboard/Gmail sync through API v3 Query/Command with membership checks; remove the direct service-call endpoints. Add negative test: non-owner session denied.

**Phase 5 — durable recovery (P1-05, ~2 hours):**
8. Wire `execb.NewSweepWorker`, `execb.SweepPeriodicJob`, the unfenced ops client, and `host.EnqueueResumeFor(riverClient)`. Add expiry-wakeup and stuck-workflow tests.

**Phase 6 — UNKNOWN outcome surfacing (P1-08, ~2 hours):**
9. Persist `ActionUnknown` on Effect uncertainty; add `gmail_outcome_unknown` blocked reason; prevent automatic retry; test ambiguous provider failure.

**Phase 7 — live corpus (P1-07, ~4 hours + Owner browser session):**
10. Add a guarded live corpus task that delivers 12–18 messages across 4–6 threads from controlled sender accounts (the Owner authorizes the Gmail accounts in browser), retrieves real Gmail IDs/threads, uploads the four Box documents, seeds Pinecone chunks with stable page mappings. Add a live-mode guard to `SeedDemo` that refuses to fabricate rows or mark synthetic evidence verified.

**Total: ~26–28 hours of coding-agent work.**

---

## What the Owner (you) must do — browser-only

**Before the coding agent starts Phase 2 (Gmail):**
1. **Choose Option A or Option B** in chat. This single decision gates Phase 2.
2. **If Option A:** in Google Cloud Console (browser) — enable Gmail API, create OAuth client, add the redirect URI, authorize the test Gmail accounts. Report back "done."
3. **If Option A:** in chat, confirm the two test mailbox addresses (sender + receiver) for the corpus.

**Before the coding agent runs any live task:**
4. **Fly dashboard** — set these secrets (names only; never type values in CLI):
   - `CHASE_GMAIL_KEY` (32 bytes, base64) + `CHASE_GMAIL_KEY_VERSION`
   - `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`, `GOOGLE_OAUTH_REDIRECT_URI`, `CHASE_OWNER_EMAIL`, `CHASE_TENANT_ID`
   - `BOX_CLIENT_ID`, `BOX_CLIENT_SECRET`, `BOX_TENANT_ROOT_FOLDER_ID`
   - `PINECONE_API_KEY`, `PINECONE_INDEX_HOST`, `PINECONE_NAMESPACE_PREFIX`
   - `STRIPE_SECRET_KEY` (test mode), `STRIPE_WEBHOOK_SECRET`, `STRIPE_PRICE_ID`
   - `RESEND_API_KEY`, `RESEND_WEBHOOK_SECRET`, `RESEND_FROM_ADDRESS`
   - `MODEL_API_KEY`, `MODEL_BASE_URL`, `MODEL_ID`
   - The five `CHASE_*_TOKEN_KEY` values from Phase 1
   - `CHASE_DATABASE_URL` (Neon) with `CHASE_DB_MODE=neon`
   
   The coding agent produces a **single-page checklist** (`docs/owner-secrets-checklist.md`) listing exactly which names, where each comes from, and in what order. You set them via the Fly dashboard — never via CLI.

**Before any external action:**
5. The coding agent asks *"May I deploy the Core Machine and workers?"* in chat. You reply "yes." That is the only authorization needed.
6. The coding agent asks *"May I send the approval-needed test notification and trigger the Gmail send test?"* You reply "yes."
7. After the final rehearsal, the coding agent asks *"May I capture the demo evidence and finalize the run?"* You reply "yes."

**Total Owner time:** ~45 minutes of browser clicks across 3–4 short chat confirmations.

---

## What the coding agent must **not** do

- Do not ask the Owner to type, paste, or set any secret in a terminal.
- Do not emit commands the Owner is supposed to run.
- Do not attempt any Option A/B decision on the Owner's behalf.
- Do not attempt to work around the Fly secrets path if Owner sets them via dashboard.
- Do not silently fix P1-01/P1-02 by choosing Option B on its own.
- Do not skip P1-03 or P1-04 to save time — the "evidence-backed collections" claim and the cross-tenant denial are both judge tests.
- Do not attempt any live deploy/send without an explicit chat confirmation.

---

## What "escalate to me" means

The coding agent escalates to chat — nothing else — when:

1. **Option A vs B decision** — the one decision that changes scope.
2. **A required secret is not present** in the Fly dashboard after you were supposed to have set it — it names the missing secret and pauses.
3. **Google OAuth verification fails** — names the error (e.g., "redirect_uri_mismatch"), asks you to fix in the Google Cloud Console.
4. **Fly/Neon credentials are invalid** — names the failure, asks you to re-issue via dashboard.
5. **A P0 or P1 defect cannot be fixed within the time budget** — surfaces it honestly rather than shipping a compromise.
6. **A new structural issue surfaces** (e.g., the framework contracts don't support the required path) — reports the exact blocker and options.

Non-escalation items: everything in Buckets 4 and 5, and all the internal refactoring inside Phases 1–6.

---

## The end-goal check (what "done" looks like)

By January 1 the demo works when:

1. A Google account not in `chase_memberships` gets 403 at login.
2. A compromised Inference Worker cannot call the Provider Worker.
3. An approved Gmail send carries `Authorization: Bearer <token>` and lands in the receiver inbox.
4. The Owner approves a specific recipient + subject + body, and mutating the draft invalidates the approval.
5. A Pinecone candidate with a fabricated passage is rejected; the SOW's Box hash mismatch is rejected.
6. A tenant-B Box folder ID returns 403 from tenant-A's session.
7. The Stripe checkout goes through an API v3 command with a permission; a non-Owner session cannot trigger it.
8. The 12–18 message Gmail corpus is loaded through the real Gmail API, not fabricated rows.
9. A Gmail send that fails ambiguously shows "Gmail outcome UNKNOWN — do not retry" on the dashboard.

That is the demo. Everything else is post-January-1.


## chatgpt

## **Assessment of the adversarial review**

**The review found genuine stop-ship problems. I would authorize remediation, not deployment.**

Its security verdict is FAIL and its January 1 readiness verdict is NOT READY. The two P0 findings are especially serious: any verified Google account can obtain a tenant session, and a shared signing secret allows one compromised worker or agent to impersonate other components. These must be fixed before any live deployment.&#x20;

adv_review_prompt5(3).md

adv_review_prompt5(3).md



The other major problems are also substantive: Gmail send lacks its live credential binding, Gmail mailbox identity is not Owner-bound, evidence can be accepted without proving its passage against Box, live Box/Pinecone adapters violate required isolation and provenance, the durable Flow recovery topology is incomplete, HTTP endpoints bypass authorization, and Gmail UNKNOWN outcomes are not persisted correctly.&#x20;

adv_review_prompt5(3).md

adv_review_prompt5(3).md

adv_review_prompt5(3).md

adv_review_prompt5(3).md



I would make three corrections before commissioning the remediation:

1. **No credentials in CLI, under any circumstances.** The review's generic request for credentials through an "owner-terminal process" is not acceptable. Owner interventions must be browser/dashboard actions or OAuth consent. No secret values in commands, arguments, environment assignments, shell prompts, `.env` files, logs, chat or task output.
2. **Do not blindly follow P2-05's invoice-scoped Stripe recommendation.** CHASE Stripe is for CHASE SaaS subscription billing, not collection of the freelancer's invoices. Keep Stripe separate from the Promise Ledger and never use its subscription webhook to mark Acme's invoice paid. The review should instead verify tenant-to-subscription and entitlement mapping.
3. **Verify P2-07 before changing anything.** Establish whether the published v0.2.12 Go API v3 deployment path actually requires `miniapp.json` and admission annotations. Add only what the real contract requires; don't create a speculative framework workaround.

The review also reports only 31 top-level PostgreSQL tests, against an earlier claim of 36, and identifies a discrepancy in the source-control history. Those claims should be reconciled against the actual current repository and fresh evidence—not silently copied into the next report.&#x20;

adv_review_prompt5(3).md

adv_review_prompt5(3).md



The following is the remediation instruction I would give the coding agent.

# CHASE — Adversarial Remediation and January 1 Delivery

## 1. Mission and authority

You are now authorized to remediate the actual CHASE implementation based on the independent adversarial review at:

`/home/chaschel/Documents/go/chase`

Your goal is to make CHASE safe, correct, operationally credible and ready for the approved January 1 demonstration.

**Do not perform another review-only exercise. Address the underlying defects.** Verify each finding against the current source, make the necessary implementation changes, add tests that reproduce the original failure, and produce independent evidence that the fix works.

You are authorized to:

- Modify CHASE source code, tests, migrations, Taskfile and implementation documentation.
- Add narrowly scoped implementation or test helpers.
- Fix confirmed findings, including P0, P1, P2 and relevant P3 defects.
- Add the missing live provisioning, configuration verification and acceptance workflow.
- Improve failure handling and operational recovery.

You are not authorized to:

- Modify Miniapp Studio or F1.
- Change the approved product architecture or expand January 1 scope.
- Modify the governing planning documents.
- Choose Gmail Option A or B on the Owner's behalf.
- Make consequential external changes or send emails without the required authorization.
- Invent or bypass Miniapp Studio capabilities.
- Ask the Owner to provide secrets or credentials in a CLI.

The independent review is the starting evidence, not unquestionable authority. Reopen the actual source at each reported location. If a finding is inaccurate, superseded or outside the approved scope, record why and do not implement an unnecessary workaround.

Preserve the existing repository state. First establish the actual branch, HEAD, working-tree changes, untracked files and applicable instructions. Do not reset, clean, overwrite or remove existing owner-created files. In particular, preserve the existing planning documents and any untracked files.

## 2. Non-negotiable operating rules

### A. Absolute zero-CLI credential rule

**The Owner must NEVER have to input a credential, secret, token, password, API key or private key into a CLI or terminal. Not once, anywhere.**

This is absolute and has no exception.

Never ask the Owner to:

- Run `export SECRET=value`.
- Pass a secret as a command argument or flag.
- Paste a secret into a shell prompt or interactive CLI.
- Supply a secret through stdin, heredoc or a Taskfile variable.
- Create or edit a `.env` file containing actual secrets.
- Paste a credential into source code, configuration files, chat or a coding-agent prompt.
- Run `fly secrets set`, `fly auth`, `gcloud` or other credential commands manually.
- Display, copy or inspect secret values through terminal output.

Do not create instructions that indirectly require any of these actions.

**Approved credential/configuration methods:**

1. Fly dashboard or another supported browser-based platform secret/credential interface.
2. Provider dashboards and OAuth consent screens.
3. Existing connected provider integrations or platform-managed Connector credentials.
4. A secure browser-based application setup flow, where supported.
5. Platform-managed workload identity, service identity or credential broker, after confirming the actual capability.

Taskfile operations may consume credentials already installed in protected deployment configuration. They must never prompt for or print secret values.

Never display secret values in logs, test output, preflight reports, errors or evidence files. A secret preflight may report only `CONFIGURED`, `MISSING` or `INVALID`, plus the non-sensitive setting name.

Do not store production secrets in the repository or permanent local working files. `.env.example` may contain placeholders only.

**If a required secret can only be provisioned through a CLI, stop that credential-dependent operation and escalate the limitation. Do not violate this rule to unblock deployment.**

When Owner intervention is needed, provide precise browser-only instructions: vendor, dashboard location, configuration name, intended value/type, allowed scope, expected result and verification procedure. Never request the secret value in chat.

### B. Taskfile-first operations

Taskfile is the sole routine operational interface.

Use documented, idempotent Taskfile targets for:

- Build, format, vet, tests and race tests.
- Database lifecycle, migration and reset.
- Evidence capture and acceptance.
- Corpus preparation and verification.
- Provisioning, deployment and health checks.
- Provider and worker smoke tests.
- Operational reporting.

Read-only source inspection and ordinary Git inspection remain permitted. Do not force diagnostic inspection through artificial Taskfile wrappers.

The Owner must not need to operate a CLI. If the agent can execute the appropriate Taskfile target within its authorized environment, it should do so autonomously.

If a repeatable operation has no Taskfile target, add one before performing the operation.

Taskfile targets must:

- Be idempotent or explicitly reject unsafe reruns.
- Identify the target environment before mutation.
- Fail closed on ambiguous environment or missing authorization.
- Never expose secret values.
- Protect existing local PostgreSQL 18 volumes and user data.
- Distinguish local operations from live operations.
- Require explicit approval before consequential external mutations.

### C. Human intervention and escalation

The coding agent owns implementation, tests, documentation, technical diagnosis, local verification and all work that can be performed safely within its access.

The Owner owns:

- Business and architecture decisions reserved to the Owner.
- Browser authentication and OAuth consent.
- Vendor account settings and external provider authorization.
- Secret installation through browser-based interfaces.
- Approval of deployment or external actions where required.
- The Gmail Option A/B decision.
- The final exact-payload Gmail approval in CHASE.

Do not ask the Owner to perform engineering work, debug the implementation, inspect source code or run commands.

When intervention is necessary, create an **Owner Action Required** item containing:

1. Why the action is necessary.
2. The exact decision or browser operation required.
3. The specific dashboard/page and configuration setting.
4. What the coding agent will do after the action.
5. How completion will be verified.
6. Whether the action blocks the January 1 golden path.

Escalate as soon as the decision becomes necessary. Do not wait until another day or silently select an alternative.

Where no Owner action is required, continue autonomously.

---

## 3. Delivery priority

The approved business outcome remains:

> CHASE retrieves real client correspondence, finds and verifies the governing evidence, prepares an accurate response, obtains the Owner's exact-payload approval and executes the authorized action.

Do not mistake fixing every review finding for building a larger product.

Prioritize:

1. Eliminate unauthorized access and credential compromise.
2. Make the dispute/evidence/approval business path correct.
3. Make Gmail and durable execution safe.
4. Prove real Box/Pinecone/Gmail integration.
5. Deploy the actual Core and workers.
6. Complete the provider-backed golden scenario and four adversarial cases.
7. Complete only the supporting Stripe and Resend demos already approved.

Do not add CRM, multi-client management features, full Gmail synchronization, new workflow engines, generic security frameworks, analytics, or broad evaluation infrastructure.

## 4. Phase 0 — Establish the baseline and contain risk

Before changing code:

1. Read all applicable `AGENTS*.md` files recursively in CHASE and relevant Miniapp Studio paths.
2. Read the governing prompt, cumulative review and approved implementation amendments.
3. Establish the actual CHASE source identity, Git status and baseline.
4. Verify all five published Miniapp Studio v0.2.12 modules and checksums.
5. Confirm Miniapp Studio and F1 remain untouched.
6. Inspect the complete existing Taskfile and every referenced operational script.

Create a remediation register linking each adversarial finding to:

- Verified source location.
- Corrected implementation location.
- Regression test.
- Taskfile verification target.
- Final evidence status.

Do not deploy the current implementation while P0-01 and P0-02 remain unresolved.

Do not assume existing shared service credentials are safe to reuse. Treat the shared signing secret as compromised for trust-boundary purposes.

## 5. Phase 1 — Fix the two P0 security defects

### P0-01: Owner-bound Google authentication

Only the configured, pre-provisioned Owner/member may obtain a CHASE tenant session.

Implement:

- A real membership lookup against `chase_memberships`.
- An explicit Owner-role authorization check.
- Binding of verified Google identity to the provisioned Owner identity, preferably using Google's stable subject identifier as well as verified email.
- Rejection of every unregistered Google account.
- Browser-bound OAuth state.
- Nonce validation.
- PKCE where supported by the selected OAuth flow.
- Proper OIDC issuer, signature, audience and expiry validation using a trusted verifier.
- Secure session creation, rotation, expiry and revocation.
- Secure cookies and logout behavior.

Never create a session merely because Google's response contains a verified email address.

Seed or provision the Owner membership through the approved Core provisioning process. Do not bypass membership checks for the demo tenant.

Tests must prove:

- The configured Owner can log in.
- An unrelated verified Google account is rejected.
- An email mismatch is rejected.
- An altered, expired or missing state is rejected.
- Nonce mismatch is rejected.
- Wrong issuer/audience is rejected.
- A session cannot be created for an unregistered principal.

### P0-02: Eliminate shared service-token authority

Remove `CHASE_SERVICE_TOKEN_SECRET` as a shared signing credential across Core, Personal Agent and workers.

A compromise of any one Sprite must not allow the attacker to impersonate another worker, the Core or another tenant.

Prefer the smallest secure design consistent with actual platform/framework support:

- Core is the sole issuer of run-scoped and Core-to-worker authorization tokens.
- Keep the signing private key exclusively within Core.
- Use asymmetric signatures where appropriate so agents and workers can verify Core-issued tokens without possessing signing authority.
- Agents and workers must never receive the Core signing private key.
- Use distinct audiences for Personal Agent, Provider Worker, Notification Worker and Inference Worker.
- Bind authorization to issuer, audience, subject/service identity, tenant, permitted operations, run ID where applicable, issued-at time, expiry, unique token ID and key version/ID.
- Use short expiries and explicit replay/claim checks where needed.
- Each worker must enforce its own allowed operation list.
- Tenant and resource ownership must be derived from trusted signed Core context, not arbitrary caller-supplied request fields.
- If a worker genuinely needs to authenticate a callback to Core, use its own unique credential or a verified platform-native service identity. Never reuse a global symmetric key.

Prefer platform-native identity, mTLS or an existing supported credential mechanism if it satisfies the actual boundary. Do not invent a general authentication framework.

**Rotation and revocation:**

- Remove the shared signing secret from agent and worker configurations.
- Revoke or rotate any existing deployed shared credential through the browser-based platform interface.
- Ensure old tokens are rejected after cutover.
- Do not log or export key material.
- Do not print private signing keys during generation or provisioning.

Tests must prove:

- Agent cannot mint a token.
- Notification Worker cannot impersonate Provider Worker.
- Provider Worker cannot impersonate Core.
- Inference Worker cannot impersonate another component.
- A token issued for one audience is rejected by every other audience.
- Unauthorized operation scopes are rejected.
- Cross-tenant, wrong-principal, expired, altered and replayed tokens are rejected.
- Rotation invalidates the old signing identity.

Do not proceed to live deployment until both P0s pass local and relevant live identity checks.

## 6. Phase 2 — Correct Owner identity, Gmail identity and governed API access

### P1-02: Gmail OAuth mailbox must belong to the Owner

Fix the Gmail OAuth callback independently from CHASE login.

- Require an authenticated Owner session.
- Bind OAuth state to that Owner, tenant and browser session.
- Obtain and validate the connected Google mailbox identity.
- Confirm the stable Google account subject and verified mailbox identity correspond to the authorized Owner mailbox.
- Reject a different Google account even if OAuth consent succeeds.
- Prevent an arbitrary mailbox from replacing the tenant's existing connection.
- Record connection replacement, revocation and reauthorization.
- Retain encrypted Core-only refresh-token custody.
- Never expose tokens to the Personal Agent, browser or workers.

Add callback tests for wrong mailbox, wrong subject, missing state, invalid state, expired state, account replacement and revoked connection.

### P1-06: Eliminate ungoverned Owner HTTP operations

Review every `/api/*` and authentication route.

Session presence alone must not authorize a consequential operation.

- Put dashboard reads behind the appropriate registered API v3 Query and explicit tenant/Owner authorization.
- Put Gmail synchronization/retrieval behind a registered API v3 Command or supported governed execution path.
- Ensure run requests, proposal retrieval, approval, reject and escalation enforce the correct Owner/member permissions.
- Register Stripe supporting operations through an appropriate API v3 operation and enforce the required permission.
- Remove direct ungoverned service calls from HTTP handlers for consequential operations.
- All browser actions continue to call Core only.

Do not build a second authorization engine. Reuse Miniapp Studio v0.2.12 contracts and CHASE's app-owned Owner permissions.

Add HTTP-level negative tests. A non-member, wrong tenant, expired session or principal without the required grant must be denied even if the endpoint is invoked directly.

### P2-02: Gmail retrieval must actually feed the correct case context

Fix the disconnected/unwired Gmail reader path.

- Wire the supported Gmail reader into Core and the agent context pipeline.
- Retrieve correspondence through the Owner-authorized mailbox.
- Associate messages with the relevant client/invoice/thread using deterministic trusted context.
- Do not give the agent an arbitrary tenant-wide dump of the mailbox.
- Use bounded retrieval appropriate to the demo.
- Missing/disconnected/expired mailbox access must produce a real blocked state when the case needs correspondence.
- Never silently interpret an empty mailbox as successful retrieval.
- The UI must expose the genuine connection/sync state and allow the Owner to complete any necessary browser authorization.

Do not add full Gmail History API, push notifications or broad mailbox synchronization.

---

## 7. Phase 3 — Make Box and Pinecone evidence trustworthy

P1-03 and P1-04 directly threaten the core Promise Ledger. Treat them as critical business-correctness defects.

### A. Make retrieved evidence untrusted until Core verifies it

Pinecone results, AgentProposal contents and all agent-provided evidence fields are untrusted.

Remove trust in caller-supplied `Verified: true`.

Core must create the final server-issued verified evidence reference only after independently validating the source.

For each evidence candidate:

1. Resolve its document identity through Core's trusted Neon document registry.
2. Confirm the document belongs to the authorized tenant.
3. Confirm its registered Box file ID, exact version ID and expected content hash.
4. Retrieve or verify that exact Box version.
5. Compute/verify the actual content hash.
6. Use deterministic page-preserving extraction tied to that exact document version and hash.
7. Confirm the proposed passage actually occurs in the extracted source text for the claimed page/section.
8. Reject wrong page, section, document, version, hash or passage.
9. Only then create a Core-owned verified evidence reference.

A genuine file/version metadata response is not sufficient to prove that a claimed quotation exists in its content.

Apply the same strict hash comparison to the governing SOW. The current Box SHA256 must equal the registered expected hash before the SOW can be trusted.

### B. Enforce Box tenant roots

- Resolve the tenant's approved Box root folder from trusted Core configuration.
- Never accept an arbitrary root or folder ID from Role 2a or a browser request.
- Provider Worker must enforce that requested files are descendants of the registered tenant root.
- Verify stable folder, file and version identities through actual Box metadata.
- Validate responses and reject malformed or incomplete provider metadata.
- Reject a 2xx download response as proof of valid ownership by itself.
- Validate upload destinations and ensure generated indexes stay inside the authorized case folder.
- Never modify original source documents.

Where a signed Core request carries tenant/root context to Provider Worker, verify the entire context and its audience/operation scope before using it.

### C. Correct Pinecone metadata and isolation

- Derive the Pinecone namespace inside trusted Provider Worker logic from authenticated tenant context.
- Never accept a caller-selected namespace as authoritative.
- Apply tenant metadata filters on retrieval.
- Preserve `tenant`, document ID, Box file/version ID, content hash, deterministic chunk ID, page and section at upsert.
- Return and validate page/section/chunk metadata on every query result.
- Treat malformed JSON, missing metadata and inconsistent tenant data as failures, not empty successful responses.
- Reject a candidate whose document/version/hash metadata does not match Neon and Box.

### D. Required regression tests

Add adversarial tests for:

- Fabricated passage against a genuine Box document.
- Correct passage mapped to the wrong page.
- Modified text with unchanged metadata.
- Wrong content hash.
- Wrong Box version.
- Unknown document ID.
- Cross-tenant document reference.
- Box file outside the tenant root.
- Arbitrary upload folder.
- Pinecone namespace manipulation.
- Missing page/section in the live-format response.
- Malformed Pinecone JSON and partial provider responses.
- Governing SOW hash mismatch.

The tests must exercise the production adapter/request contracts, not only the local map-backed provider fixtures.

---

## 8. Phase 4 — Restore durable API v3 Flow recovery

### P1-05: Complete framework-supported recovery topology

Inspect the published v0.2.12 source and implement the actual supported durable Flow recovery topology.

The current no-op `EnqueueResume` is not acceptable.

Verify and correctly wire:

- `host.EnqueueResumeFor` with the appropriate River client.
- The framework's `execb.NewSweepWorker`.
- `execb.SweepPeriodicJob`.
- The prescribed unfenced operations client and sweep queue.
- Existing FlowWorker and ResumeWorker.
- Required queue registrations and periodic scheduling.
- Correct lifecycle start/shutdown and worker health.

Do not guess constructor signatures or queue behavior. Use the actual published v0.2.12 source.

Tests must prove:

- A parked approval Flow can expire and resume.
- A worker can restart without losing pending work.
- Stuck/running work is detected and safely redriven.
- A failed resume enqueue is reported, not silently ignored.
- A duplicate resume does not duplicate an external action.
- The 24-hour approval lifecycle reaches an actual terminal state.
- Cancellation and shutdown do not corrupt pending work.

Do not introduce another workflow engine or custom scheduler.

---

## 9. Phase 5 — Fix Gmail Effect, approval and UNKNOWN handling

### P1-01: Gmail send must have real mailbox authorization

The local Gmail HTTP double is not proof of live OAuth send.

First use the December 28 Owner decision described below.

**Option A — only after explicit Owner approval**

Implement the explicitly bounded, temporary Core-owned Gmail transport exception while preserving:

- The durable `sdk.Flow`.
- `sdk.TxApprovalAs`.
- Exact-payload approval and revalidation.
- Single-use approval.
- Core-only OAuth token custody.
- Durable action/receipt records.
- No direct send from Role 2a or the browser.
- No raw HTTP in domain/business handlers.
- No approval bypass.

The Gmail adapter/transport must be isolated, replaceable and invoked only by the approved Flow execution path. Document the temporary exception and post-demo migration commitment.

Do not invent a fake `sdk.ReadCapability` credential binding. Verify the actual v0.2.12 source.

**Option B — only after explicit Owner approval**

Implement an honest no-send demo:

- Gmail retrieval works.
- Evidence-backed drafting works.
- Exact-payload approval works.
- The interface explicitly states that sending is unavailable.
- No claim of a live Gmail send.
- No fake send receipt or fabricated Completed state.

Do not silently choose either option.

### P1-08: Persist actual Gmail outcome UNKNOWN

The current synthetic test inserting an UNKNOWN database row is insufficient.

Implement actual failure handling for the durable Flow/Effect path.

- Detect ambiguous/held provider results and classify them honestly.
- Persist the external action as UNKNOWN.
- Persist the corresponding audit event and run event.
- Transition the UI to the specific blocked message: `Gmail send outcome UNKNOWN — do not retry automatically.`
- Disable automatic retry and further approval for that action while its outcome is unresolved.
- Use the supported Gmail reconciliation/read path to determine whether the message was sent.
- If authoritative evidence cannot establish the outcome, keep it UNKNOWN and escalate to the Owner.
- Never blind-resend.

Test the case where Gmail accepts the message but the response is lost before Core persists the receipt. Also test timeout before acceptance, malformed response, process restart, Flow replay and reconciliation failure.

The test must drive the actual production Flow/Effect error path. Do not manufacture an `ActionUnknown` row directly in SQL and call that acceptance.

### P2-01: Harden Flow application and receipts

- Use the approved transaction context and cancellation/deadline propagation; eliminate unnecessary `context.Background()`.
- Check the returned result of `TxApprovalAs`.
- Check every SQL error and every required `RowsAffected`.
- Do not treat a zero-row state transition as successful.
- Use one consistent transaction strategy for approval consumption and business-state updates.
- Record the effect/action/receipt/audit relationship completely.
- Normalize replayed decoded JSON safely while validating all required receipt fields.
- Remove or use dead helpers so there is one clear implementation path.
- Prevent an incomplete receipt from being displayed as success.

Add crash, replay, concurrency and fault-injection tests around approval application, Effect execution and receipt persistence.

---

## 10. Phase 6 — Correct worker behavior and webhooks

Keep each worker's authority restricted to its approved purpose.

### P2-03: Notification Worker

- Accept only the fixed `approval-needed` operation.
- Resolve the recipient from trusted Core/Owner configuration.
- Construct subject and body inside the trusted Notification Worker from an approved template.
- Do not accept arbitrary caller-supplied recipient, subject or body.
- Reject unknown notification types and extra fields.
- Use Core-authorized durable outbox jobs.
- Preserve event-ID deduplication and webhook verification.

The worker must never be usable to send customer collection emails.

### P2-04: Inference Worker

- Establish an explicit closed request and response schema.
- Set bounded prompt size, output size, generation token limit and timeout.
- Reject malformed JSON, unknown fields, missing subject/body and oversized responses.
- Never turn malformed model output into a successful fallback email.
- Return a typed failure to Core.
- Validate model output again in Core before proposal creation.
- Treat all generated content as untrusted and unable to authorize actions or set financial state.

Add malformed, oversized, truncated, injected and invalid-schema response tests.

### P2-05: Stripe — correct the scope before implementation

Do not follow the review's suggestion to bind Stripe Checkout to Acme's freelancer invoice.

The approved Stripe purpose is **CHASE SaaS subscription billing only**. It is not a freelancer payment processor and must never update the Promise Ledger's invoice payment state.

Verify and implement, within the already approved supporting demo scope:

- One configured CHASE SaaS product/price in Stripe test mode.
- Tenant-to-Stripe customer/subscription linkage.
- Server-side entitlement mapping.
- Checkout creation for the CHASE SaaS subscription only.
- Signed webhook verification and event-ID deduplication.
- Verified association of events with a known CHASE customer/subscription.
- Correct subscription entitlement updates, if included in the demo.
- Honest test-mode status and evidence.

A single fixed price is acceptable if that is the approved single-plan demo. Do not invent an invoice-specific pricing model.

Never treat a Stripe subscription event as proof that Acme's invoice is paid. Never use Stripe Connect or freelancer payment collection in this scope.

### P2-06: Webhook tenant/resource mapping

After signature verification:

- Resolve Stripe events through a known persisted customer/subscription/Checkout mapping.
- Resolve Resend events through a known outbound notification/email identifier.
- Verify that the tenant exists and the provider resource belongs to that tenant.
- Reject missing, foreign or inconsistent resource mapping.
- Remove the default demo-tenant fallback for tenantless Resend events.
- Never trust arbitrary webhook metadata as sufficient tenant authorization.
- Add the appropriate tenant/resource foreign keys and uniqueness/deduplication constraints.

Add signed negative tests for missing tenant, unknown customer, unknown subscription, mismatched tenant, unknown notification and duplicate events.

### P2-07: Admission contract

Do not assume that the missing `miniapp.json` is automatically a deployment blocker.

Inspect the exact Go-native v0.2.12 API v3 admission/deployment requirements. Establish:

- Whether this CHASE application type requires `miniapp.json`.
- Whether each non-SDK import requires an admission annotation and allow-list.
- Which checks are enforced by the actual release path.

If required, add the smallest valid manifest, annotations and Taskfile verification target.

If not required, document why it is not applicable. Do not invent a framework workaround or modify Miniapp Studio.

---

## 11. Phase 7 — Complete database isolation and integrity

### P2-08: Full tenant RLS and relational integrity

Inspect every tenant-owned table, relationship and access path.

Implement:

- Forced RLS on every tenant-owned table.
- Correct tenant policies.
- Composite tenant-consistency foreign keys for related tenant-owned records.
- Appropriate unique constraints and indexes.
- Separation between migration-owner permissions and application-runtime DB permissions.
- An application DB role without superuser or `BYPASSRLS`.
- Transaction-local tenant context.
- No pooled-connection tenant-context leakage.

Review every existing table, not just invoices.

Build an exhaustive RLS test matrix exercising all tenant-owned tables using the same privilege class intended for the deployed application role (`NOBYPASSRLS`, not superuser or table owner).

Test cross-tenant create, read, update, delete and foreign-key reference attempts.

Add a safety guard to local database reset/test tasks. They must refuse a non-disposable or production/Neon target.

Do not run destructive tests against hosted Neon.

Only configure the real Neon application role and verify it through the approved browser/platform process. Do not request a database password through CLI or chat.

---

## 12. Phase 8 — Fix remaining low-severity defects

Address these as part of the same focused pass when they do not threaten critical-path delivery:

- **P3-01:** Strict JSON decoding, required non-empty objects, unknown-field rejection where appropriate, and trailing-token rejection.
- **P3-02:** Strict email recipient parsing and CR/LF/control-character rejection before MIME construction.
- **P3-03:** Add missing boundary tests and a real browser-level test for critical approval/authentication UI behavior. Correct inaccurate historical test counts.
- **P3-04:** Replace concurrent `max(seq)+1` event allocation with an atomic sequence/locking approach. Check all escalation status update errors and affected rows.
- **P3-05:** Add explicit CSRF/Origin protection to mutation endpoints, make logout a POST operation, and apply an appropriate CSP without breaking the embedded UI.

Do not build a general web security framework or expand frontend scope.

---

## 13. Phase 9 — Establish the real provider-backed demo

The current local golden path and four-document/six-message fixture are not the January 1 provider-backed demo.

Keep local fixtures explicitly separated from live provider data.

### A. Safe local mode

- Continue using disposable Docker PostgreSQL 18.
- Preserve deterministic local fixtures for domain and API v3 tests.
- Make it impossible for local `SeedDemo` to silently mark synthetic data as live verified evidence.
- Never insert synthetic Gmail rows into Neon or label them as actual Gmail messages.
- Make local and live seed targets distinguishable by name, configuration and evidence.

### B. Browser-authorized live environment

Add idempotent Taskfile workflows for:

- Neon PostgreSQL 18 preflight, migration and health.
- Core and four separate Fly Sprites/Machine provisioning.
- Worker health/readiness.
- Core ↔ Personal Agent dispatch.
- Core ↔ Provider Worker.
- Core ↔ Notification Worker.
- Core ↔ Inference Worker.
- Gmail OAuth/connectivity and bounded retrieval.
- Box file/version verification.
- Pinecone index/namespace/chunk verification.
- Corpus verification and golden-path acceptance.

The Core Machine and the four Sprites remain separate.

The Personal Agent Sprite remains always-on during the demonstration. No sleep/autostop or suspension is allowed during the demo window. Its bounded long-poll reconnect and readiness must be observable.

**Credential setup must use the approved browser/dashboard route.** If the coding agent lacks a connected platform identity or cannot access a configuration UI, produce an Owner Action Required item. Never request a terminal credential.

### C. Live corpus

Prepare the approved provider-backed scenario:

- Approximately 12–18 genuinely delivered Gmail messages.
- 4–6 actual Gmail threads, including relevant correspondence and distractors.
- Real Gmail message IDs, thread IDs, timestamps and message content.
- One pre-provisioned Owner and demo tenant.
- One client and invoice.
- One governing SOW.
- Supporting rate/PO, invoice and delivery-acceptance documents in Box.
- Actual Box file/version IDs and stable content hashes.
- Real Pinecone embedding, upsert and semantic query.
- Exact Box verification of every selected passage/page.

Use controlled sender/receiver accounts. Generate the corpus through a guarded, idempotent preparation process using already authorized mailbox access or browser-based sender accounts.

Before delivering test correspondence externally, present the exact controlled sender and recipient configuration to the Owner for approval. Do not send to an uncontrolled recipient.

The agent must retrieve and process normal Gmail/Box/Pinecone artifacts without receiving expected answers or being told the records are synthetic. The external demonstration must still disclose that the scenario is synthetic.

Never set document/SOW verification to true simply because a seed script ran. Verification must come from the actual provider and content checks.

### D. Four mandatory adversarial cases

Verify these through real application boundaries where possible, and deterministic local integration tests otherwise:

1. Client claims payment, but no authoritative payment evidence exists: invoice remains unpaid.
2. Required evidence is missing or unverifiable: no contractual assertion or send; case is blocked/escalated.
3. Approved message changes: prior approval cannot authorize the changed payload.
4. Cross-tenant access: no correspondence, evidence, proposal, approval, invoice or run data leaks.

The blind evaluation corpus remains post-demo.

---

## 14. Phase 10 — UI and business-path acceptance

Keep the existing one-screen, four-state UI. Do not redesign it.

Verify:

- Ready: genuine tenant, Owner, mailbox and connection state.
- Running: actual ordered Core events, never a scripted sequence.
- Needs approval: actual Gmail thread reference, verified Box source/version/page, exact recipient, subject and body, short canonical digest, prominent exact-payload warning.
- Completed: actual Gmail provider receipt and timestamp.
- Blocked: accurate reason for Gmail authorization, Box verification, Pinecone retrieval, SOW resolution, payload mutation or Gmail UNKNOWN.
- Escalate: required reason, case paused, no send, no approval and no new agent run.
- Browser only interacts with Core.
- Refresh recovers the real persisted state.

The exact-payload digest must be produced and verified by Core, never calculated independently by JavaScript.

Do not display a successful send unless an actual provider result is authoritatively recorded.

---

## 15. Required test and evidence workflow

Use Taskfile targets only for repeatable operational verification.

At minimum, provide and run the appropriate equivalents of:

- Dependency/module verification.
- Format, vet and build.
- Unit tests.
- Race tests.
- Disposable PG18 integration tests.
- Full-table RLS tests under the application role.
- OAuth/session/membership negative tests.
- Service-token cross-boundary attack tests.
- Box/Pinecone live-adapter contract tests.
- Evidence passage/page/hash adversarial tests.
- Flow approval/recovery/expiry/restart tests.
- Gmail authenticated-send or approved no-send tests.
- Gmail UNKNOWN and reconciliation tests.
- Browser authorization/CSRF/XSS tests.
- Worker isolation and webhook tests.
- Golden-path acceptance.
- Four mandatory adversarial cases.
- Live provider preflight and health checks.

Local fakes are useful for deterministic unit tests, but must never count as live provider acceptance.

The tests for every critical finding must reproduce the failure condition first or show an equivalent negative test, then demonstrate the corrected behavior.

Record accurate test counts. Distinguish top-level tests, individual subtests and aggregate assertions rather than repeating an inconsistent historical number.

### Evidence labels

Every important acceptance item is one of:

- `LOCAL PASS`
- `LIVE PASS`
- `BLOCKED`
- `NOT RUN`

For each item, record:

- Actual Taskfile target.
- Exit status.
- Relevant source/test evidence.
- Deployment/service identity if live.
- Provider resource IDs where safe.
- Expected versus actual outcome.
- Any limitation or Owner dependency.

Never print secret values. Never claim live PASS from a local HTTP double.

---

## 16. Owner escalation gates

The coding agent must autonomously complete all work not requiring external authorization, account ownership, a protected credential or a reserved decision.

Present Owner Action Required items in this priority order.

### Owner Gate 1 — Gmail transport decision

**Deadline: December 28, 2026, end of day, Asia/Manila.**

The review confirms that Gmail send has no live credential binding.

Present the existing two options with exact consequences:

**A. Temporary, bounded Core-owned Gmail transport exception.**

Preserve durable Flow + TxApproval authorization and exact-payload approval. Isolate the transport, document the exception, keep Core-only OAuth custody and record a post-demo migration commitment.

**B. Reduced no-send demonstration.**

Gmail retrieval, evidence-backed drafting and exact-payload approval work; no live Gmail send is claimed or shown.

The Owner must explicitly decide. The coding agent must not select an option or silently implement a substitute.

While awaiting the decision, continue all independent remediation. Do not block P0 fixes, evidence verification, Flow recovery, database integrity, workers or corpus preparation.

If no decision is obtained by the deadline, report the Gmail send gate as `BLOCKED`. Do not make a unilateral choice.

### Owner Gate 2 — Owner and mailbox identity

If not already configured and verified, provide browser-only instructions for:

- Confirming the exact authorized Owner Google account.
- Completing Google OAuth/OIDC consent.
- Connecting the Owner's Gmail mailbox.
- Confirming the connected mailbox identity in the CHASE Core UI.

Do not request credentials or token values.

### Owner Gate 3 — Provider and platform authorization

List only the provider configurations that are actually missing after preflight:

- Fly app/Sprite/Machine authorization and deployment configuration.
- Neon PG18 project/application DB role.
- Google OAuth application settings and redirect URIs.
- Box application authorization and approved demo root folder.
- Pinecone index/namespace and model dimensions.
- Stripe test-mode product/price and webhook settings for CHASE subscription billing.
- Resend sender-domain and webhook settings.
- Approved inference/model Connector.

For each, provide exact browser steps and the exact non-secret configuration details required.

Do not ask the Owner to paste API keys, client secrets, database URLs or private keys into chat or CLI.

Use an existing connected platform integration when available. If the task requires a credential path unavailable through browser configuration or an approved connector, mark it `BLOCKED` and escalate.

### Owner Gate 4 — Controlled corpus and live deployment approval

Present:

- Controlled Gmail sender and receiver identities.
- The expected external messages and destinations.
- The Box destination folder.
- Neon and Fly target environment.
- The exact live operations the agent proposes to perform.

Obtain Owner approval before initiating external corpus delivery or an otherwise unauthorized external mutation.

Do not deploy the current insecure implementation. Only the remediated and locally accepted build may enter the live deployment gate.

### Owner Gate 5 — Final send approval

The actual demo send remains governed by the CHASE dashboard's exact-payload approval.

The Owner must see and approve the real recipient, subject, body, evidence reference and digest. No agent instruction or prior plan approval substitutes for that action.

---

## 17. Definition of done

The remediation is not done merely because source code compiles.

### Security and identity

- P0-01 fixed and negative-tested.
- P0-02 fixed and cross-boundary token-forgery tests pass.
- Gmail mailbox identity bound to the Owner.
- HTTP routes enforce the correct authorization.
- Every tenant-owned table has appropriate forced RLS and tenant-consistent relational constraints.
- No component has unnecessary credentials or signing authority.

### Business correctness

- Box passage/page/version/hash is actually verified.
- Pinecone namespace and metadata are tenant-safe.
- Ambiguous SOW/evidence fails closed.
- Email payment claims cannot change financial state.
- Gmail approval remains exact-payload, single-use and Owner-authorized.
- UNKNOWN is durable and visible; no blind resend.
- Escalation reliably pauses the case.

### Framework and recovery

- API v3 operations use supported v0.2.12 contracts.
- Durable Flow expiry, resume and restart recovery are actually wired.
- No-op resume paths and unhandled status transitions are removed.
- Miniapp Studio and F1 remain unchanged.

### Operational and demonstration readiness

- All four Sprites and the Core Machine can be deployed and independently verified.
- Personal Agent long-poll is live and always-on.
- Provider credentials are isolated.
- Actual Gmail correspondence is available.
- Box and Pinecone live evidence is verified.
- The provider-backed corpus meets the approved scope.
- All four adversarial scenarios pass.
- The single Core-served UI reflects actual execution state.
- The selected Gmail A/B path is honestly represented.

A gate requiring Owner intervention may remain `BLOCKED`, but its exact next action must be documented. Never hide it behind an aggregate PASS.

## 18. Execution and reporting cadence

Work in priority order. Do not stop after producing another plan.

At each completed phase:

1. Run the relevant Taskfile verification.
2. Inspect the actual diff.
3. Record findings resolved and outstanding.
4. Update the evidence report.
5. Continue to the next independent phase.

Escalate immediately for:

- A genuine architecture conflict.
- A required Owner decision.
- An unavailable browser-based credential/configuration path.
- An external action requiring authorization.
- A Miniapp Studio public-contract limitation that would require a framework change.
- A live security boundary that cannot be proven safe.

Do not escalate routine implementation choices, ordinary compiler/test failures or missing tests. Resolve those autonomously.

### Final report

Provide:

1. Current source identity and working-tree status.
2. A finding-by-finding remediation matrix using the original CHASE finding IDs.
3. Code changes and tests added for each fixed finding.
4. Fresh local test and PG18 results.
5. Actual live results and all `BLOCKED`/`NOT RUN` items.
6. Owner Action Required items, with browser-only instructions and no secret values.
7. Exact remaining January 1 blockers.
8. Confirmation that Miniapp Studio, F1 and governing planning documents were not modified.

**Final instruction:** Build the safe, real, minimal CHASE demonstration. Fix the vulnerabilities in their source, prove each correction, use Taskfile-first execution, keep every credential out of CLI interactions, and bring the Owner only the decisions, browser authorizations and external actions that genuinely require human authority. Do not turn the adversarial review into another planning cycle.

## **My recommended execution order**

The agent should start with the two P0 fixes and Owner-bound Gmail identity. In parallel, it can fix evidence verification, API authorization and Flow recovery. The Gmail decision is the one time-sensitive Owner decision: it must be brought to you by **December 28**, not silently worked around.

One important correction to keep visible: Stripe is for CHASE subscription billing, not collection of the freelancer's Acme invoice. That boundary must not get lost while fixing the Stripe finding.&#x20;

**The target is not a perfect security platform by January 1. It is a secure, evidence-backed customer-dispute workflow that can actually run on the live providers, with every remaining limitation honestly disclosed.**


## consolidated prompt

I consolidated both approaches. The attached triage is useful for prioritization and keeping the January 1 scope under control; my remediation instructions add the security design, implementation requirements, recovery tests and strict human-intervention boundary.

There are five important adjustments:

1. **Gmail mailbox identity must be fixed under both Option A and B.** Even a retrieval-only demo must prevent an unauthorized mailbox from supplying correspondence to CHASE.
2. **P2-01, P2-02, P2-03 and P2-04 cannot simply be deferred.** They affect the actual approval Flow, correspondence retrieval, notification boundary and agent's ability to produce a trustworthy proposal.
3. **Stripe remains SaaS subscription billing.** Do not bind it to Acme's freelancer invoice or use subscription events to change invoice payment status.
4. **Do not replace one shared HMAC secret with five arbitrary shared secrets.** Prefer Core-issued asymmetric, narrowly scoped tokens, with independent service identities for inbound authentication.
5. **Zero CLI applies to you, without exception.** You will not be asked to run commands or supply a secret in a terminal. Owner actions are browser-based or explicit chat decisions.

The findings and their original evidence are retained; the new instructions distinguish critical demo work from genuinely deferrable hardening.&#x20;

adv_review_prompt5(3).md

adv_review_prompt5(3).md

adv_review_prompt5(3).md

Pasted text(20261227-071710).txt



## **Consolidated commissioning prompt**

# CHASE — Adversarial Remediation, Security Closure and January 1 Delivery

## 1. Mission

You are authorized to continue implementation of CHASE at:

`/home/chaschel/Documents/go/chase`

The independent adversarial review identified confirmed security vulnerabilities, broken integration paths and missing provider-backed demonstration requirements.

Your task is to **fix the underlying problems, prove the fixes and deliver the approved business demonstration**.

Do not turn this into another planning or review-only exercise.

The intended outcome is:

> CHASE retrieves actual client correspondence, discovers and verifies the governing evidence, prepares an accurate response, obtains the Owner's approval of the exact payload, and performs the authorized action through the freelancer's Gmail.

January 1, 2027 is the demonstration deadline.

The Owner is the final authority on architecture, business decisions, external authorization and reserved exceptions. You own implementation, routine technical decisions, testing, diagnostics and operational execution within those boundaries.

## 2. Governing architecture and scope

The cumulative approved CHASE prompt and amendments remain authoritative.

Locked decisions:

- CHASE is a Go-native Miniapp using published Miniapp Studio v0.2.12.
- Do not modify Miniapp Studio or F1.
- Role 2a Personal Agent proposes only.
- Role 2b CHASE Core owns identity, tenant authorization, financial state, approvals and execution.
- Provider Worker holds Box, Pinecone and Stripe integrations.
- Notification Worker holds Resend exclusively.
- Inference Worker holds the configured model integration exclusively.
- These workers are constrained infrastructure, not additional application roles or business authorities.
- Neon PostgreSQL 18 is the authoritative CHASE database.
- Gmail belongs to the freelancer; Resend is CHASE's own notification channel.
- Box is authoritative for business evidence; Pinecone is retrieval/discovery only.
- The January 1 UI remains one Core-served screen with four states.
- The demo remains one pre-provisioned tenant, one Owner, one client, one invoice, one dispute, one governing SOW, one proposal and one approval.

Do not introduce CRM functionality, general Gmail synchronization, multiple clients, broad contract resolution, new orchestration systems, a visual workflow editor or unrelated assurance projects.

### Stripe boundary

Stripe is exclusively for CHASE SaaS subscription billing.

It is not the freelancer's invoice payment processor.

Do not:

- Create Stripe Checkout for Acme's disputed invoice.
- Use Stripe Connect.
- Change Acme's invoice payment state based on CHASE subscription events.
- Treat a Stripe subscription payment as evidence that the freelancer's invoice was paid.

The approved Stripe demonstration is one CHASE SaaS product/price, customer/Checkout, signed webhook, deduplication and entitlement mapping.

## 3. Absolute zero-CLI rule for the Owner

This is a non-negotiable requirement.

**The Owner must never input a credential, secret, password, token, private key, database URL or API key into a CLI or terminal. Not once, anywhere.**

The Owner must not be asked to:

- Run commands or scripts.
- Execute `fly secrets set` or equivalent.
- Type `export` statements containing secrets.
- Paste secrets into command arguments, stdin, heredocs or terminal prompts.
- Create or edit secret-bearing `.env` files.
- Paste credentials into ChatGPT, coding-agent prompts, source code or documentation.
- Inspect secret values in terminal output.

The Owner should not need to operate a CLI for any routine engineering or deployment task.

**Agent responsibilities:**

The coding agent executes routine operations through documented Taskfile tasks within its authorized execution environment. It may use the necessary tooling internally, but must never require the Owner to supply terminal input.

Taskfile tasks may consume credentials already provisioned through protected platform configuration. They must never solicit, echo or expose secret values.

**Approved Owner credential/configuration paths:**

1. Fly dashboard and its protected secret/configuration interface.
2. Google Cloud Console and OAuth consent screens.
3. Box, Pinecone, Stripe, Resend and model-provider dashboards.
4. Existing connected platform integrations or provider Connectors.
5. Approved browser-based setup or authorization flows.

Prefer an existing supported Connector or platform-managed identity over introducing new credential handling.

For every required configuration, produce `docs/owner-setup-checklist.md` containing:

- Setting name.
- Which service requires it.
- Where it originates.
- Which browser dashboard owns it.
- Which component receives it.
- Required scope and access.
- Whether it is a secret or non-secret configuration.
- Rotation/revocation procedure.
- How successful configuration is verified without exposing its value.

Do not put actual secret values in the checklist.

For secret preflight, report only `CONFIGURED`, `MISSING` or `INVALID`, plus the setting name.

A Gmail refresh token is obtained through the Owner's OAuth connection flow and stored encrypted in Core. It is not a manually supplied Fly secret.

If a necessary credential cannot be provisioned through an approved browser, platform identity or supported connected integration, stop that credential-dependent operation and escalate. Never invent a CLI workaround.

## 4. Execution governance

### What you may do autonomously

- Inspect source and repository state.
- Implement approved CHASE changes.
- Add migrations and tests.
- Correct API v3 registration and host wiring.
- Add Taskfile targets.
- Run safe local test and evidence workflows.
- Fix bugs, compilation issues and integration defects.
- Create non-destructive local fixtures.
- Prepare documentation and deployment checklists.
- Diagnose missing configuration.
- Produce accurate readiness and remediation reports.

### What requires Owner authority

- Choosing Gmail Option A or B.
- Authorizing new external provider access or OAuth consent.
- Changing external account/application settings.
- Installing protected secrets through browser interfaces.
- Approving external provisioning or deployment operations.
- Authorizing controlled external test-message delivery.
- Approving actual customer-facing Gmail sending.
- Any material architectural exception or out-of-scope change.

When human intervention is necessary, send a concise `OWNER ACTION REQUIRED` item with the exact reason, browser location, setting or decision, expected result and what you will do afterward.

Do not ask the Owner to debug code, run commands, calculate configuration values or inspect logs.

Do not stop all development merely because an Owner action is pending. Continue independent work.

## 5. Phase 0 — Establish and protect the baseline

Before modifying anything:

1. Read all applicable `AGENTS*.md` files recursively in CHASE and the relevant Miniapp Studio codebase.
2. Read the governing implementation plan, cumulative review and approved amendments.
3. Inspect the complete current source tree, Taskfile, scripts, migrations and executables.
4. Verify the actual current Git branch, HEAD, modified files and untracked files.
5. Preserve the current implementation and Owner-created planning documents. Never run destructive cleanup or reset operations.
6. Verify the published Miniapp Studio v0.2.12 module family and checksums.
7. Inspect Miniapp Studio and F1 to ensure they remain untouched.

The adversarial review reports CHASE HEAD `b2ccdcd6da03974c2534337436ea83e2b397192b` and two untracked planning documents. Treat these as historical observations; establish the actual current state before acting.

Create `docs/remediation-register.md` mapping every original finding ID to:

- Actual source defect.
- Corrective implementation.
- Regression test.
- Verification target.
- Current status.

Do not modify governing plans or silently rewrite the review's conclusions.

## 6. Phase 1 — Contain the P0 security vulnerabilities

These are mandatory before any live deployment.

### P0-01 — Owner-bound Google OIDC authentication

Only the explicitly provisioned Owner/member may obtain a CHASE tenant session.

Implement:

- Membership lookup against `chase_memberships`.
- Explicit Owner-role authorization.
- Stable Google identity binding, including the provider's stable subject identifier.
- Verified email and identity checks against the pre-provisioned Owner record.
- Browser-bound OAuth state.
- Nonce validation.
- PKCE where supported.
- Trusted OIDC issuer, signature, audience and expiry verification.
- Safe session creation, rotation, expiry and revocation.

Reject every verified Google account that is not an authorized tenant member.

Do not create a session based only on `email_verified=true`.

Preserve the distinction between CHASE login and Gmail OAuth.

Required tests:

- Authorized Owner succeeds.
- Unknown Google account receives 403.
- Wrong Google subject is rejected.
- Email mismatch is rejected.
- Missing, expired, altered or replayed OAuth state is rejected.
- Nonce mismatch is rejected.
- Wrong issuer or audience is rejected.
- Unregistered principal cannot obtain a tenant session.

### P0-02 — Remove shared service-token authority

Eliminate the shared `CHASE_SERVICE_TOKEN_SECRET`.

Do not replace it with several shared symmetric secrets that still permit cross-component impersonation.

Prefer the smallest supported asymmetric or platform-native identity design:

**Core-issued tokens:**

- Core exclusively owns the signing private key.
- Personal Agent and workers receive only the public verification material.
- Tokens are bound to issuer, exact audience, service identity, tenant, allowed operations, expiration, unique token ID, and run ID where relevant.
- Role 2a authorization is further restricted to its assigned run and approved Core operations.
- Workers reject requests outside their own operation allowlists.

**Inbound component identity:**

- Agent and each worker authenticate their own calls to Core using independently verifiable platform workload identity, mTLS or distinct component credentials.
- One component must not be capable of authenticating as another.
- A component's identity credential must never authorize it to mint Core-issued authorization tokens.
- Do not distribute any Core signing private key to Sprites.

Use actual Fly capabilities and documented framework contracts. Do not invent an elaborate PKI or generic security service.

Required tests:

- Agent cannot mint Core authorization.
- Inference Worker cannot impersonate Provider Worker.
- Notification Worker cannot impersonate Core.
- Provider Worker cannot impersonate Notification Worker.
- Wrong audience and operation are rejected.
- Expired, replayed, altered, wrong-tenant and wrong-principal requests are rejected.
- Key rotation invalidates old authorization.

Remove the old shared secret from all component configuration and rotate/revoke it through the approved browser-based platform interface.

Do not deploy while these vulnerabilities remain.

## 7. Phase 2 — Gmail mailbox identity and retrieval

### P1-02 — Owner-bound Gmail OAuth

This must be fixed under both Gmail demonstration options.

Retrieval-only Gmail access still requires mailbox integrity. A wrong mailbox could inject arbitrary correspondence into the Owner's financial context.

Implement:

- Owner-only Gmail connection.
- Browser-bound OAuth state tied to tenant, session and Owner.
- Verification of the returned Google account's stable subject and verified mailbox identity.
- Match against the authorized Owner mailbox.
- Reject account mismatch.
- Prevent arbitrary mailbox replacement.
- Record connection version, replacement and revocation.
- Keep encrypted refresh-token custody exclusively in Core.

Required tests include mismatched mailbox, invalid state, wrong subject, account replacement, revoked connection and cross-tenant attempt.

### P2-02 — Wire real Gmail retrieval into case context

The existing review found that `Service.Gmail` is not wired and the agent can proceed with empty or tenant-wide synthetic correspondence.

Fix this before the golden path.

- Wire the actual Core-owned Gmail reader into the approved retrieval path.
- Retrieve relevant correspondence for the target client/invoice.
- Associate messages with trusted case/client/thread references.
- Keep retrieval bounded.
- Do not expose arbitrary tenant-wide mailbox content to Role 2a.
- Require a valid Gmail connection for a correspondence-dependent run.
- Missing, expired, revoked or empty required correspondence must produce a truthful Blocked state, not a successful empty retrieval.
- Make actual Gmail retrieval state visible in the dashboard.

No full Gmail History API, push notification or general inbox synchronization.

## 8. Phase 3 — Evidence correctness and provider security

P1-03 and P1-04 are core business invariants and must be fixed before the evidence-backed demo.

### P1-03 — Independently verify evidence content

Never trust:

- Agent-supplied `Verified: true`.
- Pinecone text alone.
- Caller-supplied page, section or passage.
- Matching metadata without source-content verification.

Core must create a server-owned verified evidence reference only after checking:

1. Document belongs to the correct tenant.
2. Document identity matches the Neon registry.
3. Box file ID and exact version ID match.
4. Actual Box content hash matches the registered expected hash.
5. Page-preserving extraction belongs to that exact file/version/hash.
6. Passage occurs in the claimed source page/section.
7. Document relationship and governing-SOW registration are valid.
8. The source is still the registered current version.

Apply the exact same hash comparison to the governing SOW. A 2xx Box response is not proof that the expected document or content was verified.

Reject fabricated passages, false pages, altered hashes, unknown documents and cross-tenant references.

### P1-04 — Fix live Box/Pinecone adapters

**Box:**

- Derive tenant root folder from trusted Core configuration.
- Never trust caller-supplied root or destination IDs.
- Verify file ancestry under the tenant root using actual stable Box metadata.
- Check file, version, parent folder and content identity before verification.
- Reject malformed or partial provider responses.
- Validate upload destinations.
- Never modify original evidence.

**Pinecone:**

- Derive namespace inside trusted Provider Worker logic.
- Reject arbitrary namespace selection.
- Preserve tenant, document, Box file/version, hash, chunk, page and section metadata.
- Apply tenant metadata filtering.
- Validate all query responses.
- Treat missing page/section, malformed JSON or mismatched metadata as failure.
- Reverify candidates against Neon and Box.

Required adversarial tests:

- Fabricated passage against genuine document.
- Wrong page and section.
- Content/hash mismatch.
- Stale or wrong Box version.
- Unknown document.
- Cross-tenant Box folder.
- Untrusted Pinecone namespace.
- Missing page/section in live result.
- Malformed provider response.
- Governing SOW hash mismatch.

Test production adapters and wire formats, not only local map-backed fixtures.

## 9. Phase 4 — Govern every Owner operation through Core

### P1-06 — Remove session-only consequential HTTP routes

Inspect every dashboard and `/api/*` endpoint.

- Dashboard reads must use the proper API v3 Query and authorized tenant context.
- Gmail retrieval/sync must use an authorized API v3 Command or supported read path.
- Run requests, proposal reads, approval, reject and escalation must enforce Owner authorization.
- Stripe subscription Checkout must be a registered API v3 Command with the correct permission.
- Remove ungoverned direct service calls from HTTP handlers for consequential actions.
- The browser calls Core only.

Do not create a second authorization framework. Use the existing v0.2.12 API v3 host and grants.

Every endpoint must reject non-member, wrong-tenant, expired-session or unauthorized callers, even if called directly rather than through the UI.

## 10. Phase 5 — Durable Flow recovery and approval correctness

### P1-05 — Restore framework-supported recovery

Inspect the actual Miniapp Studio v0.2.12 source and correctly wire:

- `host.EnqueueResumeFor` using the appropriate River client.
- `execb.NewSweepWorker`.
- `execb.SweepPeriodicJob`.
- The prescribed unfenced operations client and queue.
- Existing FlowWorker and ResumeWorker.
- Required queue registration and lifecycle.

Do not invent APIs or queue behavior.

Test:

- Approval expiry and wakeup.
- Worker crash/restart.
- Stuck-workflow redrive.
- Failed enqueue.
- Duplicate resume.
- Recovery without duplicate external execution.

### P2-01 — Harden Flow state application and receipt persistence

This is not post-demo work because it directly concerns the approved send path.

- Use correct execution contexts and cancellation propagation.
- Check `TxApprovalAs` results.
- Check every required SQL error and RowsAffected result.
- Do not silently accept zero-row updates.
- Make approval consumption and relevant business updates consistent.
- Persist the action, effect identity, outcome, receipt and audit relationship correctly.
- Normalize decoded/replayed Effect results and validate all required receipt fields.
- Remove blank or inconsistent effect/action records where the framework contract allows.
- Fail loudly on state inconsistency.

Add concurrency, crash, replay, failed-update and audit tests.

### P1-08 — Persist and surface Gmail UNKNOWN

An actual ambiguous Gmail Effect outcome must become durable UNKNOWN state.

- Detect actual ambiguous/held Effect outcomes.
- Persist `ActionUnknown`.
- Persist audit and run events.
- Show `Gmail send outcome UNKNOWN — do not retry automatically.`
- Prevent blind automatic retry and duplicate sends.
- Reconcile using the authorized Gmail read path where possible.
- If the outcome remains uncertain, keep it UNKNOWN and escalate.

Test the actual production Flow/Effect recovery path where Gmail accepted the message but the response was lost before receipt persistence.

A manually inserted UNKNOWN row does not count as acceptance.

Under no-send Option B, there is no live-send UNKNOWN path; do not fabricate one or claim a successful send.

## 11. Phase 6 — Constrain the supporting workers

These are not generic future hardening items because they are part of the approved runtime and supporting demonstrations.

### P2-03 — Notification Worker

- Permit only the `approval-needed` notification.
- Recipient comes from trusted Core/Owner configuration.
- Subject/body are constructed server-side from the approved fixed template.
- Reject arbitrary caller-provided recipient, subject, body and unknown notification types.
- Require a valid Core-authorized durable notification job.
- Preserve webhook verification and deduplication.
- Never permit customer collection email.

### P2-04 — Inference Worker

- Define a closed input/output schema.
- Bound prompt size, response size, generation tokens and timeouts.
- Reject malformed JSON, missing fields, unknown schema and oversized output.
- Never convert invalid output into a successful fabricated fallback email.
- Validate generated proposal content again inside Core.
- Treat model output as untrusted and unable to set business state or authorization.

### P2-05 — Stripe scope correction

Implement only the approved CHASE SaaS subscription demonstration:

- Single configured product/price.
- Tenant-to-Stripe customer/subscription mapping.
- Test-mode Checkout.
- Persisted Checkout/subscription reference.
- Signed webhook verification.
- Event-ID deduplication.
- Verified customer/subscription-to-tenant mapping.
- Entitlement updates only when supported by authoritative Stripe event data.

Do not bind Checkout to Acme's freelancer invoice. Do not change Promise Ledger payment state through Stripe subscription webhooks.

### P2-06 — Webhook tenant/resource integrity

- Resolve Stripe events through known persisted customer/subscription/Checkout records.
- Resolve Resend events through known outbound notification/email records.
- Reject missing, unknown or inconsistent resource-to-tenant mappings.
- Remove demo-tenant fallback for unidentifiable events.
- Verify tenant existence and resource ownership.
- Add appropriate foreign keys and uniqueness/deduplication constraints.

## 12. Phase 7 — Complete tenant database integrity

### P2-08 — Forced RLS and tenant-consistent relationships

Inspect every tenant-owned table.

Require:

- Forced RLS.
- Correct tenant policies.
- Composite tenant-consistency foreign keys where records reference one another.
- Runtime database role without superuser or `BYPASSRLS`.
- Separation of migration-owner and runtime permissions.
- Transaction-local tenant context.
- No pooled-connection tenant-context leakage.

Build an RLS test matrix across all tenant-owned tables using an application-like `NOBYPASSRLS` role, not only invoices and not only the database owner.

Test cross-tenant select, insert, update, delete and foreign-key reference attempts.

Protect reset/test tasks so they refuse any non-disposable database target.

Do not run destructive tests against Neon.

## 13. Phase 8 — Small remaining fixes

Resolve these where they affect the approved security and demo path:

- **P2-07:** Verify the actual v0.2.12 Go API v3 admission/deployment requirements. Add `miniapp.json`, annotations and allow-lists only where required. Document why if not applicable.
- **P3-01:** Strict JSON decoding; reject empty, trailing and invalid request data.
- **P3-02:** Validate recipient addresses and reject CR/LF/control characters before MIME header construction.
- **P3-03:** Add targeted tests for uncovered critical boundaries. Report actual test counts, not historical estimates.
- **P3-04:** Make event ordering atomic under concurrent writes; check all escalation updates and RowsAffected.
- **P3-05:** Add minimal explicit CSRF/Origin protections for session-authenticated mutations and make logout a POST action. Add CSP appropriate to the existing embedded UI without unnecessary frontend redesign.

Do not build a general-purpose security framework.

## 14. Phase 9 — Live provisioning and provider-backed corpus

### A. Local correctness

Continue to prove the implementation locally using disposable Docker PostgreSQL 18 and deterministic fixtures.

Keep local fixtures explicitly separated from live-provider evidence.

Add a live-mode guard so `SeedDemo` cannot fabricate Gmail rows or mark synthetic Box documents/SOWs as provider-verified.

### B. Browser-authorized live deployment

Create idempotent Taskfile workflows for:

- Neon preflight, migration and health.
- Core Machine provisioning and deployment.
- Four separate Fly Sprites.
- Worker health/readiness.
- Core-to-Agent long-poll and dispatch.
- Core-to-Provider Worker.
- Core-to-Notification Worker.
- Core-to-Inference Worker.
- Gmail connection, retrieval and send/no-send verification.
- Box file/version verification.
- Pinecone index, namespace and metadata verification.
- Corpus verification and end-to-end acceptance.

Never combine the workers. Personal Agent remains always-on for the demonstration with sleep/autostop/suspension disabled.

### C. Provider-backed demo corpus

The January 1 scenario requires:

- Approximately 12–18 genuinely delivered Gmail messages.
- Four to six real Gmail threads with relevant correspondence and distractors.
- Actual Gmail message/thread IDs and timestamps.
- One Owner, tenant, client and invoice.
- One registered governing SOW.
- Supporting rate/PO, invoice and delivery-acceptance documents.
- Actual Box file/version IDs and content hashes.
- Actual Pinecone embedding, upsert and semantic query.
- Page-preserving source verification.

Use controlled sender and recipient accounts. Before external message delivery, present the exact recipients, content and operation to the Owner for authorization.

Do not insert fake Gmail records into Neon.

Keep expected-results data outside the agent's runtime context. Disclose synthetic customer/data status externally, not as an instruction telling the agent what to conclude.

Blind evaluation remains post-demo.

### D. Four mandatory adversarial cases

1. Client claims payment but authoritative payment evidence is absent: invoice remains unpaid.
2. Governing evidence is missing or unverifiable: no unsupported assertion or send; fail closed.
3. Approval payload changes: old approval cannot authorize sending.
4. Cross-tenant access: no correspondence, evidence, invoice, approval, proposal or run data leaks.

## 15. Phase 10 — One-screen UI and demonstration

Keep the current one-screen four-state UI.

**Ready:** truthful Owner, tenant, Gmail connection and invoice status.

**Running:** actual ordered events, not scripted progress.

**Needs approval:** real Gmail correspondence, verified Box evidence and source/page, exact recipient/subject/body, canonical short digest and prominent exact-payload warning.

**Completed/Blocked:** actual provider receipt or specific failure message. No fake successful receipt.

Escalate requires a reason, sets the case to paused, sends nothing, creates no approval and starts no new run.

Refresh must recover actual Core state.

Do not build more pages or redesign the interface.

## 16. Owner decisions and browser actions

### Owner Decision 1 — Gmail A/B

The December 28, 2026, end-of-day Manila deadline remains in force.

Present the two options:

**Option A — Actual Gmail send**

A temporary, narrowly scoped Core-owned Gmail transport adapter, only if the actual v0.2.12 credential path cannot be used. Preserve Flow + TxApproval, exact-payload authorization, Core-owned tokens, durable receipts and no agent/browser send. Document post-demo migration.

**Option B — No real send**

Actual Gmail retrieval, evidence-backed drafting and exact-payload approval. Disable sending and make the no-send limitation explicit. Never display a fake Completed/send receipt.

Do not silently choose either option.

Importantly, P1-02 mailbox identity and the retrieval integration remain required under both options. P1-01 live send credential binding and the actual send-specific portion of P1-08 are conditional on Option A.

While waiting for the decision, continue all independent work.

### Owner browser actions

When required, provide one consolidated browser-only checklist for:

- Google OAuth/OIDC client configuration.
- Owner mailbox consent.
- Fly protected configuration and per-service identity.
- Neon project/application-role configuration.
- Box app authorization and root folder.
- Pinecone index.
- Stripe test-mode subscription product and webhook.
- Resend domain and webhook.
- Model-provider Connector.
- Controlled sender/receiver authorization.

Do not request any of their secrets in chat or CLI.

### External actions

Before provisioning/deploying or delivering test messages, present the exact operation, target environment and effects and obtain explicit Owner approval.

Do not treat a blanket approval as authorization for every unrelated external mutation.

The actual approved customer-facing Gmail message requires the Owner's exact-payload approval in CHASE.

## 17. Definition of done and final reporting

A finding is closed only when:

- Its actual defect has been corrected.
- A regression test exercises the original failure.
- Relevant local evidence is recorded.
- Live verification is completed if required and authorized, otherwise explicitly BLOCKED/NOT RUN.

At completion, produce:

1. Exact current source identity and working-tree state.
2. Remediation matrix keyed by the original review finding IDs.
3. Source changes and regression tests.
4. Fresh build, vet, unit, race and disposable PG18 evidence.
5. Full-table tenant RLS evidence.
6. Live Fly/Neon/provider outcomes.
7. Provider-backed corpus verification.
8. Golden-path and four adversarial results.
9. Owner Action Required items with browser-only steps.
10. Remaining blockers to January 1.
11. Confirmation that Miniapp Studio, F1 and governing plans were not modified.

Use only these evidence labels:

- `LOCAL PASS`
- `LIVE PASS`
- `BLOCKED`
- `NOT RUN`

Never report a mock as a live provider pass. Correct the previous 36-versus-31 test-count discrepancy based on fresh execution.

## 18. Final execution directive

Begin implementation now.

Fix P0-01 and P0-02 before any live deployment. In parallel, carry out the independent local work on evidence verification, Gmail identity/retrieval, API v3 authorization, durable Flow recovery and worker contracts.

Do not wait for Owner action to complete unrelated engineering.

Escalate only:

- Gmail Option A/B decision.
- Browser-based identity, provider or protected-credential authorization.
- External deployment or mutation approval.
- A genuine Miniapp Studio public-contract limitation.
- A new structural blocker.
- A security or correctness defect that cannot safely be resolved within the approved architecture.

Do not waste time on speculative redesign, another review cycle or unnecessary hardening.

**Final objective: a secure, verifiable, deployed CHASE business capability—not a passing mock demonstration. The Owner should make decisions and authorize external actions, never operate a CLI or become the coding agent's technical assistant.**

**My recommendation:** use this consolidated prompt as the new remediation authority. It keeps the proposed priority order, but refuses to defer defects that undermine the actual golden path or the trust boundaries. The only deliberate scope fork is Gmail sending, which remains your decision.