I’ll first read the three planning documents and survey the CHASE repository as it currently exists. I will not modify anything while planning.

The CHASE directory is greenfield: it contains only the planning Markdown files, with no `go.mod`, source, or tests. I’m now inspecting the actual published Miniapp Studio v0.2.12 SDK/runtime contracts so the plan uses real APIs rather than inferred ones.

While the API survey agents finish, I’m reading the critical SDK entry points directly to pin exact signatures and integration constraints.

I’m starting the CHASE implementation. First I’m completing the mandatory instruction discovery and baseline environment checks; then I’ll bootstrap the module and phases.

Instruction discovery is complete (no `AGENTS*.md` in CHASE; all eight Miniapp Studio instruction files reviewed). I’m bootstrapping the CHASE module now and will build the domain, persistence, API v3 app, providers, agent long-poll, UI, and tests incrementally.

I’m adding the first deterministic unit tests for CHASE’s domain rules and Gmail token vault, then I’ll verify the new internal packages build and pass before moving on to the API host.

I caught a path error in the last write: two new provider files were written into the Miniapp Studio worktree instead of CHASE. I’m removing only those two newly created untracked files immediately and placing them under `/home/chaschel/Documents/go/chase`.

The domain, vault, store adapters, migrations, provider worker contracts, and API v3 app registration are now written. I’m resolving the v0.2.12 module graph and compiling the new packages to catch integration issues early.

The domain, schema, provider worker contracts, and SDK registrations now compile. I’m wiring the Core HTTP surface, session/OIDC endpoints, and Role 2a long-poll protocol next, then I’ll run the first PostgreSQL-backed end-to-end test.

I caught the same path mistake on the UI files and am correcting it immediately: moving only those new UI files out of the Miniapp Studio worktree into `/home/chaschel/Documents/go/chase/internal/host/`.

I’m adding the deterministic evidence corpus and PDF text/page extraction next, so the seed task and evidence verification share one source of truth.

The CHASE host now builds and passes real API v3 Query execution against PostgreSQL 18. I’m adding the full golden-path test next: Role 2a long-poll, evidence search/verification, draft, proposal, Flow approval, and approved Gmail send.

The Flow now executes and the Gmail effect succeeds, but I found a replay-shape issue: on a later Flow turn the recorded Effect result arrives as decoded JSON rather than the original Go struct, so the receipt lost `provider_message_id`. I’m normalizing the Effect result through JSON in the Flow handler before recording the receipt.

The CHASE golden path now completes end to end: Role 2a long-poll, evidence search/verification, draft, proposal, Flow approval via `TxApprovalAs`, and the approved Gmail effect with a recorded receipt. I’m running the full test suite including the new adversarial and RLS tests.

The full suite exposed two test-order/transaction issues: a test wasn't resetting schemas, and failure-marking inside a rolled-back command transaction didn't persist the blocked run. I'm fixing those and re-running the complete suite.

The full CHASE suite now passes on PostgreSQL 18, including golden path, RLS isolation, blocked reasons, long-poll redelivery, and provider tests. I’m checking that the Flow handler is accepted by Miniapp Studio’s canonical flow translator, then I’ll finish the worker/core binaries, Taskfile, and documentation.

I’m adding the five executable entrypoints (Core, Personal Agent, Provider Worker, Notification Worker, Inference Worker) and the Taskfile-driven local PostgreSQL/test workflow now.

I’m adding the remaining acceptance surfaces: signed Stripe/Resend webhook handling with event-ID deduplication and tests, plus the architecture/task documentation.

The implementation and tests are in place. I’m writing the required instruction-discovery record, architecture record, corpus notes, README, and then I’ll run the final Taskfile verification/evidence commands.

The implementation is feature-complete for the local vertical slice; I’m running the final Taskfile verification lanes now, including the full PG18 suite, race suite, and acceptance subset.

The full implementation is ready for final verification. I’m running the complete Taskfile lane set now: static/build, hermetic tests, PostgreSQL 18 tests, race tests, acceptance tests, and evidence capture.

Implemented CHASE as a Go module at **`github.com/pithomlabs/chase`** in `/home/chaschel/Documents/go/chase`, using the published **Miniapp Studio v0.2.12** module family. No Miniapp Studio files were modified; the Studio worktree remains clean at `b7908b1142733347ea29c09eb0617a000a412ba3`.

## What was built

- **Module and task workflow**
  - `go.mod` / `go.sum` pin all five Miniapp Studio v0.2.12 modules (`root`, `kernel`, `runtime`, `sdk`, `t1`), Go 1.27.3.
  - `Taskfile.yml` exposes `deps:verify`, `fmt`, `vet`, `build`, `test`, `test:race`, `test:db`, `test:race:db`, `acceptance`, `evidence`, `corpus:verify`, `core:seed`, `core:run`, `agent:run`, worker tasks, and `live:preflight`.
  - `scripts/test-db.sh` provisions a disposable digest-pinned PostgreSQL 18 container with cleanup.
- **Domain rules** (`internal/domain`)
  - Deterministic single-governing-SOW resolution with zero/multiple/unverified failure.
  - Tenant-bound evidence verification against exact Box file/version/content hash.
  - Exact-payload approval digest, 24h expiry, single-use semantics, and payload-change invalidation.
  - Payment claims in email never mark an invoice paid.
  - Escalation pauses collection with a reason and never sends/creates an approval.
  - Structured `AgentProposal` validation and six specific blocked reasons.
- **PostgreSQL 18 schema/RLS** (`internal/store`)
  - Migration `000001_chase_core.up.sql` defines tenant, client, invoice, document, governing-SOW, evidence, Gmail connection, Gmail message, agent run/event, proposal, approval, external action, send receipt, notification, Stripe/Resend event, audit, and session tables.
  - Forced RLS with `app.tenant_id` tenant policies on tenant-owned tables.
  - Repository supports both API v3 transaction-scoped `sdk.Reader`/`sdk.Writer` handles and host-owned pgx transactions.
- **Miniapp Studio API v3 application** (`internal/app`, `internal/host`)
  - Registered `sdk.Query` and `sdk.Command` operations for dashboard, proposal, run request, proposal submission, approval decision, and escalation.
  - Durable approval/send Flow using `sdk.Flow`, `sdk.Approval`, `sdk.WithSignals`, `sdk.Wait`, `sdk.TxApprovalAs`, and `sdk.Effect`; approval decisions are delivered through `sdk.Deliver` from a bound writer.
  - Core host uses the single app-owned pool, kernel/runtime/t1/River migrations, `minirun.Stores` with `Atomic`/`Lifecycle` = `*pgstore.Store`, `fx.NewDriver`, `execb.NewGovernedHost`, `execa.New`, Flow runtime, approvals, grants, and River `FlowWorker`/`ResumeWorker`.
  - Google OIDC routes, PostgreSQL `webauth.Store` implementation, separate Gmail OAuth routes, and AES-256-GCM Gmail refresh-token vault with key-version rotation.
  - Core-owned Gmail retrieval extension and sync route (`internal/host/gmail.go`).
- **Providers and workers**
  - `internal/providers`: Box/Pinecone/Stripe/Resend/Inference worker contracts, service-token authentication, strict request validation, tenant mismatch rejection, closed responses, Stripe/Resend webhook signature verification and event deduplication, local reference backends, and live HTTP backend constructors.
  - Five binaries: `cmd/chase-core`, `cmd/chase-agent`, `cmd/chase-provider-worker`, `cmd/chase-notification-worker`, `cmd/chase-inference-worker`.
  - `internal/agent`: Role 2a long-poll client with 30s-style bounded polling, immediate reconnect after no-work, capped exponential backoff, run-scoped tokens, and proposal-only execution.
- **Evidence/corpus**
  - Deterministic text-native PDF builder/extractor with page mapping (`internal/evidence/pdf.go`) and four synthetic Acme documents plus synthetic correspondence.
- **UI**
  - One Core-served screen (`internal/host/ui/index.html`) with Ready, Running, Needs approval, and Completed/Blocked states, real event rendering, exact-payload approval warning/digest, Approve & Send, Reject, and Escalate.

## Verification executed

All final runs used the real module graph and local PostgreSQL 18:

| Command | Result |
|---|---|
| `task deps:verify fmt vet build corpus:verify` | **PASS**, exit 0; corpus reports 4 documents / 6 messages |
| `task test` | **PASS**, exit 0 |
| `task test:race` | **PASS**, exit 0 |
| `task test:db` | **PASS**, exit 0 on disposable PostgreSQL 18 |
| `./scripts/test-db.sh -json` | **PASS** — `pass=36 fail=0 skip=0`, exit 0 |
| `task test:race:db` | **PASS**, exit 0 |
| `task acceptance` | **PASS**, exit 0; golden path, RLS, blocked states, missing evidence, Gmail vault/sync, webhooks, Stripe/Resend local demos |
| `task evidence` | **PASS**, exit 0; captured `plans/evidence/acceptance-20261227T060821Z.log` |
| `task live:preflight` | **BLOCKED**, exit nonzero — missing owner credentials listed by variable name only |

The golden-path test `TestGoldenPathRole2AAgentApprovalGmailSend` exercised Role 2a long-poll → trusted context read → Pinecone query → Box file/version verification → Core-mediated draft → proposal validation → durable Flow approval via `TxApprovalAs` → approved Gmail effect once → recorded send receipt. Duplicate/conflicting approval requests did not produce another Gmail call.

## Live gates and limitations

- **BLOCKED / NOT RUN:** Fly provisioning of Core plus four Sprites, live role-to-role dispatch, real Google OIDC login, Gmail OAuth consent/retrieval/send, live Box/Pinecone/Stripe/Resend/model calls, and hosted Neon PostgreSQL 18 acceptance. `plans/evidence/live-preflight-v1.log` records the missing credential variable names.
- **Gmail live credential path:** the published v0.2.12 `sdk.ReadCapability` path does not carry fx credential minting, and `fx.MintedLease` cannot be constructed with a token outside `runtime/fx`; the live Gmail credential path therefore remains the documented Owner decision item (Option A temporary Core-owned Gmail transport exception vs Option B reduced no-send demo), due **December 28, 2026 end of day Asia/Manila** if not proven. The local golden path uses a Gmail HTTP double and does not claim live Gmail integration.
- **Gate B:** per the later review correction, CHASE uses Go-native API v3 and does not change the declarative MiniappSpec v1 read-only gate. F1 remains open and untouched.
- **Upstream packaging quirk:** published `t1@v0.2.12` contains a test-only import of the retired root `store` package; `go mod tidy -e` was required to resolve `go.sum`. This does not affect CHASE’s production build or tests.
- **Taskfile-first:** repeatable build/test/migration/seed/acceptance/evidence operations are exposed through `Taskfile.yml`; read-only inspection was used directly where appropriate.

## Key documentation and evidence paths

- `README.md`
- `docs/instruction-discovery.md`
- `docs/architecture.md`
- `docs/demo-corpus.md`
- `docs/runbook.md`
- `plans/evidence/README.md`
- `plans/evidence/acceptance-20261227T060821Z.log`
- `plans/evidence/live-preflight-v1.log`

No commit was created in `/home/chaschel/Documents/go/chase` because the directory is not a Git repository.

# Context

`/home/chaschel/Documents/go/chase` is currently a greenfield directory containing only `plans/*.md` — no `go.mod`, source, tests, migrations, Taskfile, or Git repository. The implementation will create the CHA SE module at **`github.com/pithomlabs/chase`** using the published **Miniapp Studio v0.2.12** contracts, and will not modify Miniapp Studio, CHASE's separate planning docs, or F1.

The governing scope is `plans/prompt3_min2.md` as amended by `plans/prompt3_min2_review.md`. The review is cumulative; its later sections are authoritative:
- The earlier “Gate B” blocker is corrected: CHASE is a Go-native API v3 Miniapp, so it uses the supported API v3 mechanisms and does not try to enable writes in declarative MiniappSpec v1.
- G-01 is closed by published Miniapp Studio v0.2.12. CHASE still must verify its own live Neon/Fly/provider integration.
- Role 2a (Personal Agent) proposes only; Role 2b (CHASE Core) owns authority, validation, state and execution.
- Provider Worker, Notification Worker, and Inference Worker are trusted infrastructure, not additional Miniapp roles or business authorities, and retain separate credential boundaries.
- The January 1 demo corpus is one provider-backed golden scenario plus four adversarial cases; a blind evaluation corpus is post-January 1.
- The dashboard is one Core-served screen with four states and six explicit Blocked reasons.
- Routine repeatable operations must be Taskfile-first; diagnostic reads and ordinary Git operations are exempt.
- The Product demo is one client (Acme Studio), one invoice, one dispute, one governing SOW, one proposal, one exact-payload approval, and one real Gmail send; Stripe and Resend are independent supporting demonstrations.

# Verified Miniapp Studio v0.2.12 constraints

These are the concrete facts the implementation must account for:

1. **Module family:** Miniapp Studio v0.2.12 is published as five Go modules, Go 1.27.3: root `github.com/PithomLabs/miniapp-studio`, `.../kernel`, `.../runtime`, `.../sdk`, `.../t1`. CHASE must pin and verify the published modules/checksums in `go.sum`; no local `replace` as the release path.
2. **API v3 registration:** `sdk.New`, `sdk.Query`, `sdk.Command`, `sdk.Job`, `sdk.Batch`, `sdk.Flow`; contexts `sdk.Reader`, `sdk.Writer`, `sdk.Task`, `sdk.Item`, `sdk.Run`; DB handles are only transaction-scoped `ctx.DB()` / `sdk.LoadAs` / `sdk.TxAs` / `sdk.TxApprovalAs`.
3. **Provider contracts:** `sdk.Capability[Req,Resp]` (`Ref`, `Call`, `Reconcile`, `Classify`), `sdk.ReadCapability[Req,Resp]`, `sdk.Connection.Do`, `sdk.CapabilityDeclaration`, `sdk.ProviderIdempotency`, `sdk.Limits`; runtime binders `execb.BindCapability`, `execb.BindReadCapability`, `execb.BindDescriptors`, `execb.BindCredentials`.
4. **Approval contract:** approval delivery uses `sdk.Approval` + Flow `sdk.WithSignals`, `sdk.Wait` for the signal, and `sdk.TxApprovalAs` in the Flow context. The approval path must **not** use a Class A `NewGoverned` Command or a hand-built approval flag.
5. **Flow translation constraints discovered in source:** `flowtranslate` supports `sdk.Wait` and `sdk.TxApprovalAs`, but not `sdk.WaitAs`; use `sdk.Wait` with JSON/unmarshal or `sdk.Wait` over a signal name/composite literal that `flowtranslate.resolvePin` accepts. Bind all flow versions before `DefinitionFor`; register the resulting `durable.Definition`.
6. **Host composition constraints:** canonical production pieces are `pgutil.NewPoolChecked` / `dbenv` for the single app-owned pool, `kernel/pgstore.OpenWithPool` + framework migration paths, `minirun.Stores` with `Atomic`/`Lifecycle` wired to `*pgstore.Store`, `fx.NewDriver`, `execb.NewGovernedHost` (or `NewHost` where appropriate), `execa.New`/`NewGoverned`, `host.BindCommander`, `BindRiverClient`, `BindGrants`, `BindFlowRuntime`, `BindApproval`, and River workers. `execb.NewGovernedHost` arms broker budgets, so CHASE must seed `studio.broker_budgets` rows for every consequential capability scope via `broker.SetBudget`.
7. **Framework gaps to handle explicitly, not hide:**
   - There is no complete host template in Miniapp Studio; build composition from the tested runtime patterns and verify locally.
   - `sdk.Run` exposes only `Context()` (not `Identity()`); Flow handlers must not trust request/agent-supplied tenant data and must use the tenant-scoped `Writer`/DB context from `TxApprovalAs`.
   - `sdk.ReadCapability` currently invokes the bound read adapter directly and does not use `fx` credential minting or enforce operation `Spec.Uses`. Therefore external authenticated reads (especially Gmail OAuth reads) need an explicit Phase 0 proof; stop and escalate the exact source evidence if v0.2.12 cannot support the required Core-held Gmail credential safely.
   - Browser-facing approval decisions should use framework-supported delivery (`sdk.Deliver` from a bound Command/Writer or `execb.Host.DeliverHookFor` in a Core transaction), never a direct GET or provider call.
   - Workflow files may import `sdk`/`spec` directly; other Studio packages and `net/http` need the required `// admit:allow <reason>` annotations and matching `miniapp.json` allow-lists. Response types must be closed projections.

# Implementation plan

## Phase 0 — Repository bootstrap and instruction/architecture records

Create in `/home/chaschel/Documents/go/chase`:

- `go.mod`:
  - `module github.com/pithomlabs/chase`
  - `go 1.27.3`
  - require the five published Miniapp Studio v0.2.12 modules and direct dependencies actually imported (`pgx/v5`, River where runtime composition needs it, `golang.org/x/oauth2` for Google OAuth/OIDC, a pinned pure-Go PDF text extractor such as `github.com/ledongthuc/pdf`, and no unnecessary dependencies).
- `go.sum` produced through a Taskfile dependency-verification target using the official Go proxy/sumdb; verify nested sums against Miniapp Studio’s v0.2.12 `modules.lock` where applicable.
- `Taskfile.yml` with documented, idempotent tasks for:
  - environment/instruction discovery and dependency verification;
  - disposable local PostgreSQL 18 start/stop/reset and migration;
  - build, format, vet, unit tests, race tests, PostgreSQL integration tests;
  - demo fixture seeding (tenant, client, invoice, SOW metadata, synthetic documents);
  - deterministic Box/Pinecone seed and corpus verification;
  - API v3 acceptance tests, adversarial corpus tests, UI state tests;
  - provider/worker smoke tests, golden-path rehearsal, evidence generation;
  - idempotent Fly/Neon bootstrap/provision/deploy/health verification and live smoke tests (owner credentials required);
  - architecture/contract checks and final report.
- `docs/instruction-discovery.md`: record every discovered `AGENTS*.md` and applicable Miniapp Studio instruction file read (CHASE currently has none; Miniapp Studio has its eight `AGENTS*.md`), scope, restrictions, conflicts, and resolution.
- `docs/architecture.md`: the required 15-row architecture record (Role 2a runtime, Role 2b runtime, DB access, authentication, Role 2a→Core, Core→Provider Worker, Core→Inference Worker, Core→Notification Worker, Gmail read/send, Box/Pinecone, Stripe, Approval, UI, Lifecycle, Testing), each naming actual v0.2.12 package/API, source reference, execution location, CHASE-owned vs framework-owned responsibilities, local proof, and live proof status.

## Phase 1 — Data model, migrations, and tenant isolation

Create an embedded CHASE migration set invoked through Miniapp Studio’s supported migration path (`pgutil.MigrateFS` / `migratedb`) — not an independent pool or ad-hoc DDL path.

Minimum tables (PostgreSQL 18, each tenant-owned table has `tenant_id`, constraints, and forced RLS with a tenant policy):
- `chase_tenants`, `chase_memberships` / authenticated Owner identity mapping;
- `chase_clients`;
- `chase_invoices` with amount, due date, `payment_state` (`unpaid`), `collection_state` (`disputed`/`paused`), revision;
- `chase_documents` with Box file/folder/version identity, content hash, trusted relationship kind;
- `chase_governing_sows` with client, effective dates, active/current Box file/version reference, one-active-SOW invariant;
- `chase_evidence_refs` with document, page/section, passage, Box verification status, Pinecone metadata;
- `chase_gmail_connections` with encrypted refresh-token ciphertext, key version, OAuth status, token/connection version, never plaintext tokens;
- `chase_gmail_threads` / selected correspondence references;
- `chase_agent_runs` (`queued`, `claimed`, `running`, `completed`, `failed`, lease/claim fields) and `chase_agent_run_events` (`gmail.retrieving`, `evidence.searching`, `evidence.verifying`, `proposal.drafting`);
- `chase_proposals` with base business revision, extracted facts, evidence refs, subject/body, canonical digest, status;
- `chase_approvals` with tenant, Owner, action, recipient, subject, body digest, invoice/subject revision, 24h expiry, single-use state, consumed timestamp;
- `chase_external_actions` / `chase_send_receipts` with stable effect/send identity, Gmail response ID/thread ID, status and honest UNKNOWN state;
- `chase_notifications` / Resend delivery records;
- `chase_stripe_events` and `chase_resend_events` for signature-verified, event-dup-deduplicated webhook inboxes;
- `chase_audit_records` (not claimed tamper-evident).

Also implement deterministic single-active-SOW resolution and all domain rules in `internal/domain` (or equivalent small packages):
- Given invoice/client, require exactly one active SOW whose effective dates cover the invoice and whose current Box file/version verifies.
- Zero, multiple, conflicting, missing, or unverifiable SOW/evidence => fail closed and require human escalation; the LLM never selects the governing agreement.
- Correspondence is untrusted input; prompt injection cannot change tenant scope, authorization, or financial state.
- A client payment claim in email never changes `payment_state` or `collection_state` without authoritative evidence.
- Exact approval digest is computed from canonical recipient + subject + body + invoice/subject revision; changing the payload invalidates prior approval; approval is single-use and expires after 24 hours.
- Escalate means set collection state to `paused`, require/record a reason, send nothing, create no approval, and start no new run.

## Phase 2 — API v3 application surface and Core host

Define the CHASE app in `internal/app` using actual v0.2.12 SDK shapes:
- `app := sdk.New("chase")`
- `sdk.Query` operations for case/dashboard state, current proposal/approval, run state/events, and supporting status.
- `sdk.Command` operations for recording the demo case seed, requesting an agent run, delivering an approval decision (calling `sdk.Deliver` from a bound Writer with the stored flow `execRef`), rejecting, escalating/pausing, and Stripe/Resend webhook processing where appropriate.
- `sdk.Flow` for the durable approval/send lifecycle:
  - declare `sdk.Approval[...]("chase.send.approval", sdk.Expires(24*time.Hour), sdk.BindTo(...), sdk.RequirePermission(...))`;
  - register Flow with `sdk.WithSignals("chase.send.approval")`;
  - `sdk.Wait(ctx, "await_approval", sdk.Signal[...]{Name: "chase.send.approval"})` (not `WaitAs`, due `flowtranslate`), then `sdk.TxApprovalAs(ctx, "apply_approval", "chase.send.approval", ...)` to lock/re-read approval, verify exact digest/subject revision, consume approval, and update action state transactionally;
  - call the Gmail send capability via `sdk.Effect(...)` only after the approval-applied transaction;
  - preserve any provider-supported idempotency; otherwise hold/reconcile ambiguous outcomes as UNKNOWN and never blindly resend.
- Generate and bind the Flow manifest with the framework’s canonical translator; bind all versions before `DefinitionFor`/`Register`.

Core host in `cmd/chase-core` + `internal/host`:
- Open one app-owned PostgreSQL 18 pool with `pgutil.NewPoolChecked`/`dbenv` in production (local `pgutil.NewPool` or test harness for local tests).
- `pgstore.OpenWithPool`; apply kernel migrations, runtime migrations (`runtime/migrate`), t1 durable/approvals/evidence/River migrations, and CHASE migrations.
- Construct `minirun.Stores` with `Idempotency`, `Journal`, `Receipts`, `Audit`, `Authz`, `Atomic: ks`, `Lifecycle: ks`.
- Construct `fx.NewDriver`, an approval/grants store, `execb.NewGovernedHost` (seed budget rows with `broker.SetBudget` for every capability scope), bind River client/commander/grants/flow runtime/approvals/capabilities.
- Use `execa.New`/`execa.NewGoverned` for Class A queries/commands as appropriate; do not use `NewGoverned` for the Gmail approval path.
- Serve the single Core HTTP UI via `t1/httpbound.NewServer`; session handling uses `t1/webauth` (with a CHASE Postgres `webauth.Store` implementation) plus Google OIDC login; Google login does not grant Gmail access.
- Gmail OAuth is a separate flow requesting only `gmail.readonly` and `gmail.send`; store only encrypted refresh token in CHASE Core (AES-256-GCM, key from Core deployment secret, key-version column, rotate/re-encrypt and revoke paths, never log tokens).
- Register all operations in the app and bind jobs/flows/approvals/capabilities; ensure `miniapp.json` declarations and source import annotations match admission rules.

## Phase 3 — Provider extensions and constrained workers

Create separate binaries and Go extension packages:
- `cmd/chase-provider-worker` + `internal/providers/{box,pinecone,stripe}`:
  - holds only Box/Pinecone/Stripe connector credentials;
  - narrow authenticated internal HTTP contract with versioned request/response schemas, bounded bodies/timeouts, service auth via framework credential path, and tenant derived only from verified Core context;
  - Box: retrieve/verify file metadata + version/content, upload generated evidence index, enforce tenant-root/descendant checks with stable Box IDs;
  - Pinecone: namespace derived from trusted tenant, upsert deterministic chunks, query, metadata verification, Pinecone-hosted embedding inference; no embeddings in Inference Worker;
  - Stripe: test-mode product/price/customer/Checkout operations; signed webhook verification and event deduplication.
- `cmd/chase-notification-worker` + `internal/providers/resend`: Resend-only Notification Worker, approved template “Approval needed”, signed webhook inbox with event-ID dedupe; never send customer invoice email.
- `cmd/chase-inference-worker` + `internal/providers/inference`: one configured model Connector, no database and no Box/Pinecone/Stripe/Gmail/Resend access; bounded schema-validated inference only.
- `internal/providers/gmail`:
  - OAuth token manager and AES-256-GCM vault in Core;
  - `sdk.Capability` for approved send with `sdk.Connection` to Gmail API and Fext credential minting via `fx.CredentialBinding`/`CredentialMinter`;
  - Gmail API read path via the exact v0.2.12 supported mechanism validated in the Phase 0 spike. If `ReadCapability` cannot carry the Core-held OAuth credential safely, stop that dependency and present the exact source/test evidence and the documented Owner options rather than adding raw HTTP or a parallel effect mechanism.
- All provider SDK/HTTP code stays inside extension packages; Studio core is not modified.

## Phase 4 — Role 2a Personal Agent and dispatch

Implement `cmd/chase-agent` and `internal/agent`:
- No database, no provider credentials, no Gmail/Box/Pinecone/Stripe/Resend/model credentials.
- Long-poll from Sprite to Core over the authenticated private path:
  - maximum poll ~30 seconds;
  - Core returns assigned run immediately or explicit no-work at timeout;
  - immediate reconnect after no-work;
  - exponential backoff with jitter capped at ~5 seconds on connection failure;
  - Core persists run before dispatch; explicit claim/ack/lease; unacknowledged/expired claims become safely redeliverable; duplicate delivery binds to stable run ID so no duplicate proposal/execution.
- Always-on Fly Sprite configuration for the demo (disable sleep/autostop/suspension), with explicit readiness check.
- Run-scoped, short-lived Core-minted authorization bound to tenant, agent identity, run ID, audience, permitted operations, and expiry; reject expired/replayed/cross-run/cross-tenant use.
- Calls only Core-mediated operations for context read, evidence search, evidence read, and proposal submission. It may request Inference Worker work through Core; it must not receive raw model credentials.
- Submits only the structured `AgentProposal` shape from the review; never treats it as authorization or business mutation.

## Phase 5 — Evidence, Box/Pinecone seed, and demo corpus

- Build one deterministic Taskfile seed task for four text-native synthetic Acme documents:
  - Box file/version → text extraction with page mapping → deterministic page/section chunks → Pinecone embeddings → Pinecone upsert with metadata (`tenant`, `document_id`, `box_file_id`, `box_version_id`, `content_hash`, `chunk_id`, `page`, `section`).
  - Upload a simple Markdown/JSON evidence index into the case Box folder (never modify originals).
  - Idempotent reruns and verify existing state first.
- Corpus for the Jan 1 scope: one Gmail demo mailbox with ~12–18 realistically delivered messages across 4–6 threads + a few unrelated/distractor messages, using controlled sender accounts and real Gmail delivery; do not inject fake Gmail rows into Neon. Plus the four mandatory adversarial cases (payment claim without verification, missing/unverifiable evidence, changed approved payload, cross-tenant access). Blind corpus is explicitly post-January 1.
- Surface synthetic status only in external/demo materials, not in agent instructions/tool responses/runtime context.
- Keep expected-results manifest outside agent runtime context.

## Phase 6 — Dashboard UI

One Core-served screen, four states, no separate frontend service:
- Ready: tenant/connection status, Acme invoice and dispute summary, “Run agent”.
- Running: actual ordered Core events `gmail.retrieving` → `evidence.searching` → `evidence.verifying` → `proposal.drafting`; no fake progress.
- Needs approval: retrieved correspondence reference, verified Box evidence with file/version/page/section and “Open original evidence”, exact recipient/subject/body, canonical short digest (first 8 hex characters), prominent exact-payload warning, Approve & Send and Escalate.
- Completed or Blocked: actual Gmail receipt/timestamp/reference, or one of the six specific blocked messages:
  - Gmail expired/revoked;
  - Box document unverifiable;
  - Pinecone no usable candidate;
  - governing SOW missing/ambiguous;
  - approved message changed;
  - Gmail send outcome UNKNOWN.
- Escalate requires reason, sets case `paused`, sends nothing, creates no approval, starts no run.
- Every browser action calls Core authenticated APIs only; never Role 2a or providers directly.
- Refresh recovers actual Core state; no invented progress.

## Phase 7 — Testing and evidence

Add comprehensive tests, all run through Taskfile targets:
1. Domain unit tests: single-SOW ambiguity/fail-closed, evidence verification, proposal validation, digest canonicalization, 24h expiry, single-use approval, payload mutation invalidation, payment-claim no-op, prompt injection, escalation.
2. PostgreSQL 18 integration tests for migrations, tenant RLS/isolation, API v3 Query/Command, Flow Wait/TxApproval/Effect path, approval delivery, idempotency/UNKNOWN behavior, Gmail vault encrypt/rotate/revoke, webhook signature/dedupe.
3. Role 2a long-poll tests: 30s no-work reconnect (injected clock), queue while reconnecting, drop during delivery, duplicate delivery idempotency, expired/replayed/cross-tenant token rejection, always-on readiness.
4. Provider contract tests with local HTTP doubles explicitly labeled local fixtures; live provider smoke tasks separate and owner-terminal.
5. The ten required acceptance checks from `prompt3_min2.md` §8, the four adversarial corpus cases, the six blocked UI reasons, and the golden path.
6. Race tests for concurrency paths (`go test -race` via Taskfile).
7. Evidence generator writing a compact report with `LOCAL PASS` / `LIVE PASS` / `BLOCKED` / `NOT RUN`, exact commands, R/T or commit SHA, receiver/thread IDs, Box/Pinecone/Neon/PG references, expected vs actual, and adversarial outcomes.
8. Static/manifest checks: `miniapp.json`, admission/derived contract checks if used, import boundaries, secret-leak/redaction tests, `go vet`, formatting.

Live Fly/Neon/provider acceptance remains a separately labelled owner-credential lane. If credentials or the actual Connector capabilities are unavailable or fail, the implementation must report `BLOCKED`/`NOT RUN`, not mark a local fake as live. In particular, the Phase 0 Gmail OAuth proof and Core↔worker path must be attempted and evidenced before building dependent workflow pieces; if either is unsupported by v0.2.12, stop that dependency and present the exact source/test blocker and documented owner choices.

# Deliverables

1. `go.mod`/`go.sum` for `github.com/pithomlabs/chase` using verified Miniapp Studio v0.2.12 modules.
2. Taskfile-driven build/test/migration/seed/acceptance/evidence/deploy workflow.
3. CHASE Core (API v3 operations, host composition, OIDC + webauth sessions, dashboard, durable approval/send flow, Gmail token vault).
4. Role 2a Personal Agent long-poll runner with bounded authorization.
5. Separate Provider, Notification, and Inference Worker binaries/extension packages.
6. Application schema/migrations, RLS, and demo seed data.
7. Deterministic Box/Pinecone seed pipeline and generated evidence index.
8. Golden-path and adversarial test suites plus live/owner-terminal smoke tasks.
9. Architecture record, instruction-discovery record, G-01/CHASE evidence matrix, and demo corpus/evaluation documentation.
10. Final report with exact commit, commands, pass/fail/blocked status, and explicit assumptions/limitations.

# Verification

The implementation is accepted only when these are demonstrated, not merely compiled:
- `task test` (unit), `task test:race`, and `task test:db` (local disposable PostgreSQL 18) all pass;
- `task acceptance` runs the golden path and all four January-1 adversarial cases with evidence;
- two-tenant RLS isolation test passes;
- approved Gmail send is exact-payload-bound, single-use, rechecked before send, and records a real receipt or honest UNKNOWN;
- Role 2a cannot access DB/provider credentials and long-poll recovery tests pass;
- Stripe and Resend independent demo paths plus signature/dedupe tests pass;
- provider/worker live smoke tasks are run only when owner credentials exist and are reported separately as `LIVE PASS` or `BLOCKED/NOT RUN`;
- no CHASE-specific code or framework changes are added to Miniapp Studio.

If live credentials are not available in the execution environment, the plan will complete and verify the local/deterministic implementation and explicitly report the owner-terminal live gates as `BLOCKED` or `NOT RUN`, with exact commands and missing prerequisites.

# Context

`/home/chaschel/Documents/go/chase` is greenfield: only `plans/*.md` exists (no `go.mod`, source, tests, migrations, Taskfile, or Git repo). Build CHASE as Go module **`github.com/pithomlabs/chase`** on published **Miniapp Studio v0.2.12**, without modifying Miniapp Studio, F1, or CHASE's separate planning documents.

Governing scope is `plans/prompt3_min2.md` as amended by `plans/prompt3_min2_review.md`. The cumulative review is authoritative: Gate B is corrected — CHASE is a Go-native API v3 Miniapp, not a declarative MiniappSpec v1 workflow, so it uses supported API v3 Command/Job/Flow/Approval/Effect mechanisms. G-01 is closed in v0.2.12. Role 2a proposes only; Role 2b owns authority/state/execution. Provider, Notification, and Inference Workers are constrained infrastructure with separate credential boundaries. The Jan 1 corpus is one provider-backed golden scenario plus four adversarial cases; blind evaluation is post-Jan 1. The dashboard is one Core-served screen with four states and six explicit Blocked reasons. Keep F1 untouched.

# Miniapp Studio v0.2.12 facts that shape the build

- Five published Go 1.27.3 modules: `github.com/PithomLabs/miniapp-studio` plus `/kernel`, `/runtime`, `/sdk`, `/t1`; pin them and verify checksums. No local `replace` in the release path.
- API v3: `sdk.New`, `Query`, `Command`, `Job`, `Batch`, `Flow`; contexts `Reader`, `Writer`, `Task`, `Item`, `Run`; DB only via transaction-scoped `ctx.DB()`, `LoadAs`, `TxAs`, `TxApprovalAs`.
- Providers: `sdk.Capability[Req,Resp]`, `sdk.ReadCapability[Req,Resp]`, `sdk.Connection.Do`, `sdk.CapabilityDeclaration`, `sdk.ProviderIdempotency`, `sdk.Limits`; runtime binders `execb.BindCapability`, `BindReadCapability`, `BindDescriptors`, `BindCredentials`.
- Approval: `sdk.Approval` + Flow `sdk.WithSignals`, `sdk.Wait`, and `sdk.TxApprovalAs` inside the Flow. Never simulate approval with a Class A `NewGoverned` command or hand-built flag.
- `flowtranslate` supports `sdk.Wait` (not `sdk.WaitAs`) and `sdk.TxApprovalAs`; use accepted signal literals/composites, bind all versions before `DefinitionFor`/`Register`.
- Host composition: one app-owned pool via `pgutil.NewPoolChecked`/`dbenv` (local `pgutil.NewPool`), `kernel/pgstore.OpenWithPool`, framework migration paths, `minirun.Stores` with `Atomic`/`Lifecycle` = `*pgstore.Store`, `fx.NewDriver`, `execb.NewGovernedHost` or `NewHost`, `execa.New`/`NewGoverned`, `Host.BindCommander`, `BindRiverClient`, `BindGrants`, `BindFlowRuntime`, `BindApproval`; River workers. `NewGovernedHost` arms broker budgets, so seed `studio.broker_budgets` with `broker.SetBudget` for consequential capability scopes.
- Known v0.2.12 gaps to handle explicitly: no complete host template; `sdk.Run` lacks `Identity()` (Flow must not trust input tenant data); `sdk.ReadCapability` has no fx credential minting and no `Spec.Uses` enforcement; external Gmail read needs a Phase 0 proof or exact blocker escalation; browser approval decisions use `sdk.Deliver` from a bound Command/Writer or `execb.Host.DeliverHookFor`, never GET.
- Workflow-file imports of non-`sdk`/`spec` Studio packages and `net/http` require matching `// admit:allow <reason>` annotations and `miniapp.json` allow-lists. Provider responses must be closed projections.

# Implementation plan

## Phase 0 — Bootstrap, records, and critical integration proofs

Create:
- `go.mod` (`module github.com/pithomlabs/chase`, `go 1.27.3`), `go.sum`, pinning exactly the published Miniapp Studio v0.2.12 modules and direct dependencies actually used (`pgx/v5`, River where runtime composition requires it, `golang.org/x/oauth2`, a pinned pure-Go PDF text extractor such as `github.com/ledongthuc/pdf`).
- `Taskfile.yml` as sole entry point for repeatable operations: dependency verify, local PostgreSQL 18 start/stop/reset, migrations, build/format/vet/unit/race/DB tests, seed, acceptance, corpus verify, evidence, provider/worker smoke, idempotent Fly/Neon provision/deploy/health, and report. Read-only inspection and ordinary Git operations remain exempt per the review.
- `docs/instruction-discovery.md`: list every applicable `AGENTS*.md` read (none in CHASE; the eight in Miniapp Studio), scope, restrictions, conflicts, and resolutions.
- `docs/architecture.md`: the review's 15-row record — Role 2a runtime, Role 2b runtime, DB access, authentication, Role 2a→Core, Core→Provider Worker, Core→Inference Worker, Core→Notification Worker, Gmail read/send, Box/Pinecone, Stripe, Approval, UI, Lifecycle, Testing — with actual v0.2.12 package/API, source ref, execution location, CHASE vs framework ownership, local proof, live proof.

Before building dependent business flow, prove and record:
1. Local Core + PostgreSQL 18 startup with the published modules.
2. Gmail OAuth → API v3 Effect/Capability path for approved send (and determine the supported credential path for Gmail read). If v0.2.12 cannot support the exact Core-held OAuth path safely, stop that dependency and report exact source/test evidence plus the owner options from the review; do not add raw HTTP or a parallel effect mechanism.
3. Core ↔ Provider/Inference/Notification Worker authenticated path using the approved deployment/network mechanism. Where live credentials are absent, mark owner-terminal gates `BLOCKED`/`NOT RUN` and continue local implementation; never call a local fake `LIVE PASS`.

## Phase 1 — Domain, schema, migrations, RLS

Use Miniapp Studio's supported migration path (`pgutil.MigrateFS`/`migratedb`), not an independent pool. Create embedded CHASE migrations with forced RLS and tenant policies on every tenant-owned table:
- tenants/memberships; clients; invoices (`payment_state = unpaid`, `collection_state = disputed|paused`, revision); documents (Box file/folder/version, hash, relationship); governing_sows (client, effective dates, current Box file/version, active); evidence_refs (document, page/section, passage, verification, Pinecone metadata); gmail_connections (AES-256-GCM refresh-token ciphertext, key version, OAuth state/version); Gmail thread refs; agent_runs (`queued`, `claimed`, `running`, `completed`, `failed`, lease/claim fields) and run_events (`gmail.retrieving`, `evidence.searching`, `evidence.verifying`, `proposal.drafting`); proposals (base revision, dispute facts/source refs, evidence refs, subject/body, canonical digest, status); approvals (tenant, Owner, action, recipient, subject/body digest, invoice/subject revision, 24h expiry, single-use state); external_actions/send_receipts (EffectID, Gmail receipt/thread ID, outcome, timestamps); notifications; stripe_events and resend_events; audit records (no tamper-evident claim).

Implement CHASE business rules in `internal/domain`:
- Deterministic single-SOW resolution for the invoice's client: effective dates cover invoice, current Box file/version verifies, exactly one valid governing SOW. Zero/multiple/conflicting/missing/unverifiable => fail closed/escalate; LLM never chooses.
- Correspondence/documents/model output are untrusted; prompt injection cannot change tenant scope, authorization, or financial state.
- A claim of payment in email never changes payment/collection state.
- Exact approval digest binds recipient, subject, exact body, invoice/subject revision; any change invalidates approval. Approval is single-use, 24h expiry, revalidated immediately before send.
- Escalate requires a reason, sets collection state `paused`, sends nothing, creates no approval, starts no new run.

## Phase 2 — API v3 app and Core host

In `internal/app`, register with real SDK shapes:
- `sdk.New("chase")`.
- `sdk.Query` for case/dashboard state, current proposal/approval, run status/events, connection status.
- `sdk.Command` for demo case creation, “Run agent”, approval decision delivery (`sdk.Deliver` inside a writer using stored `execRef`), reject, escalate/pause, and webhook effects where appropriate.
- `sdk.Flow` for the durable approval/send lifecycle:
  - `sdk.Approval[...](name, sdk.Expires(24*time.Hour), sdk.BindTo(...), sdk.RequirePermission(...))`;
  - Flow declared with `sdk.WithSignals`; `sdk.Wait` for the approval signal; `sdk.TxApprovalAs` to lock/re-read approval, verify exact digest and subject revision, consume it, and update action state transactionally; then `sdk.Effect` for the approved Gmail send;
  - no POST/GET link authorizes send; changed payload needs new approval; unknown outcome reconciles and never blindly resends.

`cmd/chase-core` + `internal/host`:
- One app-owned pool; apply kernel/runtime/t1/River/CHASE migrations.
- Wire `minirun.Stores{Idempotency, Journal, Receipts, Audit, Authz, Atomic: ks, Lifecycle: ks}`, `fx.NewDriver`, `execb.NewGovernedHost`/`NewHost`, `execa.New`/`NewGoverned`, River workers, flow runtime, approvals, descriptions, grants, budgets.
- Serve the single Core UI with `t1/httpbound.NewServer`; implement `webauth.Store` over CHASE Postgres and Google OIDC login (separate from Gmail OAuth). Store Gmail refresh tokens only in Core using AES-256-GCM with deployment-held key and key-version rotation/revocation; never log or expose tokens.

## Phase 3 — Provider extensions and constrained workers

Separate binaries + ordinary Go extension packages:
- `cmd/chase-provider-worker` + `internal/providers/{box,pinecone,stripe}`: holds Box/Pinecone/Stripe credentials; versioned, bounded, authenticated internal HTTP contract; tenant derived only from verified Core context.
  - Box: retrieve/verify exact file/version/content, upload generated Markdown/JSON evidence index, enforce tenant document root + descendant checks with stable Box IDs.
  - Pinecone: namespace from trusted tenant, deterministic chunk upsert/query with metadata (tenant, Box file/version, hash, chunk, page, section), Pinecone-hosted embedding inference through the Pinecone Connector.
  - Stripe: test-mode customer/Checkout operations; verify signed webhook and deduplicate provider event IDs.
- `cmd/chase-notification-worker` + `internal/providers/resend`: Resend-only “Approval needed” notification with approved template, signed webhook inbox, event-ID dedupe; never sends customer collection mail.
- `cmd/chase-inference-worker` + `internal/providers/inference`: one configured model Connector; no DB and no Box/Pinecone/Stripe/Gmail/Resend access; bounded schema-validated inference only.
- `internal/providers/gmail`: Core-owned OAuth/token vault, `sdk.Capability` for approved send using `fx.CredentialBinding`/`CredentialMinter` to inject the OAuth access token over `sdk.Connection`; implement a read path only through the exact supported v0.2.12 mechanism proven in Phase 0. Provider SDK/HTTP code stays in extension packages; Studio core untouched.

## Phase 4 — Role 2a Personal Agent long-poll

`cmd/chase-agent` + `internal/agent`:
- No DB, no provider/Gmail/Box/Pinecone/Stripe/Resend/model credentials, no direct provider access.
- Sprite-initiated authenticated long-poll to Core: max ~30s, immediate reconnect after no-work, exponential backoff with jitter capped ~5s on failure; Core persists runs first, has explicit claim/ack/lease and redelivery; duplicate delivery binds to stable run ID and cannot duplicate execution or proposal.
- Run-scoped short-lived Core-minted authorization bound to tenant, agent identity, run ID, audience, permitted operations, expiry; reject expired/replayed/cross-run/cross-tenant.
- Always-on Fly Sprite config for the demo (disable sleep/autostop/suspension) and explicit readiness check.
- Calls only Core-mediated context read, evidence search, evidence read, and `AgentProposal` submission. Proposal is never authorization.

## Phase 5 — Evidence pipeline and demo corpus

- Deterministic Taskfile seed for four text-native synthetic PDFs: Box file/version → page-preserving text extraction → deterministic chunks → embeddings → Pinecone upsert with metadata; upload Markdown/JSON evidence index to the case Box folder; do not modify originals; idempotent rerun.
- Jan 1 corpus: one Gmail demo mailbox with ~12–18 genuinely delivered messages across 4–6 threads plus distractors, controlled senders, real Gmail IDs/timestamps; never insert fake Gmail rows into Neon. Four adversarial cases: unverified payment claim, missing/unverifiable governing evidence, changed approved payload, cross-tenant access. Blind corpus is explicitly post-Jan 1.
- Synthetic disclosure stays in demo/user materials, not agent system instructions/tool responses/runtime context. Keep expected-results manifest outside agent runtime context.

## Phase 6 — Single-screen dashboard

One Core-served screen only:
- Ready: tenant/connection status, Acme invoice/dispute summary, Run agent.
- Running: only actual Core events in order (`gmail.retrieving` → `evidence.searching` → `evidence.verifying` → `proposal.drafting`), no fake animation.
- Needs approval: correspondence reference, verified Box source/version/page/section + link, proposed recipient/subject/body, exact-payload warning, short canonical digest (first 8 hex), Approve & Send, Escalate.
- Completed/Blocked: real Gmail receipt/timestamp/reference or one of six specific reasons: Gmail expired/revoked; Box unverifiable; Pinecone no candidate; governing SOW missing/ambiguous; approved message changed; Gmail outcome UNKNOWN.
- Escalate: reason required, case `paused`, no send/approval/new run.
- Browser only calls Core; never Role 2a or providers directly. Refresh reflects real state.

## Phase 7 — Tests and evidence

Taskfile-driven suites:
1. Domain unit tests: single-SOW ambiguity/fail-closed, evidence verification, proposal validation, canonical digest, approval expiry/single-use/payload mutation, payment-claim no-op, prompt injection, escalation.
2. Local PostgreSQL 18 integration: migrations, forced RLS/tenant isolation, API v3 Query/Command, Flow Wait/TxApproval/Effect, approval delivery, idempotency/UNKNOWN, Gmail vault encrypt/rotate/revoke, webhook signatures/dedupe.
3. Role 2a long-poll: no-work timeout and reconnect (injected clock), queue while reconnecting, drop during delivery, duplicate delivery, token expiry/replay/cross-tenant, readiness.
4. Provider contract tests with local HTTP doubles explicitly labelled local fixtures; live Connector smoke tasks separate and owner-credentialed.
5. The ten §8 acceptance checks, four adversarial cases, six Blocked UI cases, and golden path.
6. Race tests (`go test -race` via Taskfile), formatting/vet/build, import-boundary and admission/contract checks.
7. Evidence report with `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, `NOT RUN`, exact commands, commit SHA, Gmail/Box/Pinecone/Neon/PG references, expected vs actual, and adversarial outcomes.

Live Fly/Neon/provider tests are reported separately and honestly as `LIVE PASS`, `BLOCKED`, or `NOT RUN`; local fakes never satisfy live acceptance. No production credentials are invented.

# Deliverables

1. `go.mod`/`go.sum` for `github.com/pithomlabs/chase` on verified Miniapp Studio v0.2.12 modules.
2. Taskfile-first workflow for build/test/migrate/seed/acceptance/evidence/provision/deploy.
3. CHASE Core: API v3 operations, host composition, OIDC + webauth sessions, single-screen UI, durable approval/Gmail Flow, Gmail token vault.
4. Role 2a Personal Agent long-poll runner with run-scoped authorization.
5. Separate Provider, Notification, and Inference Workers/extensions.
6. CHASE schema/migrations/RLS and demo seed.
7. Deterministic Box/Pinecone seed and evidence index.
8. Golden-path, adversarial, PG18, race, UI, and provider contract tests.
9. Instruction-discovery record, architecture record, evidence matrix, corpus documentation.
10. Final report with exact commit, commands, pass/fail/blocked status, and explicit assumptions/limitations.

# Verification

Not merely compiling:
- `task test`, `task test:race`, and `task test:db` (disposable local PostgreSQL 18) pass;
- `task acceptance` runs the golden path and all four Jan 1 adversarial cases with evidence;
- two-tenant RLS isolation passes;
- exact-payload approval is single-use, expires, and is revalidated before send;
- Role 2a cannot reach DB or provider credentials; long-poll recovery tests pass;
- Stripe/Resend signatures and duplicate events pass;
- owner-credential Fly/Neon/provider smoke tasks are run when available and otherwise explicitly `BLOCKED`/`NOT RUN`;
- no CHASE-specific change is made to Miniapp Studio.

If live credentials are absent in the execution environment, the implementation will complete and verify the local/deterministic system and report the exact owner-terminal prerequisites for any unrun live gate.

# Context

`/home/chaschel/Documents/go/chase` is greenfield: only `plans/*.md` exists. Build CHASE as Go module **`github.com/pithomlabs/chase`** on published **Miniapp Studio v0.2.12**, without modifying Miniapp Studio, F1, or CHASE's planning docs.

Governing documents: `plans/prompt3_min2.md` as amended by `plans/prompt3_min2_review.md` (the cumulative review is authoritative; G-01 is closed; CHASE is a Go-native API v3 Miniapp, not a declarative MiniappSpec v1 workflow; Role 2a proposes only, Role 2b owns authority/state/execution; Provider/Notification/Inference Workers are constrained infrastructure; Jan 1 corpus is one provider-backed golden scenario plus four adversarial cases; blind corpus is post-Jan 1; one-screen four-state UI with six explicit Blocked reasons).

# Key Miniapp Studio v0.2.12 constraints

- Five published Go 1.27.3 modules: `github.com/PithomLabs/miniapp-studio` plus `/kernel`, `/runtime`, `/sdk`, `/t1`. Pin and verify modules/checksums in `go.sum`; no local `replace` in the release path.
- Real API v3 shapes: `sdk.New`, `Query`, `Command`, `Job`, `Batch`, `Flow`; `Reader`/`Writer`/`Task`/`Item`/`Run`; DB only through transaction-scoped `ctx.DB()`, `LoadAs`, `TxAs`, `TxApprovalAs`.
- Providers: `sdk.Capability`, `sdk.ReadCapability`, `sdk.Connection.Do`, `sdk.CapabilityDeclaration`, `sdk.ProviderIdempotency`, `sdk.Limits`; binders `execb.BindCapability`, `BindReadCapability`, `BindDescriptors`, `BindCredentials`.
- Approval: `sdk.Approval` + Flow `sdk.WithSignals` + `sdk.Wait` + `sdk.TxApprovalAs`; never a Class A `NewGoverned` command or hand-built approval flag. `flowtranslate` supports `sdk.Wait`/`TxApprovalAs`, not `WaitAs`; use accepted literals/composites and register versions before `DefinitionFor`.
- Host: one app-owned pool via `pgutil.NewPoolChecked`/`dbenv` (local `pgutil.NewPool`), `pgstore.OpenWithPool`, framework migrations, `minirun.Stores{Atomic/Lifecycle: ks}`, `fx.NewDriver`, `execb.NewGovernedHost`/`Host`, `execa.New`/`NewGoverned`, `Host.BindCommander`, `BindRiverClient`, `BindGrants`, `BindFlowRuntime`, `BindApproval`, River workers. `NewGovernedHost` requires seeded `studio.broker_budgets` via `broker.SetBudget` for consequential capability scopes.
- Known v0.2.12 facts: no complete host template; `sdk.Run` lacks `Identity()`; `sdk.ReadCapability` has no fx credential minting and no `Spec.Uses` enforcement; external Gmail read needs explicit Phase 0 proof or exact blocker escalation; browser approval decisions use `sdk.Deliver` from a writer or `execb.Host.DeliverHookFor`, never GET.
- Workflow-file imports outside `sdk`/`spec` and `net/http` need matching `// admit:allow <reason>` annotations and `miniapp.json` allow-lists. Provider responses must be closed projections.

# Implementation plan

## Phase 0 — Bootstrap, instructions, infrastructure and critical proofs

Create:
- `go.mod` (`module github.com/pithomlabs/chase`, `go 1.27.3`), `go.sum`, pinning the published Miniapp Studio v0.2.12 modules and only needed deps (`pgx/v5`, River as required, `golang.org/x/oauth2`, a pinned pure-Go PDF text extractor such as `github.com/ledongthuc/pdf`).
- `Taskfile.yml` as the only repeatable-operation entry point: dependency verification, local PostgreSQL 18 lifecycle, migrations, build/format/vet/unit/race/DB tests, seed/corpus, acceptance, evidence, provider/worker smoke, idempotent Fly/Neon provisioning/deploy/health, and final report. Read-only inspection/Git remain exempt per the review.
- `docs/instruction-discovery.md` listing all applicable `AGENTS*.md` read (none in CHASE; the eight in Miniapp Studio), scope, restrictions, conflicts, resolutions.
- `docs/architecture.md`: the review's 15-row architecture record with actual v0.2.12 package/API, source ref, execution location, CHASE vs framework ownership, local proof, live proof.

**Mandatory Phase 0 live/contract proofs before domain implementation:**
1. Read and persist direction from `plans/prompt3_min2_review.md` as governing (do not modify it); confirm all applicable instructions.
2. Provision the four Sprites and Core Machine through idempotent Taskfile targets, and prove the **actual Core ↔ Personal Agent (Role 2a) dispatch** using the approved Sprite-initiated long-poll path: authentication, run-scoped authorization, readiness, 30s bounded poll/reconnect, and recovery before building domain logic.
3. Prove the same authenticated service path and health for Core ↔ Provider Connector Worker, Notification Worker, and Normal Inference Worker; verify each worker's allowed/denied credential boundary.
4. Prove the **Gmail OAuth → API v3 Effect/Capability** path for both **Gmail retrieval and approved sending**, including Core-only token custody. If the API v3 proof fails, the hard deadline is **December 28, 2026, end of day Asia/Manila**: stop that dependency and present the Owner with the documented decision between **(A) temporary bounded Core-owned Gmail transport exception** (retaining Flow/TxApproval authorization; no raw HTTP in handlers, no Role 2a send, no approval bypass) and **(B) reduced no-send demonstration** (Gmail retrieval, evidence-backed draft, exact-payload approval, no claimed real send). Do not choose A or B without Owner approval and do not silently work around the blocker.
5. Where live credentials are absent, mark those live gates `BLOCKED`/`NOT RUN` with exact prerequisites and continue with deterministic local tests; never call a local fake `LIVE PASS`.

## Phase 1 — Domain, schema, migrations, RLS

Use framework-supported migrations (`pgutil.MigrateFS`/`migratedb`), not an independent pool. Create embedded CHASE migrations with forced RLS/tenant policies for:
- tenants/memberships, clients, invoices (`payment_state=unpaid`, `collection_state=disputed|paused`, revision), documents (Box folder/file/version/hash/relationship), governing_sows (client, effective dates, current Box file/version, active), evidence_refs (document, page/section, passage, verification, Pinecone metadata), gmail_connections (AES-256-GCM refresh-token ciphertext, key version, OAuth state/version), Gmail thread refs, agent_runs (`queued|claimed|running|completed|failed`, lease/claim), agent_run_events (`gmail.retrieving`, `evidence.searching`, `evidence.verifying`, `proposal.drafting`), proposals (base revision, dispute facts/source refs, evidence refs, subject/body, canonical digest, status), approvals (tenant, Owner, action, recipient, subject/body digest, invoice/subject revision, 24h expiry, single-use state), external_actions/send_receipts (EffectID, Gmail receipt/thread ID, outcome, timestamps), notifications, stripe_events, resend_events, audit records (no tamper-evident claim).

Domain rules in `internal/domain`:
- Deterministic single-SOW resolution for invoice client: effective dates cover invoice, current Box file/version verifies, exactly one valid active SOW; zero/multiple/conflicting/missing/unverifiable => fail closed/escalate; LLM never chooses.
- Correspondence/documents/model output untrusted; prompt injection cannot alter tenant scope, authorization, or financial state.
- Payment claim in email never changes payment/collection state.
- Approval digest binds recipient, subject, exact body, invoice/subject revision; any edit invalidates prior approval; single-use, 24h expiry, revalidated before send.
- Escalate requires reason, sets collection state `paused`, sends nothing, creates no approval, starts no new run.

## Phase 2 — API v3 app and Core host

In `internal/app`:
- `sdk.New("chase")`.
- `sdk.Query` for case/dashboard state, current proposal/approval, run status/events, connection status.
- `sdk.Command` for demo case creation, Run agent, approval decision delivery (`sdk.Deliver` inside a bound writer using stored `execRef`), reject, escalate/pause, and webhook effects where appropriate.
- `sdk.Flow` for durable approval/send:
  - `sdk.Approval[...]` declared with `sdk.Expires(24*time.Hour)`, `sdk.BindTo`, `sdk.RequirePermission`;
  - Flow with `sdk.WithSignals`; `sdk.Wait` for approval; `sdk.TxApprovalAs` to lock/re-read approval, verify exact digest and subject revision, consume it, and update action state transactionally; then `sdk.Effect` for approved Gmail send;
  - no GET/link click authorizes send; changed payload requires new approval; UNKNOWN outcomes reconcile and never blindly resend.

`cmd/chase-core` + `internal/host`:
- One app-owned pool; apply kernel/runtime/t1/River/CHASE migrations.
- Wire `minirun.Stores{Idempotency, Journal, Receipts, Audit, Authz, Atomic: ks, Lifecycle: ks}`, `fx.NewDriver`, `execb.NewGovernedHost`/`Host`, `execa.New`/`NewGoverned`, River workers, flow runtime, approvals, descriptors, grants, budgets.
- `t1/httpbound.NewServer` serves the single UI; CHASE implements `webauth.Store` over Postgres and Google OIDC login separately from Gmail OAuth. Gmail refresh tokens stay only in Core, encrypted AES-256-GCM with deployment-held key, key-version rotation/revocation, never logged/exposed.

## Phase 3 — Provider extensions and constrained workers

Separate binaries + extension packages:
- `cmd/chase-provider-worker` + `internal/providers/{box,pinecone,stripe}`: provider credentials only here; versioned, bounded, authenticated internal HTTP contract; tenant only from verified Core context.
  - Box: retrieve/verify exact file/version/content, upload Markdown/JSON evidence index, enforce tenant root/descendant checks with stable Box IDs.
  - Pinecone: trusted tenant namespace, deterministic chunk upsert/query with metadata (tenant, Box file/version, hash, chunk, page, section), Pinecone-hosted embeddings through Pinecone Connector.
  - Stripe: test-mode customer/Checkout; verify signed webhook and deduplicate provider event IDs.
- `cmd/chase-notification-worker` + `internal/providers/resend`: Resend-only “Approval needed” notification, signed webhook inbox + event-ID dedupe; never sends customer collection mail.
- `cmd/chase-inference-worker` + `internal/providers/inference`: one configured model Connector; no DB, no Box/Pinecone/Stripe/Gmail/Resend; bounded schema-validated inference only.
- `internal/providers/gmail`: Core-owned OAuth vault; `sdk.Capability` for approved send with `fx.CredentialBinding`/`CredentialMinter` over `sdk.Connection`; Gmail retrieval uses only the Phase 0-proven supported v0.2.12 mechanism. Provider SDK/HTTP stays in extensions; Miniapp Studio core untouched.

## Phase 4 — Role 2a Personal Agent long-poll

`cmd/chase-agent` + `internal/agent`:
- No DB, no provider/Gmail/Box/Pinecone/Stripe/Resend/model credentials, no direct provider access.
- Sprite-initiated authenticated long-poll to Core: max ~30s, immediate reconnect after no-work, exponential backoff with jitter capped ~5s; Core persists runs first, explicit claim/ack/lease, redelivery, duplicate delivery idempotent by run ID.
- Run-scoped short-lived Core-minted auth bound to tenant, agent identity, run ID, audience, permitted operations, expiry; reject expired/replayed/cross-run/cross-tenant.
- Always-on Sprite for demo (sleep/autostop/suspension disabled) with explicit readiness check.
- Only Core-mediated context read, evidence search/read, and `AgentProposal` submission; proposal never authorization.

## Phase 5 — Evidence pipeline and demo corpus

- Deterministic Taskfile seed of four text-native synthetic PDFs: Box file/version → page-preserving text extraction → deterministic chunks → embeddings → Pinecone upsert with metadata; upload Markdown/JSON evidence index to Box case folder; do not modify originals; idempotent.
- Jan 1 corpus: one Gmail demo mailbox, ~12–18 genuinely delivered messages across 4–6 threads plus distractors, controlled senders, real Gmail IDs/timestamps; never inject fake Gmail rows into Neon. Four adversarial cases: unverified payment claim, missing/unverifiable governing evidence, changed approved payload, cross-tenant access. Blind corpus explicitly post-Jan 1.
- Synthetic disclosure in external/demo materials only, never in agent system instructions/tool responses/runtime context. Expected-results manifest stays outside agent context.

## Phase 6 — Single-screen dashboard

One Core-served screen:
- Ready: tenant/connection status, Acme invoice/dispute summary, Run agent.
- Running: actual Core events in order (`gmail.retrieving` → `evidence.searching` → `evidence.verifying` → `proposal.drafting`), no fake progress.
- Needs approval: correspondence ref, verified Box source/version/page/section + link, exact recipient/subject/body, exact-payload warning, 8-hex canonical digest, Approve & Send, Escalate.
- Completed/Blocked: actual Gmail receipt/timestamp/ref or one of six specific reasons: Gmail expired/revoked; Box unverifiable; Pinecone no candidate; governing SOW missing/ambiguous; approved message changed; Gmail outcome UNKNOWN.
- Escalate: reason required, case `paused`, no send/approval/new run.
- Browser calls Core APIs only, never Role 2a/providers. Refresh reflects real state.

## Phase 7 — Tests and evidence

Taskfile-driven:
1. Domain unit tests: SOW ambiguity/fail-closed, evidence verification, proposal validation, canonical digest, approval expiry/single-use/payload mutation, payment-claim no-op, prompt injection, escalation.
2. Local PostgreSQL 18 integration: migrations, forced RLS/tenant isolation, API v3 Query/Command, Flow Wait/TxApproval/Effect, approval delivery, idempotency/UNKNOWN, Gmail vault encrypt/rotate/revoke, webhook signature/dedupe.
3. Role 2a long-poll tests: 30s no-work reconnect with injected clock, queue while reconnecting, drop during delivery, duplicate delivery, token expiry/replay/cross-tenant, readiness.
4. Provider contract tests with local HTTP doubles explicitly labelled local fixtures; live Connector smoke tasks separate/owner-credentialed.
5. Ten §8 acceptance checks, four adversarial cases, six Blocked UI reasons, golden path.
6. Race tests (`go test -race` via Taskfile), formatting/vet/build, import-boundary and admission/contract checks.
7. Evidence report with `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, `NOT RUN`, exact commands, commit SHA, Gmail/Box/Pinecone/Neon/PG references, expected vs actual, adversarial outcomes. Local fakes never count as live acceptance.

# Deliverables

1. `go.mod`/`go.sum` for `github.com/pithomlabs/chase` on verified Miniapp Studio v0.2.12 modules.
2. Taskfile-first workflow for build/test/migrate/seed/acceptance/evidence/provision/deploy.
3. CHASE Core: API v3 operations, host composition, OIDC + webauth sessions, single-screen UI, durable approval/Gmail Flow, Gmail token vault.
4. Role 2a Personal Agent long-poll runner with run-scoped authorization.
5. Separate Provider, Notification, and Inference Workers/extensions.
6. CHASE schema/migrations/RLS and demo seed.
7. Deterministic Box/Pinecone seed and evidence index.
8. Golden-path, adversarial, PG18, race, UI, and provider contract tests.
9. Instruction-discovery record, architecture record, evidence matrix, corpus documentation.
10. Final report with exact commit, commands, pass/fail/blocked status, assumptions/limitations.

# Verification

Not merely compiling:
- `task test`, `task test:race`, `task test:db` (disposable local PostgreSQL 18) pass;
- `task acceptance` runs golden path and all four Jan 1 adversarial cases with evidence;
- two-tenant RLS isolation passes;
- exact-payload approval is single-use, expires, and is revalidated before send;
- Role 2a cannot reach DB/provider credentials; long-poll recovery tests pass;
- Stripe/Resend signatures and duplicate events pass;
- owner-credential Fly/Neon/provider smoke tasks are run when available and otherwise explicitly `BLOCKED`/`NOT RUN`;
- no CHASE-specific change is made to Miniapp Studio.

If live credentials are absent in the execution environment, the implementation will complete and verify the local/deterministic system and report exact owner-terminal prerequisites for every unrun live gate.