D9 is locked. I believe we're ready to commission the implementation plan.

One additional issue must be explicitly investigated in Phase 0: **LLM inference**. The personal Agent Sprite has only a Core Connector, while the Provider Worker has no LLM or decision-making responsibility. The coding agent must establish how model inference and embeddings are provided without placing provider credentials on personal Sprites or violating D9.

Here is the prompt. It instructs the coding agent to investigate first, design second, and write the plan—not implement the product.

# CHASE — Autonomous Implementation Plan Commission

## Mission

Act as the principal software architect responsible for producing the complete, implementation-ready engineering plan for **CHASE**, a serious SaaS product built on Fly.io Sprites 2 and Miniapp Studio API v3.

CHASE is a personal AI accounts-receivable agent for freelancers, independent professionals and small agencies.

**Product promise: Get paid. Without chasing.**

The product discovers outstanding invoices, understands client correspondence, remembers payment commitments, prepares contextual follow-ups, reconciles payments and tracks cases until resolution.

The underlying intellectual foundation is the **Promise Ledger**: an evidence-backed, persistent record of invoices, commitments, payments, disputes and next actions.

We have seven days to deliver a compelling, genuinely working proof of concept for Fly Hackmas, while ensuring the architecture can mature into a real managed SaaS or self-hosted product without redesign.

Your assignment is to produce the implementation plan. Do not implement the application.

---

# 1. Non-negotiable operating principles

1. The end goal is a working product that solves a real financial problem. Do not overengineer.
2. Use Miniapp Studio's existing v0.2.11 framework contracts and API v3 machinery. Never recreate framework capabilities.
3. All application business logic, authorization, durable execution and consequential effects must use the existing Miniapp Studio architecture.
4. Go is the application implementation language.
5. PostgreSQL 18 is the database compatibility target; Neon is the hosted PostgreSQL target.
6. Fly.io is the exclusive PaaS infrastructure.
7. Fly Sprites 2 and the personal persistent Agent Sprite are mandatory product architecture, not optional infrastructure.
8. Box, Pinecone, Stripe and Resend must have meaningful, demonstrable responsibilities.
9. All integrations must be real in the demonstrated workflow. Mocks must be explicitly labelled and must never masquerade as successful live calls.
10. Engineering operations must be Taskfile-first. No ad hoc operational CLI workflows; missing tasks must be added to the appropriate Taskfiles.
11. Security boundaries must be enforced through code, framework contracts, Connector policies and infrastructure—not prompts or developer instructions alone.
12. Minimize ceremony and unnecessary abstractions. Defer anything that does not materially contribute to the product, security or necessary operational reliability.

# 2. Phase 0 — hard architectural and compatibility gate

Before writing the implementation sequence, inspect the actual repositories and authoritative source contracts.

### Miniapp Studio

Target: `github.com/PithomLabs/miniapp-studio`

Required baseline: v0.2.11.

Verify:

- Actual tag, branch, commit and publication state.
- Frozen framework manifest and digest.
- Kernel K1–K8 contracts.
- API v3 authoring and admission contracts.
- SDK Capability and ReadCapability contracts.
- Role 2a and Role 2b boundaries.
- Existing approval, Effects, reconciliation and durable execution facilities.
- T1 webauth, approvals, durable, identity and providerkit facilities.
- Existing limitations, especially F1 operator session issuance and G-01 stale-PENDING ownership.
- v0.2.11 restrictions on consequential writes and mutating agent tools in retryable turns.

The v0.2.11 release candidate must not be treated as an accepted production release.

If G-01 and other required release gates are not closed:

- Do not bypass them.
- Do not introduce direct SQL business-write paths to circumvent framework restrictions.
- Do not create an alternative workflow, authorization or durable execution engine.
- Either wait for accepted v0.2.11 or evaluate v0.2.10 with its explicitly documented limitations.
- Identify the consequences and required owner decision.

Do not silently assume that a framework capability exists merely because it is described in a plan or documentation.

### Existing infrastructure

Inspect the actual Fly organization and its already-configured Sprites Connectors.

Known configured connectors:

- Box
- Pinecone
- Stripe
- Resend

Verify actual availability and restrictions for each connector. Test the actual Pinecone index type and connector operations during the authorized infrastructure-validation phase.

Google Workspace Connector is unavailable in our Fly dashboard. Do not depend on it.

### Mandatory additional investigation: model inference

D9 defines the personal Agent Sprite as having only a narrow Connector to CHASE Core. The Provider Connector Worker has no LLM or decision-making responsibilities.

Determine the supported, minimal architecture for:

- Agent model inference.
- Embedding generation.
- Provider credential custody.
- Agent-to-Core communication.

Do not put model API keys on personal Agent Sprites.

Do not silently add connectors or another worker that violates D9.

Recommend the simplest architecture compatible with Miniapp Studio v0.2.11, Fly Sprites 2 and the locked topology. Flag any unresolved owner decision explicitly.

### Deliverable from Phase 0

Produce a concise feasibility report:

- Verified facts.
- Existing reusable framework capabilities.
- Missing or blocked capabilities.
- Live Connector availability.
- Framework release blockers.
- Structural decisions requiring owner approval.

No implementation begins until blocking issues are clearly identified.

# 3. Locked architecture

## D1 — Tenant definition

A tenant is one paying business workspace.

- Freelancer: one tenant, typically one member.
- Agency: one tenant, multiple members.
- Agency clients are records/projects within the tenant unless independent isolation is required.

One persistent personal Sprite per tenant.

The architecture must support both managed SaaS and self-hosted deployments using one codebase.

## D3 — Authentication

- Google OIDC for CHASE login.
- Gmail OAuth is a separate authorization.
- Persistent, secure sessions using T1 webauth mechanics and a CHASE-owned persistent store.
- Initial roles: Owner and Member.
- Owner controls billing, integrations, membership and approvals.
- Member can manage invoices, review evidence and prepare follow-ups.
- Workspace invitations use Resend.
- CHASE owns membership, authorization policies and database RLS.

Do not assume Miniapp Studio supplies a turnkey SaaS identity or membership system.

## D4 — Approval

Dashboard-first approval UX.

Every approval must bind:

- Tenant.
- Authenticated approving user.
- Action.
- Exact recipient.
- Exact message digest.
- Invoice reference.
- Expiry.
- Approval subject and revision.

Approval is single-use and expires after 24 hours.

Editing invalidates the previous approval. Revalidate the invoice, recipient, mailbox authorization and user permissions immediately before sending.

Only the appropriately authorized Owner can approve external collection messages.

No email link, agent instruction or model response constitutes approval.

Use Miniapp Studio's existing approval and durable execution mechanisms.

## D5 — Promise Ledger

Neon PostgreSQL 18 is the authoritative financial ledger.

Separate:

- Clients.
- Invoices.
- Commitments.
- Payments.
- Payment allocations.
- Disputes.
- Evidence.
- Communications.
- Approvals.
- Scheduled actions.

Maintain separate payment and collection states.

Payment:\
`unpaid → partially_paid → paid`

Collection:\
`not_due → due → overdue → promise_pending → promise_broken`

Additional collection states: `disputed`, `paused`, `closed`.

The LLM interprets correspondence and proposes facts. Deterministic Go application logic validates facts, computes balances, evaluates policy and determines actions.

Amounts must use integer minor units, never floating-point money calculations.

Every material fact must have provenance.

## D9 — Final infrastructure topology

This topology is locked. Do not redesign it.

| Component                                             | Responsibility                                                                                                     | Connector access                               |
| ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------- |
| Personal Agent Sprite — one per tenant                | Role 2a; bounded reasoning and proposals                                                                           | CHASE Core only                                |
| CHASE Core — Fly Machine                              | Role 2b; authority, ledger, authorization, approvals and execution                                                 | Does not directly use Sprite-scoped Connectors |
| Provider Connector Worker Sprite — one per deployment | Trusted infrastructure; accepts authenticated, schema-constrained requests from Core; performs provider calls only | Box, Pinecone, Stripe                          |
| Notification Worker Sprite — one per deployment       | Trusted transactional notification service                                                                         | Resend exclusively                             |

Provider worker:

- No LLM.
- No business decisions.
- No arbitrary agent-supplied tenant IDs.
- No unrestricted arbitrary URLs or provider requests.
- Tenant scope derived exclusively from authenticated trusted Core context.
- Short-lived, authenticated service-to-service requests.
- Strict request and response schemas.
- Connector and endpoint allowlisting.

Notification worker:

- Resend Connector exclusively.
- Never exposed to personal Agent Sprites or Provider Worker.
- Sends CHASE transactional messages only.
- Durable outbox, idempotency and webhook-based bounce/complaint handling.
- Sending-only credential scoped to CHASE's verified domain.
- No sensitive invoice content in notification previews.
- Notification failure must never block financial or approval workflows.

**Permanent email identity distinction:**

- Resend: CHASE communicating with its customers.
- Gmail: the freelancer communicating with their clients.

Never cross these boundaries.

# 4. Integrations

## Gmail

Implement individual customer Gmail OAuth independently of Fly's Google Workspace Connector.

POC:

- Actual authorized test accounts.
- `gmail.readonly` and `gmail.send`.
- Separate Google OIDC login and mailbox consent.
- Refresh tokens encrypted and stored in Core.
- No OAuth credentials on personal Agent Sprites.
- Gmail access mediated through trusted Core operations.
- Incremental synchronization using Gmail History API and Push Notifications where feasible.

Pilot may additionally support forwarded email through AgentMail.

Public SaaS onboarding requires Google OAuth verification and the applicable restricted-scope security assessment. This is a post-POC external gate.

Design the correct production architecture now. Never claim unrestricted public Gmail authorization has been achieved by the POC.

## Box

Box is CHASE's document repository.

Use platform-owned Box storage with tenant-specific folder hierarchy:

`/CHASE/{tenant}/...`

Use stable Box folder IDs stored in Core. Folder names are organizational structure, not authorization boundaries.

Support:

- Invoice PDFs.
- Client contracts.
- Original evidence.
- Extracted document text or references.
- Generated follow-up and case artifacts.
- Tenant-specific retention and deletion.

Use the Box Connector through the Provider Worker.

## Pinecone

Pinecone is the semantic retrieval layer, not the financial source of truth.

Locked design:

- One shared serverless index per deployment.
- One namespace per tenant.
- Index created and configured outside application runtime.
- Namespace initialized and managed through authorized application provisioning.
- Namespace derived from trusted tenant context.
- No user- or agent-supplied namespace selection.
- Use Miniapp Studio's existing `sdk.ReadCapability` and `sdk.Capability` contracts.
- Do not build a multi-provider vector database framework.

Before implementation, pin:

- Embedding provider.
- Embedding model.
- Vector dimensions.
- Distance metric.
- Index schema.
- Document chunking and metadata contract.

OpenAI embeddings through a Fly Connector are the candidate. Verify actual Connector availability and the required credential path.

Test actual Pinecone Connector compatibility with the actual pre-provisioned index. In particular, do not assume document-schema indexes support the vector operations we need.

Use Box as document storage and Pinecone as the searchable representation. PostgreSQL remains authoritative.

Consult the attached design references:

- `vector_abstraction.md`
- `pinecone_multitenant.md`

Reuse their valid provider-neutral abstractions. Keep implementation scope specific to CHASE.

## Stripe

POC Stripe integration is exclusively CHASE's own SaaS subscription billing.

Demonstrate:

- Stripe test-mode customer.
- Checkout/subscription.
- Billing webhook signature verification.
- Durable event-ID deduplication.
- Subscription status and entitlement synchronization.
- Cancellation and past-due handling.

Do not present the Stripe Connector as customer payment reconciliation.

Customer payment reconciliation in the POC uses clearly labelled synthetic test payment fixtures.

Production customer-owned payment reconciliation, such as Stripe Connect, is a separate post-POC deliverable.

Keep platform billing and customer receivables in separate code paths, schemas and documentation.

## Resend

Use the locked Notification Worker topology.

Implement:

- Workspace invitations.
- Approval-needed notifications.
- Execution summaries.
- Reconnect alerts.
- Billing-related notifications.
- Durable notification outbox and idempotency.
- Delivery, bounce and complaint event processing.

# 5. Tenant provisioning and lifecycle

Specify and design idempotent, recoverable lifecycle operations.

| Lifecycle | Required behavior                                                                                                    |
| --------- | -------------------------------------------------------------------------------------------------------------------- |
| Signup    | Create tenant, owner and initial records                                                                             |
| Provision | Create personal Sprite, Box folder hierarchy, Pinecone namespace and Stripe customer/subscription                    |
| Reconnect | Reauthorize one integration without destroying existing data                                                         |
| Suspend   | Halt execution while preserving customer records                                                                     |
| Resume    | Validate integrations and safely resume                                                                              |
| Delete    | Revoke grants, remove Sprite, delete Pinecone namespace, apply Box retention/deletion policy and erase personal data |

Provisioning must use durable state and explicit statuses. Partial failure must never silently produce an active tenant.

A pre-provisioned tenant is sufficient for the seven-day judge demonstration, but the architecture must support automated onboarding without redesign.

# 6. Scheduling and agent execution

Use Fly Sprites 2 scheduled wakeups in conjunction with Miniapp Studio's existing execution machinery.

Initial policy:

- Weekday morning execution.
- Tenant timezone.
- Follow-up cadence configurable with sensible defaults.
- Daily execution summary.
- Pause/resume per case.
- Bounded retries for transient failures.
- Reconciliation before retrying uncertain external mutations.

Verify actual Fly Automation wake/sleep semantics and timezone support.

The agent proposes. Core authorizes and executes.

The durable ledger, effect journal and scheduled-action records remain authoritative. Fly Automation is a wakeup mechanism, not a new business scheduler.

# 7. User-facing product

Keep the interface minimal and focused on business outcomes.

Required screens:

1. Signup/login and workspace setup.
2. Connect integrations.
3. Receivables dashboard.
4. Invoice/client detail and evidence.
5. Promise Ledger history.
6. Approval inbox.
7. Integration health and reconnect.
8. Subscription/billing settings.

Dashboard should answer immediately:

- How much money is outstanding?
- Who owes it?
- Which commitments are overdue?
- What is the agent doing next?
- What requires my approval?

Do not build a generic chat interface or full accounting application.

# 8. Security, reliability and operations

Plan the minimum production-credible controls:

- RLS on all tenant-owned records.
- Trusted tenant derivation at every boundary.
- No database handles in Role 2a.
- No raw provider credentials in personal Agent Sprites.
- Short-lived authenticated Core-to-worker requests.
- Strict Connector allowlists.
- Prompt-injection resistance.
- Idempotent Gmail ingestion.
- Duplicate-resistant payment allocation.
- Atomic approval consumption and exact-payload authorization.
- Audit records for every approval and consequential external action.
- Uncertain-effect reconciliation.
- Rate limits and tenant execution budgets.
- Error isolation between integrations.
- Integration health and reconnect workflows.
- Neon PG18 backup and recovery.
- Tenant data export and deletion.
- Sprite and worker checkpoint/recovery considerations.

Do not claim absolute leak prevention. State actual enforced security guarantees and residual risks.

# 9. Testing and acceptance

Define reproducible evidence-driven acceptance gates.

At minimum:

**G1 — Framework compatibility**

- Accepted framework baseline.
- API v3 admission.
- G-01 and required consequential-write gates satisfied.

**G2 — Authentication and tenancy**

- OIDC signup/login.
- Session persistence and revocation.
- Owner/member permissions.
- Cross-tenant access denial.
- RLS verification.

**G3 — Promise Ledger**

- Invoice extraction.
- Commitment recognition.
- State transitions.
- Evidence provenance.
- Duplicate detection.
- Correct monetary arithmetic.

**G4 — Gmail**

- Real authorized test mailbox.
- Read and incremental synchronization.
- Approved outbound send.
- Expired/revoked token recovery.

**G5 — Box and Pinecone**

- Real Box document upload/retrieval.
- Real Pinecone upsert/query/delete where required.
- Cross-tenant namespace isolation.
- Embedding dimension consistency.
- Citation/source provenance.

**G6 — Stripe and Resend**

- Actual Stripe test-mode subscription lifecycle.
- Verified and deduplicated webhooks.
- Actual Resend notification.
- Duplicate notification prevention.
- Bounce/complaint handling.

**G7 — Approval and security**

- Exact payload approval.
- Single-use enforcement.
- Expiry.
- Edit invalidation.
- Prompt-injection attempts.
- Zero unapproved external messages.

**G8 — Sprite lifecycle**

- Persistent state across sleep/restart.
- Scheduled wakeup.
- Recovery from transient failures.
- Personal Agent Sprite cannot access forbidden Connectors.

**G9 — SaaS and self-hosted reproducibility**

- Tenant provisioning.
- Suspension and deletion.
- Seeded judge sandbox.
- Documented self-hosted configuration.
- Taskfile-driven setup and verification.

Tests must distinguish synthetic fixtures, live provider calls, skipped tests and unverified assumptions. Never report a mock as a live success.

# 10. Seven-day delivery strategy

Separate two objectives:

**Seven-day POC:** A complete, reliable, end-to-end judge demonstration.

**Post-POC productionization:** OAuth public verification, customer-owned payment reconciliation and any remaining operational launch requirements.

Prioritize the POC as follows:

1. One real tenant and persistent personal Sprite.
2. Actual Gmail ingestion.
3. Evidence-backed Promise Ledger.
4. Actual Box storage.
5. Actual Pinecone semantic retrieval.
6. Contextual follow-up with owner approval.
7. Stripe subscription billing in test mode.
8. Resend transactional notification.
9. Scheduled wakeup, persistence and security demonstration.
10. Reproducible judge sandbox and self-hosting documentation.

Do not sacrifice end-to-end completion for peripheral features.

# 11. Required planning deliverables

Inspect the repository's existing conventions and create:

1. **Canonical implementation plan** — architecture, contracts, components, data model, interfaces, security boundaries and implementation sequence.
2. **Task tracker** — sequenced, independently verifiable tasks with priorities, dependencies, acceptance criteria and completion evidence.
3. **Architecture decisions** — preserve all existing approved decisions; identify only genuinely unresolved decisions.
4. **Test and acceptance plan** — explicit gates, fixtures, expected results and live integration checks.
5. **Seven-day execution roadmap** — critical path and deliverables per day.
6. **Operational and deployment plan** — managed SaaS and self-hosted profiles.
7. **Risk register** — structural blockers, external dependencies, security risks and production limitations.

Use existing repository naming, planning and documentation conventions. Do not create redundant documentation.

# 12. Execution instructions

- Inspect the entire relevant codebase and framework baseline before proposing abstractions.
- Reuse existing Miniapp Studio framework contracts.
- Do not modify Miniapp Studio.
- Do not implement CHASE.
- Do not deploy infrastructure or create external resources.
- Do not access, print or expose credentials.
- Do not assume integrations work without evidence.
- Do not invent framework APIs.
- Do not introduce unnecessary dependencies.
- Do not expand the product into a generic agent platform.
- Do not ask the owner questions that repository evidence can resolve.
- Escalate only structural blockers and decisions requiring owner authority.
- Keep the plan concise enough to execute but detailed enough to eliminate architectural guesswork.

## Definition of done

The implementation plan is complete when an independent coding agent can implement it autonomously, without redesigning the architecture or inventing critical business rules.

The plan must make clear:

- What to build.
- What not to build.
- Which framework contracts to use.
- Where every credential belongs.
- How tenant isolation is enforced.
- How every consequential action is authorized and reconciled.
- How the real integrations work.
- How the seven-day POC is demonstrated.
- What remains before public SaaS launch.

**The objective is not an impressive architecture exercise. It is to ship CHASE, prove consumer value, impress the judges through real sponsor integrations, and establish a credible foundation for a business.**

**My instruction:** Don't authorize implementation automatically when the plan is produced. First review its critical path, Phase 0 findings and seven-day feasibility. We should approve the plan only when there are no unresolved structural blockers.