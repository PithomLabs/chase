The review identifies three genuine blockers and five design gaps. I’ve resolved them in the revised CHASE prompt below.

The two projects can proceed concurrently, but with a strict dependency: **Miniapp Studio works toward v0.2.12 while CHASE planning proceeds independently. CHASE implementation remains blocked until v0.2.12 is released and G-01 is accepted.** There is no fallback to v0.2.10 or v0.2.11.

## **1. Revised CHASE implementation-plan prompt**

The key decisions are now explicit:

- **G1:** Hard dependency on accepted Miniapp Studio v0.2.12. F1 operator-session issuance is not a CHASE blocker; CHASE owns its sessions using T1 `webauth` mechanics.
- **Resend:** Keep the sending-only key. Receive bounce and complaint webhooks through a signed public HTTPS route on Core.
- **D10:** Add a deployment-level Trusted Inference Worker Sprite, separate from the Provider Worker. It handles model inference only, not business decisions or actions.
- **Embeddings:** Use Pinecone-hosted embedding inference through the Provider Worker, subject to live verification and pinning the exact model, dimension and index configuration before implementation.
- **Ingress:** Core owns signed Stripe and Resend webhook routes. Skip Gmail push for the POC; use scheduled Gmail History API synchronization.
- **Automation:** Core's trusted provisioning function owns the Fly automation credential. A tenant timezone change requires idempotent delete-and-recreate of its automation.
- **Audit:** Application-level append-only records are not represented as tamper-evident.



# CHASE — Revised Implementation-Plan Commission

## Objective

Produce the complete, implementation-ready CHASE plan for the seven-day proof of concept.

CHASE is a personal AI accounts-receivable agent for freelancers and solo businesses.

**Product promise:** Get paid. Without chasing.

Its core intellectual property is the **Promise Ledger**: an evidence-backed source of truth for invoices, clients, commitments, payments, allocations, disputes, communications, approvals and next actions.

The product discovers unpaid invoices, understands correspondence, remembers client payment promises, prepares contextual follow-ups, reconciles payments and tracks cases to closure.

Do not build a generic invoicing application, generic agent swarm or broad consumer assistant. Keep the first release focused on collecting money owed to the business.

## 1. Two independent projects and their dependency

We are working concurrently on two separate projects:

1. Miniapp Studio — framework remediation, specifically G1/G-01, targeting v0.2.12.
2. CHASE — product planning and, after the framework dependency is satisfied, implementation.

Keep repositories, branches, implementation tasks and deliverables separate. This CHASE commission must not modify Miniapp Studio.

CHASE architecture and planning may proceed while Miniapp Studio is being fixed. CHASE implementation must not proceed until the framework dependency below is satisfied.

### G1 — Framework compatibility: HARD BLOCKER

No CHASE implementation card involving consequential Miniapp business writes may start until:

- Miniapp Studio v0.2.12 has been properly released and independently accepted.
- G-01, stale-`PENDING` ownership, is fixed and its acceptance evidence is available.
- The accepted release explicitly permits the consequential business writes CHASE requires.

There is no fallback to v0.2.10 or v0.2.11. Do not bypass the restriction with direct SQL, private framework internals, alternative effect engines or application-specific workarounds.

The G-01 remediation is a separate Miniapp Studio deliverable. CHASE may document its dependency but must not implement that fix.

**F1 — operator session issuance is not a CHASE blocker.** CHASE owns its own persistent sessions and Google OIDC login using Miniapp Studio T1 `webauth` mechanics.

The plan must identify the exact framework release, tag, commit, publication status and G-01 acceptance evidence. Do not treat a release candidate as an accepted release.

Mark implementation tasks as blocked by G1 until the dependency is genuinely satisfied. The seven-day implementation schedule starts only after that point.

## 2. Phase 0 — inspect before designing

Inspect the CHASE repository and its existing plans, architecture decisions, implementation notes and relevant Miniapp Studio contracts.

Verify actual framework APIs, package contracts, release status and connector configurations. Do not invent APIs or assume that an integration works merely because documentation describes it.

Use the existing locked design decisions as authoritative. Preserve decisions D1–D9 and do not reopen settled architecture unless actual evidence establishes a structural contradiction. In particular, preserve the existing decisions on tenancy, authentication, approvals, Promise Ledger, Gmail, Box, Pinecone, Stripe, Resend and the Role 2a/Role 2b topology.

Produce a Phase 0 evidence report identifying:

- Verified capabilities and their exact source/version.
- Connector allowlists and successful live test results.
- Unsupported or unverified operations.
- Required owner decisions.
- G1 dependency status.
- Features that must remain blocked.

Do not create external resources, deploy, alter credentials or modify code during this planning commission.

## 3. Locked architecture

### Tenant model

A tenant is one paying business workspace.

A freelancer normally has one tenant and one user. An agency can have multiple members. Agency clients normally remain records within that tenant unless independent billing, access or isolation genuinely requires separate tenancy.

Use Miniapp Studio's existing multi-tenant framework primitives. Do not rebuild tenancy.

One dedicated persistent Personal Agent Sprite per tenant.

Managed SaaS and self-hosted deployments use the same codebase.

### Authentication and membership

Google OIDC is CHASE login. Gmail OAuth is an entirely separate customer-mailbox authorization. Logging in with Google does not grant Gmail access.

Use secure persistent server-side sessions based on T1 `webauth` mechanics with a CHASE-owned persistent session store.

Initial roles:

- Owner: billing, integrations, membership and approvals.
- Member: invoice/evidence management and preparation of follow-ups.

CHASE owns membership, workspace authorization policies and RLS. Miniapp Studio does not provide turnkey SaaS identity or membership.

### Approval

Dashboard-first approval with the exact proposed payload.

Show recipient, exact message, invoice reference, relevant evidence and expiry.

Approval binds to tenant, authenticated approver, action, recipient, exact message digest, invoice/subject and revision.

Approval expires after 24 hours and is single-use. Editing the content invalidates the previous approval and requires a new approval for the new digest.

Immediately before sending, recheck invoice state, mailbox authorization, user permissions and approval validity.

Owner is the default approver for external collection messages. Email notifications may link to the dashboard, but GET requests and link clicks must never authorize an action.

Use existing Miniapp Studio API v3 approval and durable-execution mechanisms. Do not build a parallel approval broker or effect engine.

### Promise Ledger

Neon PostgreSQL 18 is the authoritative financial source of truth.

Core records include clients, invoices, commitments, payments, payment allocations, disputes, evidence, communications, approvals and scheduled actions.

Keep payment state and collection state separate.

Payment states:\
`unpaid → partially_paid → paid`

Collection states include:\
`not_due`, `due`, `overdue`, `promise_pending`, `promise_broken`, `disputed`, `paused` and `closed`.

Use integer minor currency units, never floating-point amounts.

LLMs interpret correspondence and propose facts. Deterministic Go code validates evidence, amounts, state transitions, authorization and next actions.

Every material fact must retain its provenance. Never infer that an invoice is paid solely from an email.

SQLite and Pinecone are not authoritative financial ledgers.

## 4. D9 topology and D10 inference decision

Preserve D9:

| Component                                     | Responsibility                                                            | Credentials                             |
| --------------------------------------------- | ------------------------------------------------------------------------- | --------------------------------------- |
| Personal Agent Sprite, one per tenant         | Role 2a; proposes and assists                                             | Narrow Connector to CHASE Core only     |
| CHASE Core, Fly Machine                       | Role 2b; business authority, ledger, approvals, RLS and durable execution | CHASE-owned secrets and persistent data |
| Provider Connector Worker, one per deployment | Trusted infrastructure; executes constrained provider operations          | Box, Pinecone and Stripe Connectors     |
| Notification Worker, one per deployment       | Trusted infrastructure; CHASE notifications                               | Resend Connector exclusively            |

Provider Worker is not an agent. It has no LLM, no business decision authority and no direct access to the financial ledger. It accepts only authenticated, schema-constrained requests from Core. Tenant scope comes exclusively from authenticated Core context, never from user- or agent-supplied tenant IDs.

### D10 — Trusted Inference Worker Sprite

Add one deployment-level Trusted Inference Worker Sprite.

This is a deliberate addition to D9, not a change to the responsibilities of the existing workers.

It:

- Holds only the required model Connector(s).
- Provides model inference to Core through an authenticated, schema-constrained service interface.
- Has no database, Box, Pinecone, Stripe, Gmail or Resend access.
- Does not authorize business operations, execute tools, send emails or mutate the Promise Ledger.
- Does not receive raw provider credentials.
- Does not become another agent or Miniapp application role.

Core mediates every model request. Agent and model outputs are untrusted proposals. Core validates all proposed facts, tool calls, amounts, permissions and business transitions before execution.

The Personal Agent Sprite must not receive a model-provider credential or gain direct provider access as a shortcut.

The Provider Worker remains free of LLM decision-making.

### Embeddings

Use Pinecone-hosted embedding inference through the existing Pinecone Connector on the Provider Worker, subject to actual capability verification.

Before implementation, pin and record:

- Exact hosted embedding model identifier.
- Vector dimension.
- Similarity metric.
- Index type and schema.
- Namespace strategy.
- Any required text preprocessing/version.

Run an actual end-to-end test against the configured Connector and index. Do not rely on documentation or a mock.

If the actual Connector/index combination cannot perform the required embedding and vector operations, mark the dependent feature blocked and report the precise limitation. Do not silently introduce a second embedding provider or misconfigure the index.

Pinecone remains a search representation, never the authoritative financial record.

## 5. Integrations

### Gmail

Implement customer-specific Gmail OAuth independently. Do not depend on the unavailable Google Workspace Connector.

POC scopes: `gmail.readonly` and `gmail.send`.

Store encrypted Gmail tokens in Core. Tokens never enter Personal Agent Sprites or the Provider Worker.

Use scheduled synchronization through Gmail History API, tracking `historyId`. **Skip Gmail Pub/Sub push notifications for the seven-day POC.** The scheduled wake mechanism already provides the required synchronization trigger.

Make sync incremental, idempotent and recoverable. Handle expired history cursors and reconnect requirements explicitly.

Clearly disclose Google OAuth test-mode refresh-token expiry and the fact that public Gmail onboarding requires Google's verification and applicable restricted-scope security assessment. Do not claim public Gmail onboarding is ready in the POC.

### Box

Box is the document repository.

Use the Provider Worker and platform-owned Box Connector. Store stable Box folder IDs in Core; paths and folder names are not security boundaries.

Use a tenant folder hierarchy such as `/CHASE/{tenant}/...`.

Phase 0 must verify:

- Whether the configured Box Connector is first-party or custom.
- Its actual `allowed_endpoints`.
- Folder creation, listing, upload, download and required metadata operations.
- Tenant-folder isolation and failure behavior.

Do not assume an endpoint is supported. Store invoices, original evidence, extracted text references, contracts and generated artifacts. Define retention and deletion behavior.

### Stripe

Stripe is exclusively CHASE's SaaS subscription billing provider in the POC.

It is not the freelancer's customer-payment reconciliation integration.

Use Stripe test mode for customer creation, Checkout/subscription creation, billing webhooks, event-ID deduplication and entitlement synchronization.

Phase 0 must verify the actual Stripe Connector's support for every exact required API operation, particularly customer creation, Checkout Session creation and subscription creation. Do not assume the Connector's read/manage allowlist includes these operations.

Stripe webhooks arrive through Core's public ingress, not through the Connector.

If the Connector cannot perform the required operation, report it as a blocker for automated subscription billing. Do not bypass the Connector architecture by introducing an unapproved raw Stripe credential or direct SDK path.

Customer payment reconciliation in the POC uses explicitly labelled synthetic fixtures. Keep those fixtures separate from CHASE subscription billing in the schema, code, tests and documentation.

Production reconciliation using customer-owned payment sources, such as Stripe Connect, is post-POC.

### Resend

D8 is unchanged:

Resend is CHASE's voice to its own customers. Customer-connected Gmail is the freelancer's voice to their clients. Never cross these identities.

The Notification Worker exclusively holds a sending-only Resend key scoped to CHASE's verified domain. No Personal Agent Sprite or Provider Worker receives it.

Use a durable outbox and idempotency. The Notification Worker accepts only trusted Core-created notification jobs and approved templates, never arbitrary LLM-generated requests.

**Delivery, bounce and complaint handling:** Do not attempt to read delivery status through the sending-only Connector key. The configured Connector does not expose webhook administration, and delivery-status reads may require a full-access key.

Instead:

- Resend sends delivery, bounce and complaint events to a narrow public HTTPS endpoint on CHASE Core.
- Core verifies the Resend webhook signature using the separate webhook signing secret.
- Core persists the verified event in a durable webhook inbox.
- Deduplicate by provider event ID.
- Reject invalid signatures, malformed payloads and replayed events.
- Process state changes through authorized Core operations.

Keep the Resend Connector key sending-only. Do not widen it merely to obtain delivery status.

Resend messages cover approval notifications, invitations, summaries, billing and integration health. Never use Resend to contact a freelancer's customers about invoices. Notification failures must not block financial or approval workflows. Do not include sensitive invoice content in notification previews.

## 6. Public ingress and provider callbacks

Core, running as the Fly Machine, owns the narrow public HTTPS webhook ingress.

Define separate routes and verification rules for:

- Stripe billing events: verify Stripe signatures against the unmodified request body using the configured webhook secret.
- Resend delivery events: verify the provider's webhook signature using the configured signing secret.

Both routes must:

- Verify signatures before accepting events.
- Validate event type and payload schema.
- Enforce replay and duplicate-event protection.
- Persist verified events to a durable inbox before acknowledging them.
- Deduplicate using stable provider event IDs.
- Reject invalid, unrecognized or malformed events.
- Apply business changes through existing Core/API v3 authority and durable execution.
- Avoid performing consequential work directly inside the HTTP request handler.

Do not expose a general-purpose webhook proxy or arbitrary URL callback facility.

Gmail push is intentionally excluded from the POC; scheduled History API synchronization is the chosen path.

## 7. Scheduled automations and provisioning

Use Fly Sprites 2 scheduled wakeups as the wake mechanism, integrated with Miniapp Studio durable execution. Do not introduce a separate scheduler.

Initial cadence: weekday mornings in the tenant's timezone. Follow-up intervals are policy defaults, not unconditional rules: consider 1, 7 and 14 days overdue, while respecting commitments, disputes, contractual terms and user configuration.

Core's durable ledger/effect journal and scheduled-action state remain authoritative. The Agent proposes; Core authorizes and executes.

### Automation credential

Name the trusted deployment-level Sprite Automation Provisioner as the only holder of the Fly credential used to create, update, delete and reconcile Sprite automations.

For the initial implementation this may be a bounded, Core-owned provisioning function, provided the credential remains server-side and is never exposed to Personal Agent Sprites, tenant users or model inference.

Use the narrowest available Fly credential scope. Verify the actual permissions required for Sprite automation management. Document any broader unavoidable permission.

### Timezone changes

Fly automation timezone changes must be treated as delete-and-recreate, not an in-place update.

Persist desired timezone, automation configuration, provider automation ID and revision in Core. Reconciliation must be idempotent and recoverable after partial failure. Never leave two active schedules for the same tenant.

Provide pause/resume, bounded transient retries and safe recovery of uncertain execution outcomes.

Display last successful run and a meaningful “nothing to do” status.

## 8. Tenant lifecycle

Specify an idempotent, recoverable lifecycle:

- Signup: create tenant, owner and initial records.
- Provision: Personal Agent Sprite, Box folder tree, Pinecone namespace and Stripe customer/subscription.
- Reconnect: reauthorize one integration without destroying tenant data.
- Suspend: stop agent execution while preserving records.
- Resume: verify integration health and safely resume.
- Delete: revoke grants, remove Sprite, delete Pinecone namespace, apply Box retention/deletion policy and remove personal data.

Partial provisioning must never silently mark a tenant active. Persist operation status and provide retry/recovery.

One preprovisioned demo tenant is acceptable for the POC. The architecture must support automated onboarding later without redesign.

## 9. Audit honesty

Record approvals, consequential business transitions, external actions, provider events and reconciliation outcomes.

Use application-level append-only audit records with appropriate authorization controls.

**Do not describe these records as tamper-evident or immutable.** The current framework does not provide a tamper-evident hash chain. State clearly that privileged database access could still alter records. Do not claim cryptographic integrity or absolute leak prevention.

## 10. Security and correctness

Use Miniapp Studio API v3 machinery for applicable lifecycle, authorization, Commands, Effects, approvals and durable execution.

Do not modify Miniapp Studio or introduce parallel workflow, effect, scheduler, authorization or tenancy engines.

Respect Role 2a/Role 2b separation. Role 2a proposes. Role 2b is the deterministic business authority.

Never expose raw provider credentials to agents or models. Derive tenant context from authenticated trusted context. Treat all external content, email text, attachments, retrieved documents and model output as untrusted, including prompt-injection attempts.

No consequential external email may be sent without valid exact-payload approval. A send with uncertain outcome must be reconciled before retry; do not blindly resend.

## 11. Testing and acceptance

Build an evidence-based corpus of 30–50 labelled email threads and invoice cases.

Include adversarial cases:

- Duplicate invoices and messages.
- Equal-amount invoices.
- Partial payments.
- Payments without invoice references.
- Conflicting promises and broken promises.
- Disputes and payment pauses.
- Prompt injection in email bodies and attachments.
- Invalid or expired approvals.
- Changed message after approval.
- Duplicate webhook events.
- Unknown external-send outcomes.
- Expired OAuth tokens and stale Gmail history cursors.

Measure business outcomes:

- Invoice extraction accuracy.
- Commitment extraction accuracy.
- Payment reconciliation correctness.
- Correct next-action decisions.
- Invoices paid, dollars collected, days overdue reduced and administrative hours saved.

Suggested POC targets: at least 95% accuracy on required invoice extraction fields, 100% precision for invoices marked paid, and zero unapproved outgoing emails. Define exact denominators and evidence for each metric.

Test actual configured Connectors where live acceptance is claimed. Mocks and fixtures must be explicitly labelled. Never report mock success as live integration success.

Include:

- Unit and integration tests.
- Real PostgreSQL 18 tests.
- Tenant isolation and authorization tests.
- Concurrency and idempotency tests.
- Failure/recovery tests.
- Security and prompt-injection tests.
- End-to-end approval and send tests.

Use Taskfile-first, zero-CLI execution. If a required task is missing, add it to the appropriate Taskfile rather than using ad hoc CLI commands.

## 12. Required outputs

Produce:

1. A revised canonical CHASE implementation plan.
2. A task tracker with dependencies, priorities, owners, acceptance criteria and explicit blocked status.
3. Architecture decisions, including D10 and the webhook/automation decisions above.
4. A seven-day implementation roadmap that begins only after accepted Miniapp Studio v0.2.12.
5. A test and evidence plan with explicit pass/fail gates.
6. A deployment and operational runbook.
7. A risk register distinguishing structural blockers, POC limitations and post-POC work.
8. A dependency register identifying the exact Miniapp Studio v0.2.12 acceptance evidence required to unblock CHASE.

The plan must distinguish POC deliverables from productionization. Do not disguise Gmail OAuth verification, customer-owned payment reconciliation or other post-POC work as seven-day deliverables.

## 13. Planning-only boundary

This commission is to produce and review the plan, not implement CHASE.

Do not modify code, credentials, external resources, deployments or Miniapp Studio. Do not start CHASE implementation cards.

Use the existing repository's canonical document locations and naming conventions. Do not create competing plans or duplicate sources of truth.

Escalate only structural blockers and genuine owner decisions. Make reasonable implementation recommendations within the locked architecture.

**Definition of done:** A separate implementation agent can execute the CHASE plan without redesigning the architecture, while G1 remains an explicit, enforceable prerequisite.

## **2. Separate Miniapp Studio prompt — G1 remediation for v0.2.12**

This is a separate workstream, not a CHASE task. I recommend giving this prompt to the Miniapp Studio coding agent in the Miniapp Studio repository.

It directs the agent to implement the smallest framework-level correction for G-01, prove the ownership and recovery semantics under concurrency, and prepare v0.2.12. It deliberately keeps F1 and unrelated framework improvements out of scope.



# Miniapp Studio v0.2.12 — G1 Framework Compatibility Remediation

## Mission

Resolve **G1 — Framework compatibility**, specifically **G-01: stale-`PENDING` ownership**, in Miniapp Studio and prepare the framework for an accepted v0.2.12 release.

This is an independent Miniapp Studio project. CHASE is being planned concurrently in a separate repository and workstream.

Do not modify CHASE, implement CHASE-specific behavior or introduce CHASE-specific contracts into Miniapp Studio.

The purpose of this work is to close the framework-level correctness issue that currently prevents applications such as CHASE from safely performing consequential Miniapp business writes.

## 1. Scope and constraints

Work exclusively in the Miniapp Studio repository.

Target: **Miniapp Studio v0.2.12**.

G-01 is the scope and release objective. Do not turn this into a general framework refactor or use it as an opportunity to add unrelated capabilities.

Preserve:

- Miniapp Studio's framework-only purpose.
- The existing Role 2a / Role 2b application model.
- API v3 contracts and existing durable execution mechanisms.
- Existing tenancy, authorization and transaction-policy boundaries.
- The framework freeze: no provider integrations, plugin loader, new workflow engine or application-specific business logic.
- PostgreSQL 18 as the release compatibility target.
- Taskfile-first and zero-CLI engineering workflow.

Do not modify the framework's public contracts unless the G-01 correction demonstrably requires it. If a public contract change is required, document the compatibility impact and versioning consequences before proceeding.

Do not bypass the defect using direct SQL from applications, private framework internals, a parallel effect engine or application-specific recovery logic.

## 2. Phase 0 — establish the actual baseline

Before editing:

1. Inspect the current repository, branch, working tree, local and remote refs, tags and latest main commit.
2. Verify the actual v0.2.11 state. Do not assume that a release candidate is an accepted release merely because it is visible on GitHub.
3. Read the canonical G1/G-01 definition, README, release documentation, framework contract manifest, relevant ADRs and implementation code.
4. Trace the exact `PENDING` lifecycle through acquisition, ownership, execution, renewal or expiry, completion, failure, cancellation, retry and recovery.
5. Identify the authoritative state store, transaction boundaries, concurrency controls and all code paths that can change ownership or finalize the operation.
6. Identify the existing tests and gaps that led to G-01 remaining open.

Produce a concise evidence report identifying:

- What `PENDING` represents in the actual implementation.
- How its current owner is identified.
- How stale ownership is detected.
- What currently prevents or permits reclamation.
- What happens when the original owner resumes after another owner has taken over.
- Whether any stale owner can still finalize or execute a consequential operation.
- The smallest framework-level correction that closes the defect.

Do not infer semantics from names alone. Trace the implementation.

If the actual repository contradicts release documentation, report the discrepancy and use the implementation plus canonical release policy as the basis for the remediation.

## 3. Required G-01 correctness semantics

The implementation must establish an unambiguous ownership and recovery model for `PENDING` operations.

At minimum, prove these invariants:

### Ownership

- Every active `PENDING` operation has one authoritative current owner.
- Ownership acquisition and ownership transfer are atomic.
- Two competing workers cannot both hold valid authority to finalize the same operation.
- A worker that has lost ownership cannot complete, mutate or otherwise finalize the operation.
- Ownership checks apply at the consequential state transition, not merely when work starts.

### Stale ownership and reclamation

- The framework has a defined and testable rule for determining when ownership is stale.
- A stale operation can be recovered without relying on an application to manipulate private framework state.
- Reclamation cannot create two valid owners.
- A previously stalled owner cannot resume and overwrite the state established by the new owner.
- Recovery remains safe under concurrent workers, process crashes and retries.

Use the smallest reliable mechanism supported by the existing framework and database contracts. Conditional state transitions, ownership generations or fencing tokens may be appropriate, but inspect the current architecture before choosing an implementation.

Do not add a general-purpose distributed-lock service or another execution engine.

### Consequential-operation safety

A stale ownership fix must not make uncertain external operations unsafe.

In particular:

- Do not repeat a consequential external action merely because the worker that initiated it disappeared.
- If an action may have succeeded but its result was not durably recorded, represent the outcome as uncertain and reconcile before another execution.
- Preserve existing record-once/replay guarantees where available.
- If the framework cannot establish whether an external action occurred, fail closed rather than blindly retrying.
- Read-only operations may retain their existing retry behavior, but must not gain accidental mutation authority.

Do not simply enable all mutating agent tools because G-01 is fixed. Verify the separate durable execution and record-once/replay requirements that govern those tools.

### Transactions and authorization

- Ownership changes and consequential state transitions must respect existing transaction and TxPolicy semantics.
- Authorization must be checked through the existing framework contracts.
- Tenant context must never be treated as authorization by itself.
- No stale owner may bypass authorization because it acquired ownership earlier.
- Failure, rollback and cancellation must leave a state that can be safely recovered.

## 4. Required adversarial tests

Build tests against the actual framework implementation. Use real PostgreSQL 18 for database-dependent concurrency and recovery tests.

At minimum, cover:

1. Normal acquisition and successful completion.
2. Two workers concurrently attempting to acquire the same `PENDING` operation.
3. A worker becoming stale and another worker safely reclaiming ownership.
4. The original worker resuming after ownership has transferred.
5. The stale original worker attempting to finalize after takeover.
6. A process crashing before performing the consequential action.
7. A process crashing after the external action may have occurred but before the result is durably recorded.
8. Duplicate requests and retries.
9. Concurrent renewal, expiry and ownership-transfer attempts.
10. Cancellation while ownership is changing.
11. Database transaction rollback during acquisition or finalization.
12. Multiple workers and processes racing over the same operation.
13. Repeated recovery attempts after partial failures.
14. Read-only operations retaining their intended behavior.
15. Mutating operations remaining disabled where record-once/replay requirements are not satisfied.

The critical adversarial test is:

**Worker A acquires ownership, becomes stale, Worker B takes ownership and proceeds, then Worker A resumes. Worker A must be unable to execute or finalize using its old ownership.**

Run the test repeatedly and under the race detector where applicable.

Use deterministic synchronization barriers rather than sleeps as the primary mechanism for concurrency tests.

Tests must prove outcomes through persisted state and observable execution evidence, not only mocked return values.

## 5. Implementation requirements

Implement the smallest correct framework-level remediation.

Requirements:

- Reuse existing API v3, durable execution, database and transaction-policy machinery.
- Keep ownership state authoritative and durable.
- Make state transitions conditional on the currently valid owner/version.
- Make retries and recovery idempotent.
- Preserve existing behavior for unrelated framework functionality.
- Preserve fail-closed behavior when ownership or external execution outcome is uncertain.
- Avoid introducing CHASE concepts or provider-specific behavior.
- Avoid schema migrations unless the implementation genuinely requires them. If required, make them reversible and test them against PostgreSQL 18.
- Document any unavoidable compatibility change.

Do not weaken tests or relax release gates to obtain a green result.

## 6. F1 is out of scope

F1 — operator session issuance — is not the CHASE framework compatibility blocker addressed by this work.

Do not bundle F1 remediation into G-01 merely because both appear in release-candidate documentation.

Only expand scope if direct code evidence proves an F1 dependency is inseparable from correctly implementing or testing G-01. If that happens, document the exact dependency and request an owner decision before expanding the work.

CHASE will implement its own persistent sessions using T1 `webauth` mechanics. Do not add CHASE-specific session functionality to Miniapp Studio.

## 7. Acceptance evidence

G-01 may be marked closed only when all of the following are true:

- The ownership and stale-recovery invariants are documented.
- The adversarial ownership-transfer test passes.
- A stale owner demonstrably cannot finalize after takeover.
- Concurrent acquisition and recovery tests pass against real PostgreSQL 18.
- Ambiguous external outcomes fail closed and are not blindly repeated.
- Existing API v3 and TxPolicy guarantees remain intact.
- Existing tests and regression suites pass.
- Race testing passes for the relevant concurrency paths.
- The release documentation and framework contract manifest accurately describe the behavior.
- Independent review finds no remaining path for stale ownership to authorize a consequential write.

Provide an evidence matrix mapping each G-01 invariant to:

- Implementation location.
- Test name.
- Test execution result.
- Evidence artifact.
- Acceptance conclusion.

Do not report G-01 as closed based solely on unit tests or documentation changes.

## 8. Validation and engineering workflow

Use the repository's Taskfile-first workflow.

All routine build, test, vet, race, database, validation and release-preparation operations must use documented, idempotent Taskfile tasks.

If a required task is missing, add or improve the Taskfile task. Do not work around it with ad hoc CLI commands.

Use the existing local Docker PostgreSQL 18 environment. Do not add a PostgreSQL 19 compatibility lane.

Run the appropriate:

- Formatting checks.
- Static analysis and vet.
- Build and full test suites.
- PostgreSQL 18 integration and concurrency tests.
- Race tests.
- Release-contract and manifest checks.
- Independent review.

Preserve existing database volumes and test isolation rules.

No Fly deployment is required to prove the database ownership invariant.

## 9. Version and release preparation

Prepare the framework for **v0.2.12**.

Update the appropriate:

- Release notes.
- Framework contract manifest.
- G1/G-01 status and acceptance evidence.
- ADR or design documentation, if needed.
- Tests and test evidence.
- Version and compatibility references.

Do not claim that v0.2.12 closes G-01 until the evidence matrix is complete and independently reviewed.

Prepare the release candidate and release checklist. Do not tag, publish or claim a completed release unless the required release gates have passed and the applicable owner authorization is present.

The final release must be traceable to its exact commit and tag.

## 10. Project separation and final report

This workstream must not:

- Modify the CHASE repository.
- Start CHASE implementation.
- Introduce CHASE-specific code or contracts.
- Change settled architecture unrelated to G-01.
- Silently resolve unrelated open framework gates.

At completion, report:

1. Baseline repository and release status.
2. Root cause of G-01, with implementation references.
3. Chosen remediation and why it is the smallest correct fix.
4. Files and contracts changed.
5. Adversarial test matrix and results.
6. PostgreSQL 18 and race-test evidence.
7. Independent review findings.
8. Remaining limitations or blockers.
9. v0.2.12 release readiness and exact commit.
10. Explicit G-01 verdict: PASS, FAIL or BLOCKED.

**Definition of done:** A released and accepted Miniapp Studio v0.2.12 closes G-01 with reproducible evidence and permits the consequential business-write behavior required by downstream applications, without weakening existing authorization, durability or external-action safety guarantees.

## **Sequencing**

The practical sequence is:

1. **Now:** Run the Miniapp Studio G1 remediation prompt in its own repository.
2. **In parallel:** Run the revised CHASE planning prompt. It can inspect, design and prepare the implementation plan, but all implementation cards remain blocked by G1.
3. **After v0.2.12:** Verify the actual tag, commit, publication and accepted G-01 evidence.
4. **Then:** Commission CHASE implementation against the accepted framework release.

This lets the two projects move forward concurrently without allowing CHASE to build around an unresolved framework defect.&#x20;