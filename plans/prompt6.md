## deepseek

# CHASE — Scoped Adversarial Re-Review Prompt (Post-Remediation)

## Mission

Review the remediation commit `7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04` on `/home/chaschel/Documents/go/chase` (branch `main`, parent `b2ccdcd6da03974c2534337436ea83e2b397192b`).

The prior review (`plans/adv_review_prompt5.md`) found 23 confirmed issues: Security **FAIL**, API v3 compliance **CONDITIONAL**, Jan 1 readiness **NOT READY**.

The remediation claims all P0/P1/P2/P3 findings addressed, all shared remediation complete, live Gmail send fail-closed pending the Owner's Option A/B decision, and all four adversarial cases + the golden path passing on local PostgreSQL 18.

**Your job is to verify these claims and assess January 1 demo readiness.**

This is a **review-only** assignment. Do not implement, refactor, modify source, change dependencies, create commits, modify Miniapp Studio, or modify F1.

## Why this re-review is scoped (not a fresh full audit)

The prior review established the baseline. This review checks:

1. Whether each of the 23 confirmed findings is **actually fixed** in the new commit.
2. Whether the fixes **introduce new defects** — especially in the security-critical paths (OIDC, per-component tokens, evidence verification, approval/send).
3. Whether the **January 1 demo is achievable** given what exists and what remains Owner-blocked.
4. Whether any P0/P1 defect remains that would need to be fixed before the demo can proceed.

Do **not** re-review unchanged code paths that passed the prior review unless a remediation change touched them. Do **not** propose new features or scope expansion.

## Required inputs

Read in full:

1. `plans/adv_review_prompt5.md` — the 23 findings to verify against.
2. `plans/review_prompt5.md` — the remediation authority (Owner decisions applied).
3. `plans/plan5_prompt5.md` — the implementation plan the remediation followed.
4. `docs/remediation-register.md` — the finding-by-finding matrix produced by the implementation agent.
5. `docs/admission-decision.md`, `docs/architecture.md`, `docs/owner-setup-checklist.md`, `docs/demo-corpus-delivery.md`, `docs/demo-corpus.md`.
6. `docs/instruction-discovery.md`.
7. The actual source tree at commit `7d18f19` (not the parent).
8. `git diff b2ccdcd..7d18f19 --stat` and per-file diffs of the security-critical paths.

## Establish reviewed implementation

Before reviewing:

1. Verify `git log --oneline b2ccdcd..7d18f19` shows exactly one remediation commit.
2. Verify `git status` is clean except for the six untouched owner planning files in `plans/`.
3. Verify Miniapp Studio worktree at `b7908b1142733347ea29c09eb0617a000a412ba3` is unchanged.
4. Verify F1 was not modified.
5. Verify `go mod verify` and `go.sum` unchanged for any framework module — no replace directives.
6. Record the exact test command outputs (with SHA and exit codes) for the claims the agent made in the remediation register.

Do not trust the remediation register's `LOCAL PASS` labels without inspecting what the test actually asserts.

## Review methodology — targeted by finding

For each finding, verify the fix in this order:

### Critical security path verification (P0 — must be perfect)

**CHASE-P0-01 — Owner-bound OIDC**
- Open `internal/host/auth.go`. Verify:
  - Real OIDC verification via `go-oidc/v3` (issuer, JWKS, signature, `iss`, `aud`, `exp`, `nonce`) — not a tokeninfo-only check.
  - PKCE S256 present.
  - Nonce checked against stored value.
  - OAuth state stored server-side (DB) and browser-bound (cookie) — one-time, expiry-bounded.
  - Callback queries `chase_memberships` for the verified email + subject; unknown accounts 403.
  - No path creates a session without the membership check.
- Read `internal/host/auth_test.go` — do the negative tests actually exercise the boundary, or do they call helpers directly and assert nothing meaningful?

**CHASE-P0-02 — Per-component asymmetric credentials**
- Open `internal/security/service_token.go`, `internal/security/core_token.go`, `internal/security/component_auth.go`.
- Verify:
  - No `CHASE_SERVICE_TOKEN_SECRET` remains anywhere (`grep -rn CHASE_SERVICE_TOKEN_SECRET` returns nothing).
  - Ed25519 keys — private in Core only, public in verifiers. Confirm the agent binary does not contain `CHASE_CORE_SIGNING_KEY`.
  - Claims include `iss/aud/sub/tenant/ops/run_id/iat/exp/jti/kid`.
  - Each worker's operation allowlist is enforced server-side, not client-side.
  - Component identity keys are distinct — an agent's key cannot be accepted as a Provider Worker key. Verify by reading the verification code paths, not by trusting a test name.
  - Nonce/replay protection exists for component calls to Core.
- Read the negative tests. Do they prove cross-component impersonation actually fails, or do they instantiate mismatched keys and assert failure trivially?

### Demo-blocking correctness (P1 — must be right for the demo)

**CHASE-P1-02 — Gmail mailbox identity**
- Verify Gmail OAuth callback compares returned Google `sub` + verified email against the Owner membership, not just the session principal. One mailbox per tenant, connection version, revocation via `POST /gmail/disconnect`.

**CHASE-P1-03 — Evidence verification**
- Open `internal/app/service.go` around `SearchEvidence` and `SubmitProposal`.
- Verify: `chase_documents` row resolved by `document_id`, tenant ownership checked, exact Box file/version/hash required, non-empty hash required, page-preserving extraction verified, passage must appear in claimed page text, server-issued `chase_evidence_refs` row is the only path to a proposal.
- Verify SOW Box SHA256 == registered hash check exists.
- Verify the agent's `Verified:true` is never trusted — the passage must be re-derived from Box content.
- Read the tampering tests: is there one that constructs a fake passage in a Pinecone candidate and asserts Core rejects it?

**CHASE-P1-04 — Live Box/Pinecone invariants**
- Verify Box verify request carries the tenant root, checks parent chain, rejects files outside root.
- Verify Pinecone namespace is derived server-side from the authenticated tenant (not from request body), and upsert/query preserve page/section/chunk metadata.
- Verify malformed JSON in provider responses is an error, not an empty success.

**CHASE-P1-06 — Governed Owner operations**
- Verify dashboard reads, Gmail sync, Stripe checkout go through API v3 Query/Command registrations (`sdk.Query` / `sdk.Command`), not direct service calls.
- Verify grants check on every Owner route.
- Verify Stripe never touches `chase_invoices.payment_state` or `collection_state`.

**CHASE-P1-05 — Flow recovery**
- Verify `host.EnqueueResumeFor` wired (not no-op).
- Verify `execb.NewSweepWorker`, `execb.SweepPeriodicJob`, unfenced ops client registered.
- Read the recovery tests — do they actually force expiry wakeup and restart recovery?

**CHASE-P1-08 — UNKNOWN outcome**
- Verify the actual ambiguous Effect path persists `chase_external_actions.status='unknown'` and sets `gmail_outcome_unknown` UI state — not by manual DB insert.
- Verify the send-specific part is correctly gated by `CHASE_GMAIL_SEND_MODE` (Option A/B pending).

**CHASE-P1-07 — Corpus guard**
- Verify `SeedDemo` refuses non-local DB mode (`CHASE_DB_MODE != local` fails).
- Verify `docs/demo-corpus-delivery.md` has 14 messages / 5 threads (the requirement is 12–18 / 4–6).
- Verify the live corpus is NOT fabricated in Neon — the Owner sends via Gmail UI.

### Medium correctness and safety (P2 — verify but not demo-blocking unless they gate the demo)

Quick-verify each: P2-01 (`ApplyApprovalForWriter` semantics + RowsAffected), P2-02 (case-scoped Gmail, connected-mailbox required), P2-03 (notification template enforcement), P2-04 (inference strict schema), P2-05 (Stripe SaaS scope), P2-06 (webhook mapping, no demo-tenant fallback), P2-07 (admission decision — verify the reasoning in `docs/admission-decision.md` matches actual `admit.Check`/`deploy.Bundle` code, no speculation), P2-08 (composite FKs + full 22-table RLS matrix).

### Low correctness (P3 — verify but only flag if a P3 fix is broken or introduces a new defect)

P3-01 (strict JSON), P3-02 (To: header sanitization), P3-03 (test coverage — verify the 31/36 discrepancy is now stated accurately), P3-04 (atomic run-event seq + escalation error checks), P3-05 (CSRF + POST logout + strict CSP).

## Test quality audit — critical

For every `LOCAL PASS` in the remediation register, verify the test actually exercises the boundary. Specifically:

- Does the OIDC test call `/auth/google/callback` with a mocked provider response, or does it just call `verifyGoogleIDToken` with a synthetic token?
- Does the token forgery test try to actually mint a Provider Worker token from an agent key, or does it just call `Verify` with a wrong audience?
- Does the evidence tampering test construct a fake Pinecone candidate with a fabricated passage, or does it just assert `ValidateEvidence` on a bad metadata row?
- Does the UNKNOWN test drive the real Flow/Effect path, or does it insert an `ActionUnknown` row directly?
- Does the RLS matrix test actually use a `NOBYPASSRLS` role across all tenant tables?

**If a `LOCAL PASS` is really just a unit test that assumes what it's testing, downgrade it to "test name observed, boundary not independently verified."**

## Demo-readiness assessment — the primary output

For January 1 to be achievable, these must be true by end of day:

1. **The golden path works locally** — Gmail dispute email → Core context read → Pinecone search → Box verify → clause extract → proposal → approval → Gmail send (or, under Option B, the send step is honestly gated). Verify by reading the actual golden path test and confirming it drives real Flow + TxApproval through local doubles (and check what the doubles actually assert).
2. **All four adversarial cases pass locally** — payment claim, missing evidence, payload mutation, cross-tenant. Verify each test exists and does what it claims.
3. **P0 security fixes verified** — a broken OIDC or broken token boundary means the demo *cannot* run safely; a failed P0 is a hard demo blocker even if the golden path passes.
4. **Gmail Option A/B is still Owner-pending** — verify the plan correctly keeps live send disabled and the choice is documented, not silently made.
5. **Live gates are honestly BLOCKED** — verify `task live:preflight` reports missing names only (no values), and no live operation was performed.

Then state clearly:

- **What still blocks January 1** — list only items that must be resolved for the demo to work.
- **What is Owner-action** — list items only the Owner can complete (Option A/B decision, browser OAuth consent, dashboard secret configuration, corpus delivery).
- **What is coding-agent-action** — list items the coding agent must still fix.
- **What is NOT demo-blocking** — list defects that can wait until post-Jan-1.

## What to look for as "new defects introduced by the remediation"

The remediation touched ~25 files across auth, tokens, evidence, Flow, workers, webhooks, and UI. Focus on:

- **New auth paths that bypass the old checks.** Did adding `chase_memberships.google_sub` create a second auth path? Is the old tokeninfo check still callable somewhere?
- **New worker contract paths that trust caller-provided tenant.** With asymmetric tokens, is tenant still derived from the token, or did a new path allow body-supplied tenant?
- **Evidence verification ordering.** Is the SOW hash check applied consistently, or does one code path still accept `Verified:true`?
- **Flow transaction semantics.** Did refactoring into `flow_tx.go` introduce a state where action can be recorded before effect or after, without the atomicity the prior review required?
- **Stripe scope.** Verify no code path now updates `chase_invoices.payment_state` from a Stripe webhook — even a stray `UPDATE` from an old test fixture.
- **UI CSP.** Verify strict CSP (`script-src 'self'`) is actually served and doesn't silently allow inline scripts from residual code.
- **Admission decision.** Verify `docs/admission-decision.md` conclusion (no `miniapp.json` required for current standalone host path) matches actual `admit.Check`/`admit.Verify`/`deploy.Bundle` behavior in v0.2.12 — not speculative reasoning.

## What NOT to re-review

- Working code paths that passed the prior review and were not touched by remediation.
- The local fixture content (unchanged).
- The corpus delivery packet (it is a document, not code).
- Miniapp Studio internals (unchanged; do not re-review).
- Anything P3-adjacent that is merely "cosmetic" — flag once, don't chase.

## Output structure

### A. Executive verdict

Separate verdicts on:

- **Remediation completeness** — of 23 findings, how many verified fixed? How many partially? How many still open?
- **P0 correctness** — PASS / CONDITIONAL / FAIL
- **Demo readiness for January 1** — READY / CONDITIONAL / NOT READY
- **New defects introduced** — count and severity

### B. Per-finding verification table

| Finding | Claimed fix | Verified? | Notes |
|---|---|---|---|
| P0-01 | Owner-bound OIDC | Verified / Partial / Not Fixed | |
| P0-02 | Per-component Ed25519 | ... | |
| ... | ... | ... | |

**Verified** means: source inspected, test actually exercises the boundary, no counterexample found.
**Partial** means: fix present but boundary not fully covered.
**Not Fixed** means: source shows the defect still reachable.

### C. New defects introduced

Same finding format as prior review: ID, severity, confidence, location, attack sequence, minimum remediation.

### D. Demo readiness gap list

Three sections:

1. **Blocks demo today** — must be fixed by coding agent before any live operation
2. **Owner action required** — cannot be fixed by coding agent (browser/dashboard/OAuth/decision)
3. **Not blocking** — post-January-1 work

### E. Test quality audit

For the ten most load-bearing `LOCAL PASS` claims, verify the test actually does what it claims.

### F. Recommended next steps (ordered)

Numbered list of what must happen in the next 24–72 hours to reach January 1:

1. Coding-agent fixes required (specific)
2. Owner actions required (specific)
3. Verification the coding agent must run after the fixes

### G. Review limitations

What could not be verified (live OAuth, live Fly, live Neon, live provider calls, actual browser DOM).

## Strict review-only restrictions

- Do not edit CHASE source, tests, plans, documentation, or Taskfile.
- Do not modify Miniapp Studio or F1.
- Do not create branches, commits, or tags.
- Do not add dependencies or change module versions.
- Do not deploy, provision, or mutate live infrastructure.
- Do not send real emails or trigger external business actions.
- Do not expose secrets in the report.
- Do not fix any finding while reviewing it.
- Do not accept `LOCAL PASS` in the remediation register as proof — verify the test actually exercises the boundary.
- Do not accept `BLOCKED` without confirming the correct Owner-decision/credential gate is what blocks it (not a code defect mislabeled).

## Final instruction

Be skeptical of the remediation register's `LOCAL PASS` labels. A passing test suite proves the code compiles and doesn't obviously crash — it does not prove the security boundary is enforced. **Your most valuable output is the list of what a judge or an attacker could do to this code on January 1 that would embarrass CHASE, and whether the remediation actually prevented it.**

The Owner has already allocated the browser actions and the credential setup — that is not what this review questions. The review asks: **given the code as it exists at `7d18f19`, is January 1 achievable, and what is the smallest set of changes that closes the gap?**


## chatgpt

## **Current assessment from the remediation files**

The remediation appears substantially complete at the **local implementation and testing level**.

The committed remediation is `7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04`. The latest reported PostgreSQL 18 run has 57 top-level tests and 100 passing events, including subtests, with no failures or skips. The report covers the original P0–P3 findings, and Miniapp Studio and F1 are reported unchanged.&#x20;

prompt5_imp.md

README(20261227-102455).md



However, **CHASE is not yet demonstrated to be live-ready**. The actual Fly/Neon deployment, Gmail OAuth, Box, Pinecone, Stripe, Resend, model calls and Owner-delivered corpus remain blocked or unverified. There is also no real browser end-to-end test yet.&#x20;

README(20261227-102455).md



I spotted one documentation inconsistency worth explicitly testing: `docs/runbook.md` is still titled "local and owner-terminal" and instructs the reader to run `task live:preflight`. This conflicts with your absolute zero-CLI rule. The Owner checklist is browser-only, but all operational documentation needs to agree.&#x20;

runbook(1).md

owner-setup-checklist.md



## **Scoped adversarial review prompt**

This is deliberately a review of the remediation *delta*, not another full review of the original greenfield implementation. It should answer: what is genuinely fixed, what remains broken, what needs your intervention, and how close the deployed demonstration is.

# CHASE — Scoped Adversarial Remediation Review and Demo Readiness Assessment

## Mission

Perform an independent, scoped adversarial code review of the CHASE remediation committed after the original adversarial review.

Repository:

`/home/chaschel/Documents/go/chase`

Reported baseline commit:

`b2ccdcd6da03974c2534337436ea83e2b397192b`

Reported remediation commit:

`7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04`

Your objective is to establish:

1. Whether the original P0/P1/P2/P3 findings were actually fixed.
2. Whether the remediation introduced new defects or security regressions.
3. Whether the application is locally ready for the golden-path demonstration.
4. What remains before the application can run credibly on real Fly, Neon, Gmail, Box and Pinecone infrastructure.
5. Which remaining tasks the coding agent can complete autonomously.
6. Which exact interventions require the Owner.
7. Whether January 1 delivery is achievable under the remaining scope.

This is an independent verification assignment, not an implementation assignment.

**Do not modify files, fix issues, refactor code, change dependencies, create commits, deploy services, provision resources or trigger external actions.**

The output must be a decision-quality readiness assessment, not another generic security report.

## 1. Governing authority

Read the current implementation and these documents:

- `docs/remediation-register.md`
- `docs/architecture.md`
- `docs/admission-decision.md`
- `docs/demo-corpus.md`
- `docs/demo-corpus-delivery.md`
- `docs/owner-setup-checklist.md`
- `docs/runbook.md`
- `README.md`
- Existing evidence reports and acceptance logs.
- `plans/adv_review_prompt5.md`
- `plans/review_prompt5.md`
- Applicable `AGENTS*.md` instructions recursively.

The cumulative Owner-approved remediation plan remains authoritative.

Locked requirements:

- Miniapp Studio v0.2.12, unchanged.
- F1, unchanged.
- Role 2a proposes only; Role 2b is authoritative.
- API v3 Flow + TxApproval for approval.
- Neon PostgreSQL 18 is authoritative.
- Four separate Sprites and one Core Machine.
- Core-only Gmail token custody.
- Constrained Provider, Notification and Inference Workers.
- One client, invoice and dispute golden scenario.
- One Core-served dashboard, four states.
- Provider-backed evidence and genuine Gmail correspondence.
- Stripe is CHASE SaaS subscription billing only.
- Blind evaluation corpus is post-January 1.

The Owner's zero-CLI rule is absolute.

## 2. Establish the exact remediation being reviewed

Before testing:

1. Establish the actual current CHASE branch, HEAD and working-tree status.
2. Confirm whether the reported remediation commit is present.
3. Inspect the diff from the original baseline to the remediation commit.
4. Identify any subsequent modifications or new owner files.
5. Preserve all Owner-created files and untracked planning documents.
6. Verify the published Miniapp Studio v0.2.12 dependencies and checksums.
7. Confirm Miniapp Studio and F1 remain unchanged.

Do not assume that the report's commit hash still describes the current tree.

Review the actual source changes, not just `docs/remediation-register.md`.

Record the exact reviewed commit or, if the source is dirty, identify that limitation.

## 3. Scope: review the remediation delta

Revisit every original finding by ID, but concentrate testing on the new implementation and whether it genuinely closes the original vulnerability.

Use this classification:

- `FIXED`
- `PARTIALLY FIXED`
- `NOT FIXED`
- `REGRESSION INTRODUCED`
- `NOT APPLICABLE`
- `BLOCKED / NOT VERIFIED`

A finding is FIXED only when the source implementation and relevant regression test both support the claim.

A local passing test does not establish a live provider integration.

### A. P0-01 — Google OIDC and Owner membership

Independently verify the new OIDC implementation.

Inspect:

- Actual Google issuer/JWKS/signature validation.
- Audience, expiry and nonce validation.
- OAuth state randomness, browser binding, one-time consumption and expiry.
- PKCE S256 generation and verification.
- Database-backed Owner membership lookup.
- Stable Google `sub` binding and verified email.
- Session issuance, expiry, rotation and revocation.
- Session cookie security and logout.
- Account substitution and OAuth callback replay.

Adversarial cases:

- Any unregistered Google account.
- Correct email but incorrect `sub`.
- Correct `sub` but incorrect email.
- Replayed state.
- State from a different browser.
- Expired state.
- Missing nonce.
- Wrong issuer or audience.
- Callback after membership revocation.
- Session replay or fixation.

Confirm that no other HTTP route, development mode or configuration fallback creates a tenant session without the same Owner authorization.

Required result: an unauthorized Google account cannot acquire a CHASE session or use any protected endpoint.

Live Google OAuth is separately classified as `LIVE PASS`, `BLOCKED` or `NOT RUN`.

### B. P0-02 — Ed25519 tokens and component identity

Review the complete security protocol, not just the Ed25519 signing functions.

Verify:

- Core alone has token-signing authority.
- Public verification keys are the only Core token key material distributed to agent/workers.
- Agent and each worker have independent component identities.
- One component's private key cannot impersonate another.
- Claims bind issuer, audience, subject, tenant, operations, run ID where applicable, time bounds, JTI and key ID.
- Each worker enforces operation allowlists.
- Request-body tenant/namespace/resource fields cannot override signed context.
- Replay/nonce consumption is atomic and race-safe.
- Expired/replayed tokens are rejected.
- Rotation actually invalidates old keys and old token IDs.
- Error messages and logs do not reveal key material.

Pay particular attention to the actual provisioning and deployment mechanics.

**A key-generation design is not complete merely because it uses Ed25519.** Determine where every private key is generated, how it is installed into the correct component, how public keys reach verifiers, and how rotation occurs without printing or copying private keys through an insecure path.

Do not assume browser-based secret setup is operationally viable until the actual procedure is inspectable.

Required attacks:

- Agent attempting to sign a Core authorization.
- Inference Worker attempting Provider Worker impersonation.
- Notification Worker attempting Core impersonation.
- Wrong audience and operation.
- Wrong tenant or subject.
- Replay and concurrent replay.
- Key rotation and old-key rejection.

### C. Gmail identity, retrieval and send gating

Review P1-01, P1-02 and P2-02.

**Mailbox identity:**

- Gmail OAuth must be separate from OIDC login.
- Callback must be bound to the Owner, tenant, browser session and OAuth state.
- Returned Google `sub` and verified email must match the Owner's authorized mailbox.
- Arbitrary mailbox replacement must fail.
- Disconnect/revocation must be effective.
- Token custody must remain in Core.

**Retrieval:**

- The real Gmail reader must be wired into the agent context.
- Retrieval must be case/client/invoice scoped.
- Disconnected, revoked, expired, malformed or empty required correspondence must fail closed.
- No tenant-wide mailbox dump may be passed to Role 2a.
- The real message identifiers and timestamps must be retained.
- Browser-visible connection and sync state must reflect persisted Core state.

**Gmail Option A/B:**

- The Owner decision remains unresolved unless independently evidenced as made.
- Live sending must remain disabled by default.
- No fake receipt or successful-send state is allowed.
- Option A's transport/credential implementation is gated on explicit Owner approval.
- Option B's no-send behavior must be truthful and enforced.
- P1-02 and retrieval remain required under both options.

If Option A was not selected, do not report the unimplemented send path as a code defect. Report it as an outstanding Owner decision and a gated demo capability.

If Option A was selected, review actual live credential injection, authorized mailbox send, receipts and ambiguous outcome handling.

### D. Evidence correctness — P1-03

This is a central product claim. Review it adversarially.

Trace the actual chain:

Neon document registry → Pinecone candidate → trusted tenant ownership → Box exact file/version/root → actual content hash → page-preserving extraction → passage verification → server-issued evidence reference → proposal validation → Owner-visible evidence.

Verify:

- Agent-supplied `Verified:true` is ignored.
- Core, not Role 2a, creates verified evidence IDs.
- Unknown or cross-tenant documents fail closed.
- Box file/version/root identity is verified.
- Actual content hash must be non-empty and match the registered hash.
- Passage must occur in the exact claimed page/section.
- SOW hash must match the actual Box content.
- A stale document version cannot support an approved proposal.
- The proposal cannot substitute a fabricated passage or evidence identifier.
- Evidence links point to the source the UI actually verified.

Try fabricated passages, correct passages on the wrong page, stale versions, modified content, wrong hash, malformed metadata and altered evidence IDs.

Verify the same checks operate on the production provider path, not only local fixtures.

### E. Box/Pinecone live adapter security — P1-04

Inspect the new production-format adapters and worker HTTP contracts.

**Box**

- Tenant root is trusted Core configuration.
- File ancestry is derived from real provider metadata.
- Every file/version is checked against the registered source.
- Upload folder must be within the tenant root.
- Malformed/partial JSON is rejected.
- Unknown or empty file/version IDs fail closed.

**Pinecone**

- Namespace derives exclusively from verified tenant context.
- Caller-selected namespace is rejected.
- Query filters enforce tenant/document metadata.
- Metadata round-trips include page, section and deterministic chunk ID.
- Missing metadata and malformed JSON cause typed failures.
- Every candidate is reverified against Neon and Box.

Check path traversal, Box root escape, arbitrary upload folder, namespace manipulation, malformed provider responses and partial metadata.

Clearly distinguish production-adapter HTTP contract tests from actual live Box and Pinecone proof.

### F. Durable Flow recovery — P1-05

Verify that the new recovery topology actually functions.

Inspect:

- Correct fenced River client for FlowWorker/ResumeWorker.
- Correct unfenced operations client for SweepWorker.
- `host.EnqueueResumeFor`.
- `execb.NewSweepWorker`.
- `execb.SweepPeriodicJob`.
- Queue configuration and scheduling.
- Startup and shutdown.
- Error propagation.
- Required permissions and database privileges.

Test or inspect evidence for:

- Approval expiry.
- Parked Flow wakeup.
- Crash/restart recovery.
- Stuck workflow detection/redrive.
- Resume enqueue failure.
- Duplicate resume.
- Cancellation/shutdown with pending work.

A constructor appearing in `host.go` is not proof that the worker starts, is scheduled, has the right privileges or performs successful recovery.

### G. API v3 authorization — P1-06

Inspect all Owner-facing HTTP routes and all registered API v3 Query/Command operations.

Verify:

- Dashboard uses an appropriately authorized Query.
- Gmail sync uses an authorized Command.
- Stripe Checkout uses a registered governed Command.
- All protected routes validate live Owner membership and tenant identity.
- Grants are enforced at execution time.
- No direct HTTP-to-service bypass remains for consequential operations.
- CSRF and Origin protections cover every browser mutation.
- Browser cannot call Agent or provider workers directly.

Test non-member, wrong tenant, expired session, revoked membership and absent/revoked grant.

### H. Flow/receipt integrity — P2-01 and P1-08

**Shared work required under both Gmail options:**

- Verify transaction context/cancellation propagation.
- Verify `TxApprovalAs` result handling.
- Verify all RowsAffected checks.
- Verify single-use approval consumption.
- Verify exact-payload and revision revalidation.
- Verify action/receipt/audit state consistency.
- Verify decoded/replayed Effect result validation.
- Verify incomplete receipts cannot show Completed.

**Gmail send-specific work:**

- Under Option A, test ambiguous send outcomes and `ActionUnknown` persistence through the production Flow/Effect path.
- Confirm accepted-but-response-lost does not cause a second send.
- Confirm UNKNOWN is visible and blocks retry.
- Confirm reconciliation can resolve only with authoritative Gmail evidence.
- Under Option B, confirm the send path is disabled and no fabricated UNKNOWN/send receipt is presented.

A manually inserted UNKNOWN row is not a valid production-path test.

### I. Notification, inference and Stripe/webhooks

**Notification Worker**

- Only `approval-needed`.
- Fixed server-side template.
- Recipient from trusted configuration.
- Arbitrary content/recipient rejected.
- No customer collection mail.
- Real Core-origin authentication and durable deduplication.

**Inference Worker**

- Closed input/output schema.
- Prompt/output/token/time bounds.
- Malformed/oversized output fails closed.
- No fabricated fallback.
- Core revalidates output.
- Worker cannot access database or provider credentials.

**Stripe**

- CHASE SaaS subscription billing only.
- Checkout bound to known tenant/customer.
- Subscription entitlement mapping is correct.
- No Promise Ledger invoice payment-state transition.
- Signed webhooks resolve through persisted provider resource mappings.
- Unknown/mismatched events fail closed.

**Resend webhooks**

- Resolve only known outbound notifications.
- No demo-tenant fallback.
- Signature and event dedupe remain correct.

### J. Full PostgreSQL security and disposable test guards

Review the new migration and test infrastructure.

Verify:

- All tenant-owned tables have forced RLS.
- Composite tenant-consistent foreign keys are correct.
- Application role is `NOBYPASSRLS` and not table owner.
- Migration owner is separate from application role.
- Tenant GUC is transaction-local.
- Connection pooling cannot leak tenant context.
- RLS test matrix really covers every tenant-owned table.
- Tests use representative application permissions.
- Disposable DB guard refuses Neon/hosted/non-loopback databases.
- Reset/cleanup cannot delete unrelated containers, volumes or databases.

Do not accept "22 tables pass" without independently reconciling the actual schema's complete tenant-owned table inventory against the test matrix.

### K. UI and browser security

Review:

- Four-state UI.
- Real persisted execution events.
- Exact recipient, subject and body.
- Core-calculated payload digest.
- Approval mutation invalidation.
- Accurate Blocked reason.
- UNKNOWN handling.
- Escalation semantics.
- Refresh/recovery behavior.
- Gmail connection visibility.
- Static JS/CSS and CSP.
- CSRF token and Origin/Host validation.
- Logout POST.
- XSS protection for Gmail, Box and generated content.

A static string assertion does not prove browser correctness.

The report says real browser DOM/E2E is not run. Verify whether the current environment has browser automation already available. If it does, execute the smallest safe browser test using local fixtures. If it does not, report exactly what browser verification remains and whether it can be done in the live Owner session.

### L. Zero-CLI Owner workflow — mandatory policy check

This is an absolute acceptance criterion.

The Owner must never have to enter or paste a secret, password, token, DSN, private key or API key into a CLI or terminal.

The Owner must not be asked to run commands, execute Taskfile targets, create `.env` files, paste secrets into scripts or troubleshoot terminal errors.

Review every relevant:

- README
- Runbook
- Owner setup checklist
- Taskfile
- Shell script
- Live preflight
- Deployment/provisioning instructions
- Credential and signing-key generation path

The attached runbook was titled `local and owner-terminal` and included a `task live:preflight` shell command. Determine whether the actual remediation commit corrected this. If not, report the documentation/process conflict.

**Distinguish agent-operated Taskfile execution from Owner-operated CLI.** The coding agent may run safe Taskfile targets in its authorized environment. The Owner must only use browser dashboards, OAuth consent and explicit chat approvals.

Verify that:

- Secret preflight reports setting names and CONFIGURED/MISSING/INVALID only.
- No secret values are printed or persisted to evidence.
- Private signing keys can be generated and installed without printing them.
- Core's private key never reaches Agent or workers.
- Provider/Gmail/database secrets are installed through approved browser/platform interfaces.
- The Owner does not need to copy private keys through terminal output or chat.
- Missing browser-only provisioning support is explicitly reported as an Owner blocker.

Do not perform secret provisioning during this review.

## 4. Independent verification execution

Inspect Taskfile targets and scripts first.

Run only safe, repeatable, local verification targets that do not mutate source or external infrastructure.

Possible targets:

- `task deps:verify`
- `task vet`
- `task build`
- `task test`
- `task test:race`
- `task test:db`
- `task test:race:db`
- `task acceptance`
- `task security:test`
- `task rls:test`
- `task corpus:verify`
- `task admission:check` only if applicable.

Use the exact current Taskfile targets. Do not assume a target exists.

Do not run:

- Format/code-generation operations that modify tracked files.
- Live preflight if it reveals sensitive environment details.
- Fly provisioning/deploy.
- Neon migration or reset.
- Gmail send.
- External corpus delivery.
- Stripe Checkout or webhook mutations.
- Resend delivery.
- Provider credential setup.
- Any destructive database or Docker operation not confirmed disposable.

The coding agent, not the Owner, runs permitted Taskfile targets.

Capture real exit codes and test counts. Inspect the test cases and their execution paths rather than trusting summary reports.

Do not edit or regenerate evidence files during this review. Use temporary external output where necessary.

## 5. Demo completion assessment

This is the most important deliverable.

Build a **January 1 Demo Readiness Matrix** with these gates:

| Gate                          | What constitutes PASS                                                    |
| ----------------------------- | ------------------------------------------------------------------------ |
| P0 security closure           | Owner-bound OIDC and per-component authentication independently verified |
| Owner authorization           | Every Core route is correctly authorized                                 |
| Local application correctness | Full PG18 acceptance and race suites pass                                |
| Database isolation            | Full table RLS/FK matrix uses correct privileges                         |
| Agent dispatch                | Actual Fly Role 2a Sprite receives Core-assigned runs securely           |
| Worker separation             | Four Sprites have correct identity and credential boundaries             |
| Hosted database               | Neon PG18 migrations, app role and RLS verified                          |
| Gmail identity                | Actual Owner Gmail OAuth connection verified                             |
| Gmail retrieval               | Actual messages retrieved and case-scoped through Core                   |
| Evidence                      | Actual Box files/versions/content and Pinecone results verified          |
| Inference                     | Actual model Connector responds within schema/bounds                     |
| Notification                  | Actual authorized Resend approval notification works                     |
| Stripe                        | Actual test-mode CHASE SaaS subscription flow and webhook work           |
| Provider-backed corpus        | Actual 14 messages, 5 threads retrieved, verified and case-scoped        |
| UI                            | Actual Owner can review evidence and approve the exact payload           |
| Browser acceptance            | Actual browser flow, CSRF/CSP/XSS and refresh behavior verified          |
| Gmail send                    | Actual approved send and receipt, only under Option A                    |
| Rehearsal                     | Complete demo repeated from a clean, known state                         |

For every gate report:

- Status: `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, `NOT RUN` or `FAIL`.
- Exact implementation and relevant source.
- Evidence and test.
- Dependency.
- Whether coding agent can complete it autonomously.
- Whether Owner intervention is required.
- Exact next action.
- Whether it blocks the golden path.

**Do not provide a speculative completion percentage.** Instead distinguish:

1. Remediation code closed.
2. Locally verified application.
3. Live infrastructure configured.
4. Provider-backed scenario verified.
5. Rehearsal-ready demonstration.

This prevents a locally green application from being mistaken for a completed SaaS demonstration.

## 6. Owner gates and human intervention

Identify exactly which remaining actions require the Owner.

The known candidate gates include:

- Gmail Option A/B decision.
- Google OAuth application/consent and Owner mailbox authorization.
- Fly dashboard protected configuration and application deployment authorization.
- Neon project/application role.
- Box app/root-folder authorization.
- Pinecone index configuration.
- Stripe test-mode product/price/webhook setup.
- Resend sender-domain/webhook setup.
- Model provider authorization.
- Controlled Gmail corpus delivery through browser UI.
- Final exact-payload approval in CHASE.

Do not assume every candidate is still missing. Inspect the current state and list only actual blockers.

For every Owner action:

- Give exact browser dashboard or consent-screen location.
- State exactly what setting/action is needed.
- Explain the reason.
- State the expected success result.
- State what the coding agent will do afterward.

Never issue CLI instructions to the Owner. Never request secret values in chat. Never ask the Owner to generate, copy or paste signing private keys through a terminal.

Do not choose Gmail Option A/B.

## 7. Findings and severity

Only report:

- Newly introduced defects.
- Original findings that remain unfixed.
- Fixes that are only partially effective.
- Missing proof that blocks demo readiness.
- Material discrepancies in implementation documentation.
- Regressions caused by remediation.

Do not reproduce the original 23 findings as a generic checklist if they are genuinely closed.

Severity:

- P0: critical access, credential or unauthorized action vulnerability.
- P1: golden-path/security correctness failure or demo blocker.
- P2: material reliability or supporting integration defect.
- P3: low-impact hardening or documentation issue.

Each finding must contain:

- ID and severity.
- Confirmed/strongly suspected/unverified confidence.
- Exact source file and function/line.
- Violated invariant.
- Concrete failure or attack sequence.
- Reproduction evidence or missing proof.
- Minimum correction.
- Demo impact and responsible party.

Clearly distinguish code defects from unavailable credentials, pending Owner authorization and missing live verification.

## 8. Required final report

Deliver one concise but evidence-backed report with these sections:

### A. Executive verdict

- Remediation integrity: PASS / CONDITIONAL / FAIL.
- Security after remediation: PASS / CONDITIONAL / FAIL.
- Local demo capability: PASS / CONDITIONAL / FAIL.
- Live demo readiness: READY / CONDITIONAL / NOT READY.
- Overall distance to January 1: exact gates remaining, not a guessed percentage.

### B. Original finding closure matrix

All original CHASE-P0-01 through CHASE-P3-05 findings, their actual current disposition and evidence.

### C. New or remaining adversarial findings

Only genuine outstanding defects and regressions.

### D. Live demo readiness matrix

Every gate in section 5 with status, dependency and next action.

### E. Owner actions

Only required browser actions and decisions, with exact instructions.

### F. Coding-agent next actions

An ordered, minimal list of work that can proceed autonomously, without Owner intervention.

### G. Rehearsal plan

The smallest end-to-end test sequence needed to prove the selected Gmail option and the approved golden scenario.

### H. Limitations

Everything not independently verified, including live Fly, Neon, Google, Gmail, Box, Pinecone, Stripe, Resend, model and browser behavior.

## 9. Strict review-only restrictions

- Do not modify source, tests, Taskfile or documentation.
- Do not commit, branch, tag or push.
- Do not modify Miniapp Studio or F1.
- Do not change governing plans.
- Do not deploy or provision.
- Do not send emails or deliver the corpus.
- Do not initiate Stripe Checkout or Resend messages.
- Do not reveal secrets.
- Do not ask the Owner to run any CLI command.
- Do not select Gmail Option A/B.
- Do not treat local HTTP doubles as live proof.

If a safe local test cannot be executed, report why. Do not weaken a test or invent its result.

**Final instruction:** Determine how far CHASE is from a real, credible January 1 demonstration. Be exact about what has genuinely been fixed, what is only locally verified, what remains unproven on live providers, and what the Owner must do. Focus on the remediation delta and demo readiness, not another broad architecture exercise. End with the smallest ordered set of actions that gets CHASE to a rehearsable demonstration.

## **What this review should settle**

The key question is no longer "does CHASE compile?" It is whether the following transition can be completed:

**Remediation implementation**

Reported locally complete

**Local PG18 acceptance**

Reported pass

**Owner identity and credentials**

Not live-verified

**Fly + Neon + provider deployment**

Not run

**Real Gmail corpus**

Owner delivery pending

**Real end-to-end rehearsal**

Not yet demonstrated

One extra instruction I would emphasize to the reviewer: resolve the **private-key provisioning path and zero-CLI documentation conflict** before declaring the live deployment ready. The implementation checklist describes protected settings, but the reviewer must verify that no step requires the Owner to expose or transport a private key through a terminal. Also, the runbook's "owner-terminal" section needs to be reconciled with the governing rule.

This review should give you a realistic go/no-go assessment and a short list of actions—not another multi-day redesign.