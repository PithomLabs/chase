The review should be performed by an independent agent, not the implementation agent. The most important instruction is **do not trust the implementation report or its passing test results as proof of correctness**. Verify the actual code, security boundaries, API v3 integration and live-readiness claims.

Here is the commissioning prompt:

# CHASE — Independent Adversarial Code Review

## Mission

Act as an independent senior Go security engineer, application architect and adversarial code reviewer.

Conduct a rigorous, evidence-driven adversarial review of the completed CHASE implementation at:

`/home/chaschel/Documents/go/chase`

Your job is to find defects that could cause:

- Unauthorized financial or email actions.
- Cross-tenant data exposure.
- Credential leakage or privilege escalation.
- Incorrect dispute resolution or unsupported contractual claims.
- Duplicate or unauthorized Gmail sends.
- Failure of the January 1 live demonstration.
- Violations of the approved Miniapp Studio API v3 architecture.

This is a **review-only assignment**. Do not implement fixes, refactor code, modify files, change dependencies, create commits, alter Miniapp Studio, or change F1.

Do not assume the implementation is correct because its author reports that tests pass. Independently inspect the source, verify the architectural contracts, reproduce suspected defects where safely possible, and distinguish actual evidence from claims.

## 1. Governing authority and scope

Read the complete governing documents:

- `plans/prompt3_min2.md`
- `plans/prompt3_min2_review.md`
- The cumulative amendments governing infrastructure-first deployment, Core-to-Agent long-poll, Gmail integration, corpus, approval and UI.
- Current CHASE architecture and implementation documentation.
- All applicable `AGENTS*.md` files recursively in CHASE and the relevant Miniapp Studio codebase.

The cumulative review and later approved amendments take precedence over earlier conflicting instructions.

The following decisions are locked:

**Architecture**

- CHASE is a Go-native Miniapp using published Miniapp Studio v0.2.12.
- Do not modify Miniapp Studio or F1.
- Role 2a Personal Agent proposes only.
- Role 2b CHASE Core owns identity, tenant authorization, financial state, approvals and execution.
- Provider Worker, Notification Worker and Inference Worker are separate constrained infrastructure components, not business authorities.
- Neon PostgreSQL 18 is authoritative for CHASE business state.

**API v3**

- Use actual `sdk.Query`, `sdk.Command`, `sdk.Flow`, `sdk.Approval`, `sdk.TxApprovalAs`, `sdk.Effect` and supported Capability contracts.
- The approval/send path uses Flow + TxApproval, not Class A NewGoverned or a hand-built approval flag.
- Do not invent framework features or bypass API v3 constraints.

**Demo**

- One client, invoice, dispute, governing SOW, proposal, exact-payload approval and approved Gmail response.
- One provider-backed golden scenario and four adversarial cases.
- Blind evaluation is post-January 1.
- One Core-served dashboard with Ready, Running, Needs approval and Completed/Blocked states.
- No unnecessary product features or infrastructure expansion.

**Operational rules**

- Taskfile-first for repeatable state-changing operations and evidence generation.
- Read-only diagnostic inspection and ordinary Git operations are exempt.
- Local tests and live provider acceptance must be distinguished honestly.
- Never make a live send, deployment, provisioning change or external mutation during this review.

## 2. Establish the exact reviewed implementation

Before reviewing code:

1. Identify the exact CHASE directory and enumerate its complete source tree.
2. Read all applicable instructions; do not rely solely on `docs/instruction-discovery.md`.
3. Identify the actual Miniapp Studio v0.2.12 modules and versions resolved by CHASE.
4. Inspect `go.mod`, `go.sum`, Taskfile, migration files, executable entrypoints and architecture documentation.
5. Establish the actual state of the Miniapp Studio worktree and F1. The implementation report describes two incidents where files were accidentally written into Miniapp Studio and subsequently removed. Independently verify that no source changes, untracked files, ignored artifacts or unintended modifications remain.
6. Establish the reviewed source identity. CHASE was reportedly not a Git repository and has no implementation commit. Do not invent a commit SHA or claim a clean committed revision. Record this limitation and, where practical, calculate a source-tree checksum manifest outside the repository.

Do not modify the repositories while inspecting them.

## 3. Review methodology

Use an adversarial, trust-boundary-first approach.

For every important claim in the implementation report, ask:

- Is this actually implemented?
- Is it enforced on the server, or merely assumed by the caller?
- Can an untrusted or compromised component bypass it?
- Does it remain correct under concurrency, retries, crashes and partial failures?
- Is there a test that exercises the actual vulnerable boundary?
- Does the test use the same database role, authentication path and runtime contract as deployment?
- Does the test exercise a real provider or only a local HTTP double?

Trace actual execution from entrypoint through authentication, API v3 operation, database transaction, provider boundary and resulting state.

Do not infer behavior from function names, comments, architecture diagrams or successful compilation.

Where practical, construct safe adversarial tests in disposable local environments. Temporary test harnesses may be created outside the repository, but do not modify repository source or tests.

Run existing repeatable tests through documented Taskfile targets only after inspecting their behavior and confirming that they use disposable local resources. Do not run provisioning, deployment, live smoke, real Gmail send, external webhooks or other external mutations.

## 4. Critical security and correctness review

### A. Tenant isolation and database security — highest priority

Inspect every tenant-owned table and every database access path.

Verify:

- Forced RLS is enabled on every tenant-owned table.
- Tenant policies are restrictive and correct.
- Application connections cannot bypass RLS through table ownership, superuser privileges or `BYPASSRLS`.
- The production application DB role is not a table owner or privileged migration role.
- Tenant context is set transaction-locally and cannot leak through pooled connections.
- Every query, command, Flow handler, worker callback and repository adapter uses the correct tenant context.
- Foreign keys and relationships prevent cross-tenant references.
- Reads and writes cannot use a caller-supplied tenant ID as their authority.
- No alternate host-owned pgx path bypasses framework authorization or RLS.
- SECURITY DEFINER functions, if any, have safe search paths and tenant checks.
- Two-tenant isolation tests exercise the actual application role and hostile access attempts.

Attempt to read, mutate, reference or infer another tenant's clients, invoices, Gmail correspondence, documents, proposals, approvals, agent runs and receipts.

Look specifically for cases where RLS tests pass only because the test role has elevated privileges or the application sets tenant context incorrectly.

### B. Authentication, sessions and OAuth

Review Google OIDC login independently from Gmail OAuth.

Inspect:

- OAuth state, nonce and PKCE handling where applicable.
- Callback validation and redirect URI restrictions.
- Session creation, rotation, expiry, logout and invalidation.
- Cookie security attributes, CSRF protection and session fixation.
- Owner identity and tenant membership binding.
- Account-linking behavior and authorization checks.

For Gmail OAuth, inspect:

- Scope minimization.
- OAuth state binding to the authenticated tenant and intended connection.
- Refresh-token storage and AES-256-GCM implementation.
- Random nonce generation and authenticated additional data.
- Key-version handling and key rotation.
- Concurrent token refresh and token replacement.
- Revocation and disconnect behavior.
- Token leakage through logs, errors, URLs, responses, diagnostics or browser code.

Verify that login never implicitly authorizes Gmail access.

### C. Role 2a Personal Agent boundary

Treat Role 2a as potentially compromised.

Verify that it:

- Has no database connection or credentials.
- Has no provider credentials, OAuth tokens, model credentials or direct provider access.
- Cannot modify invoices, payments, collection states, approvals or send receipts.
- Cannot authorize its own proposal.
- Can only request approved Core-mediated operations.

Adversarially test its Core-issued run authorization:

- Wrong tenant.
- Wrong agent identity.
- Wrong run ID.
- Wrong audience.
- Expired token.
- Altered claims.
- Replayed authorization or request.
- Unauthorized operation.
- Request after run completion or cancellation.

Inspect token signing, validation, expiry, revocation/replay controls and operation-level authorization.

Review long-poll dispatch:

- Sprite initiates the connection.
- Maximum approximately 30-second poll.
- Immediate reconnect after no-work response.
- Exponential backoff with jitter, capped around five seconds.
- Core persists runs before dispatch.
- Claim/acknowledgement/lease behavior is atomic and safe.
- Interrupted deliveries are recoverable.
- Duplicate delivery cannot cause duplicate business execution or proposal submission.
- Core remains authoritative for run state.
- The demo Sprite is actually configured to remain always-on.

Check whether the live design has been proven or merely simulated locally.

### D. Flow, approval and Gmail sending — highest priority

Review the actual API v3 execution path, including flow registration, translation, signal delivery, `sdk.Wait`, `sdk.TxApprovalAs`, durable replay and `sdk.Effect`.

Prove that:

1. Only an authenticated, authorized Owner can approve.
2. Approval is bound to the correct tenant, Owner, action, invoice, recipient, subject, body and relevant business revision.
3. Canonical digest construction is unambiguous and deterministic.
4. A changed recipient, subject, message body, invoice revision or relevant evidence revision invalidates approval.
5. A replayed, expired, consumed or cross-tenant approval cannot authorize sending.
6. Concurrent approval submissions cannot consume the same approval twice.
7. Browser GET, link opening, direct API invocation or forged signals cannot authorize sending.
8. The Flow re-reads and validates the actual persisted approval and business state in the proper transaction.
9. Gmail connection state, token validity, recipient and action permissions are rechecked before execution.
10. The actual send cannot occur before the approved decision.
11. Retries, restarts and Flow replay cannot silently duplicate a Gmail send.
12. Provider ambiguity is persisted as UNKNOWN and is never blindly retried.
13. Actual external receipts are recorded correctly, including the provider message and thread identifiers.

Pay particular attention to the boundary between the approval transaction and the external Gmail effect. Test crashes and retries around the point where Gmail has accepted the message but Core has not persisted the receipt.

Check for the replay-shape issue previously reported, where a recorded Effect result was decoded JSON rather than its original Go struct. Verify that normalization preserves every required receipt field and handles malformed or incomplete replay data safely.

**Gmail integration contract:** the v0.2.12 `ReadCapability` limitation was explicitly identified. Verify whether `internal/host/gmail.go` and the Gmail retrieval path use a supported, approved integration mechanism or silently introduce raw HTTP/SDK access outside the authorized exception.

The implementation report states that the live Gmail credential path remains unresolved and that the local golden path uses a Gmail HTTP double. Treat this as an unverified integration gate, not proof of live Gmail capability.

Do not authorize or invent the temporary Gmail transport exception. The December 28 Owner decision remains reserved to the Owner.

### E. Provider Worker and credential boundaries

Review the complete Core-to-worker protocol.

For each worker, verify:

- Authentication of the caller.
- Service identity and audience binding.
- Tenant identity derived from trusted Core context, never an arbitrary request field.
- Authorization of each operation.
- Request schema and response projection validation.
- Body limits, timeouts, concurrency bounds and error handling.
- No SSRF, arbitrary URL fetch, path traversal or credential forwarding.
- Secret storage and log redaction.

**Provider Worker**

- Box, Pinecone and Stripe only.
- No business database or business authorization.
- No LLM or arbitrary agent-controlled operation.
- Box tenant-root and descendant enforcement using stable IDs.
- Exact file/version/content verification.
- Pinecone namespace and metadata tenant isolation.
- Pinecone result verification against trusted Neon and Box records.

**Notification Worker**

- Resend only.
- Sends only Core-authorized notification jobs and approved templates.
- Cannot send customer collection messages.
- Webhook signature verification, timestamp tolerance and event deduplication.

**Inference Worker**

- Model Connector only.
- No DB, Box, Pinecone, Stripe, Gmail or Resend credentials.
- Cannot make business decisions or execute agent tools.
- Strict output schemas, size/token bounds and untrusted-output handling.
- No direct Role 2a access that bypasses Core authorization.

### F. Business correctness and Promise Ledger

Inspect actual business rules, not just domain unit tests.

Verify:

- Deterministic resolution of exactly one governing SOW.
- Effective-date treatment and boundary conditions.
- Missing, overlapping, conflicting or ambiguous SOWs fail closed.
- Current Box file/version and content identity are verified before relying on evidence.
- LLM output cannot select the governing agreement.
- Evidence claims trace to actual source content and page/section.
- Payment claims in email never mark invoices paid.
- Payment and collection states remain distinct.
- Escalation requires a reason, pauses the case, sends nothing and creates no approval.
- Invalid or incomplete proposals cannot bypass Core validation.
- Revision conflicts are detected rather than overwritten.

Test adversarial correspondence and documents containing prompt injection, misleading payment claims, conflicting amounts, misleading dates, unrelated client references and unsupported contractual assertions.

### G. Evidence retrieval and corpus credibility

Inspect the complete Box → extraction → chunking → Pinecone → retrieval → Box verification chain.

Verify:

- Stable document, Box file, Box version and content-hash relationships.
- Correct page/section mapping.
- Deterministic chunk IDs and seed idempotency.
- Embedding model and index dimensions are consistent.
- Tenant namespace and metadata filtering cannot be manipulated.
- Retrieved Pinecone text is not treated as authoritative until verified against the exact Box source/version.
- Missing candidates and failed source verification fail closed.
- Original Box documents are not overwritten during seeding.

The implementation report says `corpus:verify` found four documents and six messages.

The approved January 1 corpus requirement was approximately 12–18 realistically delivered Gmail messages across 4–6 threads, including distractors, plus the four adversarial cases.

Determine whether:

- The required actual Gmail mailbox corpus exists.
- Messages were genuinely delivered through controlled sender accounts.
- Real Gmail message IDs, thread IDs and timestamps are retrieved.
- The claimed corpus is only local fixtures or synthetic application records.
- Expected-results data is kept outside the agent's runtime context.

Do not confuse the local corpus unit tests with the real provider-backed demo requirement.

### H. Dashboard, browser and approval interface

Inspect the Core-served UI and every endpoint it calls.

Test:

- Authentication and authorization for every action.
- CSRF and cross-origin behavior.
- XSS through untrusted Gmail content, Box excerpts and agent-generated drafts.
- HTML escaping and safe evidence-link handling.
- No provider credentials or tokens exposed to browser code.
- No direct browser calls to workers or Agent Sprite.
- Exact recipient, subject and message body shown to the Owner.
- Canonical digest displayed by Core and verified server-side.
- Payload mutation invalidates prior approval.
- Escalation pauses the case without sending or creating approval.
- Actual execution events drive the Running view.
- Refresh recovers real persisted state.
- All six specific Blocked reasons accurately represent backend state.

Do not accept a UI that looks correct but uses scripted progress, hardcoded status or fabricated provider receipts.

### I. Taskfile and operational safety

Review every Taskfile target and referenced script.

Check:

- Destructive operations and cleanup boundaries.
- Database volume protection.
- Idempotency and failure recovery.
- Credential exposure in task output or shell tracing.
- Environment-variable handling.
- Docker image pinning and container privileges.
- Deploy/provision task safety and accidental production targeting.
- Whether tests use disposable PostgreSQL 18 resources.
- Whether evidence tasks accurately distinguish local tests from live provider results.

Do not execute live provision, deploy, connector or send tasks.

### J. Miniapp Studio v0.2.12 integration integrity

Independently verify the actual published API contracts used by CHASE.

Inspect:

- Five module versions and checksums.
- No local replace directives in the release dependency path.
- API v3 Query/Command/Flow registration.
- Correct transaction-scoped database access.
- Correct host composition and migration order.
- Flow translator compatibility.
- Approval and signal delivery.
- Capability and credential binding.
- Broker budgets.
- Admission annotations and `miniapp.json`.
- Import boundaries.
- Framework-owned versus application-owned responsibilities.

Do not accept an API surface solely because a local mock compiles.

Verify no changes were made to Miniapp Studio, including untracked and ignored files, given the implementation agent's two reported path mistakes.

## 5. Independent execution and test requirements

Inspect Taskfile targets first. Use only safe local, deterministic test lanes.

Where available, independently run:

- Dependency verification.
- Build and vet.
- Unit tests.
- Race tests.
- Disposable PostgreSQL 18 integration tests.
- Golden-path acceptance.
- RLS and cross-tenant tests.
- Long-poll recovery tests.
- Flow approval/replay tests.
- UI and adversarial cases.
- Corpus verification.

Do not run live Fly/Neon/provider tasks, provisioning, deployment, external webhook delivery or Gmail send.

Do not run formatting or code-generation targets that modify repository files.

Record actual commands and exit codes. Inspect test quality: identify tests that only assert mocked behavior, tests that use privileged database roles, tests that don't exercise production adapters and tests that duplicate implementation assumptions.

Passing tests do not negate a source-level vulnerability.

## 6. Explicit implementation-report claims to challenge

Independently verify these claims rather than repeating them:

1. "No Miniapp Studio files were modified." The report acknowledges two accidental write incidents.
2. "All 36 PostgreSQL integration tests pass." Inspect what they cover, which DB role they use and whether they reproduce deployment behavior.
3. "The golden path completes end to end." Determine whether this is a local HTTP-double simulation or an actual provider-backed run.
4. "Gmail Effect succeeds." Establish whether the actual v0.2.12 credential path is proven or the local Gmail backend merely simulates the effect.
5. "RLS isolation passes." Verify the test role and all tenant-owned tables, not just the happy-path policy.
6. "Provider/worker contracts are authenticated." Inspect actual production token issuance, validation, tenant binding and deployment configuration.
7. "The corpus is ready." Compare actual Gmail messages, threads and provider IDs with the approved January 1 requirements.
8. "The implementation is feature-complete." Compare the delivered binaries, service composition, live deployment and UI behavior with the approved scope.
9. "The Flow replay issue is fixed." Verify receipt completeness and behavior across retries, restarts and decoded Effect results.
10. "No commit was created because CHASE is not a Git repository." Report the absence of immutable source identity and whether the reviewed tree can be reliably reproduced.

## 7. Finding severity and evidence requirements

Use these severities:

- **P0 — Critical:** Unauthorized email/financial action, cross-tenant compromise, credential compromise, or equivalent catastrophic security defect.
- **P1 — High:** Major security/correctness failure, a broken critical business invariant, or a defect that makes the January 1 golden path unsafe or nonfunctional.
- **P2 — Medium:** Material reliability, recovery, integration or scope defect that has a viable workaround.
- **P3 — Low:** Limited impact, maintainability or minor correctness issue.

Every finding must include:

1. Unique ID and severity.
2. Concise title.
3. Confidence: confirmed, strongly suspected or unverified.
4. Exact file path, function/symbol and line range.
5. The violated invariant or governing requirement.
6. Concrete attack/failure sequence.
7. Impact and affected trust boundary.
8. Reproduction evidence or the exact missing proof.
9. Why current tests did not catch it, if established.
10. Minimum recommended remediation, without implementing it.

Do not report vague advice as a vulnerability. Do not inflate severity. Do not report the same root cause repeatedly as separate findings.

Clearly distinguish:

- Confirmed code defects.
- Test coverage weaknesses.
- Missing live integration proofs.
- Owner decisions still pending.
- Plan deviations.
- Non-blocking observations.

When a live provider or credential is unavailable, say `NOT VERIFIED` or `BLOCKED`; do not speculate that it works or that it is defective.

## 8. Required final report

Produce the following report in order.

### A. Executive verdict

Give separate verdicts for:

- **Local implementation correctness:** PASS / CONDITIONAL / FAIL.
- **Security and tenant isolation:** PASS / CONDITIONAL / FAIL.
- **API v3/framework compliance:** PASS / CONDITIONAL / FAIL.
- **January 1 live-demo readiness:** READY / CONDITIONAL / NOT READY.

Explain the verdict in concrete terms. A passing local golden path must not be presented as live demo readiness.

### B. Critical findings

List P0 and P1 findings first. These must be actionable and evidence-backed.

### C. Full findings register

List P0–P3, deduplicated and prioritized.

### D. Trust-boundary attack matrix

For each boundary, report what was tested and the result:

- Owner/browser → Core.
- Core → Neon.
- Core → Personal Agent.
- Personal Agent → Core.
- Core → Provider Worker.
- Core → Notification Worker.
- Core → Inference Worker.
- Core → Gmail.
- Provider Worker → Box/Pinecone/Stripe.
- Notification Worker → Resend.
- Other tenant → tenant-owned resources.

### E. Requirement/evidence matrix

Map every critical approved requirement to:

- Relevant implementation.
- Source file/function.
- Independent verification performed.
- Test or execution evidence.
- Status: PASS / FAIL / BLOCKED / NOT VERIFIED.

### F. Demo readiness gaps

List exactly what must still happen before January 1, distinguishing:

- Code changes required.
- Owner actions required.
- Credentials/configuration required.
- Live tests required.
- Corpus and rehearsal requirements.

Do not expand scope beyond the approved golden path.

### G. Minimal remediation order

Recommend the smallest ordered set of changes needed to resolve P0/P1 and demo-blocking P2 issues. Do not propose broad refactors or unrelated hardening.

### H. Review limitations

State exactly what could not be verified, particularly live Fly networking, Neon, OAuth, Gmail, Box, Pinecone, Stripe, Resend and model Connector behavior.

## 9. Strict review-only restrictions

- Do not edit CHASE source, tests, plans, documentation or Taskfile.
- Do not modify Miniapp Studio or F1.
- Do not create branches, commits or tags.
- Do not add dependencies or change module versions.
- Do not deploy, provision or mutate live infrastructure.
- Do not send real emails or trigger external business actions.
- Do not expose secrets in the report.
- Do not fix a finding while reviewing it.
- Do not treat an implementation agent's claim as independent evidence.

If a defect is found, document it and stop short of modifying the code. The Owner will decide the remediation sequence.

**Final instruction:** Be skeptical, precise and adversarial. The goal is not to validate that CHASE compiles or that its tests pass. The goal is to establish whether the actual implementation safely enforces the approved architecture and can credibly perform the real January 1 customer-dispute demonstration without unauthorized actions, cross-tenant exposure, fabricated evidence or hidden integration assumptions.

## **Why this review is especially important**

Three things in the attached report deserve particular scrutiny:

1\. **Gmail is not yet live-proven.** The report explicitly says the local golden path uses a Gmail HTTP double and the live credential path remains unresolved. The reviewer must distinguish the successful local Flow test from actual authorized Gmail execution.

2\. **The corpus is not yet demonstrated at the approved size.** The report says four documents and six messages, whereas the approved demo requires roughly 12–18 genuinely delivered messages across 4–6 threads.

3\. **The implementation had two repository-path mistakes.** The reviewer should independently verify that Miniapp Studio was left untouched, rather than relying on the implementation agent's statement.

These are review priorities, not assumptions that defects definitely exist. The review should establish the actual evidence before recommending a go/no-go decision.