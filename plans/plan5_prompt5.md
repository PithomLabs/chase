/home/chaschel/Documents/go/chase is a Go-native Miniapp on published Miniapp Studio v0.2.12, module github.com/pithomlabs/chase, current commit b2ccdcd6da03974c2534337436ea83e2b397192b.

plans/adv_review_prompt5.md found 23 confirmed issues: Security FAIL, API v3 compliance CONDITIONAL, Jan 1 readiness NOT READY. plans/review_prompt5.md is the remediation authority and corrects the review where they differ:

Absolute zero-CLI for the Owner: never request or display a credential, secret, token, DSN or key in a terminal, command, file, chat or log. Owner configuration is browser/dashboard or OAuth only.
Gmail Option A/B is an Owner decision due December 28, 2026 EOD Asia/Manila. No answer was given during this planning exchange, so this plan implements all shared remediation and keeps live Gmail send fail-closed/disabled until the Owner explicitly decides; it will not claim Option A or B completion.
P1-02 Gmail mailbox identity and P2-02 retrieval are required under both Gmail options.
Stripe is CHASE SaaS subscription billing only — never Acme's freelancer invoice and never a Promise Ledger payment transition.
P0-02 must not become several shared symmetric secrets: prefer Core-issued asymmetric, narrowly scoped tokens and distinct component identities.
P2-07 must be verified against actual v0.2.12 admission/deployment code before adding anything.
P1-02, P2-01, P2-02, P2-03, P2-04 are not deferrable; P1-01 and send-specific P1-08 depend on the Gmail decision.
Do not modify Miniapp Studio, F1, or governing CHASE plans. Preserve existing owner files. Taskfile-first for repeatable operations; read-only inspection/Git are exempt.
Implementation plan
Phase 0 — Baseline, register, guards
Verify actual Git state and Miniapp Studio/F1 integrity; preserve plans/.
Create docs/remediation-register.md mapping every finding (CHASE-P0-01…CHASE-P3-05) to defect, fix location, regression test, Taskfile target, final status.
Add disposable-DB guard to scripts/test-db.sh and test resets: refuse non-loopback or non-test databases; never reset hosted/Neon data.
Guard SeedDemo: refuse synthetic Gmail/verified Box/SOW rows outside local mode (CHASE_DB_MODE=local).
Create docs/owner-setup-checklist.md (browser-only setting name, origin, dashboard, recipient component, secret/non-secret, scope, rotation/revocation, verification); update docs/runbook.md to remove all Owner-terminal/CLI secret instructions.
Phase 1 — P0-01 Owner-bound Google OIDC
Files: internal/host/auth.go, host.go, config.go, new auth_test.go, new migration 000002_security_integrity.up.sql.

Use github.com/coreos/go-oidc/v3/oidc + golang.org/x/oauth2 for real Google issuer/JWKS/signature, iss, aud, exp, nonce verification.
Add PKCE S256, random one-time state, nonce, browser-bound HttpOnly/Secure/SameSite state cookie; reject missing/expired/altered/replayed state.
Add chase_memberships.google_sub; only verified (email, sub, role=owner) matching the pre-provisioned tenant Owner gets a session. Unknown Google accounts → 403; email/subject/tenant/issuer/audience/nonce mismatches reject.
Keep session create/rotate/expire/revoke; login remains separate from Gmail OAuth.
Tests: authorized Owner success; unknown email 403; wrong subject; email mismatch; missing/expired/tampered/replayed state; nonce mismatch; wrong issuer/audience; unregistered principal; revoked/expired session.
Phase 2 — P0-02 Per-component asymmetric credentials
Files: internal/security/service_token.go (replace), new core_token.go/component_auth.go, internal/host/{host.go,config.go}, internal/providers/{worker_http.go,worker_client.go}, all cmd/*/main.go, scripts/live-preflight.sh, tests.

Remove CHASE_SERVICE_TOKEN_SECRET everywhere.
Core is sole authorization issuer using Ed25519 private key (CHASE_CORE_SIGNING_KEY, active CHASE_CORE_SIGNING_KID); workers/agent receive only public keys (CHASE_CORE_PUBLIC_KEYS).
Token claims bind iss, exact aud (chase-agent-poll, chase-agent-run, chase-provider-worker, chase-notification-worker, chase-inference-worker), service subject, tenant, allowed operations, optional run ID, iat, exp, unique jti, key ID.
Each component has its own inbound Ed25519 identity keypair for calls to Core (Core stores only public keys); no component can mint Core authorization or another component's identity. Agent never receives a Core signing key.
Every worker enforces its operation allowlist; tenant comes only from verified token context, never request body.
Negative tests: agent cannot mint; Notification cannot impersonate Provider; Provider cannot impersonate Core; Inference cannot impersonate another; wrong audience/operation/tenant/principal, expired, altered, replayed and rotated-key tokens rejected.
Phase 3 — P1-02 + P2-02 Gmail mailbox identity and case context
Files: internal/host/{auth.go,gmail.go}, internal/app/service.go, internal/store/repository.go, migration 000002, tests.

Bind Gmail OAuth state to Owner session, tenant, browser cookie; callback verifies returned Google sub and verified email against authorized Owner membership/mailbox; reject mismatch/expired/replayed/cross-tenant state.
One mailbox per tenant; record mailbox identity, connection/token version, replacement, revocation; add CSRF-protected POST /gmail/disconnect; keep refresh tokens encrypted in Core only.
Wire tenant-aware Gmail retrieval into agent context; associate messages to invoice/client/thread via trusted DB fields and bound retrieval per case — never a tenant-wide mailbox dump.
Missing/disconnected/expired/revoked/empty required correspondence → real blocked state and run event, never empty success.
UI shows genuine Gmail connection/sync state. Tests: wrong mailbox/subject, invalid/expired/replayed state, replacement, revocation, disconnected/empty blocking, bounded case scoping, no cross-tenant/cross-client leakage.
Phase 4 — P1-03 + P1-04 evidence and Box/Pinecone
Files: internal/app/service.go, internal/domain/rules.go, internal/host/api.go, new shared internal/pdftext/ (move PDF build/extract), internal/providers/{types.go,live_backends.go,worker_http.go,local_backends.go}, tests.

Treat all Pinecone candidates, agent passages/pages/sections and Verified:true as untrusted. Core resolves document_id in chase_documents; requires tenant ownership, exact registered Box file/version/hash, trusted tenant-root ancestry, non-empty actual content hash equal to registered hash, page-preserving content extraction, passage occurrence in claimed page + section, and current document version. Only then create a server-issued chase_evidence_refs row.
Apply the same strict Box SHA256 == registered SOW/document hash check to the governing SOW. Reject fabricated passage, wrong page/section, modified text, stale/wrong version, unknown/cross-tenant doc, SOW hash mismatch.
Box live adapter: request carries trusted tenant root only; verify file/version/folder/parent metadata and full ancestor chain under root before download; validate upload destination under root; reject malformed/partial JSON and empty IDs.
Pinecone live adapter/worker: derive namespace solely from verified tenant context (reject caller namespace); upsert/query tenant-filtered records preserving tenant, document, Box file/version, hash, chunk ID, page and section; validate every hit; malformed JSON/missing metadata is an error, never empty success.
Tests exercise production request/adapter contracts via HTTP fakes: root escape, arbitrary upload folder, namespace manipulation, missing page/section, malformed/partial responses, all evidence tampering cases.
Phase 5 — P1-06 + P2-05 governed Owner operations and Stripe SaaS scope
Files: internal/app/{app.go,types.go,service.go}, internal/host/{api.go,seed.go}, internal/providers/{live_backends.go,local_backends.go,worker_http.go}, migration 000002, tests.

Dashboard reads route through registered API v3 chase.dashboard.get Query with explicit membership/Owner authorization.
Register API v3 Commands chase.gmail.sync and chase.stripe.checkout; HTTP handlers call execa.InvokeQuery/InvokeCommand; no direct service calls for consequential operations. Enforce grants and tenant membership; negative-test non-member, wrong tenant, expired session, missing/revoked grant.
Stripe remains CHASE SaaS subscription billing only: one configured product/price, tenant↔Stripe customer/subscription mapping, test-mode Checkout, persisted checkout/subscription reference, signed webhook, event-ID dedupe, known-tenant mapping, entitlement updates only.
Never bind Stripe to Acme's invoice or update chase_invoices.payment_state/collection state from Stripe events; add a regression test proving a signed subscription event leaves the Acme invoice unpaid/disputed.
Add tables chase_stripe_customers, chase_stripe_checkouts, chase_entitlements.
Phase 6 — P1-05 Flow recovery topology
Files: internal/host/host.go, tests.

Wire actual v0.2.12 APIs: host.EnqueueResumeFor, execb.NewSweepWorker, execb.SweepPeriodicJob, execb.QueueSweep, execb.QueueResumes, execa.QueueFlows.
Replace no-op EnqueueResume with host.EnqueueResumeFor(fencedRiverClient).
Keep fenced D client for FlowWorker/ResumeWorker; add prescribed unfenced ops client for SweepWorker; register execb.SweepPeriodicJob(river.PeriodicInterval(execb.SweepInterval)); start/stop both clients cleanly and surface errors.
Tests: approval expiry wakeup; restart with pending work; stuck/running redrive; failed resume enqueue reported; duplicate resume does not duplicate external effect; 24h approval reaches terminal state; cancellation/shutdown preserves pending work.
Phase 7 — P1-08 + P2-01 Flow application, receipts, UNKNOWN
Files: internal/app/{flow.go,service.go}, internal/store/repository.go, internal/providers/gmail.go, internal/host/host.go, tests.

Replace inline Flow SQL with ApplyApprovalForWriter/RecordGmailResult semantics: propagate Flow/tx context, check every error and RowsAffected, require exactly one approval consumption/state update, verify server digest, and record action/effect/receipt/audit atomically.
Detect ambiguous Gmail outcomes in the real Flow/Effect path; persist chase_external_actions.status='unknown', audit + run event, UI gmail_outcome_unknown, disable further approval/automatic retry, reconcile through authorized Gmail read where possible; otherwise keep UNKNOWN and escalate, never blind-resend.
Validate effect result and all receipt fields before Completed; malformed/incomplete receipts never display success.
Tests drive the real production Flow/Effect error path (not a manually inserted UNKNOWN row): provider accepted but response lost, timeout before acceptance, malformed response, replay/restart, reconcile failure, duplicate delivery with zero second Gmail call.
Phase 8 — P2-03/P2-04/P2-06 worker and webhook contracts
Notification Worker: only kind="approval-needed", invoice reference only, fixed server-side template, recipient derived from trusted Core/Owner config; reject unknown fields/types; never customer collection mail.
Inference Worker: closed request/response schema; bounded prompt bytes, context messages, generation tokens, response bytes and timeout; reject malformed/truncated/unknown/missing subject/body/oversized output with typed failure; no fabricated fallback; Core re-validates before proposal creation.
Webhooks: Stripe resolves only via persisted checkout/customer/subscription mapping; Resend resolves only via known outbound notification/provider email ID; remove demo-tenant fallback; reject missing/unknown/foreign/mismatched resources; signed negative + dedupe tests.
Phase 9 — P2-07/P2-08/P3 fixes
P2-07: Inspect actual v0.2.12 admit.Check/admit.Verify/deploy bundle requirements for a Go-native API v3 Miniapp. Add smallest required miniapp.json/annotations/Taskfile admission check only if actually required; otherwise document exact evidence and N/A. Do not invent a framework workaround.
P2-08: Migration 000002 adds composite tenant-consistent FKs/unique constraints across tenant-owned relationships; keep migration owner separate from runtime NOBYPASSRLS app role; exhaustive RLS test matrix across every tenant table for cross-tenant select/insert/update/delete/FK attempts; disposable-target guards; verify pooled connections never leak tenant context.
P3-01: Strict JSON decode (non-empty where required, DisallowUnknownFields, trailing-token rejection) in host and workers.
P3-02: Strict mailbox parsing + reject CR/LF/control chars before MIME construction in GmailSendCapability.
P3-03: Add targeted app/store/cmd tests for all critical boundaries and OAuth/authz/unknown/recovery/browser-UI behavior where tooling exists; reconcile 31 top-level vs 36 test-event count with fresh evidence.
P3-04: Atomic run-event sequence allocation; check all escalation updates and RowsAffected.
P3-05: CSRF token + Origin/Host checks on session mutations; logout POST; serve UI JS/CSS statically with strict CSP compatible with the one-screen UI.
Phase 10 — Corpus, deployment preparation, Owner gates, evidence
Keep local fixtures separate from live data; expand local fixture to 12–18 messages / 4–6 threads if helpful, but never label it live.
Add guarded live Taskfile targets/scripts: Neon PG18 preflight/migration/health; Core + four separate Sprites provisioning/deploy/health; Core↔Agent/Provider/Notification/Inference smoke; Gmail OAuth/retrieval/send or no-send; Box verification; Pinecone index/namespace/metadata verification; provider-backed corpus prep/verification; golden path + four adversarial cases. Live targets fail closed and report only CONFIGURED/MISSING/INVALID + setting names.
Personal Agent remains always-on; document browser-only Owner setup and per-worker credential separation in docs/owner-setup-checklist.md.
Keep docs/remediation-register.md, docs/architecture.md, docs/runbook.md, docs/demo-corpus.md and evidence index current; preserve existing evidence logs and correct the 36/31 test-count wording.
Verification
Taskfile-first lanes to add/run:

task deps:verify fmt vet build
task test (hermetic), task test:race
task test:db, task test:race:db (disposable PostgreSQL 18)
task acceptance (golden path, RLS, auth/membership negatives, evidence tampering, Flow recovery, Gmail UNKNOWN/no-send, webhook negatives, worker contracts)
task security:test (component credential/cross-impersonation matrix)
task rls:test (full-table NOBYPASSRLS matrix)
task admission:check only if P2-07 confirms required
task live:preflight and live health targets (names only, never values)
task remediation:report (finding-by-finding final matrix)
Required before claiming completion: P0-01 negative OAuth/membership tests; P0-02 cross-component token tests; P1-02 Gmail identity tests for both Gmail options; P1-03/P1-04 all evidence and Box/Pinecone contract tests; P1-05 recovery tests; P1-06 API authorization negatives; P1-08 real UNKNOWN Flow tests; P2-01/P2-03/P2-04/P2-06/P2-08/P3 regression tests; all results labelled LOCAL PASS, LIVE PASS, BLOCKED or NOT RUN, never a local double as live success.

The Gmail Option A/B owner gate remains outstanding; the plan keeps live Gmail send disabled/fail-closed until the Owner decides and implements all independent remediation.