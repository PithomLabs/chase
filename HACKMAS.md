# CHASE — Evidence-backed accounts receivable

## A. Executive summary

CHASE is an evidence-first accounts-receivable agent for freelancers and solo businesses: it checks whether the
evidence supports the next collection action **before** preparing that action for its owner. Freelancers and
solo businesses routinely have to reconcile unpaid invoices, chase clients, answer "I already paid" claims,
find the contract terms that actually govern an invoice, and draft a response that is firm without being
wrong. Getting that wrong — demanding payment that was made, or asserting terms that don't apply — damages
customer relationships and creates avoidable disputes. CHASE centralizes the invoice, the client
correspondence, and the supporting documents behind an invoice; verifies each document at its source before
relying on it; distinguishes a client's *claim* of payment from verified payment; and prepares an
evidence-backed response that stops at Owner review. It is not merely an LLM writing reminder emails: the
response is composed deterministically from recorded state and verified evidence, and when the governing
evidence cannot be established, CHASE abstains instead of inventing authority.

> **CHASE checks whether the evidence supports the next action before preparing that action for its owner.**

## B. What the end user gets

**Who it's for.** Freelancers and solo businesses who carry receivables themselves — no accounts-receivable
department, no time to manually reconcile every claim against contract documents.

**What CHASE works with.** For each case, CHASE holds together:

- the **invoice** and its recorded state (amount, due date, payment state, collection state) in the Promise
  Ledger — the system of record tracking invoices, evidence, client commitments, payments, discrepancies,
  permissions, and next actions;
- the **client correspondence** bound to that invoice (threads from the client, kept separate from unrelated
  threads until linked);
- the **supporting documents** behind the invoice — the governing statement of work (SOW), rate cards, the
  invoice document itself, delivery acceptance — discovered as candidates and then verified at the source
  (Box) by source, version, and hash before any passage is used.

**How a dispute is handled.** When a client says "I already paid," CHASE records that as correspondence —
not as payment. It checks the authoritative invoice state, reads the bound correspondence, discovers
document candidates, verifies the originals, and only then prepares a response. The response cites the
verified documents, restates the recorded mismatch (e.g. recorded unpaid/disputed vs. the client's claim),
and asks the client to identify the specific disputed item or confirm acceptance — it does not demand
payment it cannot prove is owed.

**Where the owner stays in control.** CHASE prepares; the owner decides. The workflow ends at a prepared,
exact-payload artifact awaiting Owner review. In v0.1.0 there is no customer-delivery path: nothing is sent
to the client by CHASE. (See *Scope and maturity*.)

**End-user workflow, in one line:** invoice lands disputed → owner clicks **Start review** → CHASE reads the
bound correspondence → searches for candidates → verifies evidence in Box → prepares a deterministic,
evidence-cited response → owner reviews the exact prepared message.

CHASE is deliberately **not** a general-purpose accounting platform, a CRM, or an autonomous payment
processor. It is a focused agent for one job: preparing the next, evidence-supported accounts-receivable
action — and knowing when not to.

## C. Hackmas question: What does your agent do?

> CHASE is an evidence-first accounts-receivable agent for freelancers and solo businesses. It verifies the
> documents behind an invoice, distinguishes a client's payment claim from verified payment, and prepares an
> evidence-backed collection response for the owner to review.

## D. The competitive distinction

**Evidence before action.** Most collection automation optimizes for sending quickly. CHASE optimizes for
being right first:

1. A client says an invoice was paid.
2. That statement is *correspondence*, not proof of payment — CHASE preserves the distinction.
3. CHASE checks the authoritative invoice state (in the demo: unpaid, disputed).
4. It discovers supporting-document candidates (Pinecone proposes; it does not establish truth).
5. It verifies the original source documents in Box (source · version · hash) before relying on them.
6. It prepares the response deterministically from verified facts only (composer-v1 adds no facts).
7. It stops at Owner review.

The complementary case matters just as much: in the adversarial benchmark (`inv900-missing-governing`), the
invoice and correspondence exist but no active verified SOW governs the invoice. CHASE **abstains** with
reason `governing_evidence_missing` rather than inventing contractual authority. Commercially, this is the
valuable behavior: it prevents unsupported collection claims, false confidence, and the customer-relationship
harm that follows from asserting terms you cannot verify.

## E. Architecture for developers and operators

CHASE runs as three Fly.io Sprites/Machine roles with a strict authority boundary (see `docs/architecture.md`
for the component table):

- **Role 2a — Personal Agent Sprite** (`cmd/chase-agent`, `internal/agent.Client`): the tenant-scoped bounded
  agent runtime. It long-polls Core for claimed runs and *proposes* work through the supported Core API
  (`/internal/agent/poll`, `/context`, `/evidence/search`, `/draft`, `/proposal`) using per-component Ed25519
  identity and Core-issued, operation-scoped run tokens. It has **no database pool and no provider
  credentials** (no Gmail/Box/Pinecone/Stripe/Resend/model keys), and no authority to execute business
  mutations.
- **Role 2b — CHASE Core Fly Machine** (`cmd/chase-core`, `internal/host.Host`): the trusted business
  authority and sole owner of tenant identity, financial state, evidence sufficiency, approval
  creation/consumption, and external effects. It owns the Promise Ledger, SOW resolution, evidence
  verification, approval payloads, and the owner UI. Core is the only asymmetric token issuer; runs persist
  with claim/lease/redelivery semantics.
- **Provider Connector Worker Sprite** (`internal/providers.ProviderServer`, `/v1/box/*`, `/v1/pinecone/*`,
  `/v1/stripe/checkout`): trusted infrastructure that holds provider connectors and executes authenticated,
  schema-constrained, tenant-bound requests from Core. It makes no LLM-driven business decisions. Provider
  credentials stay inside this boundary (in Fly connector-gateway mode, credentials are omitted from the
  worker entirely).

State and evidence: **Neon/PostgreSQL** is the authoritative application state (invoices, runs, evidence,
approvals) with tenant-scoped, row-level-secured storage. **Box** is the authoritative document repository —
the source of truth for evidence passages. **Pinecone** provides candidate discovery/retrieval only; its
results are proposals, never proof. The **approval broker** (in Core) presents the exact proposed customer
communication for Owner control.

```mermaid
flowchart LR
  Owner["Owner (browser)"] --> Core["Role 2b: CHASE Core Machine\nPromise Ledger · policy · approvals"]
  Agent["Role 2a: Personal Agent Sprite\nbounded loop, proposes only"] -->|"long-poll + operation-scoped tokens"| Core
  Core -->|"authenticated, schema-constrained"| Worker["Provider Connector Worker Sprite"]
  Worker --> Box["Box\nsource evidence"]
  Worker --> Pine["Pinecone\ncandidates only"]
  Worker --> Stripe["Stripe\ncheckout"]
  Core --> PG[("Neon / PostgreSQL\ntenant-scoped state")]
  Core --> Notify["Notification worker (Resend)\nowner notifications only"]
```

Trust direction matters: the personal agent proposes; Core disposes. Nothing the agent suggests becomes a
business action without Core validation, and nothing customer-facing exists beyond a prepared artifact in
v0.1.0.

## F. Hackmas question: Which Sprites connector(s) did you use?

All provider connectors are held by the trusted **Provider Connector Worker Sprite**, never by tenant
personal-agent Sprites. Statuses below distinguish *implemented* (code + live/local backends in this repo),
*configured*, and *demo-exercised* — the submitted recording used **local provider doubles**, not live
connectors (see §I).

| Connector | Purpose | Architectural owner | Status |
|---|---|---|---|
| Box | Source-document retrieval and verification (`/v1/box/verify`, evidence index) | Provider Connector Worker | Implemented (live + local backends); demo-exercised via **local double** |
| Pinecone | Evidence candidate discovery (`/v1/pinecone/query`, upsert) | Provider Connector Worker | Implemented (live + local backends); demo-exercised via **local double** |
| Stripe | Checkout creation (`/v1/stripe/checkout`) | Provider Connector Worker | Implemented (live + local backends); **not** exercised in the demo, and it did not verify the Acme invoice |
| Resend | Owner notification delivery (separate notification worker; email-delivery adapters) | Notification worker | Implemented (live + local backends); isolated — never the customer collection mailbox, never exposed to agent Sprites |

Gmail is **not** a Fly Sprites connector: client correspondence is read/synchronized through Core's Gmail
integration, and CHASE has no Gmail send path. Customer email delivery is unavailable in v0.1.0.

## G. Security, authority, and tenant isolation

- A tenant's personal agent never gets unrestricted access to shared infrastructure: no database handles, no
  provider credentials, no direct external effects (Role 2a holds none of these by construction).
- Provider credentials remain inside the trusted connector boundary; in Fly connector-gateway mode the
  worker itself holds none and calls the gateway inside the Sprite.
- Core derives and enforces tenant scope on every request; tenant roots and descendant access are validated,
  and storage is tenant-scoped with forced row-level security.
- Inter-component requests are authenticated (per-component Ed25519 identities) and schema-constrained;
  run/operation tokens are Core-issued, operation-scoped, and replay-protected by a durable nonce table.
- Evidence must be authorized and verified (source · version · hash) before it can support a business
  action. An agent proposal is not an authorized business action — Core validates exact proposals against
  recorded state.
- Owner approval is a distinct control boundary: the approval binds the **exact payload** (recipient,
  subject, body — via body/payload digests — together with invoice and sender/provider context). Any changed
  payload must not inherit a previous approval, and expired or consumed approvals must not authorize a new
  action. (In v0.1.0 the flow ends before any consumption/send path.)

The primary video demonstrates the visible parts of this model (tenant-scoped case, verified evidence,
prepared-only ending). It does not, by itself, demonstrate token replay protection, RLS enforcement, or
digest binding — those are implementation properties evidenced in source and the prior test record, not
claimed as video-proven.

## H. Reliability and operational model

Implemented mechanisms (source in `internal/app`, `internal/host`, `internal/agent`, `internal/providers`,
`internal/store`):

- **Durable workflow:** runs persist in PostgreSQL with claim/lease/redelivery; the agent long-polls with
  reconnect/backoff, and completed stages are stage-skipped on retry rather than recomputed blindly
  (durable stage-skip with transaction boundaries per stage).
- **Bounded retries:** provider read-only calls retry with backoff honoring `Retry-After`; writes are
  record-once/idempotent where the domain requires it (e.g. attempt-initiated and corpus-sender uniqueness
  constraints in migrations).
- **Evidence recovery:** candidate discovery and Box verification are separate phases; verification failures
  fail closed (evidence is not softly downgraded into a citation).
- **Ambiguous outcomes are explicit:** e.g. a Gmail synchronization that cannot prove completeness is
  flagged and propagated through case state instead of silently proceeding as if complete; expired Gmail
  authorization blocks with `gmail_expired` rather than drafting from stale correspondence.
- **Fail-closed abstention:** missing governing evidence ends the run as blocked with a typed reason
  (`governing_evidence_missing`) — a first-class outcome, not an error path.
- **Observable states:** every run records ordered, user-visible progress steps (reading → checking →
  searching → verifying → drafting) with terminal states; the owner UI surfaces needs-attention/blocked
  reasons instead of spinning indefinitely.

Not implemented / future work: customer delivery of any kind in v0.1.0, generalized autonomous discovery
across arbitrary inboxes, and bank/payment-processor verification of claims (Stripe checkout exists as a
connector capability; it is not used to verify the demo invoice).

## I. Demo guide and evidence

Two videos accompany this submission through the Hackmas portal (they are deliberately **not** committed to
this repository — no Git LFS is configured — and no public hosting URL is claimed):

- **`primary.webm` (76s)** — the genuine local Acme Studio INV-001 workflow: title → seeded case
  (USD 6,000, unpaid/disputed) → the owner's own Start review click → ordered progress with the SOURCE
  panel (Pinecone candidates vs. Box-verified documents) → the client's "payment sent" claim held as
  correspondence against the recorded unpaid/disputed state → deterministic composer-v1 proposal →
  prepared artifact awaiting Owner review (digest-bound, nothing sent).
- **`appendix.webm` (15s, BENCHMARK)** — `inv900-missing-governing`: invoice and bound correspondence with
  no verifiable governing SOW; CHASE abstains (`ui_state=blocked,
  reason=governing_evidence_missing`), test PASS in the same session. This is a benchmark evaluation against
  known ground truth, not a second live workflow.

Read the recording honestly: it is a **local demonstration against local provider doubles** (fake
Gmail/Box/Pinecone/Inference servers in the test harness; 700 ms/request latency padding in the doubles so
each genuine stage paints on screen — timing only, disclosed in the package's `capture.log.json`). What
the video proves is the local workflow's behavior end-to-end; what it does not prove is live-provider or
deployed behavior. The demo ends with a prepared artifact awaiting Owner review and **no customer message
was sent** — customer delivery is unavailable in v0.1.0.

## J. Scope and maturity

Candidly: the golden-path scenario uses a seeded tenant/client/invoice/dispute with seeded, bound
correspondence and documents. The recording is not proof of generalized autonomous discovery across
arbitrary customer inboxes, does not demonstrate live customer email delivery (none exists in v0.1.0), and
the appendix is a separate benchmark, not a second live workflow. The current version ends at Owner review
by design. Within that scope, the guarantees are real: claim ≠ proof, candidates ≠ verified evidence,
deterministic preparation from verified facts, fail-closed abstention — each demonstrated in the recording
or the benchmark, and each enforced in code paths a reviewer can read.

## K. Hackmas question: Is there anything else judges should know?

> The defining feature of CHASE is not that it can write a collection email. It is that it knows the
> difference between a client's claim, a candidate document, verified source evidence, and an authorized
> action. When the evidence is insufficient, CHASE abstains. When the evidence supports a response, it
> prepares that response while keeping the owner in control. This is the foundation for a safer, more
> trustworthy accounts-receivable agent.

## L. X post

> Meet CHASE: an evidence-first agent for freelancers & solo businesses. It verifies invoice evidence,
> separates a client's “paid” claim from proof, and prepares a response for owner review. Built on Fly.io
> Sprites 2 with Box, Pinecone & Stripe. @flydotio #Hackmas

