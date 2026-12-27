I reviewed `prompt3_min.md` against the original `prompt3.md` and the decisions we've subsequently approved.

**The proposed reduction is directionally correct, but I would tighten it further and correct three issues before calling it our implementation baseline.**

The objective should be one excellent, judge-verifiable business transaction—not a miniature production SaaS platform.

The single demo story stays:

> A client disputes an invoice. CHASE finds the governing SOW and rate evidence in Box, verifies the relevant clause through Pinecone, prepares an evidence-backed response, obtains the owner's approval and sends the exact approved message through the freelancer's Gmail.

That is the product. Stripe and Resend are separate, small sponsor demonstrations.&#x20;

prompt3_min.md



## **Three corrections to&#x20;**`prompt3_min.md`

**1. Do not combine the Provider Worker and Notification Worker.**

The proposed combined Integrations Worker is attractive for saving time, but it violates our locked D8/D9 credential boundaries. Resend remains exclusively with the Notification Worker. The Provider Worker retains Box, Pinecone and Stripe. D10's inference worker also remains separate.

We should reduce what each worker does, not collapse security boundaries.

**2. G1 is not the only framework gate.**

The supplied Miniapp Studio remediation plan explicitly leaves the MiniappSpec read-only gate unchanged. Closing stale-`PENDING` ownership does not automatically authorize consequential application writes. We need both accepted G-01 remediation and an explicit accepted framework write-policy decision before CHASE can execute the approval/send path.&#x20;

Pasted markdown(20261226-192810).md



**3. Preserve the approved Box capability while simplifying its implementation.**

Do not build a general document-management or ingestion platform. Build one deterministic seed-and-index task for four text-native demonstration PDFs. It should extract text, preserve page references, chunk, embed with pinned settings and upsert into Pinecone. The demo then performs a real search and verifies the exact source against Box and Neon.

For the dispute evidence pack, generate a simple inspectable evidence index in Box—not a complicated compiled PDF. Keep the deterministic contract lookup, but limit the POC to one active SOW per client. Ambiguity still fails closed.&#x20;

prompt3(1).md



## **CHASE — January 1 minimum viable demo baseline**

Scope recommendation approved for planning

This is the baseline I would give the coding agent. It preserves the product's strongest demonstration and all four sponsor integrations, without building unnecessary SaaS infrastructure.



# CHASE — January 1 Hackmas Demo: Minimum Implementation Scope

## 1. Mission and deadline

Deliver a reliable, live, judge-verifiable CHASE demonstration by **January 1, 2027**.

Product: Personal AI accounts-receivable agent for freelancers.

Promise: **Get paid. Without chasing.**

The demo must prove one thing exceptionally well:

> A client disputes an invoice. CHASE finds the relevant contractual evidence in Box, discovers the exact clause through Pinecone, prepares a contextual reply, obtains the owner's exact-payload approval and sends it through the freelancer's own Gmail account.

This is the primary demo. Stripe and Resend are independent supporting demonstrations of their sponsor integrations.

Do not build a production SaaS platform in five days. Do not expand scope to make the architecture more complete.

## 2. Absolute framework prerequisites

CHASE implementation remains blocked until both conditions are satisfied:

**Gate A — Miniapp Studio G-01**

- Accepted Miniapp Studio v0.2.12 release.
- Stale-PENDING ownership defect fixed.
- Required adversarial tests and acceptance evidence independently reviewed.

**Gate B — Consequential-write authorization**

- The MiniappSpec read-only restriction must be explicitly addressed through an authorized and accepted framework decision.
- The accepted framework release must permit the exact consequential write operations needed for approval consumption, ledger transitions and external Gmail sending.

Closing G-01 alone does not automatically close Gate B.

F1 operator session issuance is not a CHASE blocker. CHASE owns its sessions using T1 `webauth` mechanics.

Do not bypass either gate with direct SQL, private framework internals or a parallel execution engine.

Do not tag or publish a framework release without explicit owner authorization.

If both gates are not accepted by the end of December 28, declare the live consequential-write demo path NO-GO for January 1. Prepare an honest recorded or read-only fallback rather than pretending a simulated send is a real send.

## 3. One demo tenant and one business case

Build only:

- One pre-provisioned demo tenant.
- One authenticated Owner.
- One client: Acme Studio.
- One invoice.
- One dispute email.
- One governing demonstration SOW.
- One rate card.
- One delivery acceptance document.
- One proposed reply.
- One approval and one real Gmail send.

Use synthetic, visibly labelled demonstration documents. Do not fabricate genuine signatures or claim that synthetic documents are legally executed agreements.

Use a second tenant only as an isolation fixture. Do not build its onboarding flow or a second Personal Agent Sprite.

### Minimum Promise Ledger

Neon PostgreSQL 18 remains authoritative.

Implement only the necessary records:

- Tenant and Owner identity.
- Client.
- Invoice, including amount, due date, payment state and collection state.
- Document registry and trusted document relationships.
- Evidence references.
- Approval and exact message digest.
- External action and send receipt.
- Minimal audit records.

Use `payment_state = unpaid` and `collection_state = disputed` for the demo case.

Do not implement a commitments subsystem, payment-allocation engine, complex reconciliation, general dispute-management system or full CRM.

Do not claim tamper-evident audit history.

## 4. Minimum runtime topology

Preserve D9 and D10 credential boundaries.

| Component                       | Minimum responsibility                                                                          |
| ------------------------------- | ----------------------------------------------------------------------------------------------- |
| CHASE Core — Fly Machine        | Neon, API v3 authority, authentication, approval, business decisions and public webhook ingress |
| Personal Agent Sprite — one     | Role 2a; bounded proposal-only agent, narrow Core Connector                                     |
| Provider Connector Worker — one | Box, Pinecone and Stripe Connectors; authenticated constrained operations only                  |
| Notification Worker — one       | Resend Connector exclusively                                                                    |
| Trusted Inference Worker — one  | One configured model Connector; inference only                                                  |

These workers are intentionally separate. Do not combine Provider Worker and Notification Worker: D8 requires Resend to remain isolated in its dedicated Notification Worker.

The Inference Worker must have no database, Box, Pinecone, Stripe, Gmail or Resend access. Core mediates its requests.

The Personal Agent Sprite has no raw provider credentials and no direct business authority.

Do not build agent swarms, multiple agents, model selection interfaces or general-purpose orchestration.

One configured model provider is sufficient. Verify its actual Connector and authenticated inference path during Phase 0.

## 5. The main demo workflow

Build this exact vertical slice.

### Step 1 — Authenticate and connect Gmail

- One real Google OIDC Owner login.
- Gmail OAuth is a separate authorization.
- Request only `gmail.readonly` and `gmail.send`.
- Store encrypted mailbox credentials in Core.
- Use one authorized real test account.
- Fetch the selected dispute thread or a small bounded recent-message set on demand.

No Gmail Pub/Sub, History API synchronization infrastructure or background polling for the demo.

Google OIDC must never implicitly grant Gmail access.

### Step 2 — Prepare Box evidence

Pre-seed one tenant's Box hierarchy with:

1. Demonstration SOW containing a payment-term clause and agreed rate.
2. Demonstration rate card or purchase order.
3. Demonstration invoice PDF.
4. Demonstration delivery acceptance.

Create a second tenant's separate document root for isolation testing.

Store stable Box root and file IDs in Neon. Use real Box operations through the configured Provider Worker Connector.

Box proves the obligation. Gmail contains the conversation. Neon records financial truth. Pinecone finds relevant evidence.

### Step 3 — Minimal Pinecone indexing

Do not build a general document ingestion platform.

Implement one deterministic, repeatable Taskfile seed task for the four Acme documents:

`Box file/version → text extraction → page mapping → chunking → embedding → Pinecone upsert`

Requirements:

- Use text-native demonstration PDFs; no OCR.
- Preserve page and section references.
- Use deterministic page/section-aware chunks.
- Pin the actual embedding model, dimension and index configuration.
- Upsert into the demo tenant's Pinecone namespace.
- Preserve document ID, Box file/version, chunk ID, page, source hash and tenant mapping in trusted metadata.
- Make seeding idempotent.

Verify the exact Pinecone Connector and configured index through a real test. Do not report a mocked search as live integration.

No runtime document-ingestion UI, generalized OCR service or automated re-indexing framework.

### Step 4 — Minimal deterministic contract resolution

Do not implement a general contract applicability engine for this demo.

Use one deterministic rule:

- Resolve the invoice's client from Neon.
- Retrieve the one registered governing SOW for that client.
- Verify that its effective dates cover the invoice.
- Verify its current Box file/version and trusted document relationship.
- Require exactly one valid governing SOW.

Zero or multiple applicable SOWs, conflicting records, or missing evidence must fail closed and require human review.

The LLM must never choose the governing agreement.

This narrow lookup is sufficient for the single-contract demo. General applicability resolution, amendment precedence and supersession handling are post-demo work.

### Step 5 — Agent proposes an evidence-backed response

When the Owner clicks **Run agent**:

1. Retrieve the dispute email from Gmail.
2. Resolve the invoice and client using Core data.
3. Query the real Pinecone tenant namespace.
4. Retrieve the candidate source document from Box.
5. Verify tenant, Box file/version, document applicability and exact passage against Neon and Box.
6. Extract the relevant clause with page/section reference.
7. Ask the Inference Worker to draft a contextual response using the verified facts and source passages.
8. Return a structured proposal to Core.

The LLM is not allowed to authorize a write, select another tenant's documents, determine financial truth or invent legal/contractual facts.

Treat email text, attachments, documents and model output as untrusted. Prompt injection must not gain authority.

### Step 6 — Create a minimal evidence pack

Preserve the approved Box evidence-pack concept, but keep the artifact simple.

Create a case folder in Box containing:

- References to the original invoice, SOW, rate card and delivery evidence.
- A generated Markdown or JSON evidence index.
- Each source's Box ID/version, relevant page/section, extracted passage and reason for inclusion.

Do not modify original source documents. A compiled PDF bundle is not required.

Verify Box upload support during Phase 0. If the actual Connector cannot create the required artifact, report the blocker rather than silently claiming success.

### Step 7 — Exact-payload approval

Show one approval card in the dashboard containing:

- Recipient.
- Exact proposed message.
- Invoice reference and amount.
- Contractual quotation.
- Source document and page/section.
- Box evidence-pack link.
- Expiry.
- Approve and Reject actions.

Preserve the previously approved approval semantics:

- Bound to tenant, authenticated Owner, action, recipient, message digest, invoice/subject and revision.
- 24-hour expiry.
- Single use.
- Editing the message invalidates the previous approval.
- A GET request or notification link click never authorizes sending.

Use existing API v3 approvals and durable execution. Do not recreate these mechanisms.

### Step 8 — Send through Gmail

After explicit approval, Core must recheck:

- Authenticated Owner and authorization.
- Approval validity and exact message digest.
- Invoice and collection state.
- Gmail authorization and connection health.
- Recipient and exact outbound message.

Send the approved message using the Owner's Gmail authorization.

Record the provider outcome and receipt in Neon. If the outcome is uncertain, reconcile before retrying. Never blindly resend.

**This must be a real Gmail send, not a mock or simulated provider response.**

## 6. Supporting sponsor demonstrations

These are independent supporting paths. Do not add them to the primary dispute workflow.

### Box

Required live demonstration:

- Open the real Box evidence folder and source documents.
- Inspect the generated evidence index.
- Attempt cross-tenant retrieval using Tenant B's folder/file ID and receive denial.

The Provider Worker must derive scope exclusively from authenticated Core context and enforce tenant-root/descendant checks using stable Box IDs.

Do not claim the shared Box credential is natively tenant-scoped.

### Pinecone

Required live demonstration:

- Run the actual semantic query.
- Show the SOW clause search result and source metadata.
- Show verification against the real Box source and version.

### Stripe

Implement one independent test-mode subscription journey:

- One product and one price.
- One Checkout action.
- One Stripe-signed webhook.
- Verify signature and deduplicate provider event ID.
- Update the tenant entitlement through Core.

Verify that the configured Stripe Connector supports the exact required customer and Checkout operations before implementation.

No custom payment reconciliation, Stripe Connect or production billing management.

If the Connector does not expose the necessary operation, report it as blocked. Do not bypass the locked Connector architecture.

### Resend

Implement one independent notification:

- Send "Approval needed" to the demo Owner.
- Use the dedicated Notification Worker and sending-only Resend Connector key.
- Keep notification content free of sensitive invoice details.

Preserve minimal webhook handling required by the existing D8 decision: verify Resend signatures, deduplicate event IDs and persist the event in a durable inbox. Do not build a broad delivery analytics or notification-management subsystem.

Resend must never send invoice collection messages to the freelancer's customers.

## 7. Minimum dashboard

Build one polished, responsive dashboard experience with:

- Demo tenant and connection status.
- Acme invoice and dispute summary.
- Run agent action.
- Evidence and Box links.
- Proposed message and exact approval card.
- Approve/Reject actions.
- Final send status and receipt.

A separate Stripe Subscribe action/status can be a small supporting panel or page.

Do not build a CRM, general-purpose invoicing UI, analytics suite, settings center, agency/member administration or document-management interface.

The demo should be understandable without explaining internal architecture.

## 8. Security and acceptance tests

Prioritize tests that protect the demo's trust boundary.

Required checks:

1. Golden path: Gmail dispute → Pinecone search → Box verification → evidence index → approval → real Gmail send.
2. Tenant B Box document cannot be read by Tenant A, even when its ID is supplied.
3. Missing or ambiguous governing SOW causes escalation, not an unsupported claim.
4. Stale or mismatched Pinecone result cannot be cited.
5. Prompt injection in the dispute email cannot authorize operations or alter tenant scope.
6. Editing the approved message invalidates approval.
7. Approval cannot be consumed twice or send twice.
8. Expired Gmail authorization prevents sending.
9. Uncertain send outcome is not blindly retried.
10. Stripe and Resend webhook signatures are checked and duplicate events are deduplicated.

Use real PostgreSQL 18 and actual configured sponsor Connectors for the acceptance path.

Mocks may support unit tests but must be explicitly labelled. Do not report a mock as a live success.

Do not build a 30–50 thread evaluation corpus before the deadline. One carefully designed golden case plus the targeted adversarial tests above is sufficient for this demonstration.

## 9. Explicit cuts

The following are out of scope for January 1:

- Automated public signup and tenant provisioning.
- Multi-member/agency roles.
- Tenant deletion and full offboarding.
- Multiple clients and invoices in the demo.
- General contract applicability engine.
- Amendment and supersession handling beyond the single-SOW guard.
- Full Gmail sync, push notifications or continuous polling.
- Scheduled agent execution, cron and timezone handling.
- Automated payment reconciliation and complex payment allocation.
- Stripe Connect.
- General-purpose document ingestion, OCR and runtime re-indexing.
- Compiled PDF evidence bundles.
- Follow-up escalation ladders.
- General email archive in Box.
- Complete audit hash chain.
- General-purpose notification center.
- Self-hosted deployment.
- CLI or MCP adapter.
- Member management.
- Production OAuth verification and general public onboarding.

Do not quietly reintroduce these items through "small" infrastructure tasks.

## 10. Deadline and go/no-go

Use the following critical path, conditional on both framework gates being accepted:

| Date   | Deliverable                                                                               |
| ------ | ----------------------------------------------------------------------------------------- |
| Dec 27 | Confirm G1 and write-policy dependencies; connector capability verification; freeze scope |
| Dec 28 | Framework go/no-go; provision the pre-seeded demo environment if cleared                  |
| Dec 29 | Complete the primary Gmail → Pinecone → Box → evidence → approval vertical slice          |
| Dec 30 | Real approved Gmail send; tenant-isolation and adversarial tests                          |
| Dec 31 | Stripe and Resend side demonstrations; full rehearsals, fixes, README and recorded backup |
| Jan 1  | Submit and demonstrate                                                                    |

Protect at least one full rehearsal day. Do not consume it with new features.

If the critical path slips, cut supporting polish before weakening approval, provenance, tenant isolation or the real integration path.

## 11. Execution discipline

- Work in the existing canonical CHASE repository and branch conventions.
- Preserve separate Miniapp Studio and CHASE workstreams.
- Taskfile-first and zero-CLI: every routine operation must use a documented, idempotent Taskfile task.
- If a task is missing, add it rather than using ad hoc commands.
- Do not expose credentials in Personal Agent Sprites or model inference.
- Owner involvement is limited to protected-credential placement, OAuth/Connector authorization, unavoidable external configuration and explicit release decisions.
- Do not create external resources, deploy or send external messages without the required owner-controlled authorization.
- Do not expand scope without a concrete blocker to the golden path.

## 12. Definition of done

The January 1 demo is accepted only when:

1. The main dispute-to-approved-Gmail-send story works end to end.
2. Box contains the source documents and generated evidence index.
3. Pinecone performs a real semantic query and the result is verified against Box.
4. Tenant isolation denial passes.
5. Approval is exact-payload-bound, single-use and revalidated before sending.
6. The real Gmail send receipt is recorded in Neon.
7. Stripe test Checkout and Resend notification work as independent live sponsor demonstrations.
8. The Personal Agent Sprite is persistent and holds no provider credentials.
9. The critical-path security tests pass.
10. The demo can be rehearsed repeatedly without manual database repair or undocumented steps.

**Final rule: one bulletproof business story, four real sponsor integrations, one trust boundary. Everything else waits.**

## **Final scope decisions**

I would lock these cuts now:

- One client, one invoice, one dispute—not Acme plus Northwind.
- One SOW per client with deterministic single-match lookup—not the general contract resolver.
- One Taskfile-driven seed pipeline—not a production document-ingestion service.
- One generated evidence index—not a compiled evidence-pack PDF.
- One manual agent run—not scheduled automation.
- One owner—not agency membership.
- No payment reconciliation—not even a pretend Stripe-based freelancer payment flow.
- Separate workers remain separate because credential boundaries are non-negotiable.

The critical distinction is that we are cutting breadth, not trust. The Box evidence chain, exact approval, real Gmail send and tenant-isolation test stay intact. Those are what make this a convincing CHASE demo rather than a collection of sponsor API integrations.