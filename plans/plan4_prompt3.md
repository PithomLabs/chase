Context
/home/chaschel/Documents/go/chase is greenfield: only plans/*.md exists (no go.mod, source, tests, migrations, Taskfile, or Git repo). Build CHASE as Go module github.com/pithomlabs/chase on published Miniapp Studio v0.2.12, without modifying Miniapp Studio, F1, or CHASE's separate planning documents.

Governing scope is plans/prompt3_min2.md as amended by plans/prompt3_min2_review.md. The cumulative review is authoritative: Gate B is corrected — CHASE is a Go-native API v3 Miniapp, not a declarative MiniappSpec v1 workflow, so it uses supported API v3 Command/Job/Flow/Approval/Effect mechanisms. G-01 is closed in v0.2.12. Role 2a proposes only; Role 2b owns authority/state/execution. Provider, Notification, and Inference Workers are constrained infrastructure with separate credential boundaries. The Jan 1 corpus is one provider-backed golden scenario plus four adversarial cases; blind evaluation is post-Jan 1. The dashboard is one Core-served screen with four states and six explicit Blocked reasons. Keep F1 untouched.

Miniapp Studio v0.2.12 facts that shape the build
Five published Go 1.27.3 modules: github.com/PithomLabs/miniapp-studio plus /kernel, /runtime, /sdk, /t1; pin them and verify checksums. No local replace in the release path.
API v3: sdk.New, Query, Command, Job, Batch, Flow; contexts Reader, Writer, Task, Item, Run; DB only via transaction-scoped ctx.DB(), LoadAs, TxAs, TxApprovalAs.
Providers: sdk.Capability[Req,Resp], sdk.ReadCapability[Req,Resp], sdk.Connection.Do, sdk.CapabilityDeclaration, sdk.ProviderIdempotency, sdk.Limits; runtime binders execb.BindCapability, BindReadCapability, BindDescriptors, BindCredentials.
Approval: sdk.Approval + Flow sdk.WithSignals, sdk.Wait, and sdk.TxApprovalAs inside the Flow. Never simulate approval with a Class A NewGoverned command or hand-built flag.
flowtranslate supports sdk.Wait (not sdk.WaitAs) and sdk.TxApprovalAs; use accepted signal literals/composites, bind all versions before DefinitionFor/Register.
Host composition: one app-owned pool via pgutil.NewPoolChecked/dbenv (local pgutil.NewPool), kernel/pgstore.OpenWithPool, framework migration paths, minirun.Stores with Atomic/Lifecycle = *pgstore.Store, fx.NewDriver, execb.NewGovernedHost or NewHost, execa.New/NewGoverned, Host.BindCommander, BindRiverClient, BindGrants, BindFlowRuntime, BindApproval; River workers. NewGovernedHost arms broker budgets, so seed studio.broker_budgets with broker.SetBudget for consequential capability scopes.
Known v0.2.12 gaps to handle explicitly: no complete host template; sdk.Run lacks Identity() (Flow must not trust input tenant data); sdk.ReadCapability has no fx credential minting and no Spec.Uses enforcement; external Gmail read needs a Phase 0 proof or exact blocker escalation; browser approval decisions use sdk.Deliver from a bound Command/Writer or execb.Host.DeliverHookFor, never GET.
Workflow-file imports of non-sdk/spec Studio packages and net/http require matching // admit:allow <reason> annotations and miniapp.json allow-lists. Provider responses must be closed projections.
Implementation plan
Phase 0 — Bootstrap, records, and critical integration proofs
Create:

go.mod (module github.com/pithomlabs/chase, go 1.27.3), go.sum, pinning exactly the published Miniapp Studio v0.2.12 modules and direct dependencies actually used (pgx/v5, River where runtime composition requires it, golang.org/x/oauth2, a pinned pure-Go PDF text extractor such as github.com/ledongthuc/pdf).
Taskfile.yml as sole entry point for repeatable operations: dependency verify, local PostgreSQL 18 start/stop/reset, migrations, build/format/vet/unit/race/DB tests, seed, acceptance, corpus verify, evidence, provider/worker smoke, idempotent Fly/Neon provision/deploy/health, and report. Read-only inspection and ordinary Git operations remain exempt per the review.
docs/instruction-discovery.md: list every applicable AGENTS*.md read (none in CHASE; the eight in Miniapp Studio), scope, restrictions, conflicts, and resolutions.
docs/architecture.md: the review's 15-row record — Role 2a runtime, Role 2b runtime, DB access, authentication, Role 2a→Core, Core→Provider Worker, Core→Inference Worker, Core→Notification Worker, Gmail read/send, Box/Pinecone, Stripe, Approval, UI, Lifecycle, Testing — with actual v0.2.12 package/API, source ref, execution location, CHASE vs framework ownership, local proof, live proof.
Before building dependent business flow, prove and record:

Local Core + PostgreSQL 18 startup with the published modules.
Gmail OAuth → API v3 Effect/Capability path for approved send (and determine the supported credential path for Gmail read). If v0.2.12 cannot support the exact Core-held OAuth path safely, stop that dependency and report exact source/test evidence plus the owner options from the review; do not add raw HTTP or a parallel effect mechanism.
Core ↔ Provider/Inference/Notification Worker authenticated path using the approved deployment/network mechanism. Where live credentials are absent, mark owner-terminal gates BLOCKED/NOT RUN and continue local implementation; never call a local fake LIVE PASS.
Phase 1 — Domain, schema, migrations, RLS
Use Miniapp Studio's supported migration path (pgutil.MigrateFS/migratedb), not an independent pool. Create embedded CHASE migrations with forced RLS and tenant policies on every tenant-owned table:

tenants/memberships; clients; invoices (payment_state = unpaid, collection_state = disputed|paused, revision); documents (Box file/folder/version, hash, relationship); governing_sows (client, effective dates, current Box file/version, active); evidence_refs (document, page/section, passage, verification, Pinecone metadata); gmail_connections (AES-256-GCM refresh-token ciphertext, key version, OAuth state/version); Gmail thread refs; agent_runs (queued, claimed, running, completed, failed, lease/claim fields) and run_events (gmail.retrieving, evidence.searching, evidence.verifying, proposal.drafting); proposals (base revision, dispute facts/source refs, evidence refs, subject/body, canonical digest, status); approvals (tenant, Owner, action, recipient, subject/body digest, invoice/subject revision, 24h expiry, single-use state); external_actions/send_receipts (EffectID, Gmail receipt/thread ID, outcome, timestamps); notifications; stripe_events and resend_events; audit records (no tamper-evident claim).
Implement CHASE business rules in internal/domain:

Deterministic single-SOW resolution for the invoice's client: effective dates cover invoice, current Box file/version verifies, exactly one valid governing SOW. Zero/multiple/conflicting/missing/unverifiable => fail closed/escalate; LLM never chooses.
Correspondence/documents/model output are untrusted; prompt injection cannot change tenant scope, authorization, or financial state.
A claim of payment in email never changes payment/collection state.
Exact approval digest binds recipient, subject, exact body, invoice/subject revision; any change invalidates approval. Approval is single-use, 24h expiry, revalidated immediately before send.
Escalate requires a reason, sets collection state paused, sends nothing, creates no approval, starts no new run.
Phase 2 — API v3 app and Core host
In internal/app, register with real SDK shapes:

sdk.New("chase").
sdk.Query for case/dashboard state, current proposal/approval, run status/events, connection status.
sdk.Command for demo case creation, “Run agent”, approval decision delivery (sdk.Deliver inside a writer using stored execRef), reject, escalate/pause, and webhook effects where appropriate.
sdk.Flow for the durable approval/send lifecycle:
sdk.Approval[...](name, sdk.Expires(24*time.Hour), sdk.BindTo(...), sdk.RequirePermission(...));
Flow declared with sdk.WithSignals; sdk.Wait for the approval signal; sdk.TxApprovalAs to lock/re-read approval, verify exact digest and subject revision, consume it, and update action state transactionally; then sdk.Effect for the approved Gmail send;
no POST/GET link authorizes send; changed payload needs new approval; unknown outcome reconciles and never blindly resends.
cmd/chase-core + internal/host:

One app-owned pool; apply kernel/runtime/t1/River/CHASE migrations.
Wire minirun.Stores{Idempotency, Journal, Receipts, Audit, Authz, Atomic: ks, Lifecycle: ks}, fx.NewDriver, execb.NewGovernedHost/NewHost, execa.New/NewGoverned, River workers, flow runtime, approvals, descriptions, grants, budgets.
Serve the single Core UI with t1/httpbound.NewServer; implement webauth.Store over CHASE Postgres and Google OIDC login (separate from Gmail OAuth). Store Gmail refresh tokens only in Core using AES-256-GCM with deployment-held key and key-version rotation/revocation; never log or expose tokens.
Phase 3 — Provider extensions and constrained workers
Separate binaries + ordinary Go extension packages:

cmd/chase-provider-worker + internal/providers/{box,pinecone,stripe}: holds Box/Pinecone/Stripe credentials; versioned, bounded, authenticated internal HTTP contract; tenant derived only from verified Core context.
Box: retrieve/verify exact file/version/content, upload generated Markdown/JSON evidence index, enforce tenant document root + descendant checks with stable Box IDs.
Pinecone: namespace from trusted tenant, deterministic chunk upsert/query with metadata (tenant, Box file/version, hash, chunk, page, section), Pinecone-hosted embedding inference through the Pinecone Connector.
Stripe: test-mode customer/Checkout operations; verify signed webhook and deduplicate provider event IDs.
cmd/chase-notification-worker + internal/providers/resend: Resend-only “Approval needed” notification with approved template, signed webhook inbox, event-ID dedupe; never sends customer collection mail.
cmd/chase-inference-worker + internal/providers/inference: one configured model Connector; no DB and no Box/Pinecone/Stripe/Gmail/Resend access; bounded schema-validated inference only.
internal/providers/gmail: Core-owned OAuth/token vault, sdk.Capability for approved send using fx.CredentialBinding/CredentialMinter to inject the OAuth access token over sdk.Connection; implement a read path only through the exact supported v0.2.12 mechanism proven in Phase 0. Provider SDK/HTTP code stays in extension packages; Studio core untouched.
Phase 4 — Role 2a Personal Agent long-poll
cmd/chase-agent + internal/agent:

No DB, no provider/Gmail/Box/Pinecone/Stripe/Resend/model credentials, no direct provider access.
Sprite-initiated authenticated long-poll to Core: max ~30s, immediate reconnect after no-work, exponential backoff with jitter capped ~5s on failure; Core persists runs first, has explicit claim/ack/lease and redelivery; duplicate delivery binds to stable run ID and cannot duplicate execution or proposal.
Run-scoped short-lived Core-minted authorization bound to tenant, agent identity, run ID, audience, permitted operations, expiry; reject expired/replayed/cross-run/cross-tenant.
Always-on Fly Sprite config for the demo (disable sleep/autostop/suspension) and explicit readiness check.
Calls only Core-mediated context read, evidence search, evidence read, and AgentProposal submission. Proposal is never authorization.
Phase 5 — Evidence pipeline and demo corpus
Deterministic Taskfile seed for four text-native synthetic PDFs: Box file/version → page-preserving text extraction → deterministic chunks → embeddings → Pinecone upsert with metadata; upload Markdown/JSON evidence index to the case Box folder; do not modify originals; idempotent rerun.
Jan 1 corpus: one Gmail demo mailbox with ~12–18 genuinely delivered messages across 4–6 threads plus distractors, controlled senders, real Gmail IDs/timestamps; never insert fake Gmail rows into Neon. Four adversarial cases: unverified payment claim, missing/unverifiable governing evidence, changed approved payload, cross-tenant access. Blind corpus is explicitly post-Jan 1.
Synthetic disclosure stays in demo/user materials, not agent system instructions/tool responses/runtime context. Keep expected-results manifest outside agent runtime context.
Phase 6 — Single-screen dashboard
One Core-served screen only:

Ready: tenant/connection status, Acme invoice/dispute summary, Run agent.
Running: only actual Core events in order (gmail.retrieving → evidence.searching → evidence.verifying → proposal.drafting), no fake animation.
Needs approval: correspondence reference, verified Box source/version/page/section + link, proposed recipient/subject/body, exact-payload warning, short canonical digest (first 8 hex), Approve & Send, Escalate.
Completed/Blocked: real Gmail receipt/timestamp/reference or one of six specific reasons: Gmail expired/revoked; Box unverifiable; Pinecone no candidate; governing SOW missing/ambiguous; approved message changed; Gmail outcome UNKNOWN.
Escalate: reason required, case paused, no send/approval/new run.
Browser only calls Core; never Role 2a or providers directly. Refresh reflects real state.
Phase 7 — Tests and evidence
Taskfile-driven suites:

Domain unit tests: single-SOW ambiguity/fail-closed, evidence verification, proposal validation, canonical digest, approval expiry/single-use/payload mutation, payment-claim no-op, prompt injection, escalation.
Local PostgreSQL 18 integration: migrations, forced RLS/tenant isolation, API v3 Query/Command, Flow Wait/TxApproval/Effect, approval delivery, idempotency/UNKNOWN, Gmail vault encrypt/rotate/revoke, webhook signatures/dedupe.
Role 2a long-poll: no-work timeout and reconnect (injected clock), queue while reconnecting, drop during delivery, duplicate delivery, token expiry/replay/cross-tenant, readiness.
Provider contract tests with local HTTP doubles explicitly labelled local fixtures; live Connector smoke tasks separate and owner-credentialed.
The ten §8 acceptance checks, four adversarial cases, six Blocked UI cases, and golden path.
Race tests (go test -race via Taskfile), formatting/vet/build, import-boundary and admission/contract checks.
Evidence report with LOCAL PASS, LIVE PASS, BLOCKED, NOT RUN, exact commands, commit SHA, Gmail/Box/Pinecone/Neon/PG references, expected vs actual, and adversarial outcomes.
Live Fly/Neon/provider tests are reported separately and honestly as LIVE PASS, BLOCKED, or NOT RUN; local fakes never satisfy live acceptance. No production credentials are invented.

Deliverables
go.mod/go.sum for github.com/pithomlabs/chase on verified Miniapp Studio v0.2.12 modules.
Taskfile-first workflow for build/test/migrate/seed/acceptance/evidence/provision/deploy.
CHASE Core: API v3 operations, host composition, OIDC + webauth sessions, single-screen UI, durable approval/Gmail Flow, Gmail token vault.
Role 2a Personal Agent long-poll runner with run-scoped authorization.
Separate Provider, Notification, and Inference Workers/extensions.
CHASE schema/migrations/RLS and demo seed.
Deterministic Box/Pinecone seed and evidence index.
Golden-path, adversarial, PG18, race, UI, and provider contract tests.
Instruction-discovery record, architecture record, evidence matrix, corpus documentation.
Final report with exact commit, commands, pass/fail/blocked status, and explicit assumptions/limitations.
Verification
Not merely compiling:

task test, task test:race, and task test:db (disposable local PostgreSQL 18) pass;
task acceptance runs the golden path and all four Jan 1 adversarial cases with evidence;
two-tenant RLS isolation passes;
exact-payload approval is single-use, expires, and is revalidated before send;
Role 2a cannot reach DB or provider credentials; long-poll recovery tests pass;
Stripe/Resend signatures and duplicate events pass;
owner-credential Fly/Neon/provider smoke tasks are run when available and otherwise explicitly BLOCKED/NOT RUN;
no CHASE-specific change is made to Miniapp Studio.
If live credentials are absent in the execution environment, the implementation will complete and verify the local/deterministic system and report the exact owner-terminal prerequisites for any unrun live gate.