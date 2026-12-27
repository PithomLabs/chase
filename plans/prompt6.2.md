## deepseek

# CHASE — Scoped Adversarial Re-Review Prompt (Post-Plan-6.1 Implementation)

## Mission

Verify the Plan 6.1 implementation claims and assess January 1 demo readiness.

The implementation claims all 10 NEW findings from `plans/adv_review_prompt6.md` are fixed, all previously-partial P0/P1 findings are closed, and all local gates pass (**81 top-level tests, 133 pass events, 0 failures, 0 skips**). Live gates are claimed `BLOCKED / NOT RUN` with only `CONFIGURED / MISSING / INVALID` output from preflight.

**Your job is to independently verify these claims. Do not trust the implementation report, test counts, or `LOCAL PASS` labels without source inspection and independent test execution.**

This is a **review-only** assignment. Do not implement, refactor, modify source, tests, docs, dependencies, Taskfile, or any `plans/` files. Do not modify Miniapp Studio or F1.

## Establish reviewed implementation

Before reviewing source:

1. Identify the new commit(s) since `7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04` (record: full commit SHA, commit message, parent chain). Report if `git log` shows one commit or multiple.
2. Verify branch is `main`, working tree is clean except for owner planning files.
3. Verify Miniapp Studio worktree is still clean at `b7908b1142733347ea29c09eb0617a000a412ba3`; F1 untouched.
4. `go mod verify` — record exit code. Note any new direct/indirect dependencies added.
5. Check that `plans/` files are byte-identical to prior state (no plan modifications).
6. Compute the actual source-tree diff size vs `7d18f19` to gauge scope.

## Verify each NEW finding independently

For each finding below, read the source, verify the fix exists, and **read the test that supposedly proves it** — confirm the test actually exercises the boundary (not just a helper, not just a mock, not a tautology).

### NEW-01 — Browser sign-in (401 vs 403)
- Open `internal/host/api.go`. Verify `/api/dashboard` returns **401** for missing/invalid session AND **403** for authenticated-but-non-member. Verify `sessionOwner` splits the two error classes.
- Open `internal/host/ui/app.js`. Verify the JS handles 401 (renders sign-in link) and 403 (renders permission message) distinctly.
- Read the test. Does it actually issue `GET /api/dashboard` with no cookie and assert `401`, or does it call helper functions?
- **Claim to verify:** "Local headless Chrome browser smoke — PASS (401 sign-in, 403 permission, ready case, unbound-thread UI, HTML escaping)". Does the browser smoke harness actually exist in the repo? Find it. Run it if safe. If it cannot be run, verify the code path it exercises is real.

### NEW-02 — Gmail thread-to-case binding
- Open `internal/store/migrations/000003_*.sql`. Verify `chase_gmail_thread_bindings` table exists with: tenant_id, gmail_thread_id, client_id, invoice_id, binding_state, source, confirmation_actor, confirmation_time, RLS policies, composite tenant FKs.
- Open `internal/host/gmail.go` `SyncGmail`. Verify fetched messages get trusted case identity persisted in the same transaction. What is the actual binding rule? Is it config-driven (trusted sender allowlist) or hardcoded to demo senders?
- Open `internal/app/service.go` `AgentContext`. Verify it now returns case-scoped messages. Verify `FetchGmail` is wired. Verify no `ListGmailMessages` tenant-wide call remains.
- Open `internal/host/api.go` `handleAgentDraft`. Verify it no longer uses `ListGmailMessages`.
- **Read the tests.** Does one test prove that a live-shaped sync result appears in `AgentContext`? Does one test prove distractors are excluded? Does the ambiguous-thread one-time confirmation persist and reuse?
- Verify the binding rule is deterministic and trusted (not agent-supplied). What happens if two clients have messages from the same sender? If the sender list is empty? If a thread contains messages from multiple senders?

### NEW-03 — Server-issued evidence IDs at draft boundary
- Open `internal/host/api.go` `handleAgentDraft` (or its replacement). Verify `AgentDraftInput` accepts only `evidence_ids`, and that caller-supplied `Passage`/`Page`/`Section`/`Verified`/`ContentHash` are rejected or ignored.
- Verify Core resolves each ID through `chase_evidence_refs` with tenant/run/document checks. Verify the entry is run-bound (new schema column).
- Verify Box content re-verification happens before the inference prompt is built.
- **Read the HTTP-level tampering test.** Does it construct a fake passage with valid metadata and prove `/internal/agent/draft` returns a typed error? Or does it call a helper?
- Verify SOW hash mismatch test exists at the proposal boundary.

### NEW-04 — Sync nonce (no permanent dedupe)
- Open `internal/app/app.go`. Verify `GmailSyncOp` no longer has constant `LogicalKey: "gmail-sync"`. Verify the new key incorporates a nonce (`gmail-sync:<nonce>` or similar).
- Open `internal/host/ui/app.js`. Verify the UI generates a fresh nonce per intentional Sync click and sends it.
- Verify Stripe checkout has the same treatment.
- **Read the API-level test.** Does it perform two syncs with new messages between, and prove the second retrieves the new messages? Or does it test the helper in isolation?

### NEW-05 — UNKNOWN/reconcile classification and transition
- Open `internal/providers/gmail.go`. Verify `recordUnknown` is called only on `OutcomeUnknown` classification. Verify 4xx → `not_applied`, not `unknown`. Verify capability validates required response fields (`id` AND `threadId`) before returning success.
- Open `internal/app/flow_tx.go` `recordGmailResultTx`. Verify it allows `unknown → applied` transition **only** when reconcile returns authoritative complete receipt. Verify other transitions still enforced.
- Verify `Reconcile` returns `EffectID`, provider message ID, thread ID.
- **Read the Flow-level tests.** Does one test exercise 4xx → `not_applied`? One test exercise missing-threadId → `unknown`? One test exercise `reconcile → applied`? One test exercise restart mid-reconcile?
- Verify no path can send twice on retry after success.

### NEW-06 — Disconnect owner membership check
- Open `internal/host/auth.go` `handleGmailDisconnect`. Verify it now calls `ownerMembership` or `sessionOwner`.
- **Read the negative test.** Does one test an outsider session and prove rejection? One test a revoked-membership session?

### NEW-07 — JTI replay protection
- Open `internal/security/service_token.go` and any new JTI replay file. Verify:
  - Core-issued tokens (`agent-run`, `provider-worker`, `notification-worker`, `inference-worker`) have JTI consumption on verify.
  - The claim is: "durable Core-backed, operation-scoped JTI replay protection for agent run tokens and worker tokens (survives worker restart)".
  - **Verify the "survives worker restart" claim.** If workers have per-process TTL guards, that does NOT survive restart. If the plan changed to durable table-backed JTI consumption on workers, verify the workers read that table (they were previously claimed to have "no database credentials" — did that change?).
- **Read the replay tests.** Does one test call the same token twice to `/v1/box/verify` and prove the second is rejected? Same for `/v1/pinecone/query`, `/v1/stripe/checkout`, `/internal/agent/context`, `/internal/agent/draft`, `/internal/agent/proposal`?
- **Critical:** Verify the claim "durable Core-backed ... survives worker restart" is actually true for workers. If workers use in-memory `sync.Map` TTL guards, they do NOT survive restart — that contradicts the claim.

### NEW-08 — Key provisioning path (A5 Option 2)
- Verify `CHASE_PROVIDER_PRIVATE_KEY`, `CHASE_NOTIFICATION_PRIVATE_KEY`, `CHASE_INFERENCE_PRIVATE_KEY` are removed from `docs/owner-setup-checklist.md`, `scripts/live-preflight.sh`, and all source.
- Verify worker mains do NOT require private keys. Verify workers accept only Core-issued bearer tokens.
- Verify `cmd/chase-keygen`, `scripts/keys-provision.sh`, `task keys:provision`, `task owner:fly-auth` exist and do what the plan claims.
- **Verify zero-CLI safety:** does `cmd/chase-keygen` ever print a private key to stdout/stderr? Does `keys-provision.sh` ever echo a key value? Does `task owner:fly-auth` require the Owner to type anything in a terminal?
- **Verify Fly auth mechanism:** what happens if `fly auth login` requires a browser the coding agent cannot open? Does the `FLY_API_TOKEN` fallback work? Does the preflight report `CONFIGURED / MISSING / INVALID` only?

### NEW-09 — Zero-CLI docs
- Grep `docs/runbook.md`, `docs/owner-setup-checklist.md`, `docs/owner-action-checklist.md`, `README.md`, `docs/demo-corpus.md` for forbidden patterns: `owner-terminal`, `Owner runs task`, `run the following command`, `paste`, `export CHASE_`, `you must set in your terminal`.
- Verify `scripts/live-preflight.sh` outputs exactly `CONFIGURED` / `MISSING` / `INVALID` with no value disclosure.
- Verify `docs/demo-corpus.md` no longer references a "future live seed task" — matches `docs/demo-corpus-delivery.md` (Owner browser delivery).

### NEW-10 — DB role separation
- Open `internal/host/host.go`. Verify `CHASE_MIGRATION_DATABASE_URL` is a separate config path. Verify migrations use migration owner pool; runtime uses `CHASE_DATABASE_URL` runtime pool.
- Verify startup check refuses to start when runtime role is superuser, `BYPASSRLS`, or table owner.
- **Read the test.** Does one test start Core with a superuser runtime URL and prove refusal? One test with a `BYPASSRLS` URL? One test with an owner URL?
- Verify the test does NOT just call a helper function — it must exercise the actual startup check.

## Verify previously-partial findings are now closed

For each of these, verify the fix claim in the implementation report:

- **P0-02** — P1-05 recovery, P1-03 evidence, P1-04 Box/Pinecone, P2-01 receipt hardening, P2-02 case-scoped Gmail, P2-08 DB integrity.
- **P1-08** — full UNKNOWN/reconcile path.
- **P3-03** — test count reconciliation now accurate.

Read the tests that supposedly close each finding and confirm they exercise the real boundary.

## Test quality audit

The implementation claims:
- `task acceptance` — **81 top-level tests, 133 pass events, 0 failures, 0 skips**
- `task security:test` — **19 pass events**
- `task rls:test` — **27 pass events**
- `task test:race:db` — race clean

**Verify each count independently.** Re-run if the environment allows. Compare against `plans/evidence/` logs.

**For the ten most load-bearing tests**, verify:
1. Does the test exercise the actual boundary or a helper?
2. Does it use the production code path or a mock?
3. Does it assert the failure mode (negative test) or only the happy path?
4. Is the "browser smoke" test actually running a browser, or is it a string-grep of the HTML?

Specifically check:
- `TestOIDCLoginRequiresProvisionedOwnerAndValidState` — does it call `/auth/google/callback` or helper?
- The evidence tampering test — does it hit `/internal/agent/draft` HTTP endpoint or `verifyCandidate`?
- The JTI replay tests — do they hit actual worker HTTP endpoints twice?
- The DB role startup test — does it start the real host or call a check helper?
- The browser smoke — find the harness. Run it. Verify it actually exercises 401/403.

## What to look for as new defects introduced

Focus on the delta since `7d18f19`. Specifically:

1. **Did the JTI replay change introduce a durability claim that doesn't match the implementation?** If workers still use in-memory `sync.Map`, the claim "survives worker restart" is false. Verify.
2. **Did adding `chase_gmail_thread_bindings` create a path where unbound messages silently succeed?** If the case-scoped query returns 0 rows, does `AgentContext` block or return empty success?
3. **Did the evidence ID change create a workflow where the agent cannot find evidence it genuinely needs?** Trace a legitimate search → evidence_ref creation → draft flow end to end.
4. **Did the `ownerMembership` check on disconnect break the owner's own disconnect flow?** Verify owner can still disconnect.
5. **Did the DB role split break the local test suite?** If local tests use one DSN, do they still pass? If not, is the local ergonomic degraded?
6. **Did the 401/403 split break authenticated API clients?** If any existing caller expects 403 on missing session, does the change break it?
7. **Did the nonce-based sync introduce a way for an attacker to force-fetch?** If nonce is caller-controlled, can a malicious caller trigger unlimited syncs?
8. **Did removing worker private keys remove any worker-to-Core auth boundary?** If workers now only verify Core-issued tokens, does the worker→Core direction (if any) still work?
9. **Did the docs rewrite leave any Owner-CLI instruction behind?** Grep carefully. Some phrased as "run X" or "execute Y" may remain.
10. **Did the browser smoke test add a dependency?** Check `go.mod` for test-only deps and confirm they don't affect the runtime build.

## Demo-readiness assessment

For January 1 to be achievable, verify:

1. **Golden path works locally** — read the golden path test, confirm it drives real Flow + TxApproval through local doubles and asserts the approval/send/receipt sequence.
2. **All four adversarial cases pass** — payment claim, missing evidence, payload mutation, cross-tenant. Read each test.
3. **P0 security fixes hold** — OIDC membership, per-component tokens, JTI replay, evidence IDs. Any broken P0 is a demo blocker.
4. **Gmail Option A/B remains Owner-pending** — verify `CHASE_GMAIL_SEND_MODE=disabled` is the default and the choice is documented, not silently made.
5. **Live gates are honestly BLOCKED** — verify `task live:preflight` reports 0 configured / 37 missing / 0 invalid, with no values printed. Verify no live operation was performed.

State clearly:

- **What still blocks January 1** — items that must be resolved for the demo to work.
- **What is Owner-action** — Option A/B decision, browser OAuth consent, dashboard secret setup, corpus delivery, final approval.
- **What is coding-agent-action** — items the coding agent must still fix before live work.
- **What is NOT demo-blocking** — defects that can wait until post-Jan-1.

## Output structure

### A. Executive verdict

Separate verdicts on:

- **Remediation integrity** — of 10 NEW findings, how many verified fixed / partial / not fixed?
- **P0 correctness** — PASS / CONDITIONAL / FAIL
- **Demo readiness for January 1** — READY / CONDITIONAL / NOT READY
- **New defects introduced** — count and severity

### B. Per-finding verification table

| Finding | Claimed fix | Verified? | Notes |
|---|---|---|---|
| NEW-01 | 401/403 split + UI + browser smoke | Verified / Partial / Not Fixed | |
| NEW-02 | Gmail thread-to-case binding | ... | |
| ... | ... | ... | |

### C. New or remaining defects

Same format: ID, severity, confidence, location, attack sequence, minimum remediation.

### D. Test quality audit

For the ten load-bearing tests, verify the boundary is actually exercised. Flag tests that are helper calls or mocks.

### E. Demo readiness gap list

1. **Blocks demo today** — coding agent must fix
2. **Owner action required** — browser/dashboard/decision
3. **Not blocking** — post-Jan-1

### F. Recommended next steps (ordered)

Numbered list of what must happen in the next 24–72 hours.

### G. Review limitations

What could not be verified (live OAuth, live Fly, live Neon, live providers, actual browser DOM if no browser available).

## Strict review-only restrictions

- Do not edit CHASE source, tests, docs, Taskfile, or `plans/`.
- Do not modify Miniapp Studio or F1.
- Do not create commits, branches, or tags.
- Do not add dependencies or change module versions.
- Do not deploy, provision, or mutate live infrastructure.
- Do not send real emails or trigger external business actions.
- Do not expose secrets in the report.
- Do not fix any finding while reviewing it.
- Do not accept `LOCAL PASS` or test counts without independent verification.
- Do not accept `BLOCKED` without confirming the correct Owner-decision/credential gate is what blocks it.

## Final instruction

The implementation claims 81 top-level tests, 133 pass events, 0 failures, all 10 NEW findings fixed, and demo-ready local code. **Your job is to find what it got wrong, what it missed, and what it introduced.**

The most valuable output is the list of:

1. **NEW findings whose fixes are only cosmetic** — the source looks fixed but the boundary still has a gap (e.g., test calls helper, not HTTP; in-memory JTI map claimed as durable; browser smoke is string-grep).
2. **Regressions in previously-passing behavior** — did fixing NEW-01 break existing API clients? Did adding the schema break local tests? Did removing worker private keys break any worker→Core path?
3. **Demo-blocking Owner actions** — what must the Owner do that the coding agent can't? Is that list clear and minimal?
4. **Hidden Option-A complexity** — if the Owner picks Option A tomorrow, how much implementation work remains? Is that work scoped in the plan? Does the implementation honestly state that Option A live send is not yet implemented (only disabled)?

**Be skeptical of the test count. Be skeptical of the browser smoke test. Be skeptical of "survives worker restart". Be skeptical of "all 10 findings fixed" until you've read the tests.**

Be specific in your findings — cite file paths, line ranges, and the exact attack sequence. Do not report vague concerns. If a fix is partial, say exactly what part is missing.


## chatgpt

EXECUTE: CHASE PLAN 6.1 — INDEPENDENT SCOPED ADVERSARIAL CODE REVIEW

ROLE
Act as an independent senior security engineer and adversarial code reviewer. Review the completed CHASE Plan 6.1 implementation.

OBJECTIVE
Determine whether the implementation is correct, secure, regression-free, and ready for the January 1, 2027 demonstration.

This is a READ-ONLY review. Do not implement fixes.

REPOSITORY
/home/chaschel/Documents/go/chase

PREVIOUS BASELINE
7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04

1. REVIEW CONSTRAINTS

- Inspect current HEAD, commit history, working tree, and complete changes since the baseline.
- Read Plan 6.1, the previous adversarial review, implementation verification report, and relevant source, tests, Taskfiles, scripts, and documentation.
- Independently verify all implementation and test claims.
- Do not modify source, tests, Taskfiles, scripts, documentation, configuration, or any plans/ files.
- Do not modify Miniapp Studio or F1.
- Preserve all untracked Owner files.
- Do not perform live deployments, provider mutations, Gmail sends, Stripe checkouts, Resend sends, or corpus delivery.
- Never request, print, or expose credentials, tokens, DSNs, or private keys.

2. REVIEW CATEGORIES — PRIORITIZED

A. GMAIL GOLDEN PATH

Trace the actual production flow:

Google OAuth → Core Gmail retrieval → trusted thread-to-case binding → case-scoped AgentContext → Role 2a → Core draft.

Verify:
- Gmail messages are associated with the correct client, invoice, and thread.
- Distractors and unrelated correspondence never enter agent context.
- Ambiguous threads remain excluded until authorized mapping.
- Owner-confirmed mappings are persisted, audited, and reused.
- Dashboard, draft, and AgentContext use case-scoped retrieval.
- Repeated intentional syncs retrieve new messages while retries remain idempotent.
- The real Gmail reader is wired into AgentContext.

Exercise the actual API command path, not only helper functions. Test two syncs with new messages introduced between them.

B. EVIDENCE INTEGRITY

Verify that the draft endpoint accepts server-issued evidence IDs only.

Core must independently resolve and verify:
- Tenant and run.
- Document and Box file identity.
- Box version and content hash.
- Page, section, and actual passage content.

Test fabricated passages, altered page/section values, stale versions, mismatched hashes, foreign-tenant references, other-run references, and forged Verified:true values.

Confirm invalid evidence never reaches Inference. Confirm proposal submission revalidates evidence and governing SOW hash.

A fabricated contractual statement presented as verified is a critical finding.

C. IDENTITY AND REPLAY PROTECTION

Review Core signing-key ownership, Agent identity, token issuance, audience/operation/tenant restrictions, durable JTI consumption, expiry, retry behavior, and worker authentication.

Test replay against actual protected endpoints, concurrent replay, and replay after Core and worker restarts.

Ensure legitimate multi-step operations, retries, polling, and recovery continue working.

Inspect:
- cmd/chase-keygen
- scripts/keys-provision.sh
- task keys:provision
- task owner:fly-auth

Verify key generation and provisioning are secure, never expose private material, and do not require the Owner to copy credentials or execute commands.

Verify browser-mediated Fly authentication actually works as documented. Do not accept documentation as proof of implementation.

D. DATABASE AND TENANT ISOLATION

Review migration 000003, composite foreign keys, forced RLS, CHASE_MIGRATION_DATABASE_URL, and runtime CHASE_DATABASE_URL.

Verify that the actual Core runtime role is:
- Non-superuser.
- NOBYPASSRLS.
- Not the owner of protected tables.

Check role inheritance, grants, connection-pool behavior, startup enforcement, and separation from migration privileges.

Test privileged-role startup rejection and cross-tenant reads, writes, and references.

Local RLS tests must prove actual runtime-role behavior, not merely create an unrelated restricted test role.

E. AUTHENTICATION AND AUTHORIZATION

Verify:
- 401/403 handling.
- Fresh-browser Google sign-in.
- Owner membership and revoked-session enforcement.
- CSRF/Origin protections.
- Gmail connect/disconnect authorization.
- Thread binding and approval authorization.

Test a fresh browser session, authenticated non-member, and revoked Owner session.

F. GMAIL SEND SAFETY AND DURABLE RECOVERY

Do not enable or perform live sending.

Review:
- Definite provider failures.
- UNKNOWN classification.
- Missing Gmail thread IDs.
- Authoritative reconciliation.
- unknown → applied transitions.
- Effect IDs and complete receipts.
- Audit records.
- Single-use approvals.
- Payload mutation.
- Duplicate prevention.

Exercise actual Flow/Effect persistence and recovery across restart, including periodic sweeps, stuck-workflow redrive, failed enqueue, and mid-reconciliation restart.

G. USER EXPERIENCE

Assess the real browser application against:

MAXIMAL ENGINE, MINIMAL INTERFACE.

Determine whether a non-technical freelancer or judge can complete the intended journey:
- Sign-in.
- Mailbox connection.
- Sync.
- Client/invoice identification.
- Ambiguous-thread confirmation.
- Correspondence review.
- Evidence review.
- Recommendation.
- Exact proposed message.
- Approval.
- Recovery.

Check first-run, loading, empty, blocked, error, and reconnect states; responsive layout, accessibility, HTML escaping, and refresh behavior.

Use normal business language. Do not expose Sprites, API v3, JTI, RLS, or worker topology.

Verify browser tests exercise actual interactions, not merely static HTML.

H. ZERO-CLI OPERATIONAL DISCIPLINE

Inspect all Owner-facing documentation and provisioning workflows.

The Owner must never be told to execute commands or paste credentials, private keys, tokens, passwords, or DSNs into terminals, chat, or files.

Taskfile operations belong to the coding agent.

Verify preflight reports only CONFIGURED, MISSING, or INVALID, without disclosing secret values or equating mere configuration presence with valid provider connectivity.

I. SUPPORTING INTEGRATIONS

Review Box, Pinecone, Stripe, Resend, and Inference Worker boundaries.

Stripe must remain CHASE SaaS billing and never alter Acme's invoice payment state.

Resend must remain restricted to approval notifications.

Provider results must preserve tenant and evidence integrity.

3. INDEPENDENTLY VERIFY LOCAL TEST CLAIMS

Verify actual execution and logs for:

- task deps:verify fmt vet build
- task test
- task test:race
- task acceptance
- task test:race:db
- task security:test
- task rls:test
- task corpus:verify
- task admission:check
- Headless Chrome browser smoke

The implementation report claims:
- 81 top-level acceptance tests.
- 133 pass events.
- Zero failures.
- Zero skips.
- Security tests: 19 pass events.
- RLS tests: 27 pass events.

Independently reconcile these results.

Confirm PostgreSQL 18 use, actual test execution, skip behavior, and whether tests exercise HTTP, API v3, worker, database, Flow, and browser boundaries.

Do not treat mocks or helper tests as proof of live provider behavior.

4. RECHECK PREVIOUS ADVERSARIAL FINDINGS

Verify closure of all original findings from adv_review_prompt6(1).md:
- P0-01 through P3-05.
- NEW-01 through NEW-10.

Identify regressions and genuinely new vulnerabilities introduced by Plan 6.1.

Do not claim a finding is fixed merely because code exists. Verify the relevant behavior.

5. MANDATORY ADVERSARIAL SCENARIOS

Assess these scenarios:

1. A payment claim does not change payment_state=unpaid.
2. Missing or fabricated evidence fails closed.
3. Changed approval payload invalidates prior approval.
4. Cross-tenant access reveals nothing.
5. Gmail distractors and unbound threads remain excluded.
6. Sync retries converge, but a new intentional sync retrieves new messages.
7. Token replay cannot repeat protected operations.
8. Pending approvals and workflows recover after restart.
9. Ambiguous sends are never blindly retried.
10. A fresh unauthenticated Owner can reach Google sign-in without terminal work.

Use local fixtures and doubles only. Mark untested live scenarios BLOCKED or NOT RUN.

6. FINDING CLASSIFICATION

For every finding provide:

- Finding ID.
- Severity: P0, P1, P2, or P3.
- Confidence: CONFIRMED, HIGH, or POTENTIAL.
- Exact source file and line locations.
- Violated invariant.
- Concrete failure or exploit sequence.
- Reproduction steps and evidence.
- Why existing tests missed it.
- Minimal remediation.
- Impact on January 1 demo readiness.
- Responsible party: coding agent or Owner.

Use these implementation statuses:

VERIFIED FIXED LOCALLY
PARTIAL
FAIL
BLOCKED
NOT RUN
NOT APPLICABLE

Never claim LIVE PASS without actual live verification.

7. REQUIRED FINAL REPORT

A. EXECUTIVE VERDICT

Choose:
- READY FOR LIVE REHEARSAL
- CONDITIONALLY READY
- NOT READY

Give separate assessments for:
- Remediation integrity.
- P0 security.
- Tenant isolation.
- Gmail retrieval and case association.
- Evidence integrity.
- Durable identity and replay protection.
- Approval and effect safety.
- Browser/Owner usability.
- Local verification.
- Live demo readiness.

B. IMPLEMENTATION INTEGRITY

Report actual baseline, current HEAD, commits reviewed, changed files, and whether Miniapp Studio, F1, and plans/ remained untouched.

C. ORIGINAL FINDING CLOSURE

Update all original P0-01 through P3-05 findings and NEW-01 through NEW-10, with evidence and remaining gaps.

D. NEW FINDINGS

List confirmed and potential regressions introduced by Plan 6.1. Prioritize actual demo blockers over theoretical improvements.

E. CATEGORY ASSESSMENT

Report findings for Gmail, evidence, identity, database, authorization, effects, recovery, UX, zero-CLI, and supporting providers.

F. DEMO-READINESS MATRIX

For every gate report:
- Status.
- Evidence.
- Remaining work.
- Responsible party.

Cover:
- Owner browser sign-in.
- Gmail authorization and retrieval.
- Case binding and corpus.
- Evidence verification.
- Role 2a/Core trust boundary.
- Token replay protection.
- Neon runtime-role separation.
- Box/Pinecone.
- Inference Worker.
- Approval/effect/reconciliation.
- Durable recovery.
- Browser usability.
- Four adversarial scenarios.
- Gmail Option A/B.
- Final rehearsal.

Use LOCAL PASS, LIVE PASS, BLOCKED, NOT RUN, or FAIL.

G. OWNER INTERVENTION

List only genuinely necessary Owner decisions and browser actions in execution order.

Confirm whether the Owner can complete everything without terminal commands or manual credential copying.

Identify opportunities to reduce recurring human intervention.

H. SHORTEST PATH TO JANUARY 1

Separate remaining work into:
1. Coding-agent implementation.
2. Owner decisions and browser authorization.
3. Live verification.
4. Final rehearsal.

I. DIRECT QUESTIONS

Answer explicitly:

1. Can the Owner use CHASE from a fresh browser with zero CLI?
2. Does real Gmail retrieval and repeated sync work correctly?
3. Can the agent draft using only server-verified evidence?
4. Is production tenant isolation actually enforced?
5. Does replay protection survive restarts?
6. Do approval and recovery workflows survive restarts?
7. Is the interface suitable for judges and actual freelancers?
8. What concretely prevents the live demonstration from running today?

8. FINAL INSTRUCTION

Review the code as an adversary, not as the implementation author.

Establish what actually works, expose what does not, and deliver an evidence-backed verdict.

Do not implement fixes, modify files, broaden the architecture, or perform live external operations.

The objective is to establish whether the completed Plan 6.1 implementation delivers a secure, trustworthy, genuinely usable CHASE demonstration.