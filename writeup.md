# Is CHASE meaningfully different from a coding-agent harness?

*Research date: 2026-12-30. CHASE evidence inspected at commit `a61318baa095983e2ef3ba37afd38f18a00d6769`
(tree `5cc55280d04a2bb3b20ee8099004f093abc48f9a`, branch `main`). Competitor and Fly claims are bound to the
official sources listed at the end; anything not traceable there is labeled as inference or left as a gap.*

## Executive answer

CHASE is not a new agent runtime, and it does not need to be. Claude Code, Google Antigravity, and OpenAI
Codex can each be extended — with tools, MCP servers, custom applications, and cloud environments — to
perform most of the individual actions CHASE performs, including querying a database, reading mail, calling
Box, Pinecone, or Stripe APIs, and preparing a customer-facing message for human approval. Nothing in this
document claims otherwise.

What those harnesses provide by default, however, is an execution contract centered on a *task*: a session,
a context window, tools, permissions, and a place to run. CHASE's distinctive contribution is the layer
underneath that contract that a business like accounts receivable cannot treat as optional: durable,
tenant-scoped business state; evidence verification against original sources before reliance; policy
enforced by a trusted core rather than by prompts; separation of the proposing agent from the executing
authority; and an approval artifact bound to the exact payload. The harnesses *can* be built into that
system. CHASE *is* that system, implemented for one domain, with the harness (its own bounded agent loop)
deliberately given the least authority in the design.

The honest caveat is scope: this is proven for one seeded invoice and one benchmark, against local doubles,
ending at Owner review with no customer delivery. The architectural claim is implemented and test-evidenced;
the product claim — value in real inboxes — is not yet demonstrated.

## What CHASE actually is

**User and pain.** Freelancers and solo businesses carry receivables without an accounts-receivable
department. For each overdue invoice they must reconcile what is actually owed, find the contract terms
that govern it, answer a client's "I already paid" claim against records, and draft a response that is firm
without being wrong. Asserting a debt that was paid, or terms that do not govern, creates disputes and
damages customer relationships. CHASE (*Collection &amp; Handling of Accounts System for Helpers and
Entrepreneurs*, `README.md`) exists for that reconciliation-and-response moment.

**Product behavior.** The owner opens a case, clicks **Start review**, and CHASE: reads the correspondence
bound to the invoice; discovers supporting-document candidates; verifies originals in Box by source,
version, and hash; checks the recorded invoice state (amount, payment state, collection state) held in the
Promise Ledger; distinguishes the client's payment *claim* from verified payment; and prepares a
deterministic, evidence-cited response (composer-v1 adds no facts — `internal/app/composer.go`) that stops
at Owner review as an exact-payload artifact. If governing evidence cannot be established, it abstains
(fail-closed `governing_evidence_missing`, implemented in `internal/app` context/flow paths and exercised by
the `inv900-missing-governing` benchmark scenario in `internal/benchmark/`). Evidence classifications used
throughout: **Implemented** (shipping code paths), **Configured** (wired but not exercised live),
**Demo-exercised** (actually run in the judge recording, against local doubles), **Test-evidenced**,
**Designed**, **Not available** — never blurred.

**What CHASE is not.** It is not a general accounting platform, a CRM, or an autonomous payment processor.
End-to-end customer delivery is **Not available** in v0.1.0 by design decision (the send route/flow/UI were
removed; the prepared artifact is the terminal state). Generalized discovery across arbitrary inboxes is
**Designed**, not demonstrated. Bank/payment-processor verification of client claims is **Not available**;
Stripe checkout creation is an implemented connector capability that did not verify the demo invoice.

## What a capable harness provides by default — and what CHASE owns itself

This is the comparison that matters. The harnesses are strong execution substrates; the question is what
they hand you before you write application code:

- **Task execution and context.** Claude Code subagents run in their own context windows with custom system
  prompts, specific tool access, and the parent's permission rules, inside a single session.[1] Codex
  subagents are spawned in parallel by the parent, which orchestrates spawning, routing, waiting, and
  closing threads.[4] Antigravity subagents run in the background with isolated context windows, scoped
  tools, and optional isolated workspaces, defined as Markdown with YAML frontmatter or created transiently
  via `define_subagent`.[5] CHASE's agent loop (`internal/agent/client.go`: long-poll `Poll`, then
  `ExecuteRun`) is deliberately *less* capable than these defaults in one respect: it may only propose,
  through Core's `/internal/agent/*` operations, and holds no database or provider credentials at all.
- **Tool and connector access.** All three integrate external systems by default: Claude Code via MCP
  servers that can query databases and even create Gmail drafts from the docs' own examples;[3] Codex via
  parent-configured MCP servers inherited by subagents;[4] Antigravity via MCP and cloud plugins whose
  OAuth credentials are encrypted at rest and supplied to the agent for authorized services.[6] CHASE instead
  puts connectors behind a trusted worker (below) and exposes to its agent only schema-constrained,
  operation-scoped proposals.
- **Permissions and approvals.** Claude Code offers tiered permission rules (Manual prompts, auto mode with a
  classifier, per-repo persisted approvals).[2] Codex subagents *inherit the parent turn's sandbox and
  approval settings*, and a custom agent file "can't replace those settings" — `sandbox_mode`,
  `approval_policy`, and `mcp_servers` placed in a custom agent file explicitly do not override the
  parent.[4] Antigravity Remote Agents use permission presets separate from the local machine, with the
  cloud default being "Always proceed (Turbo)" inside the isolated cloud environment.[6] These are
  *action* approvals (may this command/tool run?). CHASE's approval is different in kind: an artifact bound
  to an exact payload — recipient, subject, body digest (`internal/domain/models.go`: `BodyDigest`,
  `PayloadDigest`), invoice and sender context — that expires and cannot be inherited by a changed payload.
  Approving tool use is not the same control as approving *this exact customer communication*.
- **Cloud execution.** Antigravity Remote Agents run sessions and tools in an isolated, Google-managed cloud
  environment that keeps working when the laptop sleeps.[6] Claude Code documents background agents and
  agent teams for parallel independent sessions.[1] Codex's documented model here is local clients plus the
  ChatGPT/Codex service.[4] CHASE's deployment is application-owned on Fly (next section): persistent agent
  Sprites, an always-on Core Machine, and a connector-worker Sprite.

**What CHASE owns as an application** (Implemented, unless noted): durable tenant-scoped business state in
Neon/PostgreSQL under forced row-level security (`internal/store`, migrations `000001`–`000012`); the
Promise Ledger of invoices, evidence, commitments, payments, discrepancies, permissions, and next actions;
evidence policy (candidates from Pinecone are proposals; Box source/version/hash verification gates reliance —
`internal/providers/worker_http.go` verify endpoints, `internal/app` search phases); execution policy in a
trusted Core (`internal/host`: `AgentContext` gated on live Gmail authorization, deterministic composer,
exact-payload approval creation); role separation (below); and fail-closed abstention with typed blocked
reasons. A developer *could* build all of this around any of the three harnesses. The harnesses do not
provide it as a default contract — you would be designing the ledger schema, the verification policy, the
tenant model, and the approval binding yourself, and then trusting your agent configuration to enforce them.
CHASE's position is that for regulated-feeling business actions, enforcement belongs in a server, not in a
prompt.

## The core question: what is CHASE's distinctive contribution?

Adjudicated against the evidence, in descending order of strength:

1. **Application-owned authority boundary (strongest, Implemented).** The component that reasons
   (`internal/agent`, Role 2a) can propose but cannot mutate business state, touch the database, or reach a
   provider. The component that decides (Core, `internal/host`) validates proposals against recorded state
   with operation-scoped Ed25519 tokens (`internal/security/service_token.go`) whose nonces persist in the
   token-nonce table (migration `000004`). This is stricter than the harnesses' documented defaults, where
   subagents inherit the parent session's tools, permissions, and MCP servers by design.[1][4] Inference:
   for actions with financial/legal consequences, "the agent had a tool, so it could act" is not an
   authority model; CHASE treats it as a bug class.
2. **Evidence epistemology (Implemented; Demo-exercised).** CHASE separates four things harnesses typically
   merge into "what the agent found": a client *claim* (correspondence), a *candidate* (Pinecone retrieval),
   *verified evidence* (Box source/version/hash), and an *authorized action* (exact-payload approval). The
   recording demonstrates all four distinctly, including the negative case (benchmark abstention). This is
   a domain policy encoded in workflow phases (`gmail.retrieving → correspondence.preflight →
   evidence.searching → evidence.verifying → proposal.drafting`), not a prompt instruction.
3. **Durable business state as the product (Implemented; Configured at scale).** The Promise Ledger makes
   the invoice/evidence/approval history the asset, survives agent restarts via claim/lease/redelivery
   semantics (migrations `000002`, `000008`), and carries tenant isolation in the storage layer (forced RLS,
   migration `000003`) rather than in agent instructions. Harness sessions are excellent at *working*
   state; they are not tenant-scoped systems of record, and docs should not be read as claiming they are.
4. **Fail-closed abstention as a designed outcome (Implemented; Demo-exercised).** `governing_evidence_missing`,
   `gmail_expired`, and flagged partial Gmail sync propagate as typed states that stop or constrain the
   workflow. Prompt-based agents can be *instructed* to abstain; CHASE's Core *cannot proceed* without the
   gating facts, which is a different assurance property.

What CHASE is **not** distinctively contributing: a better general agent loop, better code editing, broader
tool reach, or a smarter model. Its agent is a bounded poller/executor by design; its customer wording is
deterministic templates (composer-v1), with model inference confined to Core-validated internal steps
(`internal/providers` inference server). If the question is "is this a better coding agent?", the answer is
no — and irrelevant. The defensible claim is narrower and stronger: *for this class of business action, the
default harness contract is insufficient, and CHASE implements the missing layer.*

## The role and Fly deployment model

CHASE runs three Fly roles (`cmd/chase-agent`, `cmd/chase-core`, `cmd/chase-provider-worker`;
`cmd/chase-inference-worker` and `cmd/chase-notification-worker` are separate bounded workers;
provisioning is via `cmd/chase-provision`, configured by `config/chase-config.json`):

- **Role 2a, Personal Agent Sprite** — per-tenant, persistent, long-polls Core, proposes work. No DB pool,
  no provider credentials, no business-mutation authority (Implemented).
- **Role 2b, CHASE Core Machine** — always-on Fly Machine; sole owner of identity, financial state, evidence
  sufficiency, approvals, and external effects; sole token issuer (Implemented; an earlier build reached
  prepared approval when deployed — the *submitted recording* is local, see §Demo evidence in `HACKMAS.md`).
- **Provider Connector Worker Sprite** — holds Box/Pinecone/Stripe connectors behind authenticated,
  schema-constrained, tenant-bound endpoints; in Fly connector-gateway mode it holds no credentials itself
  (Implemented backends: `internal/providers/live_backends.go`; local doubles: `local_backends.go`).

Why this split exists: persistence per tenant wants a computer that is *that tenant's* computer across
months (Sprites' core promise[8]); always-resume business authority wants an always-on service (Machines);
credential custody wants the fewest components holding keys. Sprites 2.0's rebuilt substrate is directly
relevant: a new orchestrator that starts a Sprite wherever capacity exists while guaranteeing a disk is
never mounted twice, object-store-backed checkpointable/forking disks, per-service URLs, grant-based
internal networking, scoped tokens, strict egress policies, and always-on/automation options.[9] Fly's
connector model — tokens injected by the gateway, never entering the Sprite, with default-deny scoping by
label/prefix and path[8] — is the platform feature CHASE's worker boundary both uses and illustrates.
Honest status note: the judge recording ran the identical Core/agent/worker *code* against in-process local
doubles on ephemeral PostgreSQL; live-connector and deployed-topology behavior for the final candidate is
**Configured/Test-evidenced**, not Demo-exercised.

## Lock-in: harness lock-in vs. infrastructure lock-in

These are different risks and should not be conflated. **Harness lock-in** (Claude Code/Codex/Antigravity)
binds you to a vendor's agent loop, permission model, session formats, and model access; your custom
agents/subagents are expressed in that vendor's configuration dialect (Claude `.md` agents[1], Codex TOML
agents[4], Antigravity frontmatter agents[5]) — portable in intent, not by mechanical copy. **Infrastructure
lock-in** (Fly) binds you to Sprites/Machines/connectors and Fly's private networking/token model; CHASE
mitigates this unusually well for a Fly-native system because the *application* boundary is plain HTTP +
PostgreSQL + provider APIs: Core, agent, and worker are ordinary Go binaries that also run against local
doubles in tests, and the database is portable Postgres behind a tenant-scoping layer (the layer itself —
forced RLS policies — would need reimplementation elsewhere). **Model lock-in** is comparatively light:
inference sits behind Core's draft operation, and customer wording is deterministic, so swapping the model
changes internal summarization quality, not the customer-visible artifact contract. Net: CHASE trades
harness lock-in for infrastructure lock-in, deliberately — because its value is in owned application
contracts, and those contracts should be the portable part. Rebuilding the worker boundary on another cloud is a project, not a flag flip.

## SWOT

**Strengths.** (i) Authority separation enforced in code: proposer ≠ decider ≠ connector, with scoped
tokens and replay protection. (ii) Evidence discipline as workflow structure, including a demonstrated
abstention path. (iii) Exact-payload approval semantics stronger than tool-use approval. (iv) Tenant
isolation in storage (forced RLS), not in prompts. (v) Deterministic customer artifact — auditable,
replayable, model-independent. (vi) Honest failure states (typed blocked reasons, flagged partial sync)
instead of silent degradation.

**Weaknesses.** (i) Scope: one seeded scenario + one benchmark; no generalized inbox discovery, no customer
delivery, no self-serve onboarding in the demo path. (ii) Operational weight: three Fly roles plus workers
plus Postgres is a lot of surface for a solo-business product's first version. (iii) The agent loop is
intentionally minimal — no general tool ecosystem, no MCP directory, no subagent marketplace; capability
breadth comes only from what CHASE's own Core operations expose. (iv) Demo honesty costs marketing punch:
local doubles and a 700 ms latency pad are disclosed, but judges see a simulation boundary they must reason
about. (v) Single-tenant-demo maturity: multi-tenant hosting is Implemented in design/code paths but not
exercised at scale in the submission.

**Opportunities.** (i) Other evidence-gated verticals with the same shape (insurance claims intake, vendor
invoice disputes, permit/document follow-ups) reuse the ledger/verify/approve core. (ii) Fly's forking
Sprites enable per-tenant golden images and safe evaluation forks as a product feature. (iii) The
abstention/evidence pattern generalizes into an audit/compliance story enterprises pay for. (iv) Connector
catalog growth (more document/payment sources behind the same worker boundary) compounds without touching
the agent.

**Threats.** (i) Agent harnesses keep absorbing adjacent features — richer cloud execution, better
permission inheritance models, hosted connectors with credential custody (Antigravity Remote Agents already
supply OAuth credentials "securely" to cloud runs[6]) — narrowing the "you must build it yourself" gap.
(ii) Fly platform shifts (Sprites 1→2 already required a substrate rebuild[8]) can strand topology
assumptions. (iii) Model/provider pricing or policy changes in the inference/draft path. (iv) The
never-send v0.1.0 boundary, if it persists, caps willingness to pay versus tools that close the loop —
safety today, competitive risk tomorrow.

## Comparison

*CHASE column reflects the inspected commit's classifications (see legend in §What CHASE actually is). Harness
columns reflect documented defaults only — “can be built” applies to nearly every row on every platform.*

| Dimension | CHASE | Claude Code | Antigravity | Codex |
|---|---|---|---|---|
| Agent execution model | Bounded Go loop proposing to Core (poll/execute) | Sessions + subagents in own context windows[1] | Agents + background subagents, isolated contexts[5] | Parent-spawned subagents, parent orchestrates[4] |
| Custom agents/subagents | Fixed ops exposed by Core; no general custom-agent authoring | Custom `.md` subagents, built-in Explore/Plan[1] | Custom `.md` YAML-frontmatter subagents + transient `define_subagent`[5] | Custom TOML agents (`name`, `developer_instructions`)[4] |
| Tool permissions | Core-enforced ops; agent holds no credentials | Tiered rules, Manual/auto modes, persisted approvals[2] | Presets; scoped tools in frontmatter[5][6] | Inherits parent sandbox/approval; custom file cannot override[4] |
| Human approval semantics | Exact-payload approval (digest-bound, expiring), ends at review | Tool-action approval prompts[2] | Action confirmation presets; mobile approve[6] | Parent approval policy inherited[4] |
| Connector/tool integration | Provider Worker Sprite; Box/Pinecone/Stripe behind schema ops | MCP servers + directory connectors[3] | MCP + marketplace plugins, OAuth supplied in cloud[6] | MCP servers configured on parent, inherited[4] |
| Browser/computer interaction | None in agent; headed browser only for recording | Agent tools via MCP/permissions[2][3] | Built-in browser subagent in cloud env[6] | Tools via parent config[4] |
| Durable state | Promise Ledger in Postgres; run leases/redelivery | Session/project files; memory features (docs) | Cloud conversations persist across devices[6] | Session/thread state under parent[4] |
| Tenant isolation | Forced RLS + tenant-scoped tokens in storage/Core | Per-repo/per-user settings scoping[2] | Per-account cloud envs[6] | Per-session/per-repo scoping[4] |
| Deployment model | Sprites (agent/worker) + Machine (Core) on Fly | Local/IDE/CLI + background agents[1] | Local or Google-managed cloud Remote Agents[6] | Local clients + service (documented)[4] |
| Verification before action | Evidence verify (source/version/hash) gates drafting | Permission prompts before actions[2] | Review presets ask before sensitive ops[6] | Sandbox/approval inheritance[4] |
| Evaluation/benchmarking | Scenario harness (`internal/benchmark/`), incl. abstention case | No documented business-scenario harness in fetched docs | No documented equivalent in fetched docs | No documented equivalent in fetched docs |
| Portability | Go binaries + Postgres + HTTP boundaries; Fly connector semantics are the sticky part | Config dialect/vendor ecosystem | Google account/cloud env coupling[6] | TOML/config dialect coupling[4] |
| Operational burden | Highest: 3+ roles, workers, Postgres, provisioning | Lowest for interactive dev use | Low (managed cloud) for individuals | Low–medium (managed service) |

Reading the table honestly: on *execution-convenience* rows (custom agents, tool reach, deployment ease) the
harnesses lead and CHASE does not contest them. On *authority* rows (approval semantics, tenant isolation in
storage, verification-before-action as a server-side gate), CHASE's defaults are stricter because they are
application contracts, not session settings. That asymmetry is the whole argument.

## Why this matters to Fly and the Fly community

CHASE is evidence that Sprites/Machines are not only coding sandboxes: the same substrate that hosts coding agents
can host a *business* agent whose value is explicitly **not** in its loop. Three contributions to the
community's understanding follow. First, **the computer is the easy part now** — Sprites 2.0's forking,
grant-based networking, scoped tokens, and egress policies[9] remove most of the undifferentiated work of
giving an agent a durable, safe place to live; what remains scarce is application-level authority design,
which is where builders should spend their effort. Second, **connector scoping as architecture**: CHASE's
worker Sprite exists because provider credentials should never co-reside with the reasoning component —
Fly's gateway-injected tokens and default-deny path scoping[8] make that pattern practical instead of
aspirational, and CHASE is a worked example others can copy. Third, a **negative-space lesson**: the most
valuable demo beat is an abstention. Platforms that measure only task completion will undervalue systems
designed to refuse unsupported actions.

Concrete recommendations to Fly: (1) publish a reference topology for "proposer/decider/connector" agent
systems (CHASE's three-role split) alongside the coding-agent guidance, since business agents need it more
than coding agents do; (2) expose forking/checkpoint-restore as a first-class evaluation primitive in docs
and pricing examples — per-tenant golden images and benchmark forks are natural products; (3) document
egress-policy + scoped-token recipes for the *worker Sprite* pattern (credentials outside the reasoning
Sprite) with the same prominence as generic connector setup; (4) make private-network grants to Machines and
Managed Postgres (the Sprites 2.0 WireGuard connector[8]) discoverable from the Sprites reference pages —
CHASE's Core↔worker↔Postgres locality depends on exactly this and it was hard to assemble from docs alone.

## Limitations and next milestones

| Limitation | Current evidence | Next milestone |
|---|---|---|
| Single seeded golden path; no generalized inbox discovery | Demo-exercised (seeded Acme case) | Multi-invoice/multi-client corpus with unseeded discovery |
| No customer delivery in v0.1.0 | Implemented absence (send path removed) | Owner-approved send behind the existing exact-payload approval |
| Judge recording used local doubles, not live connectors | Demo-exercised (doubles); live backends Implemented | Record against live Box/Pinecone with real credentials |
| Deployed final candidate not exercised | Configured (earlier build deployed; final candidate local) | Deploy final candidate; record topology smoke without changing claims |
| Pointer/click visibility in page screencast | Limitation disclosed in package INDEX (ring highlight used) | Desktop-capture path that renders the OS pointer |
| Multi-tenant operation at scale unproven | Implemented design/code; single-tenant demo | Two-tenant isolation exercise under load |
| Stripe capability unused in demo narrative | Implemented (checkout ops) | A scenario where checkout creation is the correct action |
| Benchmark breadth (one abstention scenario) | Test-evidenced (inv900) | Scenario suite: verified-pay claim, partial evidence, expired consent |

## So, is CHASE meaningfully different?

**Yes — in what it owns, no longer in how it runs.** The runtime questions (loop, subagents, tools, cloud
execution) are converging across Claude Code, Antigravity, Codex, and Fly-hosted agents, and CHASE
deliberately uses the boring end of that spectrum. Any of these harnesses could be extended into a CHASE-like
system; Antigravity's managed cloud execution with securely supplied OAuth credentials[6] is the closest
substrate, and Codex's inherited-authority model[4] shows the industry solving half the problem (constraining
subagents) at the session layer.

**The strongest evidence-based reason to take CHASE seriously** is the combination, enforced in a server
rather than requested in a prompt: a proposing agent with no credentials and no database, a Core that
verifies evidence at its source before drafting, tenant isolation in storage, and an approval bound to the
exact payload — with a demonstrated abstention when the evidence cannot support action.

**The strongest reason for skepticism** is equally concrete: everything above is proven on one seeded
invoice and one benchmark, against local doubles, ending before any customer sees anything. The moat is
currently architectural, not empirical. If generalized discovery, live connectors, and approved delivery
arrive with the same discipline, CHASE is a template other verticals will copy. If they stall, CHASE remains
an unusually well-built demo of principles the harnesses may yet absorb as features.

**Is Fly strategically important to CHASE?** Yes, but as substrate, not as identity. Sprites give each
tenant agent a durable computer[8][9]; Machines give Core its always-on authority; connectors give the
worker its credential custody. Remove Fly and CHASE still runs (locally, in tests, as plain binaries) with
more operational work. Remove the authority/evidence application layer and Fly alone leaves you with a
well-hosted coding agent — which is precisely the distinction this document exists to make.

**Is your moat the harness or the application?** The application — narrowly. The harness CHASE uses is
intentionally minimal; there is no moat in poll/execute. The ledger schema, verification policy,
tenant/token machinery, deterministic composer, and exact-payload approval are the accumulated, test-evidenced
work, and they are also the parts a competitor must rebuild (not re-prompt) to match. That is a real but
appropriable moat: it is measured in correctness under adversarial cases, not in secrets.

**Would you rebuild CHASE on a general agent framework?** The execution loop, yes — gladly; it is commodity
work and the harnesses are better at it. The authority, evidence, ledger, and approval layers, no: those are
the product, and rebuilding them inside a framework whose defaults inherit parent permissions[4] would mean
fighting the substrate to re-establish guarantees CHASE now gets from its topology. The likely future is a
hybrid: harness-grade execution inside CHASE's own boundary, should the agent ever need general tool reach.

**What would change your mind?** Three findings: (1) a harness shipping, by default, server-side tenant
isolation plus exact-payload business approvals plus source-verification gating — at which point CHASE's
layer becomes configuration, not identity; (2) failure in the next milestones (live connectors, generalized
discovery, approved delivery) to hold the same fail-closed properties at scale; (3) evidence that solo
businesses value closed-loop sending over abstention safety at the price CHASE's operational weight
requires. Any one of these would move CHASE from "meaningfully different application" toward "well-built
instance of a converging platform pattern" — still useful, differently valued.

## Sources

Researched 2026-12-30. CHASE claims cite repo-relative paths at the inspected commit; external claims cite
only pages actually fetched:

1. Claude Code subagents — https://code.claude.com/docs/en/sub-agents
2. Claude Code permissions — https://code.claude.com/docs/en/permissions
3. Claude Code MCP — https://code.claude.com/docs/en/mcp
4. Codex subagents (canonical; developers.openai.com/codex/subagents redirects here) — https://learn.chatgpt.com/docs/agent-configuration/subagents
5. Antigravity subagents — https://antigravity.google/docs/subagents/
6. Antigravity Remote Agents — https://antigravity.google/docs/remote-agents/
7. Antigravity overview — https://antigravity.google/docs/overview/
8. Fly Sprites 2.0 announcement — https://fly.io/blog/sprites-2/
9. Fly Sprites 2 overview — https://docs.fly.io/sprites/sprites-2/overview

Gaps recorded: Antigravity docs present no business-ledger/tenant system-of-record contract (absence noted,
not claimed as incapability); Codex fetched pages center local clients and the ChatGPT service; Claude Code
background agents/agent teams were referenced but not separately fetched, so claims stop at the subagents page.


