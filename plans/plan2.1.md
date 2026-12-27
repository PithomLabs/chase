These are genuine design gaps. I agree they must be resolved before schema and implementation.

I propose one governing architecture:

Identity establishes authority → the Promise Ledger establishes facts → deterministic policy establishes the next action → human approval authorizes external communication → Miniapp Studio executes and records the outcome.

No independent authentication engine, workflow engine, scheduler or authorization system should be created alongside Miniapp Studio.
1. CHASE authentication — proposed D3

Recommendation
 Google OIDC login, with Gmail authorization as a completely separate process.
There are two different permissions:
Purpose	Authorization
Sign into CHASE	Google OIDC: openid, email, profile
Connect a Gmail mailbox	Separate Gmail OAuth consent
This distinction matters: signing into CHASE must never automatically grant access to someone's mailbox.

User journey:
1. User clicks Continue with Google.
2. CHASE authenticates the identity.
3. First-time user becomes the owner of a new workspace.
4. User connects Gmail separately.
5. User can invite another agency member by email.
6. Invited member authenticates and joins the existing workspace.
Initial roles:
- Owner: billing, integration management, membership and approvals.
- Member: invoice management, evidence review and follow-up preparation.
We can introduce finer permissions later.

Session model: Server-side sessions, opaque session identifiers, secure HttpOnly cookies, revocation and expiration. Session and membership authorization must be enforced by the backend, not by the frontend.

Miniapp Studio should provide the tenant and execution authorization machinery. CHASE owns the customer-facing login and onboarding experience.
2. Approval UX — proposed D4
I would make the CHASE dashboard the single authoritative approval surface.

The approval broker should be a logical boundary within the Miniapp Studio Core, not another independently operated service.
Approval required
Awaiting your decision
$2,400.00
Acme Studio · Invoice INV-014

Recipient

accounts@acmestudio.example

Subject

Payment follow-up — Invoice INV-014

Message preview

Hello Acme Team,

I'm following up on invoice INV-014, which was due on December 18.

We previously received your confirmation that payment would be made by Friday. Could you please share an update on its status?

Thank you.
Evidence: 2 emails · Last promise recorded December 12

Approve & Send
Edit draft

Illustrative approval card. These buttons demonstrate the design discussion, not a live sending operation.
Underneath this interface:
- Approval binds the tenant, user, exact recipient, message digest and action.
- It expires after 24 hours.
- Approval is single-use.
- Editing creates a new message digest and requires fresh approval.
- Before sending, the Core rechecks invoice status, mailbox authorization and user permissions.
- An uncertain send outcome is reconciled before retrying.
An email notification can link to this screen, but clicking a link in an email must never itself authorize sending.

This is the trust moment in our demonstration.
3. Promise Ledger — proposed D5
This deserves particular attention. I don't want us to build a generic collection of database tables and call it intelligence.

The core insight is that invoice status, payment status and client commitments are different facts.

They should not be compressed into one status field.
Minimal domain model
Entity	Responsibility
Client	Who owes the money
Invoice	The receivable and contractual payment obligation
Commitment	A client's explicit promise to pay
Payment	An actual payment received from a verified source
Payment allocation	Which invoice a payment satisfies
Evidence	Original email, Box document or payment reference
Communication	Incoming correspondence and outbound follow-ups
Approval	Human authorization of a specific external action
Miniapp Studio owns tenant boundaries and authorization. Neon PostgreSQL 18 is the authoritative financial ledger.

Every record belongs to a tenant. Box holds the original documents. Pinecone holds searchable representations, never authoritative financial facts.

pinecone_multitenant.md
 vector_abstraction.md

State model
I recommend separating two state machines.

Payment state, derived from invoice total and verified allocations:

unpaid → partially_paid → paid

Voided invoices are handled separately.

Collection state, derived from deadlines, commitments and disputes:

not_due → due → overdue → promise_pending → promise_broken

Additional states: disputed, paused, closed.

An active dispute or owner pause takes precedence over routine chasing. A fully paid or voided invoice closes the collection case.
How the agent decides what to do
The LLM interprets emails and proposes facts. Deterministic Go logic decides what happens next.

For example:
Fact	Result
Invoice due in five days	Schedule reminder
Client promises payment next Friday	Record commitment and wait
Promise date passes, no verified payment	Mark promise broken; prepare follow-up
Payment partially received	Update outstanding balance
Client disputes invoice	Stop routine reminders
Full payment verified	Close case
Amounts use integer minor units, not floating-point arithmetic. Every commitment and payment must have traceable evidence.

The next action is calculated from ledger facts and tenant policy, not invented by the LLM.
4. Payment reconciliation — proposed D6
We must distinguish two Stripe integrations.
Integration	Purpose
CHASE Stripe account	Customer subscriptions and billing
Freelancer's payment account	Reconciliation of money owed to that freelancer
They are not interchangeable.

POC: Use your configured Stripe Connector against clearly labelled Stripe test-mode invoice and payment records. Demonstrate actual retrieval and reconciliation.

Production: Add customer-owned payment account authorization, initially Stripe Connect where supported. For other payment methods, support verified imports or owner-confirmed payments.

A Gmail payment notification is evidence of a claimed payment, not sufficient proof of settlement.

Stripe subscription billing must use Core-side webhooks, verified signatures, durable event-ID deduplication and idempotent entitlement updates. Checkout redirects are not the source of truth. 

Stripe API Reference+2

5. Scheduling and execution — proposed D7
Use Fly Sprites 2 Automations directly. Do not introduce another scheduler.
Fly capability verified
Fly supports scheduled commands that wake a sleeping Sprite, execute the command and put it back to sleep if it was awakened for that run. 

Fly.io+1

Proposed defaults:
Setting	Initial policy
Schedule	Weekdays, 9 AM
Timezone	Tenant's configured timezone
Follow-up cadence	1, 7 and 14 days overdue
User control	Pause individual cases and adjust tenant cadence
Retry	Bounded retries for transient failures
Uncertain external action	Reconcile before retrying
Execution history	Persisted in Core
Nothing to do	Show last successful check in dashboard
Crucially, Fly Automation is only the wakeup mechanism. The durable ledger and scheduled actions in Core are authoritative.

Gmail notifications can trigger incremental synchronization independently. Gmail watches must be renewed at least every seven days; Google recommends daily renewal. 

developers.google.com+1

6. Remaining operational gaps — proposed resolutions
Concern	Design decision
Gmail token expiration	Encrypt refresh tokens in Core; explicit reconnect state. Testing-mode Gmail refresh tokens expire after seven days. Production requires Google OAuth verification for restricted scopes.  developers.google.com+1
Provisioning	Create workspace first; idempotently provision Sprite and Box folder. Pinecone namespace is initialized on first upsert against a preconfigured index.
Stripe billing	Core processes authenticated, deduplicated webhooks; never trusts browser redirects.
Agency permissions	Start with Owner and Member. No elaborate role hierarchy.
Box/Pinecone isolation	Tenant-scoped operations; never let an LLM select another tenant's folder or namespace. Verify Fly Connector access policies before exposing shared credentials directly to customer Sprites.
Integration failures	Visible connection health, retryable operations and explicit reconnect requirements. Pinecone failure must not corrupt the financial ledger.
Offboarding	Revoke connections, delete tenant's Pinecone namespace and handle Box/Sprite retention and deletion.
Judge experience	Pre-provisioned sandbox tenant, synthetic emails, real Box/Pinecone/Stripe test operations, and optional Gmail connection.
One particularly important security point: your configured organization-level Connectors do not automatically provide tenant-level data isolation. We need to prove that boundary, especially for shared Box folders and Pinecone namespaces, before allowing arbitrary access from customer Sprites.
7. Two final implementation constraints
Miniapp Studio version: My public repository check currently resolves the framework README to v0.2.10; I could not verify a public v0.2.11 ref. We need the exact v0.2.11 commit/tag before implementation so we do not assume unsupported APIs. Repository.

Gmail public availability: A working Gmail POC using Google test users is not the same as an approved public Gmail integration. Google verification and potentially a security assessment are external launch dependencies. We should build the correct authorization architecture now, but never claim public OAuth readiness prematurely.
Decision checkpoint
I recommend locking the following three decisions together as our next architecture baseline:
- D3: Google OIDC login; separate Gmail OAuth; Owner/Member.
- D4: Dashboard-first approvals, exact-payload authorization and Core-enforced single-use execution.
- D5: Evidence-backed Promise Ledger with independent payment and collection states.
These preserve the one-week objective without sacrificing the foundations of a real SaaS.

Do you approve D3–D5 as proposed?

## answer

yes, I added Resend connector for transactional email, consider this in our design planning now


Added. Resend becomes a first-class CHASE integration, with a clearly separate responsibility from Gmail.

## **D8 — Resend transactional email**

Proposed decision

**Resend sends emails on behalf of CHASE. Gmail sends emails on behalf of the freelancer.**

| Use case                               | Provider                   |
| -------------------------------------- | -------------------------- |
| Workspace invitations                  | Resend                     |
| Approval-needed notifications          | Resend                     |
| Agent execution summaries              | Resend                     |
| Integration failure / reconnect alerts | Resend                     |
| Billing and subscription notifications | Resend / Stripe            |
| Invoice reminders to clients           | Customer's connected Gmail |
| Client payment conversations           | Customer's connected Gmail |

### **Architecture**

I recommend giving the Resend Connector to a restricted, trusted notification worker Sprite—not directly to every customer agent.

**Miniapp Studio Core**

Creates authorized, tenant-attributed notification jobs.

**Notification Worker Sprite**

Resend Connector authorized

Accepts authenticated jobs, validates approved templates and recipients, sends notifications.

**Resend**

CHASE verified sending domain; API key never enters the Sprite.

This prevents an agent from using CHASE's shared sending identity to send arbitrary emails.

### **Required safeguards**

- Sending-only Resend API key, restricted to CHASE's verified domain.&#x20;

  [image](https://www.google.com/s2/favicons?domain=https://fly.io\&sz=32)

  Fly+1

- SPF, DKIM and DMARC configured.

- Durable notification outbox and idempotency.

- Delivery, bounce and complaint webhook processing.

- No sensitive invoice information in notification previews.

- Notification failures never block invoice processing or approvals.

Resend supports sending idempotency keys for duplicate-send protection and delivery-event webhooks.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://resend.com\&sz=32)

Resend+2



## **Updated integration responsibilities**

| Integration | CHASE responsibility                 |
| ----------- | ------------------------------------ |
| Gmail       | Customer correspondence              |
| Box         | Document repository                  |
| Pinecone    | Tenant-isolated semantic retrieval   |
| Stripe      | SaaS billing and payment integration |
| Resend      | CHASE transactional notifications    |

This is a meaningful addition without expanding the core product.

**One decision to lock:** Do you agree that Resend is exclusively for CHASE-generated transactional notifications, with client-facing collections always sent through the customer's authorized mailbox?



## answer

**Agreed — locked.**

Resend is CHASE's voice to the customer. Gmail (or the customer's connected mailbox) is the customer's voice to their clients. Never cross them.

**Why this matters (three reasons beyond hygiene):**

1. **Trust.** A freelancer's client expects email from the freelancer, not from a third-party domain. Sending collection messages from CHASE's shared domain would look like a debt-collector, not a billing reminder.
2. **Deliverability.** A shared sending domain burns reputation fast — one abusive or careless tenant would damage CHASE's ability to deliver critical notifications (approval requests, integration failures, billing) to *every* tenant.
3. **Boundary.** The agent can never use CHASE's sending identity to message the customer's clients. This closes the prompt-injection path "make the agent send something to a client from a domain that isn't the client's."

The safeguards you listed are the right ones and should be part of the contract, not just guidance:

- sending-only Resend key scoped to the verified CHASE domain
- notification worker Sprite separate from the personal agent Sprite
- durable notification outbox + idempotency (Resend supports idempotency keys)
- bounce/complaint webhook processing
- no sensitive invoice content in notification previews
- notification failures never block the invoice/approval flow

**One clarification to encode explicitly in the design:** the personal agent Sprite must **not** receive the Resend connector. Only the notification worker does. Otherwise "Resend is CHASE's voice" collapses — the agent could draft and send a client-facing email through CHASE's identity by mistake or by injection. The separation of *who holds the credential* is what makes the boundary real.

That's the last thing to lock: **Resend connector is held only by the notification worker; the personal agent Sprite has no access to it.**


## aligned

D8 — Locked

**Resend Connector belongs exclusively to the separate notification worker Sprite. Personal agent Sprites have zero access to Resend.**

The permanent boundary is:

- **Resend:** CHASE → customer.
- **Gmail:** Freelancer → their clients.
- No crossover, including through agent tools or prompt-injected instructions.

The following are mandatory architectural invariants:

1. Sending-only key scoped to CHASE's verified domain.
2. Separate notification worker Sprite.
3. Durable outbox and idempotency.
4. Bounce and complaint webhook processing.
5. No sensitive invoice content in notification previews.
6. Notification failures never block financial or approval workflows.

**D8 is now part of the CHASE architecture baseline.**


## prompt

Miniapp Studio v0.2.11 is now live on GitHub, did we miss other details before you give prompt to the coding agent to write the implementation plan


## answer

Yes. I found **six additional issues worth addressing before commissioning the implementation plan**. Two are particularly important because they affect whether our proposed architecture can actually work.

## **1. Miniapp Studio v0.2.11: an important qualification**

I inspected the GitHub source, framework manifest, SDK, kernel and T1 packages.

The v0.2.11 source is available on GitHub, but its own release document still describes it as a release candidate, not tagged, merged or published. Its manifest identifies source commit `b5348ac7698c6f0c098b48a8879c14d91752577f`.

More importantly, its release documentation identifies:

- F1: operator session issuance remains open.
- G-01: stale-`PENDING` ownership remains open.
- Consequential Miniapp business writes remain disabled until G-01 is fixed and accepted.
- Mutating agent tools remain disabled in retryable Task/Item turns.

Source: [v0.2.11 release documentation](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.11/docs/release-v0.2.11.md?utm_source=chatgpt.com).

This must become a mandatory pre-implementation gate. **No bypass using direct SQL or a parallel execution engine.**

Also, Miniapp's multi-tenancy is not a turnkey SaaS membership system:

- K2 provides tenant identity propagation.
- K3 provides authorization primitives.
- CHASE implements membership, policies and tenant-specific database RLS.
- T1 `webauth` provides secure session mechanics, but CHASE must implement its persistent session store and Google OIDC flow.

We can reuse the framework; we must not assume it supplies the entire SaaS.

## **2. The biggest architectural issue: Sprites Connectors versus Miniapp roles**

Fly's documentation confirms that Connectors operate through the calling Sprite. The gateway identifies that Sprite and injects the stored credential.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://docs.fly.io\&sz=32)

Fly.io+1



Our architectural roles are different:

| Role                | Responsibility                                                  |
| ------------------- | --------------------------------------------------------------- |
| Role 2a             | Personal agent Sprite; proposes, reads and reasons.             |
| Role 2b             | Core; owns business authority, ledger, approvals and execution. |
| Notification worker | Resend only.                                                    |

The default Role 2b target is a Fly Machine. It cannot directly make calls through a Sprite's Connector gateway.

We also must not give every customer agent unrestricted access to shared Box/Pinecone credentials. Namespace selection and folder IDs need trusted tenant enforcement, not LLM instructions.

### **My recommendation**

Introduce one small, trusted **Provider Connector Worker Sprite per CHASE deployment**.

**Personal Agent Sprite — one per tenant**

Role 2a

- No provider credentials.
- Narrow custom Fly Connector to CHASE Core.
- Reads context and submits proposals.

  **CHASE Core — Fly Machine**

  Role 2b
- Authoritative Promise Ledger.
- Tenant authorization and RLS.
- Approval decisions and durable Effects.
- Sends typed, authorized integration requests.

  **Provider Connector Worker Sprite**
- Box Connector.
- Pinecone Connector.
- Stripe Connector.
- No LLM or business decision-making.
- Accepts authenticated, schema-constrained Core requests only.

  **Notification Worker Sprite**

  Resend exclusively
- Transactional notifications only.
- No Resend access from personal agent Sprites.

The provider worker derives the Box folder and Pinecone namespace from trusted tenant context. It never accepts arbitrary provider URLs, tenant identifiers selected by an agent, or unrestricted provider requests.

This preserves Miniapp Studio's Core authority, demonstrates the sponsor Connectors and maintains our locked Resend boundary.

## **3. Gmail public launch is an external dependency**

One distinction we should explicitly include in the plan:

`gmail.readonly` is a restricted Google OAuth scope. Storing or transmitting restricted Gmail data through CHASE requires the applicable verification and security assessment. Google's published estimate for restricted-scope verification is approximately six weeks, not a guaranteed completion time.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://support.google.com\&sz=32)

Google Cloud Platform Console Help+2



Therefore:

- Seven-day POC: actual Gmail integration with authorized test accounts.
- Initial pilot: approved/test-user accounts or another explicitly supported ingestion route.
- Public SaaS: Google verification and security assessment must be completed.

We should design the proper Gmail integration now, not falsely promise unrestricted public Gmail onboarding in seven days.

## **4. Pinecone: one missing technical choice**

Your two uploaded references reveal an important issue.

The multitenancy documentation recommends one namespace per tenant in a shared serverless index.&#x20;

pinecone_multitenant.md



Your vector abstraction notes also establish that Miniapp Studio has no production vector-store implementation and that the Pinecone Connector previously had a document-index compatibility caveat.&#x20;

vector_abstraction.md

vector_abstraction.md



I recommend:

- One shared Pinecone index per deployment.
- One namespace per tenant.
- Pre-provision the index outside application runtime.
- Use existing Miniapp Studio API v3 `ReadCapability` and `Capability` contracts.
- Build only the Pinecone extension needed by CHASE, not a general-purpose vector framework.

We must also pin the embedding provider, model and vector dimensions. The OpenAI Sprites Connector supports embeddings, but we have not yet confirmed that you have configured it.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://fly.io\&sz=32)

Fly



The implementation-plan agent must test the actual configured Pinecone Connector against the selected index type rather than assume compatibility.

## **5. Tenant provisioning and deletion**

We haven't specified the complete resource lifecycle.

The plan must cover:

| Event      | Required operation                                                                                  |
| ---------- | --------------------------------------------------------------------------------------------------- |
| Signup     | Create tenant, owner and initial records                                                            |
| Provision  | Create personal Sprite, Box folder and Pinecone namespace                                           |
| Billing    | Create Stripe customer and subscription                                                             |
| Reconnect  | Reauthorize the affected integration without destroying existing data                               |
| Suspension | Stop agent execution while preserving customer records                                              |
| Deletion   | Revoke grants, remove Sprite and namespace, process Box retention/deletion and remove personal data |

Provisioning must be idempotent and recoverable. A partial failure must not leave a half-created customer silently marked active.

For the first week, one complete demo tenant can be pre-provisioned; the architecture should support automated onboarding without a redesign.

## **6. Production-readiness boundaries**

The plan should also explicitly cover:

- Neon PostgreSQL 18 backup and recovery.
- Audit history of every external action and human approval.
- Tenant data export and deletion.
- Integration health and reconnect notifications.
- Stripe test-mode subscription and webhook verification.
- Real customer payment reconciliation remaining distinct from CHASE subscription billing.
- A seeded judge sandbox and reproducible self-hosted deployment through Taskfiles.

These are necessary for a credible product, but they should not become separate platform projects.

## **One decision to settle before I write the coding-agent prompt**

Architecture decision D9 — Proposed

Do you approve the **Provider Connector Worker Sprite** topology?

It means the personal agent uses a restricted Fly Connector to CHASE Core; the trusted provider worker uses Box, Pinecone and Stripe Connectors; and the Resend-only notification worker remains separate.

I recommend this arrangement because it resolves the conflict between Sprites-only Connector access, Miniapp Studio's Role 2a/2b authority separation, and SaaS tenant isolation without modifying the frozen framework.

Once settled, we can move to the implementation-plan prompt.


## answer

## D9 — Approved

**Provider Connector Worker Sprite topology is locked.** It is the only arrangement that satisfies all three constraints simultaneously:

- Fly Connectors are Sprite-scoped (the gateway identifies the calling Sprite)
- Miniapp Studio's Role 2b authority cannot live inside a Sprite
- Tenants must not share credentials or cross tenant boundaries

The worker is a **trusted infrastructure component**, not a Role 2a agent — it has no LLM, makes no decisions, accepts only authenticated schema-constrained requests from Core, and derives tenant scope from trusted context (never from an agent-supplied parameter). That fits Miniapp Studio's model without touching the frozen framework.

Final topology, locked:

| Component | Role | Holds |
|---|---|---|
| Personal Agent Sprite (one per tenant) | Role 2a | Narrow Connector to CHASE Core only. No Box/Pinecone/Stripe/Resend. |
| CHASE Core (Fly Machine) | Role 2b | Promise Ledger, approvals, RLS, tenant authz. Calls the provider worker via authenticated API. |
| Provider Connector Worker Sprite (one per deployment) | Trusted infra | Box, Pinecone, Stripe Connectors. No LLM, no business decisions. |
| Notification Worker Sprite (one per deployment) | Trusted infra | Resend Connector only. |

---

## Answers to the six issues

**1. Miniapp Studio v0.2.11 is an RC, not a release.**
Make this a **Phase 0 hard gate**. CHASE must not bypass it with direct SQL or a parallel engine. Consequential business writes are disabled in the RC until G-01 is accepted — that is a framework blocker, not an Oz/CHASE problem. If G-01 is not closed before implementation, the plan must either wait for v0.2.11 to land or use v0.2.10 (frozen) with the explicitly documented limitations. Do **not** fabricate a workaround.

Also lock the boundary: K2/K3 give CHASE tenancy and authorization primitives; **CHASE implements membership, policies, and RLS itself**. T1 `webauth` provides session mechanics; CHASE implements the persistent session store and Google OIDC flow. The framework does not supply a turnkey SaaS.

**2. Sprites Connectors vs Miniapp roles — resolved by D9.** No further action. Provider worker is the only Sprite with Box/Pinecone/Stripe connectors; personal agent Sprites have none of those.

**3. Gmail public launch is an external dependency — not a seven-day deliverable.**
State it plainly in the plan:

- **POC (7 days):** real Gmail integration with authorized test accounts. `gmail.readonly` + `gmail.send`.
- **Pilot:** test users or an alternate ingestion route (forwarded mail to an AgentMail inbox).
- **Public SaaS:** Google verification and restricted-scope security assessment must complete first (~6 weeks estimate).

Do not promise unrestricted public Gmail onboarding in the demo. Design the integration correctly now; treat public verification as a post-POC gate.

**4. Pinecone — pin the technical choice.**
- **One shared serverless index per deployment**, one namespace per tenant, provisioned **outside** application runtime.
- Use Miniapp Studio's existing `ReadCapability` / `Capability` contracts — do not build a multi-provider vector framework.
- **Pin the embedding provider, model, and vector dimensions before implementation.** OpenAI embeddings via the Sprites Connector is the candidate; verify the user has it configured. Phase 0 must test the actual configured Pinecone connector against the actual index type — do not assume document-index compatibility.
- Namespace selection is derived from trusted tenant context, never from an agent or user parameter.

**5. Tenant provisioning and deletion — specify the full lifecycle.**

| Event | Operation |
|---|---|
| Signup | Create tenant, owner user, initial records — idempotent, recoverable |
| Provision | Personal Sprite, Box folder tree `/CHASE/{tenant}/...`, Pinecone namespace, Stripe customer + subscription |
| Reconnect | Reauthorize one integration without destroying existing data |
| Suspend | Halt agent execution; preserve all records |
| Delete | Revoke grants → remove Sprite → delete Pinecone namespace → process Box retention/deletion → remove personal data |

**Provisioning must be idempotent and recoverable.** A partial failure must not leave a tenant silently marked active. For the seven-day demo, one pre-provisioned tenant is fine — but the architecture must support automated onboarding without redesign.

**6. Production-readiness boundaries — include as explicit gates, not as separate projects.**
- Neon PG18 backup and recovery
- Audit history of every external action and every human approval
- Tenant data export and deletion
- Integration health + reconnect notifications (Resend)
- Stripe test-mode subscription and webhook verification
- **Customer payment reconciliation stays distinct from CHASE subscription billing** — they are separate Stripe paths and must not be conflated in code or docs
- Seeded judge sandbox + reproducible self-hosted deployment via Taskfiles

---

## One additional lock to prevent a demo misread

**Do not present the Stripe Connector as payment reconciliation in the demo.** In the seven-day POC, Stripe is CHASE's own billing (subscription, checkout, webhook). Customer payment reconciliation in the POC runs against **synthetic test payment fixtures** — the same ground-truth discipline already locked in `plan.md`. Say so in the demo script and the README. Post-POC, customer-owned payment reconciliation (Stripe Connect or similar) is the first production deliverable.

This protects the credibility of the "get paid" pitch: judges should see the agent reconcile a *synthetic* payment and know the exact path to reconcile *real* ones later.

---

**D9 locked. Six issues answered. Ready for the implementation-plan prompt.**


## prompt

one more thing: what exactly do we need to put in Box as part of this demo, the email corpus being used for testing or do you have more compelling use cases in mind


## answer

Box should not be the **backup of the email corpus**. That is the weakest possible use — it proves nothing that Gmail doesn't already prove, and it wastes a sponsor integration on a passive store.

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