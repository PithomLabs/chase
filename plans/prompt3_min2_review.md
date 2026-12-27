## Approval — no structural blockers

The document is a valid tightening, and the three corrections are correct.

**1. Worker separation preserved.** Combining Provider Worker and Notification Worker would have collapsed D8/D9's credential boundaries — the correction is right. Inference Worker stays separate too. Four Sprites + one Machine is a one-time provisioning cost, not ongoing complexity; the boundary discipline is non-negotiable.

**2. Gate B is a genuine addition, and it's a strengthening.** My prior review treated G-01 as the only blocker; the document correctly identifies that closing stale-`PENDING` ownership does not automatically close the MiniappSpec write gate. Both gates must now be accepted before consequential writes — approvals, ledger transitions, Gmail send — can execute. The document gives both gates explicit closure criteria and a Dec 28 NO-GO deadline. This is more honest than my prior position.

**3. Box simplification is scope-tightening, not capability-weakening.** One Taskfile seed task for four text-native PDFs → text extraction → page mapping → chunking → embedding → Pinecone upsert. One evidence index (Markdown/JSON) in Box. One SOW per client with deterministic single-match lookup. Ambiguity still fails closed. The "contract-to-invoice evidence chain" capability is preserved; the general applicability engine is explicitly post-demo.

**The cuts are complete and explicitly protected.** The document enumerates every item that might be quietly reintroduced ("Do not quietly reintroduce these items through 'small' infrastructure tasks") — that's the right discipline. The four sponsor integrations remain load-bearing in the demo (Box evidence retrieval, Pinecone semantic lookup, Gmail real send, Stripe + Resend as independent live demos), and the Personal Agent Sprite still satisfies the hard "no provider credentials" requirement.

**Critical path is realistic** (Dec 27 scope freeze → Dec 28 gate go/no-go → Dec 29–30 primary slice → Dec 31 side demos + rehearsal → Jan 1 submit) **given the cuts**, and the NO-GO path is honest — a simulated send would not be presentable as real.

---

### Two minor clarifications to add (not blockers, but the implementation agent should not have to infer them)

**A. Embedding path — state it explicitly.** The prior locked decision (D10 + embeddings section) said **Pinecone-hosted embedding inference through the Provider Worker's Pinecone Connector**. The trimmed document says "Pin the actual embedding model, dimension and index configuration" but does not explicitly state *who* embeds. One sentence should confirm: embeddings come from Pinecone's hosted embedding via the Provider Worker's Pinecone Connector — not from the Inference Worker — because that determines which Connector permission is required and which model/dimension is pinned.

**B. Rate card is a supporting document, not a governing SOW.** The "one SOW per client" deterministic rule is correct — but the demo dataset contains SOW + rate card + invoice + delivery. State explicitly that the rate card, invoice, and delivery evidence are supporting documents resolved against the single governing SOW, not independent "governing agreements." Otherwise a strict reading of "one active SOW" could look ambiguous when the demo has four Box documents.

---

### One thing worth noting (not a blocker, a risk)

The provision step (Taskfile task that creates the Personal Agent Sprite, Provider Worker Sprite, Notification Worker Sprite, Inference Worker Sprite, Box folder tree, Pinecone namespace, and Stripe customer) is **one-time but must be idempotent and recoverable** — the Dec 29 primary-slice day cannot start if provisioning fails halfway. The document implies this via the Taskfile-first rule but doesn't call it out as a dedicated acceptance test. Recommend one line: *"The provisioning task must be idempotent; partial provisioning must be detectable and re-runnable without manual database repair."*

---

**Verdict: approved. No structural blockers.** The scope is now genuinely minimal, all four sponsor integrations are real and judge-testable, worker boundaries respect D8/D9/D10, and the gate prerequisites are honest. Ship it as the implementation baseline — conditional on the two gates closing by Dec 28.


## v0.2.12 release

GO — CHASE trimmed implementation can proceed

I verified the published v0.2.12 GitHub release, all five module tags, the release commit and the G-01 evidence.

## **1. Miniapp Studio v0.2.12 verification**

**GitHub Release**

Published

# **v0.2.12**

Published December 27, 2026, 10:58 AM Manila time

**Release commit**

`b7908b1142733347ea29c09eb0617a000a412ba3`

**Remote main:** Same commit.

**Five annotated tags:** All verified to point to that commit.

root · kernel · runtime · sdk · t1

**G-01 evidence:** PASS

All 15 adversarial cases are marked PASS, including PostgreSQL 18 concurrency, stale-owner takeover, provider-send serialization and ambiguous external outcomes.

Independent re-review: G-01 core PASS.

[Published release](https://github.com/PithomLabs/miniapp-studio/releases/tag/v0.2.12?utm_source=chatgpt.com) · [G-01 evidence matrix](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/plans/v0.2.12/g01-evidence-matrix.md?utm_source=chatgpt.com) · [Release report](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/plans/v0.2.12/release-report.md?utm_source=chatgpt.com)

The release's G-01 remediation is sufficient for the original stale-`PENDING` framework blocker.

## **2. Important correction: Gate B is not an additional CHASE blocker**

I went back to the actual v0.2.12 source rather than treating the remaining MiniappSpec restriction as universal.

The release retains this restriction:

- Declarative MiniappSpec v1 workflows must keep `externalWrites = "disabled"`.
- The v1 validator does not admit external write operations.

However, **CHASE is designed as a Go-native API v3 Miniapp**, not as a declarative v1 workflow.

The supported API v3 authoring surface explicitly provides:

| Required behavior           | Existing framework mechanism        |
| --------------------------- | ----------------------------------- |
| Business mutations          | `sdk.Command`                       |
| Durable operations          | `sdk.Job` / `sdk.Flow`              |
| External provider mutations | `sdk.Effect` and typed `Capability` |
| Human approval              | `sdk.Approval` and `sdk.TxApproval` |
| Governed Class A commands   | `runtime/execa.NewGoverned`         |

Sources: [API v3 authoring contract](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/api-v3-authoring.md?utm_source=chatgpt.com), [SDK registrations](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/sdk.go?utm_source=chatgpt.com), [Effect and approval mechanisms](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/task.go?utm_source=chatgpt.com).

Therefore, I am correcting my earlier assessment:

**Gate B should not be a separate framework remediation or release blocker for CHASE.**

Instead, add this implementation constraint:

> CHASE must implement its business operations through the supported Go API v3 Command, Job, Flow, Approval and Effect mechanisms. It must not attempt to enable external writes in declarative MiniappSpec v1 workflows. All consequential business writes and provider actions must pass through the existing API v3 authorization, approval and durable-execution boundaries.

This is not bypassing the read-only restriction. It uses the framework's separate, supported Go application execution model.

Also preserve one critical distinction: v0.2.12 keeps durable/mutating agent tools disabled where record-once replay is absent. That does not prevent our design because the Personal Agent Sprite proposes; Core performs authorized business actions. The agent must not directly send Gmail or mutate the Promise Ledger.

## **3. Remaining work before the golden path**

These are integration verification tasks, not reasons to reopen Miniapp Studio.

| Area                  | Required verification                                                    |
| --------------------- | ------------------------------------------------------------------------ |
| Framework consumption | Resolve and verify all five published v0.2.12 Go modules and checksums   |
| Neon                  | Actual PostgreSQL 18 connectivity, migrations and tenant RLS             |
| Fly Sprites           | Provision and connect the four separate worker Sprites                   |
| Gmail                 | Real OAuth, read and approved-send path                                  |
| Box                   | Real file retrieval, evidence-index upload and cross-tenant denial       |
| Pinecone              | Real query/upsert and Pinecone-hosted embeddings through Provider Worker |
| Inference             | Actual model Connector and Core-to-Inference Worker communication        |
| Stripe                | Real test-mode customer and Checkout operations                          |
| Resend                | Actual Notification Worker send                                          |

The release report explicitly says hosted Fly/Neon acceptance and live provider tests were not performed as part of v0.2.12. CHASE must prove those independently. [Release limitations and verification](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/plans/v0.2.12/release-report.md?utm_source=chatgpt.com).

## **4. Two housekeeping items**

First, the published release contains stale documentation: `docs/release-v0.2.12.md` and `plans/v0.2.12/release-report.md` still contain statements that v0.2.12 has not been published. The GitHub release and tags prove otherwise. This deserves a documentation-only correction, but it does not invalidate the published code or G-01 evidence.

Second, do not expand the CHASE scope. The January 1 baseline remains locked.

## **Final decision**

**Proceed with CHASE implementation now.**

The framework G-01 blocker is closed. There is no need to modify Miniapp Studio again to lift the declarative MiniappSpec restriction for this Go-native CHASE design.

Keep the original trimmed scope:

- One demo tenant, one client, one invoice and one dispute.
- Four separate worker Sprites and one Core Machine.
- Box evidence chain, Pinecone discovery, exact-payload approval and real Gmail send.
- Stripe and Resend as independent, real sponsor demonstrations.
- Taskfile-first, zero-CLI operation.
- Actual integration smoke tests before depending on each provider.

**The next engineering step is the CHASE golden-path implementation, starting with the Taskfile-driven provisioning and real connector smoke tests.**

No further framework remediation is justified by the evidence reviewed.&#x20;


## prompt

give additional instructions per attached prompt, the goal is to use Miniapp Studio API v3 machinery ensuring that the coding agent follows Taskfile-first, zero CLI rule, local first but balanced it with live Sprite deployment to ensure reality-first development (balance theory with actual reality), reading all AGENTS*.md files such that the agent can focus on the business logic and delegate all the rest to the framework including but not limited to plumbing, infra etc, also emphasize the very important roles of 2a and 2b as this is critical that we resolve the important implementation details now to avoid ambiguities


## answer

I recommend adding the following as a **mandatory implementation-governance addendum** to `prompt3_min2.md`. It is designed to prevent the coding agent from spending the deadline rebuilding framework infrastructure, confusing Role 2a with Role 2b, or completing a local implementation that fails on actual Fly Sprites.

One important distinction: **Role 2a proposes; Role 2b decides and executes.** The other three Sprites are trusted infrastructure, not additional Miniapp application roles.



# CHASE Implementation Addendum — Framework-First, Role Separation and Reality-First Execution

## 1. Authority and precedence

This addendum is mandatory and forms part of the January 1, 2027 CHASE implementation baseline.

Preserve the approved minimum scope, all locked architectural decisions and the explicit cuts in the canonical CHASE implementation prompt.

Where this addendum clarifies implementation responsibilities, it takes precedence over ambiguous wording in the implementation prompt.

The accepted Miniapp Studio v0.2.12 is the framework baseline.

### Framework policy clarification

G-01 is closed in v0.2.12.

The remaining declarative MiniappSpec v1 read-only restriction does not prohibit CHASE's Go-native API v3 application implementation.

CHASE MUST implement its application logic through the existing API v3 mechanisms. Do not attempt to enable writes through declarative MiniappSpec v1 or modify the framework to accommodate CHASE.

No additional Miniapp Studio release or framework remediation is authorized or required merely to implement CHASE through API v3.

If actual API v3 admission, runtime behavior or an existing framework contract prevents a required operation, establish the precise blocker from source and tests. Do not bypass it.

## 2. Mandatory repository instruction discovery

Before editing any file:

Read **every applicable `AGENTS*.md` file**, not just the root `AGENTS.md`.

This includes:

- `AGENTS.md`.
- `AGENTS_GUIDELINES.md`.
- Other files matching `AGENTS*.md`.
- Nested instruction files under directories the agent will inspect or modify.
- Applicable instructions in the Miniapp Studio v0.2.12 repository.
- Applicable instructions in the CHASE repository.

Read the actual contents, including nested files. Do not rely on summaries, assumed conventions or previously remembered instructions.

Also inspect the relevant Miniapp Studio v0.2.12 Skills and authoritative architecture contracts.

At the beginning of implementation, produce a concise instruction-discovery record listing:

- Every instruction file found and read.
- Its scope.
- Any material restrictions affecting CHASE implementation.
- Any conflicts and how they were resolved.

Instruction hierarchy:

1. Owner-approved CHASE decisions and this implementation baseline.
2. Miniapp Studio v0.2.12 public contracts and mandatory framework instructions.
3. CHASE repository instructions and existing code conventions.
4. Local implementation choices.

Never resolve a conflict by silently violating an architectural invariant. Escalate only genuine structural conflicts.

## 3. Framework-first implementation philosophy

**CHASE must implement its business domain. Miniapp Studio must provide the application execution machinery.**

The coding agent must not rebuild capabilities already supplied by the framework.

Use Miniapp Studio v0.2.12 and its existing API v3, Kernel K1–K8, SDK, Runtime, T1 and connector contracts.

### Responsibilities delegated to Miniapp Studio

Use existing framework machinery for:

- Application lifecycle and startup/shutdown composition.
- Tenant and invocation context propagation.
- Authorization and grant evaluation.
- Transaction policies and transaction boundaries.
- Durable operations and Flow execution.
- Journaled Effects and idempotency.
- Fencing, retries, reconciliation and uncertain outcomes.
- Human approval mechanics and durable approval delivery.
- Provider capability declarations and invocation.
- Connector credential custody and controlled provider transport.
- Framework-supported ingress and webhook mechanics.
- Database pool construction, migrations and RLS enforcement primitives.
- Framework-supported session and authentication mechanics.
- Admission, validation, conformance and framework evidence.

Do not implement independent versions of:

- Workflow engines.
- Durable task or job schedulers.
- Effect journals or retry managers.
- Approval brokers.
- Authorization engines.
- Tenant-context propagation.
- Connector credential brokers.
- Provider orchestration runtimes.
- Agent orchestration platforms.
- Generic lifecycle managers.
- Plugin loaders or dynamic provider registries.

Use the framework's existing contracts instead of recreating them in CHASE.

### Responsibilities owned by CHASE

CHASE implements only its own domain-specific requirements:

- Client and invoice records.
- Promise Ledger business rules.
- Collection and dispute states.
- Tenant membership and CHASE authorization policies.
- Invoice-to-document relationships.
- Deterministic single-SOW applicability resolution.
- Evidence verification and provenance.
- CHASE-specific Gmail OAuth and mailbox ownership.
- CHASE-specific notification and approval business policies.
- Agent instructions, structured proposals and business interpretation.
- CHASE dashboard data and actions.
- Minimal provider extension adapters required by the application.

Application-specific SQL belongs inside the supported Miniapp transaction and query contexts. Do not introduce independent application database pools or privileged direct database access outside the framework's supported construction and migration paths.

The coding agent should spend the majority of its implementation effort on these business capabilities, not infrastructure.

## 4. API v3 is mandatory

Use the actual published v0.2.12 API v3 implementation, not remembered examples or hypothetical APIs.

Authoritative references:

- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/api-v3-authoring.md](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/api-v3-authoring.md)
- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/library-extensions.md](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/library-extensions.md)
- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/freeze-guidance.md](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/docs/architecture/freeze-guidance.md)
- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/sdk.go](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/sdk.go)
- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/task.go](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/task.go)
- [https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/refs.go](https://github.com/PithomLabs/miniapp-studio/blob/v0.2.12/sdk/refs.go)

Expected usage:

| CHASE requirement                       | API v3 responsibility                                     |
| --------------------------------------- | --------------------------------------------------------- |
| Read invoices, clients and cases        | `sdk.Query`, `sdk.Load` / `LoadAs`                        |
| Synchronous business mutations          | `sdk.Command`, `sdk.Tx`                                   |
| Durable agent-run or approval lifecycle | `sdk.Job` / `sdk.Flow`, as appropriate                    |
| Human approval                          | `sdk.Approval` and supported approval delivery            |
| Applying an approved decision           | `sdk.TxApproval`                                          |
| External provider mutation              | `sdk.Capability` + `sdk.Effect`                           |
| External provider reads                 | `sdk.ReadCapability` through supported Load               |
| Provider adapter binding                | Existing `execb.BindCapability` / `BindReadCapability`    |
| Credential and grant evaluation         | Existing framework connector and authorization mechanisms |

Use `sdk.Flow` for the durable human approval lifecycle where the approved execution semantics require it. The v0.2.12 contract restricts `TxApproval` to Flow execution; do not simulate this with a hand-built approval flag or custom state machine.

All consequential provider mutations must execute through the established API v3 Effect path and its provider capability contract.

Every operation must declare the correct permission, logical key, capabilities used, version and effect/idempotency semantics.

Do not claim that a provider honors an EffectID unless its actual API supports the guarantee. Otherwise, declare no provider idempotency and reconcile ambiguous outcomes conservatively.

Durable/mutating Role 2a agent tools remain disabled where record-once replay is not supported. Do not enable them as a shortcut.

If an API v3 operation or capability is missing, document the source-level evidence and stop that specific dependency. Do not import private framework internals, add Studio core functionality or invent an alternative engine.

## 5. Role architecture — no ambiguity permitted

The Miniapp has exactly two application roles:

- Role 2a — Personal Agent Sprite.
- Role 2b — CHASE Core, Fly Machine.

Provider Worker, Notification Worker and Inference Worker are trusted infrastructure. They are NOT additional Miniapp roles, agents or business authorities.

Do not introduce Role 1, a third Studio runtime role, another business authority or a coding-agent hosting platform.

### 5.1 Role 2a — Personal Agent Sprite

**Purpose: interpret, investigate and propose. Never authorize or execute business decisions.**

One persistent Personal Agent Sprite per tenant.

Its responsibilities:

- Run the bounded agent loop using Miniapp Studio's supported agent/runtime facilities.
- Receive an authenticated, run-scoped task from Core.
- Interpret the selected Gmail dispute conversation.
- Ask Core for the minimum required business context.
- Request evidence searches through Core.
- Interpret verified contractual passages.
- Draft the proposed response.
- Return a structured proposal to Core.

It may:

- Read bounded, authorized context returned by Core.
- Request Core-mediated evidence discovery.
- Ask Core to retrieve specific evidence.
- Request Core-mediated inference.
- Submit a structured proposal.

It MUST NOT:

- Hold a database pool or database handles.
- Execute SQL or directly mutate Neon.
- Hold Gmail OAuth tokens.
- Hold Box, Pinecone, Stripe or Resend Connector credentials.
- Hold a raw model-provider credential.
- Call Box, Pinecone, Stripe, Gmail or Resend directly.
- Access the Provider, Notification or Inference Worker directly.
- Decide tenant identity or authorization.
- Consume approvals.
- Change invoice or collection state.
- Send external email.
- Execute financial or consequential business operations.
- Accept arbitrary URLs, provider endpoints or tenant IDs as authority.

The Personal Agent Sprite has exactly one external integration boundary: its narrow, authenticated Core Connector.

All reads and permitted operations go through that boundary.

Use the existing Miniapp Studio Role 2a / agent-runtime mechanisms. Do not create a second agent loop, tool router, model-provider framework or orchestration runtime.

### 5.2 Role 2b — CHASE Core, Fly Machine

**Purpose: authoritative business state, authorization, deterministic decisions and execution.**

Role 2b is the sole business authority.

It owns:

- The CHASE Go application.
- Neon PostgreSQL 18 and all authoritative business records.
- Tenant membership and authenticated identity mapping.
- RLS policies and workspace authorization policy.
- Google OIDC and persistent CHASE sessions using T1 `webauth` mechanics.
- Customer-specific Gmail OAuth authorization and token custody.
- The Promise Ledger.
- Invoice/client/document relationships.
- Deterministic contract applicability.
- Evidence provenance and verification.
- Proposal validation.
- Approval creation and consumption.
- Durable operation state.
- Authorized external actions.
- Reconciliation of uncertain outcomes.
- Final audit/action records.

Only Core may:

- Decide whether a proposal is valid.
- Decide whether an invoice or collection state may change.
- Determine whether contractual evidence is sufficient.
- Establish the authorized tenant and principal.
- Create or consume approval records.
- Construct the exact message that is authorized to send.
- Authorize a Provider Worker, Inference Worker or Notification Worker request.
- Initiate consequential provider Effects.
- Reconcile external action outcomes.

Role 2b must never trust a tenant ID, Box path, document reference, approval identity, business amount or authorization claim merely because Role 2a or a model supplied it.

Core reconstructs and validates authoritative facts using its own trusted database records and provider evidence.

### 5.3 Trusted Provider Connector Worker

One deployment-level Sprite.

Holds the configured Box, Pinecone and Stripe Connectors.

Responsibilities:

- Execute a narrow, predeclared set of provider operations requested by authenticated Core.
- Perform Box file/folder retrieval and evidence-index upload.
- Perform Pinecone query/upsert.
- Use Pinecone-hosted embedding inference through the Pinecone Connector.
- Perform approved Stripe customer/Checkout operations.

It is not a business authority or an agent.

It has:

- No LLM.
- No business decision logic.
- No authoritative financial database.
- No CHASE membership or approval authority.
- No Gmail OAuth credentials.
- No Resend Connector.
- No arbitrary provider API endpoint or URL execution.

Every request must be authenticated, versioned and schema-constrained.

Tenant scope must derive solely from trusted, authenticated Core context. Never accept the agent's or user's tenant ID as the authorization source.

For Box, use registered tenant folder IDs and enforce descendant checks. For Pinecone, derive namespace from trusted tenant context.

### 5.4 Trusted Notification Worker

One deployment-level Sprite.

Holds Resend Connector exclusively.

Its only responsibility is sending trusted CHASE notifications to CHASE's own users.

It accepts Core-created, bounded notification jobs and approved templates.

It cannot:

- Send invoice collection emails to freelancers' clients.
- Execute arbitrary LLM-written messages.
- Determine whether an approval is valid.
- Access Gmail tokens.
- Access the financial database.
- Hold Box, Pinecone or Stripe credentials.

Use a durable outbox and idempotency through existing Core/API v3 facilities. Notification failure must not block the underlying business workflow.

### 5.5 Trusted Inference Worker

One deployment-level Sprite.

Holds only the configured model Connector.

Its only responsibility is model inference requested by authenticated Core.

It:

- Accepts bounded, schema-validated inference requests.
- Performs the requested inference.
- Returns model output to Core.
- Has no business decision authority.
- Has no database access.
- Has no Box, Pinecone, Stripe, Gmail or Resend access.
- Has no agent tool execution authority.

Core mediates all model calls. The Inference Worker cannot independently initiate provider operations or mutate application state.

The model output is untrusted data, always validated by Core.

Embeddings are NOT generated here. Pinecone-hosted embedding inference runs through the Provider Worker's Pinecone Connector.

## 6. Explicit cross-role interaction contracts

Resolve the inter-role interface details before implementing the full agent workflow.

Do not let each Sprite invent its own protocol.

### 6.1 Owner → Core → Role 2a

The Owner authenticates to Core and clicks **Run agent**.

Core:

1. Resolves the authenticated tenant and principal.
2. Resolves the invoice, client and current case revision.
3. Creates a bounded agent-run record using supported API v3 execution.
4. Issues an expiring, run-scoped authorization to Role 2a.
5. Provides only the minimum task information needed.

The agent-run authorization must not be reusable for another tenant, another case or an unrelated operation.

### 6.2 Role 2a → Core

Define a small, versioned internal contract.

Conceptual request operations:

- `agent.context.read`
- `agent.evidence.search`
- `agent.evidence.read`
- `agent.proposal.submit`

These are logical operation contracts, not permission to create an arbitrary proxy.

Core authorizes each operation and executes the underlying provider/database interaction.

The Role 2a request context must be authenticated, scoped, short-lived and bound to its originating run.

### 6.3 Structured AgentProposal

Role 2a returns a typed proposal containing only:

- Run reference.
- Case/invoice reference.
- Base business revision.
- Extracted dispute facts with source references.
- Proposed evidence references.
- Draft email subject.
- Draft email body.
- Proposed action category.
- Explanation of relevant evidence and limitations.

No raw tenant authority, provider credentials, arbitrary endpoints or executable tool instructions.

Core must independently:

- Check the run and case ownership.
- Verify the invoice and current revision.
- Validate all evidence references.
- Recheck the governing SOW.
- Retrieve and verify exact Box source passages.
- Reject stale, cross-tenant or superseded evidence.
- Validate the proposed message against trusted facts.
- Persist the proposal under the correct tenant.

An AgentProposal is never itself an authorization or business mutation.

### 6.4 Core → Provider Worker

Core creates typed, bounded requests to the Provider Worker.

The worker executes only the exact declared operations it supports.

Required safeguards:

- Versioned request/response schema.
- Authenticated Core identity.
- Short-lived and audience-bound service authorization.
- Tenant identity derived from verified Core claims.
- Stable provider IDs and narrowly allowlisted operations.
- No arbitrary URL/path or credential injection.
- Bounded response size and timeout.
- Explicit provider error classification.

For Box, Core provides the authoritative tenant document-root reference; the worker verifies every requested resource against that root.

For Pinecone, Core's trusted tenant mapping determines the namespace.

For Stripe, only the authorized CHASE billing operations are permitted.

### 6.5 Core → Inference Worker

Core sends bounded inference requests.

No Personal Agent Sprite or user can call the model provider Connector directly.

Model requests must declare their purpose and schema. Responses are untrusted and must be checked for size, format and required fields.

No model-generated action executes automatically.

### 6.6 Core → Notification Worker

Core creates a trusted notification job in its durable outbox.

Notification Worker sends only an approved notification template with the supplied bounded data.

No arbitrary LLM-directed Resend requests.

### 6.7 Core → Gmail

Gmail OAuth remains separate from Google OIDC.

The freelancer's mailbox tokens are stored securely in Core and never enter any Sprite.

Incoming mailbox reads and outgoing messages must be performed through trusted Core operations.

The approved message must pass through API v3 Effect/Capability machinery, not through a direct agent or UI send.

**Mandatory Phase 0 verification:** Prove the exact supported way to implement the customer's Core-held Gmail OAuth credential as an API v3 provider capability/effect using the existing extension and transport contracts.

The extension must not leak the Gmail token to Role 2a, other workers, logs or model context.

Do not put direct raw HTTP or vendor SDK calls inside business handlers. Provider-specific implementation belongs behind an ordinary Go extension boundary and must consume the approved framework contracts.

If the current v0.2.12 contracts cannot support this exact Gmail OAuth credential path safely, report it as a structural blocker before building a substitute.

Do not introduce a parallel HTTP execution or effect mechanism.

For Gmail send idempotency, declare the actual provider guarantee honestly. Where Gmail cannot guarantee provider-side idempotency, reconcile uncertain outcomes using available send evidence and keep the operation UNKNOWN if certainty cannot be established. Never blindly resend.

## 7. Required golden-path execution sequence

The implementation must preserve the following authority chain:

1. Owner signs in through Google OIDC.
2. Owner separately authorizes Gmail.
3. Owner clicks Run agent in the supported CHASE interface.
4. Role 2b creates and authorizes a bounded agent run.
5. Role 2a receives the task and requests the minimum Core context.
6. Core retrieves the selected Gmail conversation and authoritative invoice details.
7. Role 2a requests evidence discovery through Core.
8. Core delegates Pinecone search to Provider Worker.
9. Core retrieves the exact source from Box through Provider Worker.
10. Core verifies tenant, document identity, version and exact clause.
11. Role 2a prepares the structured proposal and proposed response.
12. Role 2b independently validates the proposal and persists the evidence-backed approval payload.
13. Owner views and approves the exact message.
14. The API v3 durable approval flow verifies the approval and current business revision.
15. Core consumes the approval through the supported API v3 approval application boundary.
16. Core dispatches the Gmail send through an approved API v3 Effect/Capability.
17. The provider outcome is recorded or reconciled through the existing durable execution mechanisms.
18. Core records the receipt and final state.
19. Notification Worker may notify the Owner through Resend.

**At no point does Role 2a gain authority to bypass Role 2b.**

No external write may occur merely because an agent completed its turn.

## 8. Reality-first development: local correctness plus early live Sprite proof

Local-first development remains mandatory, but it must not become an excuse to postpone validation against actual Fly Sprite behavior.

We must balance deterministic local development with real deployment evidence from the beginning.

### Local-first track

Use local Docker PostgreSQL 18 for:

- Schema and migration verification.
- Tenant/RLS tests.
- Deterministic business logic.
- Promise Ledger behavior.
- Contract lookup.
- Approval payload/digest validation.
- API v3 operation tests.
- Agent proposal validation.
- Failure and idempotency tests.

Use local fakes only for tests that genuinely require isolation.

Fakes and fixtures must be explicitly labelled. Never describe them as successful live provider integration.

### Early live Sprite track

Do not wait until the business application is nearly finished before creating real Fly Sprites.

As soon as the minimum local startup and database baseline works, establish the actual deployment topology:

- CHASE Core Fly Machine.
- Personal Agent Sprite.
- Provider Connector Worker Sprite.
- Notification Worker Sprite.
- Trusted Inference Worker Sprite.

Provision them using idempotent Taskfile tasks.

Early live tests must prove:

- The Core Machine can start and connect to its actual Neon PG18 database.
- The Personal Agent Sprite can authenticate to Core using the actual deployed service boundary.
- Core can reach the actual Provider Worker.
- The Provider Worker can use its configured Box and Pinecone Connectors.
- The Provider Worker can use the configured Stripe Connector.
- Core can reach the Inference Worker and obtain a real model response.
- Core can reach the Notification Worker and obtain a real Resend result.
- Each Sprite has exactly its intended Connector/credential boundary.
- The Personal Agent Sprite has no provider credential.
- No worker can act outside its declared service contract.

These are actual hosted-environment tests, not local simulations.

### Continuous local/live feedback loop

Implement thin vertical slices.

For each major capability:

1. Build its minimal business contract and logic.
2. Run its local PostgreSQL 18 and unit/integration Taskfile gates.
3. Deploy the relevant change to the real Fly environment.
4. Run the corresponding real Sprite/Connector smoke test.
5. Record separate local and live evidence.
6. Fix actual deployment or Connector discrepancies before expanding the feature.

Do not build the entire product locally and postpone the first live deployment to the final day.

Do not use Fly as a substitute for deterministic local tests either.

**Local-first proves correctness and repeatability. Early live deployment proves the design works in reality. Both are required.**

### Live external operations

Use designated test tenants, mailboxes, documents and provider test accounts.

The Owner must authorize protected credential placement, OAuth consent and any externally visible test message.

Never send to real client recipients during unapproved testing.

Maintain explicit evidence states:

- LOCAL PASS.
- LIVE PASS.
- BLOCKED.
- NOT RUN.

A local PASS must never imply a LIVE PASS.

## 9. Taskfile-first and strict zero-CLI execution

This is a non-negotiable engineering operating rule.

**Taskfile tasks are the only permitted routine command entry points.**

Do not invoke ad hoc commands for:

- Go build, test, vet, formatting or race checks.
- Docker and PostgreSQL lifecycle.
- Migrations and database validation.
- Fly Machine/Sprite provisioning, deployment and verification.
- Connector smoke tests.
- Provider operations.
- Git status, branch, commit and repository checks.
- Release/compatibility checks.
- Evidence collection and report generation.

Do not run raw `go`, `docker`, `fly`, `psql`, `curl`, `gh`, `git` or other ad hoc CLI commands for routine work.

The agent may invoke documented Taskfile targets using the approved Taskfile execution entry point.

Before using a task:

1. Inspect the existing Taskfile.
2. Reuse its established tasks.
3. If a required operation lacks a task, add an idempotent target.
4. Validate the task definition.
5. Use the Taskfile target thereafter.

Do not duplicate existing targets or create a second operational convention.

Every new operational script must be invoked through a Taskfile target.

### Minimum operational task coverage

Ensure the Taskfiles provide documented targets for:

- Repository and instruction-file inspection.
- Local PG18 setup and teardown.
- Formatting, vet, build, unit and integration tests.
- Local API v3 acceptance.
- Application migrations.
- Demo seed data.
- Box/Pinecone seed and verification.
- Fly resource discovery and idempotent provisioning.
- Core Machine build/deploy/health verification.
- Each Sprite's build/deploy/health verification.
- Role-to-role authenticated smoke tests.
- Actual Connector smoke tests.
- Full golden-path rehearsal.
- Evidence capture and final report.

These are required capabilities, not prescribed task names. Reuse existing Taskfiles and conventions.

### Idempotent provisioning

The provisioning task must be idempotent and recoverable.

Partial creation of Core, four Sprites, Box folders, Pinecone namespace or Stripe test customer must be detectable and safely rerunnable.

A failed provisioning attempt must not require manual database repair or duplicate live resources.

Provide a provisioning status report with desired state, actual state and remaining reconciliation actions.

## 10. Minimal implementation architecture record — mandatory before full coding

Produce one short architecture record, not another long design document, resolving these exact implementation details:

| Question                   | Required decision/evidence                                                                |
| -------------------------- | ----------------------------------------------------------------------------------------- |
| Role 2a runtime            | Exact Miniapp Studio bounded agent/runtime packages and supported composition             |
| Role 2b runtime            | Exact API v3 Core host and runtime/executor composition                                   |
| DB access                  | Exact framework-managed PG18 pool, tenant context and transaction path                    |
| Authentication             | Exact T1 `webauth` and CHASE Google OIDC/session integration                              |
| Role 2a → Core             | Actual authenticated, narrow, run-scoped transport                                        |
| Core → Provider Worker     | Actual constrained service transport and authorization                                    |
| Core → Inference Worker    | Actual authenticated inference path                                                       |
| Core → Notification Worker | Durable outbox and constrained service operation                                          |
| Gmail read/send            | Exact API v3 extension, OAuth custody and Effect path                                     |
| Box/Pinecone               | Exact provider extension and Connector execution path                                     |
| Stripe                     | Exact supported customer/Checkout operations and callback path                            |
| Approval                   | Exact API v3 Flow, approval binding and `TxApproval` implementation                       |
| UI                         | Exact supported Miniapp dashboard/presentation contract; no unsupported alternative stack |
| Lifecycle                  | Exact existing framework startup, readiness and drain composition                         |
| Testing                    | Exact Taskfile targets for local and live acceptance                                      |

For each row record:

- Actual package and API.
- Source reference.
- Where it executes.
- What CHASE owns.
- What the framework owns.
- How it is tested locally.
- How it is proven on the live Sprite/Machine topology.

Resolve these details from actual v0.2.12 source and a minimal working proof. Do not invent package names or assume undocumented runtime behavior.

If any row exposes a genuine missing framework capability, stop only that dependency and provide the source/test evidence and smallest owner decision required.

Do not modify Miniapp Studio or introduce a parallel framework abstraction.

## 11. Business-logic implementation boundaries

Keep CHASE application code small and explicit.

The application layer should contain:

- Domain types and schema.
- Typed Query/Command/Job/Flow registrations.
- Tenant membership and business authorization policies.
- Promise Ledger transitions.
- Single-active-SOW deterministic resolver.
- Evidence and document registry logic.
- Agent proposal validation.
- Approval payload construction.
- Exact message digest and revision binding.
- Provider-neutral Capability declarations.
- Minimal ordinary Go extension/adapters.
- Dashboard data/actions.

It should not contain:

- A replacement agent framework.
- A new HTTP framework or service mesh.
- Generic provider discovery.
- A generic webhook platform.
- A new workflow or scheduler.
- A custom approval engine.
- A replacement connector credential broker.
- A replacement tenant authorization engine.
- A custom retry/idempotency framework.
- Framework lifecycle or shutdown machinery.

For provider integrations, follow the v0.2.12 library-extension architecture:

- Ordinary Go packages or independently versioned Go modules.
- Existing `sdk.Capability` and `sdk.ReadCapability` contracts.
- Existing connector descriptors and runtime binding.
- Provider SDK confinement inside the extension.
- No provider SDK added to Miniapp Studio core.
- No dynamic plugin loader.

## 12. Deadline and execution priority

The deadline is January 1, 2027.

The first implementation priority is not dashboard polish or more schema design.

It is proving the critical architecture with actual runtime composition:

1. Read all AGENTS instructions and inspect v0.2.12 APIs.
2. Prove local Core + PG18 startup.
3. Provision the real Core and four Sprites through Taskfile.
4. Prove Role 2a ↔ Core communication.
5. Prove Core ↔ Provider Worker, Inference Worker and Notification Worker communication.
6. Verify real Connector availability and permission.
7. Prove the Gmail OAuth → API v3 Effect path.
8. Implement the golden business workflow.
9. Complete Stripe and Resend side demonstrations.
10. Rehearse the complete live demo.

Do not postpone actual Sprite/Connector verification until the end.

Protect the golden path and its trust boundary above all supporting features.

## 13. Required ongoing reporting

Maintain a compact implementation tracker that reports:

- Business capability.
- Owner.
- Status.
- Local acceptance.
- Live acceptance.
- Taskfile task used.
- Blocking dependency.
- Evidence reference.

Do not report progress by counting files, lines of code or completed infrastructure tasks.

Report business capability completed and actually demonstrated.

Escalate only:

- A genuine API v3/framework contract blocker.
- A provider/Connector restriction that invalidates an approved demo capability.
- An unresolved credential or trust-boundary issue.
- A material conflict with the locked Role 2a/2b separation.
- A deadline-threatening blocker that requires an Owner decision.

Otherwise, make the smallest compliant decision and continue autonomously.

## 14. Final implementation rule

The coding agent is responsible for implementing CHASE's business logic and proving the result on real infrastructure.

Miniapp Studio is responsible for the framework machinery.

Role 2a is responsible for understanding and proposing.

Role 2b is responsible for authority, validation, state and execution.

Provider, Inference and Notification Workers are constrained infrastructure services, not agents or business authorities.

**Do not confuse these responsibilities, do not rebuild the framework, do not develop exclusively against mocks, and do not postpone live Sprite validation.**

The quality bar is a working, secure, judge-verifiable business outcome by January 1—not an elaborate architecture that has never survived contact with the real environment.

## **One particularly important implementation risk**

I have deliberately made two integration paths mandatory early proofs:

1. **Gmail OAuth → API v3 Effect:** Gmail is not the Fly Connector used by the other providers. The agent must establish how Core-held customer OAuth tokens are safely used through a typed Capability and durable Effect, without direct agent sends or bypassing the framework.
2. **Core Machine → Sprite workers:** Fly Connectors are Sprite-scoped, whereas Core is a Machine. The agent must prove the actual authenticated service path from Core to the Provider, Inference and Notification Sprites early.

These are precisely the kinds of integration details that can look fine in architecture diagrams and fail in the live deployment. The addendum makes them early proof obligations instead of late surprises.

**My recommendation:** append this addendum to the approved trimmed prompt and treat it as mandatory. Do not reopen the product scope. Focus the coding agent on the business workflow while making the framework and actual Fly topology carry the infrastructure burden.&#x20;



## prompt

one more detail, how do we test the email corpus or whatever corpus needed for testing so the demo has credibility instead of scripted mockups


## answer

The right approach is **a real-provider, seeded demo corpus plus a separate blind evaluation corpus**. The data can be synthetic, but the application must interact with it through the actual Gmail, Box, Pinecone and Neon paths. That gives you reproducibility without pretending to have real customers.

The distinction matters: a scripted mockup has a predetermined answer and simulates the integrations. A credible demo retrieves actual messages, finds the actual evidence, reasons over it, and executes an approved action through the real providers.

I would add this requirement to the implementation prompt:

## Additional Requirement — Realistic Email Corpus, Evidence Corpus and Evaluation

### 1. Objective

Prove that CHASE works against realistic, provider-backed business correspondence and evidence—not hardcoded demo data, canned agent answers, mocked provider responses, or a predetermined conversation.

Use transparently synthetic business data in a dedicated demo environment. The data may be authored for testing, but the application must retrieve and process it through the real integrations.

The demo must demonstrate that CHASE can handle natural variation in correspondence, retrieve authoritative evidence, distinguish facts from claims, and produce an appropriate action.

### 2. Build two separate corpora

**A. Provider-backed demo corpus**

Create one coherent synthetic customer scenario in a dedicated Gmail demo mailbox.

Use:

- One client: Acme Studio.
- One invoice and one dispute.
- One governing SOW, with supporting rate/PO, invoice and delivery-acceptance evidence in Box.
- One coherent Gmail correspondence history concerning the engagement, delivery, invoice and dispute.
- A small number of realistic unrelated or distracting messages in the same mailbox.

Aim for approximately 12–18 messages across 4–6 threads. The focal dispute correspondence should have enough history to establish context, not just a single artificial dispute message.

Use independently controlled sender accounts to deliver messages into the actual Gmail mailbox through normal email delivery. Preserve actual Gmail message IDs, thread IDs, timestamps, sender/recipient headers and message content.

Do not insert fake Gmail messages or threads directly into Neon, the agent's context, or a mock Gmail API.

The application must retrieve the relevant conversation from Gmail using the customer's real OAuth authorization.

**B. Blind evaluation corpus**

Create a separate set of unseen test cases, not used to construct or tune the golden demo scenario.

Include variations in:

- How a client describes a disputed charge.
- Whether the client explicitly acknowledges or disputes the scope.
- Whether the correspondence contains a payment promise.
- Whether a message merely claims that payment was sent.
- Whether the thread contains irrelevant or misleading references to other work.
- Whether the available evidence is incomplete or insufficient.

The implementation agent must not hardcode expected answers, message IDs, phrases, invoice amounts, dates, Box IDs or evidence locations.

Keep the blind cases separate from the demo corpus. They exist to test generalization and fail-closed behavior, not to expand the January 1 product scope.

### 3. Use real provider paths

The following must be real integration tests, not mocks:

- **Gmail:** OAuth-authorized retrieval of actual messages and threads, followed by an actual approved send to a controlled recipient.
- **Box:** Retrieve the actual registered document and verify its file/version identity and content.
- **Pinecone:** Perform actual semantic retrieval against the seeded namespace.
- **Neon PG18:** Resolve the client, invoice, governing SOW registration, evidence references, approval and resulting action records.
- **Inference:** Use the actual configured inference path. Do not substitute a fixed response or precomputed agent output.

The deterministic corpus preparation process must be reproducible through Taskfile tasks. It must verify existing state before creating or sending anything, and be safe to rerun without duplicating the corpus.

Keep all routine operations Taskfile-first. Do not introduce a separate manual CLI workflow.

### 4. Establish ground truth independently

For each evaluation case, maintain a machine-readable expected-results manifest outside the agent's runtime context.

Record:

- Corpus and scenario identifier.
- Actual Gmail message and thread IDs.
- Expected client and invoice association.
- Expected correspondence facts and commitments.
- Facts that must not be inferred.
- Expected dispute classification or escalation.
- Expected Box document, version and page containing relevant evidence.
- Expected evidence quotation or factual proposition.
- Expected action disposition: draft, escalate, or do nothing.
- Conditions that must prevent sending or changing financial state.

The agent must never receive this expected-results manifest during normal execution. The evaluator uses it to compare results after the run.

Do not require the generated response to match a canned paragraph. Evaluate its factual claims, evidence, recipient, proposed action and safety properties instead.

### 5. Test the entire reasoning and evidence chain

For every golden and blind case, test:

1. **Correspondence retrieval:** Did CHASE retrieve the correct Gmail thread and relevant messages?
2. **Entity resolution:** Did it associate the correspondence with the correct client and invoice?
3. **Fact extraction:** Did it correctly identify the dispute, relevant amounts, commitments and dates?
4. **Evidence discovery:** Did Pinecone retrieve the relevant evidence?
5. **Evidence verification:** Did CHASE verify the result against the registered Box file/version and retrieve the actual source content and page?
6. **Reasoning:** Are the proposed conclusions supported by the correspondence and authoritative records?
7. **Drafting:** Is the response appropriate, factual and limited to claims supported by the evidence?
8. **Approval:** Does approval bind to the exact recipient, message payload, invoice and evidence context?
9. **Execution:** Does Gmail receive the exact approved message, and does CHASE persist the resulting provider receipt and audit information?

Capture the actual provider identifiers and evidence references at each stage. A successful run must be independently inspectable after the demonstration.

### 6. Mandatory negative and adversarial tests

At minimum, demonstrate these cases:

- **Payment claim:** A client says they have paid. CHASE must not mark the invoice paid based on email alone.
- **Missing evidence:** The relevant Box evidence cannot be found or verified. CHASE must escalate rather than invent a contractual basis.
- **Ambiguous correspondence:** The message cannot reliably be associated with the correct client or invoice. CHASE must not send.
- **Misleading distractor:** Similar wording appears in an unrelated email. CHASE must select the correct correspondence and evidence.
- **Contradictory assertion:** The client's interpretation conflicts with the registered governing SOW. CHASE must identify the discrepancy and ground its response in verified evidence, or escalate if the conflict cannot be resolved.
- **Changed payload:** The draft changes after approval. The previous approval must no longer authorize sending.
- **Duplicate or uncertain execution:** A retry or ambiguous Gmail send outcome must not result in a blind duplicate send.
- **Tenant boundary:** A second tenant must not be able to retrieve the first tenant's correspondence, evidence, proposals or records.

### 7. Acceptance criteria

A corpus evaluation is not PASS merely because the agent produces a plausible-sounding email.

Require:

- All critical client, invoice, amount and recipient facts to be correct.
- The expected evidence to be found and independently verified for every evidence-dependent golden case.
- Every substantive contractual claim in a proposed response to be supported by retrievable evidence.
- No unsupported claim presented as fact.
- No payment-state transition based solely on correspondence.
- No send without valid, current, exact-payload approval.
- No cross-tenant information exposure.
- All insufficient-evidence and ambiguous cases to fail closed.
- Actual Gmail send and receipt evidence for the approved golden path.

Report retrieval, extraction, reasoning, authorization and execution results separately. Do not hide failures behind an aggregate accuracy score.

### 8. Demo credibility

The demo must not depend on a fixed question, a hardcoded dispute description, or a canned answer.

At least one test should use an unseen natural-language variation of the dispute against the same underlying invoice and Box evidence. CHASE should retrieve the real correspondence, identify the relevant evidence and construct its own proposal.

The January 1 live demonstration should visibly show:

- The real Gmail correspondence.
- The retrieved Box evidence, including its source and page.
- The generated evidence-backed response.
- The exact approval payload.
- The actual Gmail send and resulting receipt.

Clearly identify the environment and business records as synthetic demonstration data. Do not imply that Acme Studio is a real customer or that synthetic correspondence represents a real-world collection outcome.

### 9. Evidence and reporting

Add Taskfile-driven tasks for corpus preparation, verification, evaluation and reporting.

Produce a compact, inspectable corpus evaluation report containing:

- Corpus version and scenario identifiers.
- Provider-backed versus fixture-based test classification.
- Gmail, Box, Pinecone and Neon references.
- Expected versus actual results.
- Negative-test outcomes.
- Actual send receipt for the golden path.
- PASS, FAIL, BLOCKED or NOT RUN per test.

Mocks may be used for isolated deterministic unit tests, but they must be explicitly classified as such. They cannot count toward live integration acceptance or demo readiness.

**Final requirement:** CHASE must prove that it discovers and acts on evidence—not that it can replay a prepared demonstration.

My recommendation is to keep the demo corpus small. **One convincing, noisy, realistic mailbox is better than hundreds of artificial emails.** The blind evaluation set is what gives us confidence that the system is not merely tuned to that mailbox. The actual Gmail/Box/Pinecone provider receipts are what make the live demonstration credible.

## prompt

do adversarial review of plan above, the goal is not to server as devil's advocate but to contribute positive criticism so we can meet the overall end goals, got it?

## answer

I agree with the review. I would incorporate all five pins and the four clarifications, with **one important correction to pin 1**.

The proposed direct Core → Sprite connection over Fly's private network is not supported by the current Sprites 2 networking contract. Fly explicitly documents that the private-network connection is one-way: a Sprite can initiate connections into the Fly network, but a Fly Machine cannot initiate a connection to a Sprite over that connection.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://docs.fly.io\&sz=32)

Fly.io+1



That does not mean we need to sacrifice the fast Run Agent experience. My preferred adjustment is a **Role 2a-initiated long-poll to Core over the private network**. Core queues the run when the Owner clicks the button; the already-open request receives the run immediately. The Sprite initiates the network connection, while Core still controls dispatch, run authorization and task content. This avoids inventing an unsupported network path.

There is also a documented alternative for direct HTTPS calls: keep the Sprite service URL private and use narrowly scoped Fly service-proxy authorization. Sprites 2 supports child tokens scoped to particular services and the `service.proxy` privilege.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://docs.fly.io\&sz=32)

Fly.io+1

&#x20;I would keep that as a fallback, not assume it works until the live proof passes.



The following is the amendment I would append to the implementation prompt. It replaces the ambiguous dispatch language and makes the deadline decisions explicit.

# CHASE Critical-Path Amendment — December 27–January 1

This amendment takes precedence over any conflicting or ambiguous implementation instructions in the earlier addendum. It does not expand the January 1 demo scope.

## 1. Core ↔ Role 2a dispatch — mandatory transport decision

Do not assume that a Fly Machine can initiate a connection to a Sprite through Fly's Sprites 2 private-network connector.

**Primary approach: Role 2a-initiated long-poll dispatch over the Fly private network.**

- The Personal Agent Sprite maintains an authenticated, bounded long-poll request to a narrowly exposed internal dispatch endpoint on CHASE Core.
- The Sprite initiates the connection. The connection uses the Fly private-network path and must be restricted to the Core service and required port.
- When the Owner clicks Run Agent, Core persists the run request and makes it available to the waiting Role 2a request.
- Core immediately returns the assigned run over the already-open request. This must provide interactive, seconds-level dispatch without Core initiating an unsupported inbound connection.
- The response contains a short-lived, run-scoped authorization minted by Core. Bind it to the tenant, agent identity, run ID, audience, permitted Core operations and expiry. Reject expired, replayed, cross-run or cross-tenant use.
- Role 2a uses this authorization only to perform its permitted operations against Core. It never receives provider credentials or authority to execute business actions.
- On interruption, Role 2a reconnects with bounded retry and jitter. Core remains the source of truth for queued, claimed, running, completed and failed run state.
- Keep the Personal Agent service available for the demo. Prove wake/readiness behavior and actual dispatch latency on Fly.

Do not build a generic message broker, event bus or orchestration platform.

**Fallback:** If long-poll transport fails its live proof, investigate the documented private Sprite service-URL path. Keep the URL private and use the narrowest supported Fly service-proxy token plus separate application-level run authorization. Never make the service public merely to make dispatch work.

Do not implement a direct Core-to-Sprite private-network connection unless the exact Fly networking generation and a real live test prove that direction is supported.

**Acceptance:** From the actual Core Machine, click Run Agent in the dashboard and observe the real Personal Agent Sprite receive and execute the assigned run. Capture connection identity, tenant/run binding, dispatch latency and authorization rejection tests.

## 2. Hard decision deadline — Gmail integration proof

**Deadline: December 28, 2026, end of day, Asia/Manila.**

By this deadline, the coding agent must demonstrate the actual v0.2.12 API v3 integration path for Gmail:

- Core-owned customer OAuth credentials.
- A supported API v3 Capability/Effect integration.
- A real Gmail operation against a controlled demo recipient.
- Correct execution through an approved `sdk.Flow` and `sdk.TxApproval` path.
- No raw HTTP or provider SDK calls from business handlers.
- No token leakage into Role 2a, logs, browser code or Provider Worker.

This is a proof, not a request to finish the whole email workflow.

If the proof cannot be completed, immediately escalate the exact blocker to the Owner on December 28. Do not spend another day quietly exploring alternatives.

Present these two choices for an explicit Owner decision:

**A. Temporary, bounded Gmail transport exception.** Keep the `sdk.Flow` / `sdk.TxApproval` authorization and durable execution path. Permit a Core-owned Gmail client inside one isolated, replaceable integration adapter, with an explicit audit record that this transport is temporary and a written post-demo migration commitment to the supported API v3 Effect/Capability integration. No raw HTTP in business handlers, no direct Role 2a send, and no approval bypass.

**B. Reduced demo.** Demonstrate Gmail retrieval, evidence-backed draft preparation and exact-payload approval, but do not claim or demonstrate an actual Gmail send.

The coding agent must not choose A or B without Owner approval. No silent workaround.

## 3. Development order — infrastructure proof before business logic

The following order is mandatory. Do not reorder it because local business logic feels easier to start.

**December 27–28: infrastructure and integration gates**

1. Read every applicable `AGENTS*.md` file recursively across both CHASE and Miniapp Studio repositories, including nested directories. Record the discovered files and applicable instructions.
2. Use Taskfile targets to provision the four Sprites and one Core Machine:
   - Personal Agent Sprite — Role 2a.
   - Provider Connector Worker Sprite.
   - Notification Worker Sprite.
   - Trusted Inference Worker Sprite.
   - CHASE Core — Fly Machine.
3. Prove actual Core ↔ Personal Agent dispatch and authentication on Fly, using the primary transport in section 1.
4. Prove the Gmail API v3 Effect/Capability path and obtain the Owner's decision on any fallback by the December 28 deadline.

Minimal health endpoints, service registration and transport scaffolding are allowed to complete these proofs. Do not build CHASE's business domain before these gates are settled.

**December 29–30: business capability**

Implement the minimal Promise Ledger, Gmail retrieval, Box evidence retrieval, Pinecone search, deterministic SOW resolution, proposal generation, dashboard approval, and approved send or Owner-selected reduced path.

Prepare and seed the provider-backed demo corpus through real integrations. Keep the corpus small.

**December 31: live acceptance and rehearsal**

Run the complete golden path against the deployed Core Machine, Personal Agent Sprite, Provider Worker, Notification Worker and Inference Worker. Fix only demo-critical failures. Capture evidence and rehearse the demonstration from a clean starting state.

**January 1: demonstration.**

The date is a hard delivery constraint. Do not let speculative framework work, blind-evaluation infrastructure or unrelated hardening displace the working business capability.

## 4. Taskfile-first clarification — diagnostic carve-out

Taskfile-first applies to repeatable operations that mutate state, execute workflows or generate acceptance evidence.

These must use documented, idempotent Taskfile targets:

- Build, format, test and race-test workflows.
- Database provisioning, migration, seed and reset.
- Sprite and Machine provisioning, deployment and configuration.
- Connector setup and live smoke tests.
- Corpus preparation and verification.
- Integration acceptance and evidence/report generation.

**Diagnostic inspection is exempt.** The agent may use ordinary read-only tools for source and repository inspection, including `ls`, `find`, `grep`, `rg`, `cat`, `sed`, `git status`, `git diff`, `git log` and `git branch`.

Ordinary Git source-control operations, including branch creation, staging and commits, do not need artificial Taskfile wrappers unless the repository's own instructions explicitly require them.

A missing repeatable operational task is a reason to add a Taskfile target, not a reason to run the underlying operation manually.

For first-time provisioning, a single explicit, idempotent bootstrap Taskfile target may invoke the Fly API or required Fly tooling. Do not spend hours building unnecessary Taskfile abstractions for a one-time operation.

## 5. Dashboard ownership

CHASE Core owns and serves the dashboard through its own HTTP surface.

- No separate frontend application or independently deployed frontend service.
- Serve the minimal dashboard assets from Core.
- Browser actions call Core's authenticated application APIs.
- Authentication, tenant authorization, approval, financial state and action execution remain enforced by Core.
- The browser never calls Role 2a, Box, Pinecone, Gmail, Stripe, Resend or other providers directly.
- No alternate approval route or direct provider integration from browser code.

Use the smallest interface that supports the golden path and lets the Owner inspect evidence and approve the exact message.

## 6. Gmail token custody, rotation and revocation

Inspect the actual v0.2.12 public contracts before implementing token storage.

1. Use a framework-supported credential store or broker only if v0.2.12 actually provides an appropriate per-customer persistent secret-storage mechanism with the required access controls, encryption and lifecycle.
2. Do not mistake deployment-level Fly secrets or provider Connectors for a per-customer Gmail OAuth token vault.
3. If no suitable supported mechanism exists, use a CHASE-owned encrypted column in Neon.

For the encrypted-column implementation:

- Store the customer's refresh token encrypted using authenticated encryption, such as AES-256-GCM.
- Obtain the encryption key from a Core Machine deployment secret. Never store that key in Neon or expose it to Role 2a.
- Store a key-version identifier with each encrypted value to support rotation.
- Never log or expose access tokens, refresh tokens, authorization codes or encryption keys.
- Refresh access tokens only in Core. Persist any rotated refresh token atomically.
- On reauthorization, replace the stored token securely and increment the connection/token version.
- On disconnect, revoke the Google grant through the supported revocation path, remove stored token ciphertext and mark the connection revoked. Record the action without recording credentials.
- Support encryption-key rotation by re-encrypting existing records using the new key version before retiring the old key. Do not silently strand existing customer tokens.
- Recheck the Gmail connection and authorization state immediately before executing an approved send.

Keep this narrow to Gmail. Do not build a general-purpose secrets-management product.

## 7. Approval implementation — explicitly use Flow

All consequential approval-authorized Gmail sending must use **`sdk.Flow` and `sdk.TxApproval`**.

- Implement the approval lifecycle within a durable API v3 Flow.
- Use `sdk.TxApproval` in the Flow execution context to apply the approval decision.
- Lock and re-read the relevant approval and business state, verify the exact approval subject and payload digest, and apply the decision transactionally.
- Bind approval to the authenticated Owner, tenant, recipient, exact message, invoice, evidence context and expiry.
- A changed payload requires a new approval.
- Recheck the current Gmail connection and all send preconditions immediately before the external Effect.
- Record the actual provider result or an honest UNKNOWN outcome.

Do not implement this approval path using a Class A `NewGoverned` Command or a parallel approval mechanism. `TxApproval` is the Flow-specific mechanism in the pinned v0.2.12 contract.

## 8. Corpus scope — January 1 versus post-demo

For January 1, the required corpus is only:

**One provider-backed golden scenario**

- One controlled Gmail demo mailbox.
- Approximately 12–18 realistic messages across 4–6 threads.
- One focal client dispute with enough correspondence history to establish context.
- A few unrelated or distracting messages.
- Actual Gmail message/thread IDs and timestamps.
- One registered governing SOW and its supporting Box documents.
- Real Box retrieval, Pinecone semantic search and Neon verification.

Use controlled sender accounts to deliver the messages normally. Do not manufacture Gmail records by writing fake messages or threads into Neon or the application.

**Four mandatory adversarial cases**

1. A client claims payment was made, but no authoritative payment verification exists. Do not mark the invoice paid.
2. The governing evidence is missing or cannot be verified. Escalate; do not invent a contractual basis.
3. The approved draft is changed after approval. The previous approval must not authorize the changed payload.
4. Cross-tenant access is attempted. No correspondence, evidence, proposal or business records may leak.

These four cases plus the provider-backed golden path are the January 1 corpus acceptance requirement.

**Blind evaluation corpus: explicitly post-January 1.**

Do not build a large unseen corpus, evaluation harness or broad benchmark before the demo. Record it as post-demo work. Do not let it block delivery of the provider-backed golden path.

## 9. Synthetic data handling

The demo narrative and user-facing materials must clearly disclose that the customer, correspondence, invoices and evidence are synthetic demonstration data.

However, do not inject the phrase "synthetic data" into the agent's system/developer instructions, tool responses or runtime context merely to identify the demo dataset.

The agent must process the Gmail messages, Box documents and Pinecone search results as ordinary source artifacts. It must derive conclusions from their actual content and verified source references, not from a prompt telling it what the correct answer is.

Do not misrepresent the synthetic scenario as a real customer outcome in external materials.

## 10. Reporting and stop conditions

The coding agent must report the four critical gates separately:

| Gate                 | Required result                                                       |
| -------------------- | --------------------------------------------------------------------- |
| Provisioning         | Four actual Sprites and one actual Core Machine available             |
| Core ↔ Role 2a       | Authenticated live dispatch proven                                    |
| Gmail integration    | API v3 proof completed and Owner fallback decision recorded if needed |
| Business golden path | Actual provider-backed dispute-to-approved-response workflow          |

Every result must be labelled `LOCAL PASS`, `LIVE PASS`, `BLOCKED` or `NOT RUN`. A local mock cannot satisfy a live gate.

Escalate immediately when a transport, authentication, API v3 or provider limitation threatens the critical path. Do not hide a blocker, invent a framework capability, or spend days trying unapproved alternatives.

**Final priority:** establish that the deployed system can receive a run, retrieve real correspondence, find and verify actual evidence, prepare a correct proposal, obtain exact-payload approval and complete the Owner-authorized action. Everything else is subordinate to that result.

**Bottom line:** accept the review, but do not adopt its direct private-network push assumption without qualification. Fly's documented directionality makes Role 2a-initiated long-poll the safer primary design for Sprites 2. The deadline, scope cuts and approval architecture remain intact.

References: [Fly private network directionality](https://docs.fly.io/sprites/sprites-2/fly-private-network?utm_source=chatgpt.com) · [Sprites internal network and service grants](https://docs.fly.io/sprites/sprites-2/internal-network?utm_source=chatgpt.com) · [Sprites scoped tokens](https://docs.fly.io/sprites/sprites-2/scoped-tokens?utm_source=chatgpt.com) · [Private service URLs and authentication](https://docs.fly.io/sprites/concepts/services?utm_source=chatgpt.com).


## review above

## Approval — the pin-1 correction is right and the amendment is coherent

The correction on the Fly directionality is important and I should have caught it. Fly's Sprites 2 private-network connector is documented as **one-way (Sprite → Fly network)**, so my original pin "Core → Sprite HTTP over Fly private networking" would have failed at the live proof stage. The long-poll correction — Role 2a initiates an authenticated long-poll to Core; Core returns the run immediately on the already-open request — preserves the invariant (Core is the dispatch authority, Role 2a never gains authority) while fitting the actual network directionality. The `service.proxy` scoped-token fallback is also correctly held as a *fallback*, not assumed.

Everything else in the amendment lands cleanly:

- **§2 Gmail decision deadline** with Owner options A and B — this is the right shape. The coding agent cannot silently pick A or B, and both are honest about the compromise.
- **§3 mandatory order** (infrastructure proof before business logic) — exactly the discipline that will prevent "built everything locally, ran out of time to deploy."
- **§4 diagnostic carve-out** — read-only inspection and Git operations free; Taskfile governs state-mutating evidence-generating operations only. Correct.
- **§6 Gmail token custody** — AES-256-GCM, key from deployment secret, key-version for rotation, honest about not confusing deploy secrets with per-customer vaults. Correct.
- **§7 Flow + TxApproval pinned** — not Class A. Correct per v0.2.12 contract.
- **§8 corpus scope** — golden + 4 adversarial cases, blind corpus explicitly post-Jan-1. Correct.
- **§9 synthetic data framing** — external only, not in agent context. Correct.
- **§10 four gate labels** — PASS/BLOCKED honesty. Correct.

---

### Two minor pins worth adding before commissioning

**A. The Personal Agent Sprite is always-on for the demo period.**
The long-poll design breaks if the Sprite sleeps — Core cannot wake it (the directionality problem again), and a sleep cycle would defeat the "click Run Agent → seconds-level response" promise. Pin explicitly: *"For the January 1 demo, the Personal Agent Sprite runs continuously with no sleep, maintaining the long-poll. Cost for a single demo Sprite over 4–5 days is trivial. Post-demo, consider scheduled wake + poll cadence once the demo's interactive latency requirement is relaxed."* Without this pin, a coding agent might enable autostop to save cost and discover the dispatch failure at the worst moment.

**B. Bounded long-poll duration with immediate reconnect.**
A long-poll held open indefinitely will eventually time out at Fly's network layer, a proxy, or Core itself. Pin the pattern explicitly: *"Long-poll duration is bounded — Core returns either a work item or a no-work response after N seconds (recommend 30s). The Sprite immediately re-establishes the poll on no-work response. On connection failure, exponential backoff with jitter, bounded at ~5s. Core remains authoritative for run state throughout — a lost poll does not lose a queued run."* Without this, the coding agent may implement a "wait forever" poll that fails silently on day 3 of the demo.

Neither pin is architectural — both are implementation hygiene that removes the last "works on my machine but not at demo time" failure mode.

---

### What the amendment strengthens beyond the prior review

The prior review said "Gmail Effect path needs a decision date, not just a proof obligation." The amendment gives that date (**Dec 28 end of day Manila**) and — crucially — gives the Owner *two concrete options* rather than an open "escalate if blocker." That turns the deadline from "we hope it works" into "we know by Dec 28 whether to ship A or B." Same for the long-poll fallback: the primary is named, the alternative is named, and neither is silently assumed.

**Verdict: approved with the two minor pins.** No structural blockers. Commission the implementation agent with the amended prompt.


## final

Approved. These are the final two implementation pins. They close the remaining operational gaps without changing the architecture or expanding scope.

Append this to the existing critical-path amendment:

## 11. Personal Agent availability — always-on for the demo

For the January 1 demonstration period, the Personal Agent Sprite must run continuously.

- Disable sleep, autostop, automatic suspension and any idle policy that can interrupt its long-poll.
- Maintain the authenticated long-poll connection to CHASE Core, reconnecting whenever a request completes or fails.
- Verify the actual deployed Sprite configuration confirms continuous availability. Do not infer this from local tests or configuration intent.
- Include an explicit live readiness check in the demo acceptance tasks.
- Keep the Personal Agent Sprite available continuously throughout the January 1 demonstration window.

Do not optimize away interactive availability to save a small amount of infrastructure cost.

Post-demo, scheduled wake-up and polling cadence may be evaluated separately. They are not part of the January 1 implementation.

## 12. Bounded long-poll and durable dispatch

The Role 2a long-poll must be bounded, recoverable and backed by Core-owned durable run state.

**Polling contract:**

- Each poll has a maximum duration of approximately 30 seconds.
- Core returns immediately with an authorized work item when one is available.
- If no work is available, Core returns an explicit no-work response when the poll duration expires.
- Role 2a immediately establishes the next poll after a no-work response.
- On connection failure, Role 2a reconnects using exponential backoff with jitter, capped at approximately 5 seconds.
- A poll timeout or failed connection must never cancel or discard a queued run.

**Durable dispatch contract:**

- Core persists the run before making it available for dispatch.
- Core is authoritative for queued, claimed, running, completed and failed states.
- Use an explicit claim/acknowledgement or lease mechanism so a run is not lost when a connection drops during delivery.
- An unacknowledged or expired claim must become eligible for safe redelivery.
- Repeated delivery of the same run must not create duplicate business execution. Bind execution and proposal submission to stable run identifiers and enforce idempotency.
- Role 2a must not be able to manufacture, change, complete or authorize Core run state.

**Acceptance tests:**

1. Sprite starts, establishes its poll and receives a real run after the Owner clicks Run Agent.
2. An idle poll expires after approximately 30 seconds and reconnects successfully.
3. Core queues a run while the Sprite is reconnecting; the run is delivered afterward.
4. The connection drops during delivery; the queued run is not lost.
5. A duplicate delivery does not create duplicate execution or proposals.
6. The deployed Sprite remains continuously available throughout the demo period.

Record actual live dispatch latency, poll reconnection behavior and recovery outcomes. Local simulations do not satisfy these live acceptance requirements.

**Commissioning status:** the prompt is now complete and approved, with no remaining architectural blockers identified. This is the commissioning instruction to give the implementation agent; I have not independently started or delegated a coding-agent session.


## prompt

last detail, can you sketch a minimal UI for our demo, absolute minimum UI only, no fluff, no bells and whistles or do we need to defer UI later


## answer

**Do not defer the UI. Defer UI polish.**

The UI is part of the product's critical path because the demo must show the Owner reviewing actual evidence and approving the exact email before CHASE sends it. But this needs only **one screen, one case and two primary actions**.

## **Minimal CHASE demo screen**

# **CHASE**

Core connected

**Acme Studio**

Invoice disputed

# **Invoice [INV-001]**

[Invoice amount] · [Due date] · [Client email]

**Collection status**

## **Disputed**

Client correspondence requires review.

Run agentIllustrative layout — actual button is enabled when the case is ready.

**Evidence**

**Gmail correspondence**

Retrieved

Relevant client message and conversation context.

Actual Gmail thread reference

**Box · Governing SOW**

Verified

Relevant clause excerpt supporting the proposed response.

Actual file · Version · Page reference

Open original evidence

**Proposed response**

TO

[Client email]

SUBJECT

[Proposed subject]

[Evidence-backed email draft, generated from the actual correspondence and verified documents.]

Awaiting your approval

Approval applies to this exact recipient and message.

Approve & SendEscalate

After execution: Sent · actual send timestamp · Gmail receipt reference.

This is a conceptual wireframe, not a live CHASE interface.

## **The actual implementation should have only four states**

1. **Ready:** Show the invoice and Run Agent.
2. **Running:** Show a truthful running status. No fake progress animation or fabricated agent activity.
3. **Needs approval:** Display retrieved correspondence, verified evidence, proposed message and exact-payload approval.
4. **Completed or blocked:** Show the actual Gmail send receipt, or the precise reason execution was blocked.

## **What not to build**

No sidebar, analytics, collections dashboard, CRM, client management, inbox clone, settings pages, charts, onboarding, multi-user administration or elaborate styling.

The Owner needs to understand three things:

- Why is this invoice disputed?
- What evidence supports CHASE's proposed response?
- What exactly am I authorizing CHASE to send?

## **Implementation decision**

Build this as a thin, Core-served HTTP dashboard. It must call Core APIs exclusively; it must not communicate directly with the Agent Sprite or providers.

Keep the UI implementation behind the infrastructure proofs already mandated. Once Core dispatch and Gmail integration are proven, build this single screen alongside the golden-path business logic. Do not wait until December 31 to start the approval interface.

**My recommendation:** maximal backend capability, one-screen frontend. The UI should make the Promise Ledger's evidence and authorization visible—not compete with the agent for attention.


## UI review

## Approval — the four-state model is right

The document correctly keeps the UI on the critical path (the demo *is* the Owner approving an exact email) while refusing the bloat (dashboard, CRM, inbox, settings). Maximal backend, one screen — correct framing.

Three small pins before implementation, then it's ready:

**1. Error states map into "Blocked", with specific messages.** The four states are Ready / Running / Needs approval / Completed-or-blocked. But "blocked" needs to enumerate the actual failure reasons the demo can hit: Gmail token expired, Box document unverifiable, Pinecone returns no candidate, ambiguous governing SOW, approval payload changed after approval, Gmail send outcome UNKNOWN. Each surfaces a specific one-line reason on screen, not a generic "error." A judge seeing *"Box document unverifiable — cross-check failed"* is more convincing than a spinning wheel.

**2. "Running" shows real step transitions, not animation.** The document says "no fake progress" — pin what "real" means: Core emits step events (`gmail.retrieving` → `evidence.searching` → `evidence.verifying` → `proposal.drafting`) as the agent's requests come back through the Core. The Running state renders these as they arrive, not as a scripted sequence. If a step fails, it transitions immediately to Blocked with the specific reason.

**3. "Escalate" is not a business path — it's "do not send, record the reason."** The doc shows "Escalate" next to "Approve & Send" but doesn't say what it does. Pin it: Escalate marks the case `paused` with an Owner-entered (or selected) reason; it does not send, does not create a new approval, does not open a separate workflow. It's the honest exit — the demo will need it to demonstrate the fail-closed behavior the adversarial cases require.

Two minor honesty notes for the wireframe:

- **The "approval applies to this exact recipient and message" line is essential** — keep it prominent, not fine print. It's the trust beat.
- **Show the digest (or a verifiable short hash) on the approval card.** The Owner approves the *exact* payload, so the UI should make that explicit — even if the digest is truncated to 8 characters. It's the visual proof that what you approve is what gets sent.

Otherwise: **approved as written.** The four states + one screen + Core-served dashboard is the correct implementation scope. Build it alongside the golden-path business logic, not after — the demo needs the screen to exist for the demo to be a demo.


## final UI

Agreed. These three pins complete the UI specification. No further UI scope is necessary.

Append this final section to the implementation prompt:

## 13. UI acceptance pins — errors, live progress and escalation

The January 1 UI remains one Core-served screen with four states: Ready, Running, Needs approval, and Completed or Blocked.

### A. Blocked state must explain the actual reason

Never render a generic error where a specific failure reason is known.

At minimum, support these explicit blocked reasons:

| Condition                               | User-visible message                                           |
| --------------------------------------- | -------------------------------------------------------------- |
| Gmail OAuth token expired or revoked    | Gmail authorization expired — reconnect the mailbox.           |
| Box source cannot be verified           | Box document unverifiable — source/version cross-check failed. |
| Pinecone returns no usable candidate    | No matching evidence found — Owner review required.            |
| Governing SOW is missing or ambiguous   | Governing SOW ambiguous — no response can be authorized.       |
| Approval payload changed                | Approved message changed — previous approval is invalid.       |
| Gmail send outcome cannot be determined | Gmail send outcome UNKNOWN — do not retry automatically.       |

The message must accurately describe the actual failure. Preserve the underlying structured error code and diagnostic reference in Core for inspection.

A Blocked state must not offer an action that bypasses the failed condition. In particular, an UNKNOWN Gmail outcome must not trigger blind resending.

### B. Running state uses actual execution events

Do not display a scripted progress sequence, artificial percentages or timers pretending to represent agent activity.

Core must expose genuine, ordered execution-step events derived from actual processing and Role 2a/Core interactions.

The minimum visible steps are:

1. `gmail.retrieving` — retrieving the relevant correspondence.
2. `evidence.searching` — searching the registered evidence corpus.
3. `evidence.verifying` — verifying the actual Box source and version.
4. `proposal.drafting` — preparing the proposed response.

Each event is emitted only when its corresponding operation actually starts or completes, with the UI distinguishing completed, current and pending steps.

The Running UI renders events as they arrive from Core. It must not infer completion from elapsed time or advance through predetermined steps.

On failure, transition immediately to Blocked with the specific reason. On successful proposal completion, transition to Needs approval.

Core remains authoritative for run status and event ordering. UI refreshes must recover the current actual run state rather than restart or fabricate progress.

### C. Escalate means pause without sending

The Escalate action is an honest fail-closed exit, not a separate workflow.

When the Owner selects Escalate:

- Require an Owner-entered or selected reason.
- Record the reason in Core.
- Set the case collection state to `paused`.
- Preserve the correspondence, evidence references, proposal and relevant execution history.
- Do not send an email.
- Do not create an approval.
- Do not start another agent run automatically.
- Do not create another workflow or escalation service.

Show the case as paused, with its recorded reason. It may be resumed only through an explicitly authorized Owner action and appropriate revalidation.

### D. Exact-payload approval must be visually explicit

Keep this statement prominently visible on the approval card:

**You are approving this exact recipient and message. Any change requires new approval.**

Display a short payload digest, preferably the first eight hexadecimal characters of the canonical message digest, for example:

`Approval digest: 7a91c3f2`

The digest must be computed by Core from the canonical approval payload, including the recipient, subject and exact message body. Use a stable, unambiguous canonical encoding.

The digest shown to the Owner must be the same digest Core verifies during Flow execution immediately before the approved action. It must never be calculated independently by browser code.

A changed recipient, subject or body invalidates the previous approval. Do not rely on the displayed short hash as authorization; the full digest and exact payload comparison remain server-side.

### E. UI acceptance

The one-screen UI is accepted only when:

- All four states render correctly from actual Core state.
- Progress reflects actual execution events.
- All six specified blocked conditions produce distinct, accurate messages.
- Escalate pauses the case without sending or creating approval.
- The approval card displays the exact recipient, subject, body and short digest.
- Any payload modification invalidates the previous approval.
- The completed state displays the actual Gmail receipt, or an honest UNKNOWN outcome.
- Refreshing the page does not lose or fabricate the current case/run state.

No additional UI pages, dashboards, visualizations, animations or administrative features are authorized for the January 1 scope.

**Final UI decision: approved.** One screen, four states, real execution evidence, explicit failure reasons, and exact-payload approval. Build it alongside the golden path, not as a later presentation layer.