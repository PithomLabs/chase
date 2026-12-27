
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

Payment states:
`unpaid → partially_paid → paid`

Collection states include:
`not_due`, `due`, `overdue`, `promise_pending`, `promise_broken`, `disputed`, `paused` and `closed`.

Use integer minor currency units, never floating-point amounts.

LLMs interpret correspondence and propose facts. Deterministic Go code validates evidence, amounts, state transitions, authorization and next actions.

Every material fact must retain its provenance. Never infer that an invoice is paid solely from an email.

SQLite and Pinecone are not authoritative financial ledgers.

## 4. D9 topology and D10 inference decision

Preserve D9:

| Component | Responsibility | Credentials |
|---|---|---|
| Personal Agent Sprite, one per tenant | Role 2a; proposes and assists | Narrow Connector to CHASE Core only |
| CHASE Core, Fly Machine | Role 2b; business authority, ledger, approvals, RLS and durable execution | CHASE-owned secrets and persistent data |
| Provider Connector Worker, one per deployment | Trusted infrastructure; executes constrained provider operations | Box, Pinecone and Stripe Connectors |
| Notification Worker, one per deployment | Trusted infrastructure; CHASE notifications | Resend Connector exclusively |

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



## prompt

did we consider below already? if not yet, it must be incorporated in our design plan now, consolidate where net valid:

one more thing: what exactly do we need to put in Box as part of this demo, the email corpus being used for testing or do you have more compelling use cases in mind: Box should not be the **backup of the email corpus**. That is the weakest possible use — it proves nothing that Gmail doesn't already prove, and it wastes a sponsor integration on a passive store.

Box should be **the authoritative repository of the documents that establish why a client owes money** — the contracts, SOWs, purchase orders, and signed terms that turn "I think you owe me" into "you agreed to this."

---

## The compelling Box use cases for CHASE (ranked)

### 1. Contract-to-invoice evidence chain (strongest)

This is the one that makes judges lean forward.

**What goes in Box:**
- The signed SOW or contract for each client (PDF)
- The purchase order or rate card that applies
- Any amendment or change order

**What the agent does:**
- When an invoice is flagged overdue or disputed, the agent **retrieves the governing contract from Box** and attaches the exact clause to the follow-up — "Per §4.2 of the signed SOW dated 12 Dec, payment is due Net-14."
- If a client disputes the amount, the agent pulls the rate card and the change order from Box and drafts a response citing both.
- The follow-up draft in the approval card shows the **contract reference**, not just the invoice number.

**Why this wins:**
- It turns "another reminder" into **evidence-backed collections** — the thing freelancers do badly by hand and agencies do with expensive legal help.
- It is a genuinely agent-shaped job: the agent needs to know *which document applies* and *which clause supports the claim*, not just that a file exists.
- It makes Box load-bearing. Remove Box, and the agent can still chase, but it cannot prove.

**Demo moment:** client replies "we never agreed to that rate." Agent pulls the SOW from Box and the rate card from Box, shows both in the approval card, and the reply says "per the rate card in your SOW, §3.1, the agreed rate is $X."

---

### 2. Tenant-isolated client document vault (the "why Box for SaaS" moment)

**What goes in Box:**
- One folder tree per tenant: `/CHASE/{tenant}/clients/{client}/contracts/`, `/invoices/`, `/correspondence/`

**What the demo shows:**
- Tenant A's agent retrieves documents only from `/CHASE/tenant-A/...`
- A cross-tenant retrieval attempt returns nothing — **Box connector access is scoped to the tenant's folder root**
- The agent cannot list or read another tenant's folder, regardless of what it is asked

**Why this wins:**
- It demonstrates **tenant isolation at the document layer**, which is a real SaaS requirement, not a demo trick.
- It proves Box is being used as a *per-customer repository*, not a single shared bucket.

---

### 3. The "collections evidence pack" on dispute

**What goes in Box:**
- Invoice PDF
- Contract / SOW
- Delivery proof (the email confirming work was accepted, the milestone sign-off, the timesheet)
- Payment history

**What the agent does:**
- When a client **disputes**, the agent does not send another reminder. It assembles a **dispute evidence pack** in Box — a folder or a single PDF bundle — containing every document that supports the claim.
- The approval card shows the pack: "Dispute response prepared. Evidence pack: SOW, invoice, delivery confirmation, payment history. Approve to send."

**Why this wins:**
- Disputes are the highest-stakes, lowest-frequency moment in receivables — exactly where an agent is most valuable and where a freelancer most needs help.
- It is a **verifiable artifact** a judge can open in Box and inspect.

---

### 4. Follow-up history as a durable record (secondary)

**What goes in Box:**
- A copy of every approval card and every sent follow-up, filed under the tenant's client folder

**Why it matters:**
- If a relationship sours or a debt is escalated, there is a **complete, timestamped record** in Box of what was said and when.
- It also survives the Sprite being reset — the ledger is in Neon, but the **documents** are in Box.

---

## The recommended Box content for the demo

| Folder | What to put in it | Why |
|---|---|---|
| `/CHASE/demo-tenant/clients/acme-studio/contracts/` | A signed SOW (PDF) with Net-14 terms and a rate clause | The contract-to-invoice evidence chain |
| `/CHASE/demo-tenant/clients/acme-studio/purchase-orders/` | A PO or rate card | Proves the amount is agreed |
| `/CHASE/demo-tenant/clients/acme-studio/invoices/` | The invoice PDF that was emailed | The claim document |
| `/CHASE/demo-tenant/clients/acme-studio/delivery/` | A short delivery confirmation / acceptance email (PDF) | Proves the work was accepted |
| `/CHASE/demo-tenant/clients/northwind/...` | A second client with a different contract | Shows multi-client organization |
| `/CHASE/other-tenant/...` | A dummy tenant's folder | The isolation test — the agent must not be able to read it |

**Do not put the email corpus in Box as the primary content.** The email corpus belongs in Gmail (or the test inbox). Box's value is the **documents that establish the obligation** — contracts, POs, delivery proof — not the correspondence that discusses it.

---

## The one-sentence rule

**Box is where CHASE keeps the documents that prove the debt exists — contracts, rate cards, delivery confirmation — so the agent can chase with evidence, not just reminders; Gmail is where the conversation happens; Pinecone is how the agent finds the right document without knowing which folder it lives in.**


## answer

**Partially, but not sufficiently.** The previous design mentioned storing contracts, invoices and evidence in Box, but it did not make Box's role in proving the underlying debt a first-class product capability. That is an important omission.

I recommend incorporating this. The strongest concept is **evidence-backed collections**, not simply document storage.

## **What we should adopt**

| Proposed use case                    | Decision             | Treatment                                          |
| ------------------------------------ | -------------------- | -------------------------------------------------- |
| Contract-to-invoice evidence chain   | Adopt — primary      | Core product capability                            |
| Tenant-isolated document vault       | Adopt                | Security requirement and demo                      |
| Collections evidence pack on dispute | Adopt — primary demo | Generated, inspectable artifact                    |
| Follow-up history in Box             | Narrow adoption      | Archive selected material evidence, not everything |

There are three important architectural refinements.

**First, separate the three sources of truth.**

- **Box:** Original documents proving the obligation: contracts, SOWs, POs, rate cards, amendments, invoices and delivery acceptance evidence.
- **Gmail:** Actual client correspondence and sent messages.
- **Neon:** Financial facts, document relationships, approvals, collection state and audit records.

**Pinecone is the discovery mechanism**, not another source of truth. It helps locate relevant documents, but the agent must verify the exact document and version against Box and trusted Neon metadata before citing it.

**Second, tenant isolation must be enforced by the Provider Worker.** We already decided that the Box Connector is shared at deployment level. We must not assume its credentials natively restrict access to a tenant's folder. Core must supply authenticated tenant context, and the Worker must enforce access using registered Box folder IDs and descendant checks. A cross-tenant access attempt must fail closed.

**Third, not every email belongs in Box.** Gmail remains the correspondence source. A particular email confirming work acceptance can be preserved as an evidence snapshot in Box when needed for a dispute. Do not back up the entire email corpus.

## **Consolidated Box design — add to the CHASE plan**

The following should replace the existing Box subsection in the implementation-plan prompt and add its acceptance requirements.



# Box — Authoritative Obligation Evidence Repository

## Product purpose

Box is CHASE's authoritative repository for the documents that establish why a client owes money.

It is not an email-corpus backup or a passive file attachment store.

**Governing principle: Box proves the obligation; Gmail contains the conversation; Neon records the financial truth; Pinecone finds the relevant evidence.**

The primary business capability is evidence-backed collections: CHASE must retrieve the applicable contractual terms, establish their relationship to an invoice and prepare a follow-up or dispute response grounded in actual evidence.

## 1. Documents stored in Box

For each tenant and client, organize:

- Signed contracts and Statements of Work (SOWs).
- Purchase orders and applicable rate cards.
- Amendments and change orders.
- Invoice PDFs.
- Delivery evidence, milestone acceptance and sign-offs.
- Relevant timesheets or completion records.
- Selectively preserved correspondence evidence, such as a client's explicit acceptance of completed work.
- Generated collections and dispute evidence packs.

Do not copy the entire Gmail corpus into Box.

Gmail remains the canonical source for conversations. Any email preserved in Box must have provenance linking it to the original Gmail message, including message ID, thread ID, sender, timestamp and content hash where available.

## 2. Document hierarchy

Use a tenant/client organization such as:

- `/CHASE/{tenant}/clients/{client}/contracts/`
- `/CHASE/{tenant}/clients/{client}/purchase-orders/`
- `/CHASE/{tenant}/clients/{client}/amendments/`
- `/CHASE/{tenant}/clients/{client}/invoices/`
- `/CHASE/{tenant}/clients/{client}/delivery/`
- `/CHASE/{tenant}/clients/{client}/correspondence-evidence/`
- `/CHASE/{tenant}/clients/{client}/cases/{invoice}/evidence-pack/`

Use stable Box folder and file IDs in Core. Paths and folder names are organizational conveniences, never authorization boundaries.

## 3. Contract-to-invoice evidence chain

This is the primary Box-powered business capability.

When an invoice becomes overdue, disputed or otherwise requires contextual follow-up:

1. Resolve the invoice, client and applicable project in the Promise Ledger.
2. Identify potentially governing contracts, SOWs, purchase orders, rate cards and amendments.
3. Resolve applicability using client/project relationships, effective dates, revisions and relevant invoice dates.
4. Search for relevant document sections using Pinecone.
5. Retrieve and verify the exact source document and version from Box.
6. Extract the relevant clause or supporting passage, preserving page, section and document references.
7. Present the supporting evidence to the agent and include it in the proposed follow-up.
8. Show the evidence references in the approval card.

A proposed follow-up must be able to identify:

- Which agreement applies.
- Which clause supports the payment terms or amount.
- Which invoice is involved.
- Which document version and page/section support the assertion.
- Whether an amendment or newer agreement changes the original terms.

For example:

"Per section 4.2 of the applicable SOW, payment is due within 14 days of invoicing."

The agent must not invent contractual provisions, assume a document is signed, or select an obsolete agreement when a newer amendment applies.

If evidence is missing, contradictory, ambiguous or insufficient, the agent must disclose that limitation and avoid making an unsupported assertion. Escalate the case for human review rather than inventing certainty.

## 4. Dispute evidence pack

This is the primary demonstration artifact.

When a client disputes an invoice or contractual amount, CHASE should prepare a structured evidence pack in Box.

The pack may contain:

- The relevant invoice PDF.
- The applicable contract or SOW.
- The purchase order or rate card.
- Applicable amendments or change orders.
- Delivery confirmation or acceptance evidence.
- Relevant payment history or allocation references.
- A generated evidence index listing each source document, its Box ID/version, relevant page or clause and why it supports the claim.

Preserve original source documents. Do not silently modify them while creating a pack.

Prefer a structured Box folder and an inspectable evidence index. A single compiled PDF is optional and must not be assumed until the available tooling is verified.

The corresponding CHASE approval card must show the pack and identify its supporting evidence.

Approval authorizes the proposed external response, not an unverified financial or legal conclusion.

## 5. Tenant isolation

The Provider Connector Worker is shared across the deployment and holds the Box Connector.

It must never derive tenant authority from an agent-provided tenant ID, a user-supplied Box path or a document search result.

Required controls:

- Core authenticates the request and supplies trusted tenant context.
- Core maintains the authorized Box root folder ID for each tenant.
- Worker resolves the authorized tenant root using trusted Core context.
- Every list, read, download, create, upload and other supported operation is checked against the tenant's registered root and allowed descendants.
- Use stable Box folder/file IDs and verify actual parent/descendant relationships.
- Reject arbitrary paths and resource IDs that escape the authorized tenant root.
- Never reveal another tenant's document metadata or search results.
- Fail closed when ownership, folder membership or resource identity cannot be established.

Do not claim the Box Connector's credential is natively tenant-scoped unless actual provider configuration proves it.

Distinguish application/Worker-enforced tenant isolation from Box-provider-level credential isolation. Document the residual risk if the shared Connector credential can access all tenant folders.

Acceptance includes a negative test: Tenant A's agent must be unable to retrieve, list, inspect or modify Tenant B's documents, even when it knows the other tenant's folder or file ID.

## 6. Neon and Pinecone responsibilities

Neon remains authoritative for financial information and the document registry.

Maintain the metadata needed to link documents to clients, projects, invoices, contractual relationships and evidence records. Include stable Box IDs, document type, version, effective dates, status, provenance and content hashes where available.

Pinecone stores derived searchable representations, using the established tenant namespace strategy.

Index metadata should retain enough information to resolve every search result to its tenant, document, Box file/version and extracted-text location.

A Pinecone result is only a candidate. Before using it:

- Check that the document belongs to the authenticated tenant.
- Check that the document is still applicable and not superseded.
- Verify the current document identity/version against trusted metadata.
- Retrieve the exact source from Box.
- Preserve the clause/page/section reference in the evidence presented to the user.

Stale or missing index records must not become authoritative evidence.

## 7. Follow-up and approval archives

Neon holds approval and action metadata, exact-payload digests, state transitions and application audit records.

Gmail holds original incoming and sent correspondence.

Box may retain selected final correspondence and evidence artifacts when doing so supports a dispute or later escalation. Do not archive every approval card and email by default.

Do not represent application-level append-only audit records as tamper-evident.

## 8. POC seed dataset

Create clearly labelled synthetic demonstration documents. Do not fabricate real signatures or present simulated agreements as genuine executed contracts.

Use a small but convincing dataset:

**Acme Studio**

- Demonstration SOW with Net-14 payment terms and an agreed rate clause.
- Demonstration purchase order or rate card.
- Demonstration invoice PDF.
- Demonstration amendment or change order, if used to test conflicting terms.
- Delivery acceptance evidence.

**Northwind**

- A second client with different payment terms and pricing to prove CHASE resolves the correct client-specific agreement.

**Second tenant**

- A dummy tenant with its own documents, used exclusively for cross-tenant isolation tests.

Use Gmail/test inbox messages for the actual correspondence corpus. Preserve only specifically relevant acceptance correspondence as an evidence artifact when needed.

## 9. POC demonstration sequence

The primary demonstration should show:

1. Gmail contains an overdue invoice and a client dispute: "We never agreed to that rate."
2. CHASE identifies the correct client and invoice.
3. Pinecone locates the applicable SOW and rate card.
4. Provider Worker retrieves and verifies the exact Box documents.
5. CHASE identifies the relevant contractual clause and resolves whether an amendment affects it.
6. CHASE assembles an evidence pack in Box with an inspectable index.
7. The dashboard approval card displays the proposed response, invoice, contractual evidence, delivery confirmation and evidence-pack reference.
8. The authorized owner approves the exact message.
9. Core rechecks the relevant state and Gmail authorization, then sends through the customer's Gmail connection.
10. The resulting action and evidence references are recorded in Neon, Gmail and the relevant Box case folder.

Also demonstrate that Tenant A cannot retrieve Tenant B's documents.

## 10. Connector verification and acceptance

Before claiming Box integration success, verify the actual configured Connector and its endpoint allowlist.

Test at least:

- Folder creation and listing.
- File upload and download.
- File retrieval and metadata/version inspection, if supported.
- Required file search or listing operations.
- Tenant-root and descendant checks.
- Cross-tenant denial.
- Evidence-pack creation and retrieval.
- Recovery after interrupted or duplicate operations.

Do not assume that a documented Box API operation is exposed by the configured Connector.

The POC must prove one end-to-end contract-backed collections/dispute workflow and one cross-tenant denial using the actual configured Box Connector.

If a required operation is unsupported, report the exact limitation and block the dependent capability rather than silently substituting mocks.

## 11. Scope priorities

**POC priorities:** contract-to-invoice evidence chain, dispute evidence pack, tenant isolation, and accurate source provenance.

**Secondary/post-POC:** expanded correspondence archiving, comprehensive document lifecycle automation, additional signature/document-management integrations and advanced evidence-pack formatting.

## **The demo I would build**

[Editable Statement of Work Template, Scope of Work, Freelancer SOW, Project Outline, Project Management, Project Scope, Canva Template - Etsy](https://images.openai.com/static-rsc-4/lmcq31Hac5ClNKslP3W7ul0EuyrBaQAZIZZuGMv_sNgoUGWO5EayO8RdeEHBRKNxydvYbcGj3t-LHwx2J3v_zOy8t-bbhFuoi-tJaYiOVQBHXORnZSuuD3i_-fAeD2x23Nz-pytR9aOj9WG8B-nSBCpI-m2K-izs-NRuapRF2GY?purpose=inline)

**1. Acme Studio SOW**

Demonstration Net-14 terms and a contractual rate clause.

[Free Purchase Order Template](https://images.openai.com/static-rsc-4/RAZM6JbCu-spnzuqatnkNaYxPsjQVhK9nF9bZqHMNIh_GgQEYhoB1706s38a_3LXZRPpUhQJ2K2CATmqtMRSu70Z4hBwXkDayjEy7WhuEXQdFuy-oUHgadal4V-79yFfccsoPSDub3St92kmEJ4-bHXtxm_wqBxrpcbdkN9ne44?purpose=inline)

**2. Purchase order and invoice**

The agreed price and actual amount being collected.

[Milestone Signoff Document Template | PDF](https://images.openai.com/static-rsc-4/oAf4dO0b-Ar0kJJPHqJuTDG09DqBEdeD16_arGaCei7dyCc8-JFrfgHD3BKy_iSR99Gwg8cDbpuvMxdxB9C6x8gWUjqQO-TS-kiNb2MlJIFZaC2exZB6MftAORWShUFt3UA5gb7JWDSHUmT01nCKDDMp0YxgRWV8ssB4TAvL34c?purpose=inline)

**3. Delivery acceptance**

Evidence that the contracted work was delivered and accepted.

[5 Essential Trial Guide Tools Every Young Litigator Should Have in The – eLEX Publishers](https://images.openai.com/static-rsc-4/5mEnqIxyJRWyuGDdxQtMT5UVR4GTBEFVs-ikkbAf-BzKeMbsGZiE2Lul56OtAA6p1Wwn1Jn-8zLf9iJpBwQ2eWOb4oKVnvoV_9zhsc9PEGGMAoYdonOyYm2A8Wuy840Cz06zNT-_Kb8fZhcUt9Ju6GeuSC4hZJU0pPE6u5gA0lc?purpose=inline)

**4. Generated dispute evidence pack**

The actual artifact CHASE creates and the judge can inspect in Box.

**My recommendation:** Make the dispute evidence pack the signature Box demonstration, supported by contract-to-invoice retrieval. Tenant isolation is a mandatory security demonstration. Follow-up archival can wait.

This makes the integration commercially meaningful: CHASE isn't simply reminding someone to pay; it is assembling the evidence that explains why they owe the money.&#x20;


**Approved. No structural blockers.** I accept both implementation-plan notes as mandatory additions to the canonical Box subsection.

Add these two requirements to the CHASE prompt:



## Mandatory implementation details — Box evidence pipeline

### A. Deterministic contract applicability resolution

Contract applicability must be resolved by deterministic Go logic in CHASE Core, never delegated to the LLM.

Implement an auditable resolution process:

1. Authenticate tenant context and identify the client associated with the invoice.
2. Resolve the applicable project or engagement.
3. Retrieve candidate contracts, SOWs, POs, rate cards and amendments from trusted Neon document relationships.
4. Filter candidates using their effective dates and the invoice's relevant date.
5. Resolve document revisions and explicit supersession relationships.
6. Determine which agreement and amendments govern the invoice.
7. Verify that the selected source documents and versions still exist in Box.
8. Return the governing document references and applicable clauses, with provenance.

The implementation must define precedence rules for overlapping documents, amendments, conflicting terms and missing effective dates.

**Ambiguity rule:** If applicability cannot be established deterministically, or multiple conflicting governing documents remain, fail closed and escalate to human review. Never let the LLM select an agreement by plausibility.

The LLM may interpret retrieved clauses and propose their relevance. It cannot establish contractual applicability or override deterministic resolution.

Add tests for overlapping contracts, superseded SOWs, amendments, retroactive changes, missing dates, conflicting rate cards and invoices spanning agreement revisions.

### B. Document extraction and indexing pipeline

Implement an explicit, recoverable document ingestion pipeline:

`Box file/version → text extraction → normalization and page mapping → chunking → embedding → Pinecone upsert`

Requirements:

- Retrieve the source file and version from Box.
- Extract PDF text using a verified, available extraction component. Define when OCR is necessary for scanned documents; do not assume OCR capability without verifying the actual implementation path.
- Preserve page numbers, section headings, offsets and source-document provenance.
- Normalize text without losing its relationship to the original document.
- Chunk documents using a documented, deterministic strategy that preserves clause and page boundaries where practical.
- Pin the embedding model identifier, dimension and relevant configuration.
- Upsert vectors into the authenticated tenant's Pinecone namespace.
- Retain stable references linking every indexed chunk to its tenant, Box file ID, source version, chunk ID, page/section and content hash.
- Record ingestion status and failures durably in Neon.

The indexing process must be idempotent and recoverable. Revisions, replacements and deletions must invalidate or supersede stale indexed representations.

**Reverse verification path:**

`Pinecone candidate → trusted Neon metadata → current Box file/version → exact source passage`

A search result is never evidence by itself. Before a clause is used in a recommendation, evidence pack or approval card, Core must verify tenant ownership, document applicability, source version and exact passage against the authoritative sources.

A stale, missing, superseded or inaccessible source must not be cited.

Acceptance requires an end-to-end test demonstrating that a clause discovered through Pinecone can be traced back to the exact current Box document, version, page and passage.

The canonical CHASE plan should now include these details, not defer them to an implementation agent's interpretation.

**Sequencing remains unchanged:** CHASE planning can continue, but CHASE implementation is still blocked until Miniapp Studio v0.2.12 closes and accepts G1/G-01.