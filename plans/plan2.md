## prompt

let us treat this project very seriously as I only have a week to finish it, imagine it as launching a real SaaS product, how do we integrate actual user email (e.g. Gmail), also I want to integrate Box and Pinecone (both have Fly Sprites 2 connectors), I want to use Miniapp Studio framework v0.2.11 with built-in multi-tenant support, Pinecone for vector search and Box for documents and stripe, I already have those 3 connectors configured in my Fly Sprites 2 dashboard, did we miss other crucial details at this critical design stage, now is the time to flesh out the design details before it gets expensive at implementation stage, let us make this question and answer until we agree to a plan


## answer

Yes. We have several important design decisions to settle before implementation. In particular, I would revise the previous CHASE architecture in five areas.
1. Gmail: build our own multi-tenant OAuth integration
Do not depend on Fly's Google Workspace Connector. It is unavailable in your dashboard, and Fly's published integration currently supports one Google account per organization anyway. 

Fly+1

Proposed implementation:
Customer clicks Connect Gmail

Google OAuth 2.0

Customer grants CHASE permission to access their Gmail account.

Miniapp Studio Core — Role 2b

Go OAuth callback, authorization-code exchange, encrypted per-tenant refresh token storage in Neon PostgreSQL.

Personal Sprite — Role 2a

Requests authorized mailbox operations through a tenant-scoped Core API. Never receives Gmail refresh tokens.


Use minimal Gmail scopes:
- gmail.readonly for reading correspondence and attachments.
- gmail.send for approved follow-ups.
Google classifies the first as restricted and the second as sensitive. Public production access requires OAuth verification; restricted-data processing can also require an independent security assessment. 

developers.google.com+2

For ongoing synchronization, use Gmail Push Notifications through Google Cloud Pub/Sub, Gmail History API for incremental synchronization, and daily watch renewal (mandatory at least every seven days). 

developers.google.com+1

Important: Google OAuth testing mode has a seven-day refresh-token expiration for external applications using these scopes. We can demonstrate Gmail integration in the POC, but must not confuse that with production-ready public OAuth authorization. 

developers.google.com

2. Correct separation of data responsibilities
I would make this a non-negotiable architecture decision.
Component	Responsibility	Source of truth?
Neon PostgreSQL 18	Tenants, invoices, commitments, payments, approvals, integration metadata	Yes
Box Connector	Original invoice PDFs, contracts, supporting documents	Yes, for files
Pinecone Connector	Semantic search over indexed documents and correspondence	No
Gmail	Original email correspondence	Yes, for email
Personal Sprite	Agent runtime, execution and persistent working environment	No, not for financial ledger
This corrects an earlier proposal: SQLite inside each Sprite should not be the authoritative financial ledger.

The agent must operate through Miniapp Studio API v3 and its tenant-authorized Core interfaces. No direct database handles in the agent process. 
3. Pinecone: tenant isolation must be enforced
Your uploaded Pinecone reference recommends one namespace per tenant within a shared serverless index.

That is the design I recommend.
CHASE shared Pinecone index
Namespace: tenant-001

Customer A's documents and correspondence

Namespace: tenant-002

Customer B's documents and correspondence

Namespace: tenant-003

Customer C's documents and correspondence


pinecone_multitenant.md
The tenant namespace must be derived from authenticated execution context, never supplied or selected by the LLM.

One additional design decision from your vector_abstraction.md: use Miniapp Studio's provider-neutral capability boundary, with Upsert, Query, Delete and Describe as generalized data operations. Keep index creation and configuration outside the runtime. Do not build a large multi-provider vector framework for CHASE's first release. 
vector_abstraction.md

Pinecone should retrieve relevant client conversations, contracts and historical commitments. It must never determine whether an invoice is paid; that belongs to deterministic ledger and payment reconciliation logic.
4. Box and Stripe: account ownership is critical
Your configured Fly Connectors hold organization-level integrations and credentials; they do not automatically establish individual customer OAuth identities. Fly allows access to be controlled by Sprite and connector policies. 

Fly.io+1

We need distinguish:

Box
- Platform-owned Box: CHASE manages a separate folder hierarchy per tenant.
- Customer-owned Box: each customer authorizes their own Box account using OAuth.
Box officially supports user OAuth, with access tokens associated with the user who granted authorization. 

Box Dev Docs+1

Stripe

There are two entirely different purposes:
- CHASE subscription billing: your Stripe platform account.
- Freelancer payment reconciliation: each freelancer's own Stripe account, requiring an individual account authorization mechanism such as Stripe Connect.
Your existing Stripe Connector should not be mistaken for multi-customer Stripe account connectivity. Fly's published Stripe Connector provides access to the configured account. 

Fly.io Changelog+1

5. Miniapp Studio version and framework boundary
I checked the actual PithomLabs/miniapp-studio repository.

There is a version discrepancy: its default branch README identifies the frozen framework contract as v0.2.10, and the v0.2.11 ref I attempted to retrieve did not resolve.

Also, Miniapp Studio is a framework and toolchain, not a hosted SaaS control plane. CHASE must own its tenant onboarding, account connections, billing, and application-specific control plane. The framework supplies the enforcement and execution machinery.

I do not want us designing against an assumed framework contract.
First decision to settle
This is the most consequential unresolved integration decision:

For Box and Stripe, are the configured connections intended to be CHASE-owned shared accounts, or should every freelancer connect their own Box and Stripe accounts?

My initial recommendation is platform-owned Box storage and Stripe for CHASE subscriptions, with customer-specific Stripe Connect deferred until the receivables integration is ready.

Let's settle this first, then address the remaining architecture decisions individually before producing the final implementation plan.


## prompt

my purpose of integrating Box and Stripe is to win the judges' heart (they are the sponsors of Fly Hackmas) and to show that our hackathon is in serious business, not mere demo, the demo should be easy for judges to test if they want to replicate it but more importantly, it should be SaaS-ready or ready for self-hosting for sole proprietors or agencies with multiple tenants, got it? Also Pinecone is there so we have serious chops to show off


## answer

Got it. I misunderstood the strategic purpose of the integrations. **Box, Stripe and Pinecone are both sponsor integrations and real architectural components.** We must demonstrate them meaningfully, not bolt them on for judging.

I am updating the design principles:

## **CHASE architecture — revised direction**

| Integration | Actual product responsibility                                                            | Judge-visible demonstration                                             |
| ----------- | ---------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Gmail       | Each user's actual mailbox through individual OAuth authorization                        | Connect Gmail, discover real invoices and client promises               |
| Box         | Document repository: invoices, contracts, evidence and generated claim/follow-up records | Upload, organize, retrieve and isolate tenant documents                 |
| Pinecone    | Semantic retrieval across historical invoices, correspondence and client commitments     | Ask contextual questions and retrieve relevant evidence with provenance |
| Stripe      | CHASE subscriptions, checkout, billing and subscription lifecycle                        | Subscribe, upgrade, cancel and verify billing events                    |

**Important distinctions:**

- Gmail OAuth tokens belong in the protected control plane, not the Sprite.

- Box uses tenant-specific folder roots and enforced access boundaries.

- Pinecone uses one namespace per tenant, with namespace selection derived from trusted tenant context.&#x20;

  pinecone_multitenant.md

- Stripe platform billing is separate from connecting freelancers' individual Stripe accounts for receivables.

- Vector operations should follow the provider-neutral Miniapp Studio capability architecture rather than introduce a separate Pinecone-only abstraction.&#x20;

  vector_abstraction.md



## **Deployment objective**

Two supported deployment profiles, one codebase:

1. **Managed SaaS:** We operate the infrastructure; customers connect their accounts.
2. **Self-hosted:** A freelancer or agency deploys CHASE into their own Fly organization and configures their own connectors and provider accounts.

Both should use Miniapp Studio's native multi-tenant framework capabilities. We should not recreate tenant isolation, authorization or durable execution.

The judge should be able to test a working hosted instance and reproduce the deployment through documented, Taskfile-driven setup.

## **First architectural decision**

We need to agree on what constitutes a tenant because it affects every integration, database boundary, Sprite and billing relationship.

My proposed definition:

**A tenant is one paying business workspace.**

- Freelancer: one tenant, usually one user.
- Agency: one tenant, multiple team members.
- Agency clients: records/projects within that tenant unless they independently require accounts, access isolation and billing.

One dedicated Sprite per tenant workspace.

**Do you agree with this tenant definition?**

This is the first decision I'd lock before proceeding to Gmail, Box and Pinecone integration contracts.



## answer

yes

Decision D1 — Locked

**Tenant = one paying business workspace.**

- Freelancer: one tenant, usually one member.
- Agency: one tenant, multiple members.
- Agency clients: projects/records within the tenant unless independent isolation is required.
- One dedicated persistent Sprite per tenant.
- Tenant owns its Box document hierarchy, Pinecone namespace, integrations and billing relationship.

## **Next decision: Gmail connection model**

My recommendation:

**Support multiple Gmail accounts per tenant, but launch with one connected mailbox per tenant for the first release.**

Examples:

- Freelancer: `me@gmail.com`
- Agency: `accounts@agency.com`, with additional mailboxes supported later.

Every mailbox gets its own OAuth authorization, securely stored in the control plane. The agent accesses it through tenant-scoped Core APIs, never holding OAuth tokens.

For agencies, authorized members should be able to manage mailbox connections according to their roles.

**Do you agree with this model?**


## prompt

yes but let us be focused on the end goals and not lose sight of it, we must not let this multi-tenant complexity get us too deep in the process and confusing forest for the trees, got it?


## answer

Absolutely. **End goal first; architecture serves the product, not the other way around.**

Our governing rules from here:

1. Every decision must support CHASE's core business outcome or a necessary security requirement.
2. Build the simplest production-credible solution using Miniapp Studio v0.2.11 and existing infrastructure.
3. Multi-tenancy must use framework capabilities, not become a separate engineering project.
4. Defer anything unnecessary for the first real customer and judge demonstration.
5. Every sponsor integration must contribute visible, meaningful product value.
6. Keep the seven-day deadline sacred.

We'll settle only consequential decisions, one at a time.

**Next milestone: a working CHASE SaaS, not an impressive architecture document.**&#x20;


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


## review

## Approval — no structural blockers

The document is a correct and substantial upgrade to the Box design. It makes Box load-bearing rather than decorative, and it does so with the right invariants.

**Why it lands cleanly:**

- **Correct separation of sources of truth** — Box proves the obligation; Gmail holds correspondence; Neon holds financial truth and the document registry; Pinecone is discovery. This is the right architecture and is consistent with everything locked previously (D5, D9, Pinecone-as-candidate).
- **Evidence-backed collections as the primary capability** — contract-to-invoice evidence chain and the dispute evidence pack are the right primary capabilities. They give Box a reason to exist beyond storage, and they give the demo its "wow" moment: the agent retrieves the *applicable clause*, not a reminder template.
- **Tenant isolation is honestly framed** — the document does not claim the shared Box connector credential is natively tenant-scoped. It requires Provider Worker enforcement of registered tenant roots and descendant checks, and it requires disclosure of the residual risk. That is the correct posture.
- **"Candidate, not truth" for Pinecone** — verify against Box and Neon before citing. Stale or missing index records must not become evidence. Correct.
- **Approval authorizes the external response, not a legal or financial conclusion** — the boundary is preserved and stated.
- **Scope discipline** — POC priorities are explicit (evidence chain, dispute pack, tenant isolation, source provenance); secondary/post-POC items are deferred (full correspondence archive, comprehensive document lifecycle, signature/DMS integrations, advanced pack formatting).
- **Synthetic fixtures, no fabricated signatures** — the seed dataset is labelled and honest.
- **Connector verification is a Phase 0 gate** — "do not assume a documented Box API operation is exposed by the configured Connector." Right posture; the plan can proceed without guessing.

**Two implementation-plan notes (not blockers, must appear in the plan itself):**

1. **Deterministic applicability resolution** must be specified in the plan, not left to the LLM — the exact algorithm for resolving which contract/SOW/amendment applies (client → project → effective dates → revision → invoice date → supersession), including what happens on ambiguity (fail closed → escalate). The document names the requirement; the implementation plan must name the mechanism.

2. **PDF/text extraction path** must be specified — for contract-to-invoice retrieval the agent needs extracted text to locate and quote clauses, and the extracted text must be indexed in Pinecone with a back-reference to the source Box document and version. That pipeline (Box file → text extraction → chunking → embedding → Pinecone upsert, and the reverse path for verification) needs to be an explicit component in the plan, with the embedding model/dimensions pinned (already flagged in the prior review).

Everything else in the document is coherent and ready to fold into the CHASE implementation-plan prompt as the canonical Box subsection. **Approved.**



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