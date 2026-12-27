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