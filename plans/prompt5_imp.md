I’ll read the two prompt documents and map their findings against the current CHASE implementation before proposing changes. No files will be modified while planning.

While the review agent completes its cross-check, I’m reading the two prompt documents directly so I can begin mapping the requested changes.

The review identifies one genuine Owner decision that changes implementation scope: the Gmail send path. I need that choice before finalizing the plan; everything else can be planned and implemented independently.

I’m starting with the two P0 fixes: Owner-bound OIDC authentication and per-component asymmetric service credentials. I’ll add the required OIDC dependency, implement the controls, and add negative tests before moving to evidence and host wiring.

I’m adding the schema migration for Owner identity, OAuth states, case-scoped Gmail messages, Stripe SaaS mappings, and tenant-consistent foreign keys, then I’ll implement the P0-01 auth code and tests.

I’m replacing the shared HMAC token layer with Core-issued Ed25519 tokens and separate per-component Ed25519 identities, including issuer, audience, operation, tenant, run, expiry, nonce/ID, and key-version claims.

I’m rewriting the authentication flow to use database-backed, browser-bound one-time OAuth state, PKCE/nonce, real OIDC verification, Owner membership/subject binding, and Owner-bound Gmail OAuth.

I’m updating the host test harness to use the new Core-issued Ed25519 tokens and per-component agent identity, then I’ll run the full suite to surface any remaining compatibility issues.

I’ll run the full CHASE test suite against the disposable PostgreSQL 18 instance to verify the P0 auth and token changes and surface remaining failures.

I’m adding regression tests for the OIDC verifier and browser-bound login/Gmail callbacks, including unknown account, wrong subject, state replay/expiry, nonce/issuer/audience failures, and CSRF/logout behavior.

I’m wiring Gmail authorization and case scoping into the agent context path now: runs will fail closed if the Owner mailbox is disconnected/expired, and only messages associated with the invoice’s client/case will be exposed.

I’m implementing evidence verification and provider contracts now: shared page-preserving PDF extraction, strict Box ancestry, tenant-derived Pinecone namespaces, page/section/chunk metadata preservation, and Core-issued evidence references.

I’m now closing the Owner authorization boundary: registering Gmail sync and Stripe checkout as API v3 commands, binding Stripe strictly to CHASE SaaS subscription/entitlement state, and resolving webhooks only through persisted resource mappings.

I’m wiring the framework’s durable Flow recovery topology now: real `EnqueueResumeFor`, `SweepWorker`, `SweepPeriodicJob`, and a separate unfenced operations River client, then I’ll verify it in the host lifecycle.

I’m tightening the Inference Worker contract next: closed request/response schemas, explicit size/token bounds, strict model-output parsing, no fabricated fallback draft, and Core-side revalidation.

I’m harden the Flow apply/receipt path now: every state transition checks errors and affected rows, approval consumption and proposal/action updates stay consistent, and incomplete provider results can never produce a Completed receipt.

I’m adding the fail-closed Gmail send gate so live sending stays disabled until the Owner explicitly chooses Option A or B, while local tests explicitly opt into the local reference mode.

I’m continuing the remediation implementation. Next I’ll verify the current diff, finish the remaining contract/hardening pieces, and run the full PostgreSQL 18 and race lanes.

I’m implementing the real Gmail `UNKNOWN` outcome path: the Gmail capability records an ambiguous send through a Core callback, persisting `chase_external_actions.status = 'unknown'`, audit/run evidence, and the dashboard’s blocked state; then I’ll add a Flow-level failure test.

I found the remaining low-severity decoder hardening is still missing, so I’m applying it now: both Core and worker JSON decoders will reject empty bodies where a request object is required and reject trailing JSON values.

I’m adding the exhaustive tenant RLS/foreign-key matrix now, plus the safety guard that refuses schema resets against non-loopback databases.

I’m adding the Inference Worker negative tests (malformed, unknown-field, missing field, oversized, and strict model-output parsing), then I’ll verify Flow recovery wiring and UI hardening.

I’m applying the remaining UI security hardening: moving inline JS/CSS to Core-served static files, adding CSP headers, and ensuring browser mutations send the session CSRF token.

I’m documenting the P2-07 admission conclusion from actual v0.2.12 source, then writing the Owner browser checklist and complete Gmail corpus delivery packet required by the amendment.

I’m updating the acceptance/evidence targets to run the complete PostgreSQL 18 suite (not a filtered subset), then I’ll refresh the evidence log and final documentation.

I’m adding a focused Flow-application test that proves single-use approval consumption, zero-row/transition refusal, and incomplete-receipt rejection on the real PostgreSQL path.

I’m running the final PostgreSQL 18, race, and evidence commands on the completed remediation tree, then I’ll refresh the evidence index with the exact final counts and commit locally.

All local verification is green on the final code, including the full PostgreSQL 18 and race lanes. I’m doing the final static check and committing the remediation locally while leaving the Owner-authored prompt/review files untouched.

The remediation is committed locally as `7d18f19`. I’m doing one final post-commit verification run for the exact committed tree, including the full PG18 and race lanes.

Implemented the CHASE adversarial remediation locally in `/home/chaschel/Documents/go/chase`.

## 1. Source identity and working-tree state

- **Repository:** `/home/chaschel/Documents/go/chase`
- **Branch:** `main`
- **Final commit:** `7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04`
  - `fix: remediate CHASE adversarial review findings`
- **Previous commit:** `b2ccdcd6da03974c2534337436ea83e2b397192b`
- **Working tree:** Clean except the six Owner-provided planning files left untracked and untouched:
  - `plans/adv_review_prompt5.md`
  - `plans/plan5_prompt5.md`
  - `plans/plan5_prompt5_review.md`
  - `plans/prompt3_imp.md`
  - `plans/prompt5.md`
  - `plans/review_prompt5.md`
- **Miniapp Studio:** Unchanged and clean at `b7908b1142733347ea29c09eb0617a000a412ba3`.
- **F1:** Unchanged.
- **Governing CHASE plans:** Unmodified.

## 2. Remediation summary by original finding ID

Full matrix: [docs/remediation-register.md](/home/chaschel/Documents/go/chase/docs/remediation-register.md)

- **CHASE-P0-01 — Owner-bound Google OIDC:** Added `internal/security/oidc.go`, real go-oidc/Google verifier, PKCE S256, nonce, one-time DB-backed browser-bound OAuth state, `chase_memberships` Owner lookup, verified email + stable Google `sub` binding, and 403 rejection for unknown/mismatched users. **LOCAL PASS**; live OAuth **BLOCKED** on Owner browser configuration.
- **CHASE-P0-02 — Shared service-token authority removed:** Replaced shared HMAC secret with Core-only Ed25519 signing (`internal/security/service_token.go`), per-component Ed25519 identities, issuer/audience/subject/tenant/operation/run/iat/exp/jti/kid claims, operation allowlists, and nonce replay protection. **LOCAL PASS**; live worker deployment **BLOCKED**.
- **CHASE-P1-01 — Gmail send credentials:** Added `CHASE_GMAIL_SEND_MODE` with fail-closed `disabled` default; no live-send claim while Owner Option A/B is undecided. **BLOCKED** on Owner Gate 1.
- **CHASE-P1-02 — Gmail mailbox identity:** Gmail OAuth requires Owner session, browser-bound/PKCE/nonce state, verified Google email + `sub` match, connection version/revocation, and `POST /gmail/disconnect`. **LOCAL PASS**.
- **CHASE-P1-03 — Evidence content verification:** Core now requires Neon document ownership, exact Box file/version/non-empty hash, tenant-root ancestry, page-preserving extraction, passage occurrence on the claimed page/section, server-issued evidence IDs, and SOW hash equality. **LOCAL PASS**.
- **CHASE-P1-04 — Live Box/Pinecone invariants:** Box verifies folder ancestry under the trusted tenant root and strict metadata/upload responses; Pinecone derives namespace server-side, applies tenant filtering, preserves page/section/chunk metadata, and rejects malformed/partial hits. **LOCAL PASS** for contract tests; live providers **BLOCKED**.
- **CHASE-P1-05 — Durable Flow recovery:** Host now wires `host.EnqueueResumeFor`, `execb.NewSweepWorker`, `execb.SweepPeriodicJob`, `execb.QueueSweep`, and a separate unfenced ops River client alongside the fenced Flow/Resume client. **LOCAL PASS**; live recovery **NOT RUN**.
- **CHASE-P1-06 — Governed Owner operations:** Dashboard uses registered API v3 Query; Gmail sync and Stripe checkout are registered API v3 Commands with grants; Owner HTTP endpoints require membership plus CSRF/Origin checks. **LOCAL PASS**.
- **CHASE-P1-07 — Corpus/deployment:** Local `SeedDemo` now refuses non-local databases; complete 14-message/5-thread Owner Gmail corpus packet is in [docs/demo-corpus-delivery.md](/home/chaschel/Documents/go/chase/docs/demo-corpus-delivery.md). Live corpus delivery is an Owner browser action and remains **BLOCKED/NOT RUN**.
- **CHASE-P1-08 — Gmail UNKNOWN:** Actual malformed/ambiguous Gmail Effect outcomes now persist `chase_external_actions.status='unknown'`, audit/run evidence, and the exact UI-blocked reason. Shared Flow/receipt hardening is complete; live send-specific UNKNOWN verification is Option-A gated. **LOCAL PASS** in explicit local send mode; live **BLOCKED** pending Owner decision.
- **CHASE-P2-01 — Flow/receipt hardening:** Consolidated into `internal/app/flow_tx.go` with context propagation, `RowsAffected` checks, exact-payload revalidation, single-use approval consumption, complete receipt requirements, and no misleading success state. **LOCAL PASS**.
- **CHASE-P2-02 — Gmail retrieval context:** Agent context now requires a connected mailbox, uses case-scoped messages (`client_id`/`invoice_id`), and blocks on disconnected/empty/unavailable Gmail rather than returning empty success. **LOCAL PASS**.
- **CHASE-P2-03 — Notification Worker:** Closed request schema; only `approval-needed`; fixed server-side template; trusted Owner recipient; arbitrary fields/kinds rejected. **LOCAL PASS**.
- **CHASE-P2-04 — Inference Worker:** Closed request/response schema, prompt/evidence/output/token bounds, strict JSON output parsing with no fabricated fallback, and Core-side revalidation. **LOCAL PASS**.
- **CHASE-P2-05 — Stripe scope:** Stripe is now strictly CHASE SaaS subscription billing with persisted customer/checkout/entitlement mapping. It never changes Acme's invoice payment state. **LOCAL PASS**; live test mode **BLOCKED**.
- **CHASE-P2-06 — Webhook mapping:** Stripe resolves only through known checkout/customer mappings; Resend resolves only through known notification provider IDs; demo-tenant fallback removed; signed negative and duplicate tests added. **LOCAL PASS**.
- **CHASE-P2-07 — Admission:** Verified actual v0.2.12 sources and documented in [docs/admission-decision.md](/home/chaschel/Documents/go/chase/docs/admission-decision.md). Current standalone Role-2b host/runtime path does not call `admit.Verify`, `admit.Check`, or `deploy.Bundle`; no speculative `miniapp.json` was added. If CHASE later deploys through the Studio bundle admission path, that manifest/annotation gate becomes required.
- **CHASE-P2-08 — Database integrity/RLS:** Migration `000002_security_integrity.up.sql` adds composite tenant-consistent FKs and unique keys. Full 22-table `NOBYPASSRLS` matrix passes cross-tenant select/update/delete/insert/FK checks.
- **CHASE-P3-01/02/04/05:** Strict empty/trailing JSON rejection, strict Gmail recipient/header validation, atomic run-event sequence, escalation error/row checks, CSRF/Origin checks, POST logout, static UI assets, and strict CSP.
- **CHASE-P3-03:** Added extensive boundary tests and reconciled test counts.

## 3. Fresh verification results

| Command | Result |
|---|---|
| `task deps:verify fmt vet build corpus:verify` | **PASS**, exit 0; corpus output `documents=4 messages=6` (local fixtures only) |
| `task test` | **PASS**, exit 0 |
| `task test:race` | **PASS**, exit 0 |
| `task test:db` | **PASS**, exit 0 on disposable PostgreSQL 18 |
| `./scripts/test-db.sh -json` | **PASS** — `events_pass=100 top_level_pass=57 subtests_pass=43 fail=0 skip=0`, exit 0 |
| `task test:race:db` | **PASS**, exit 0 |
| `task security:test` | **PASS**, exit 0 |
| `task rls:test` | **PASS**, exit 0; all 22 tenant tables/22 subtests |
| `task admission:check` | **PASS**, exit 0 |
| `task evidence` | **PASS**, exit 0; [acceptance-20261227T101320Z.log](/home/chaschel/Documents/go/chase/plans/evidence/acceptance-20261227T101320Z.log) |
| `task live:preflight` | **BLOCKED** — missing Owner credentials/configuration; [live-preflight-v2.log](/home/chaschel/Documents/go/chase/plans/evidence/live-preflight-v2.log) lists only variable names |

Test-count reconciliation: the earlier review reported 31 top-level tests / 36 test events. The current committed tree has **57 top-level tests** and **100 pass events including 43 subtests**, with **0 failures and 0 skips** on PostgreSQL 18.

## 4. Golden path and four adversarial cases

- **Golden path (`TestGoldenPathRole2AAgentApprovalGmailSend`) — LOCAL PASS:** Role 2a long-poll → Core-mediated Gmail context → Pinecone query → Box source/version/passage verification → Core-mediated draft → proposal → durable Flow `Wait` + `TxApprovalAs` → approved Gmail effect → receipt; duplicate/conflicting approval does not send twice. This uses local provider/Gmail doubles and does not prove live provider integration.
- **Payment claim (`TestPaymentClaimNeverMarksPaid` / `TestPaymentClaimAndMissingEvidenceFailClosed`) — LOCAL PASS:** email payment claim leaves `payment_state = unpaid`.
- **Missing/unverifiable evidence — LOCAL PASS:** run fails closed with `box_unverifiable`/no candidate and creates no proposal or send.
- **Payload mutation (`TestApprovalDigestBindsExactPayloadAndTTL`) — LOCAL PASS:** altered recipient/subject/body cannot use prior approval.
- **Cross-tenant — LOCAL PASS:** full RLS matrix and evidence cross-tenant rejection prevent correspondence, evidence, invoice, proposal, approval and run leakage.
- **Gmail UNKNOWN (`TestGmailUnknownOutcomePersistsAndBlocksUI`) — LOCAL PASS in explicit local send mode:** malformed provider success is persisted as `ActionUnknown`, UI shows `Gmail send outcome UNKNOWN — do not retry automatically.`, and Gmail is not called a second time.

## 5. Live/corpus status

- **LOCAL PASS only** for deterministic fixtures, worker HTTP delivery, PostgreSQL 18, and Flow execution through local doubles.
- **BLOCKED / NOT RUN** for live Fly/Neon/Google/Box/Pinecone/Stripe/Resend/model integration, live Gmail retrieval/send, and provider-backed corpus delivery.
- The repository contains local synthetic fixtures only: 4 documents, 6 messages, 3 threads. The live 14-message/5-thread corpus packet is prepared in [docs/demo-corpus-delivery.md](/home/chaschel/Documents/go/chase/docs/demo-corpus-delivery.md); it has not been claimed as delivered.

## 6. Owner Action Required (browser-only; no CLI or secrets)

1. **Choose Gmail Option A (real approved send) or Option B (reduced no-send demo)** in chat. This is required before live Gmail sending can be enabled; the default remains fail-closed.
2. In Google Cloud Console, configure the OAuth/OIDC client and Gmail API consent for the authorized Owner Google account; sign in to CHASE Core and connect Gmail through the browser.
3. In Fly dashboard, set the per-service signing/verification keys and provider configuration. Core keeps its Ed25519 signing private key; agent and workers receive only their own identities and Core public verification material.
4. In Neon dashboard, confirm the CHASE PostgreSQL 18 database and application role. Do not paste passwords into chat or a terminal.
5. In Box, Pinecone, Stripe test mode, Resend, and the model provider dashboards, configure the authorized demo resources exactly as listed in [docs/owner-setup-checklist.md](/home/chaschel/Documents/go/chase/docs/owner-setup-checklist.md).
6. Deliver the prepared 14 corpus messages across 5 threads through the controlled sender account(s) using Gmail's normal browser UI, then confirm completion in chat so Core can retrieve and verify actual Gmail IDs, thread IDs, timestamps and case scoping.
7. Authorize deployment and external test operations when prompted; the actual customer-facing Gmail send still requires the Owner's exact-payload approval in the CHASE dashboard.

## 7. Remaining blockers

- Gmail Option A/B Owner decision.
- Owner Google account/OIDC consent and Gmail mailbox consent.
- Browser-configured Fly/Neon/provider credentials and actual Sprite/Machine deployment.
- Owner-delivered Gmail corpus and independent live verification.
- Real browser DOM/E2E test (no browser automation dependency is present in this environment; HTTP/CSP/static UI tests are implemented).

The detailed per-finding matrix and evidence are in [docs/remediation-register.md](/home/chaschel/Documents/go/chase/docs/remediation-register.md) and [plans/evidence/README.md](/home/chaschel/Documents/go/chase/plans/evidence/README.md).

# Context

`/home/chaschel/Documents/go/chase` is a Go-native Miniapp on published **Miniapp Studio v0.2.12**, module `github.com/pithomlabs/chase`. Its current local commit is `b2ccdcd6da03974c2534337436ea83e2b397192b`.

`plans/adv_review_prompt5.md` found 23 confirmed issues and rated security **FAIL**, API v3 compliance **CONDITIONAL**, and January 1 readiness **NOT READY**. `plans/review_prompt5.md` is the remediation authority. It specifies to fix the actual defects, not perform another review, and it corrects several points in the earlier review:

- **Zero-CLI is absolute for the Owner**: no secret, token, password, DSN or key may ever be requested or displayed in a terminal, command, file, chat or log. Owner configuration must be browser/dashboard or OAuth based.
- **Gmail mailbox identity (P1-02) and retrieval (P2-02) are required under both Gmail options.** Gmail send Option A/B remains an **Owner decision** due **December 28, 2026 end of day Asia/Manila**. Because no answer was provided during planning, the plan implements all shared remediation and keeps live Gmail send fail-closed/disabled until the Owner explicitly chooses; it will not claim Option A or B completion.
- **Stripe is CHASE SaaS subscription billing only** — never Acme's freelancer invoice and never a Promise Ledger payment transition.
- **P0-02 must not become several shared symmetric secrets**: prefer Core-issued asymmetric, narrowly scoped tokens with independent component identities.
- **P2-07 must be verified against real v0.2.12 admission/deployment code before adding anything**.
- P1-02, P2-01, P2-02, P2-03 and P2-04 are not deferrable; P1-01 and the send-specific part of P1-08 depend on the Gmail decision.
- Do not modify Miniapp Studio, F1, or the governing CHASE planning documents. Preserve owner-created files. Use Taskfile-first repeatable operations; read-only inspection and ordinary Git inspection remain exempt.

# Implementation plan

## Phase 0 — Baseline, regression register, and safety guards

1. Verify the actual Git identity, clean/dirty state, untracked files, and Miniapp Studio/F1 integrity; preserve `plans/` untouched.
2. Create `docs/remediation-register.md` mapping every original finding ID (`CHASE-P0-01` … `CHASE-P3-05`) to: verified defect, corrected implementation location, regression test, Taskfile verification target, and final evidence status.
3. Add a disposable-database guard to `scripts/test-db.sh` and test resets: refuse any non-loopback host or database name not explicitly disposable; never reset a hosted/Neon database. Keep `chase_tenants`/test data only on the ephemeral container.
4. Add a live-mode guard to `internal/host/seed.go` so synthetic `DemoDocuments`/`DemoMessages` can never be inserted as real Gmail/Box/verified evidence when `CHASE_DB_MODE` is not local. Local fixtures remain clearly labelled.
5. Add `docs/owner-setup-checklist.md` (browser-only setting names, origin, owning dashboard, recipient component, secret/non-secret, scope, rotation/revocation, verification) and update `docs/runbook.md` to remove every Owner-terminal/CLI secret instruction.

## Phase 1 — P0-01: Owner-bound Google OIDC sessions

Files: `internal/host/auth.go`, `internal/host/host.go`, `internal/host/config.go`, new `internal/host/auth_test.go`, new migration `internal/store/migrations/000002_security_integrity.up.sql`.

- Add real OIDC verification using `github.com/coreos/go-oidc/v3/oidc` plus `golang.org/x/oauth2` (verified against Google issuer/JWKS, signature, `iss`, `aud`, `exp`, and `nonce`).
- Add PKCE S256, random `state`, per-login `nonce`, and a browser-bound `HttpOnly`/`Secure`/`SameSite` state cookie. OAuth states are one-time, expiry-bounded, and replay-rejected.
- Add durable/verifiable membership data: `chase_memberships.google_sub` (stable Google subject), membership role `owner`; only a verified `(email, sub)` matching the pre-provisioned tenant Owner may log in. Unknown Google accounts return 403; email/subject mismatch, wrong issuer/audience, wrong tenant, missing/expired/tampered/replayed state and nonce mismatch all fail closed.
- Persist session with rotation/revocation support; add explicit tests for authorized Owner login, uninvited Google email, wrong subject, email mismatch, missing/expired/altered/replayed state, nonce mismatch, wrong issuer/audience, unregistered principal, and revoked/expired session.
- Keep login separate from Gmail OAuth.

## Phase 2 — P0-02: Per-component asymmetric service credentials

Files: `internal/security/service_token.go` (replace shared HMAC), new `internal/security/core_token.go`/`component_auth.go`, `internal/host/host.go`, `internal/host/config.go`, `internal/providers/worker_http.go`, `internal/providers/worker_client.go`, all `cmd/*/main.go`, `scripts/live-preflight.sh`, tests.

- Remove `CHASE_SERVICE_TOKEN_SECRET` from every component and all docs/tests.
- Core is the sole issuer of authorization tokens using an Ed25519 signing key held only by Core (`CHASE_CORE_SIGNING_KEY`, active `CHASE_CORE_SIGNING_KID`; verifiers receive only public keys via `CHASE_CORE_PUBLIC_KEYS`).
- Core-issued token claims bind: `iss`, exact `aud` (`chase-agent-poll`, `chase-agent-run`, `chase-provider-worker`, `chase-notification-worker`, `chase-inference-worker`), component/service subject, tenant, allowed operation list, optional run ID, `iat`, `exp`, unique `jti`, and signing key ID.
- Each component gets its own distinct inbound identity keypair (Agent/Provider/Notification/Inference private key in that component only; Core stores the corresponding public keys). A component can authenticate only as itself and can never mint Core authorization or another component's identity. Agent never receives a Core signing key.
- Audit/claim checks: short expiries, exact operation allowlist enforcement in every worker endpoint, tenant derived from verified token (not body), wrong operation/tenant/principal/audience/expired/tampered/replayed tokens rejected; rotation invalidates old key IDs.
- Tests: Agent cannot mint Core tokens; Notification cannot impersonate Provider; Provider cannot impersonate Core; Inference cannot impersonate another component; every cross-audience/scope/tenant/principal/expiry/tamper/replay/rotation case is negative-tested.

## Phase 3 — P1-02 and P2-02: Gmail identity and real case-scoped retrieval

Files: `internal/host/auth.go`, `internal/host/gmail.go`, `internal/app/service.go`, `internal/store/repository.go`, migration 000002, tests.

- Gmail OAuth state is Owner/tenant/session/browser-cookie bound; callback verifies the returned Google account's stable `sub` and verified email against the authorized Owner membership/mailbox. Reject any mismatch, expired/tampered state, cross-tenant attempt, or unknown principal.
- One Gmail connection per tenant; record mailbox identity, connection/token version, replacement, revocation and reauthorization in audit. Add `POST /gmail/disconnect` (CSRF-protected) that revokes/clears the connection state; never expose tokens to Role 2a, workers or browser.
- Wire a real tenant-aware Gmail reader into the case context path. Associate fetched messages to the invoice's client/thread through trusted DB fields (add `client_id`/`invoice_id` references or equivalent trustworthy mapping) and bound retrieval to the case; never pass the whole tenant mailbox to Role 2a.
- Missing, disconnected, expired, revoked, malformed, or empty required Gmail correspondence produces a real blocked state (`gmail_expired`/`gmail_unavailable`) and a run event, never a successful empty context.
- Add UI/status support for Gmail connection and synced state. Tests cover wrong mailbox/subject, invalid/expired/replayed state, replacement, revocation, disconnected mailbox blocking, empty mailbox blocking, bounded case-scoped retrieval, and no cross-tenant/cross-client leakage.

## Phase 4 — P1-03 and P1-04: Evidence content verification and Box/Pinecone security

Files: `internal/app/service.go`, `internal/domain/rules.go`, `internal/host/api.go`, new shared `internal/pdftext/` (move `BuildPDF`/`ExtractPages` from `internal/evidence/pdf.go`), `internal/providers/types.go`, `live_backends.go`, `worker_http.go`, `local_backends.go`, tests.

- Treat every Pinecone candidate, agent passage/page/section and `Verified: true` as untrusted. Core must:
  1. resolve `document_id` in `chase_documents` and confirm tenant ownership;
  2. require exact registered Box file ID, version ID and expected content hash;
  3. call Box verification with the trusted tenant root and confirm ancestry from real Box metadata before content download;
  4. require a non-empty actual content hash equal to the registered hash;
  5. extract page-preserving text from that exact Box version/content;
  6. require the passage to occur in the claimed page text and section (normalize whitespace, reject fabricated/wrong page/section);
  7. only then insert a Core-owned `chase_evidence_refs` row with a server-issued ID.
- Proposal validation ignores agent-supplied passages as authority: Role 2a may reference evidence IDs; Core resolves those IDs through the tenant-scoped registry and re-verifies the source, Box version/hash, page/section and governing SOW. Apply the same strict `BoxVerify.SHA256 == registered SOW/document hash` check to the governing SOW.
- Box live adapter: require tenant root/folder context from trusted Core; verify file/version/parent metadata and ancestor chain under the root before download; validate upload destinations are descendants; reject malformed/partial JSON and empty IDs.
- Pinecone live adapter/worker: derive namespace solely from verified tenant context (reject caller-selected namespace), upsert and query only tenant-filtered records, preserve `tenant_id`, document ID, Box file/version, content hash, chunk ID, page and section, validate every hit and treat malformed JSON/missing metadata as errors, not empty results.
- Add adversarial tests against production request contracts: fabricated passage, wrong page/section, modified text with unchanged metadata, wrong content hash, wrong/stale Box version, unknown document, cross-tenant doc, Box file outside tenant root, arbitrary upload folder, namespace manipulation, missing page/section in live response, malformed/partial Pinecone JSON, and SOW hash mismatch.

## Phase 5 — P1-06 and P2-05: Govern every Owner operation; correct Stripe scope

Files: `internal/app/app.go`, `types.go`, `service.go`, `internal/host/api.go`, `seed.go`, `internal/providers/live_backends.go`, `local_backends.go`, `worker_http.go`, migration 000002, tests.

- Route dashboard reads through the registered API v3 `chase.dashboard.get` Query with explicit session membership/Owner authorization.
- Add and register API v3 Commands for `chase.gmail.sync` and `chase.stripe.checkout`; HTTP handlers call `execa.InvokeQuery/InvokeCommand`, never direct service calls. Enforce grants and tenant membership on every route; negative-test non-member, wrong tenant, expired session and missing/revoked grant.
- Stripe remains CHASE SaaS subscription billing only: one configured product/price, tenant-to-customer/subscription linkage, test-mode Checkout, persisted checkout/subscription reference, signed webhook verification, event-ID dedupe, verified mapping to known tenant/customer, and entitlement updates only.
- Do **not** bind Stripe Checkout to Acme's invoice and do **not** update `chase_invoices.payment_state`/collection state from Stripe subscription events. Add a regression test proving a signed subscription event leaves the Acme invoice unpaid/disputed.
- Add Stripe SaaS mapping tables (`chase_stripe_customers`, `chase_stripe_checkouts`, `chase_entitlements`) with tenant FKs.

## Phase 6 — P1-05: Complete durable Flow recovery topology

Files: `internal/host/host.go`, tests.

- Inspect and use the actual v0.2.12 APIs: `host.EnqueueResumeFor`, `execb.NewSweepWorker`, `execb.SweepPeriodicJob`, `execb.QueueSweep`, `execb.QueueResumes`, `execa.QueueFlows`.
- Replace the no-op `EnqueueResume` with `host.EnqueueResumeFor(fencedRiverClient)`.
- Keep the fenced D client for `FlowWorker`/`ResumeWorker`; add the prescribed **unfenced ops client** for `SweepWorker` and register `execb.SweepPeriodicJob(river.PeriodicInterval(execb.SweepInterval))` on it.
- Start/stop both clients cleanly in host lifecycle; surface startup and enqueue errors.
- Tests: expiry wakeup, restart with pending work, stuck/running workflow redrive, failed resume enqueue reported, duplicate resume does not duplicate an external action, 24h approval reaches a terminal state, cancellation/shutdown preserves pending work.

## Phase 7 — P1-08 and P2-01: Flow application, receipts and Gmail UNKNOWN

Files: `internal/app/flow.go`, `service.go`, `internal/store/repository.go`, `internal/providers/gmail.go`, `internal/host/host.go`, tests.

- Replace inline raw Flow SQL with one hardened implementation using `ApplyApprovalForWriter`/`RecordGmailResult` semantics: propagate the Flow/transaction context (eliminate `context.Background()` where a context exists), check every error and `RowsAffected`, require exactly one approval consumption and state update, validate the server-issued evidence/payload digest, and record action/effect/receipt/audit atomically.
- Detect ambiguous Gmail outcomes in the actual production Flow/Effect path (network timeout, 5xx, malformed success, response lost after provider acceptance). Persist `chase_external_actions.status = 'unknown'`, an audit event and a run event, set dashboard state to `gmail_outcome_unknown`, disable further approval/automatic retry for that approval, and use Gmail reconciliation/read where possible. Keep it UNKNOWN if authoritative evidence cannot establish the result; never blind-resend.
- Validate effect result and all required receipt fields before completing; malformed/incomplete receipts never display Completed.
- Tests drive the real production Flow/Effect error path (not a manually inserted UNKNOWN row): provider accepted but response lost, timeout before acceptance, malformed response, Flow replay/restart, reconciliation failure, and duplicate delivery without a second Gmail call.

## Phase 8 — P2-03, P2-04, P2-06: Worker and webhook contracts

Files: `internal/providers/types.go`, `worker_http.go`, `live_backends.go`, `webhooks.go`, `internal/host/api.go`, tests.

- Notification Worker: closed request (`kind == "approval-needed"`, invoice reference only), fixed server-side approved template, recipient resolved only from trusted Core/Owner configuration, unknown fields/types rejected, durable outbox semantics; never sends customer collection email.
- Inference Worker: closed request/response schema; bounded prompt bytes, max context messages, generation token limit, response bytes and timeout; reject malformed/truncated/unknown-field/missing-subject/body/oversized output with typed errors; never fabricate fallback email; Core validates model output again before proposal creation.
- Webhooks: Stripe events resolve only through persisted checkout/customer/subscription mappings to a known tenant; Resend events resolve only through a known outbound notification/provider email ID; remove demo-tenant fallback; reject missing/unknown/foreign/mismatched resources; keep event-ID dedupe and add negative signed tests.

## Phase 9 — P2-07, P2-08, P3: Admission, database integrity and remaining fixes

- **P2-07:** Inspect actual v0.2.12 `admit.Check`/`admit.Verify`/deploy bundle requirements for a Go-native API v3 Miniapp. If the real release path requires `miniapp.json`/annotations, add the smallest valid manifest, source annotations and Taskfile admission check; if not required, document the exact evidence and N/A decision. Never invent framework workarounds.
- **P2-08:** Add migration 000002 with composite tenant-consistent foreign keys/unique constraints for client→invoice→document/SOW/evidence/run/proposal/approval/action relationships; keep `studio_app` runtime role separate from migration owner; ensure forced RLS on every tenant table; add exhaustive NOBYPASSRLS application-role RLS tests for cross-tenant select/insert/update/delete/FK attempts across **every** tenant-owned table; add disposable-target guard to reset/test tasks.
- **P3-01:** Strict JSON decoders in host and provider workers (non-empty where required, `DisallowUnknownFields`, trailing-token rejection via second decode/EOF).
- **P3-02:** Validate recipient with a strict mailbox parser and reject CR/LF/control characters in `GmailSendCapability` before MIME construction.
- **P3-03:** Add targeted app/store/cmd tests for every critical boundary, OAuth/authz/unknown/recovery tests, and a real browser-level check of the approval/auth UI where browser tooling is available; report exact top-level test and subtest counts (reconcile the previous 36 vs 31 discrepancy).
- **P3-04:** Allocate run event sequence atomically (sequence or row lock), check every escalation update and `RowsAffected`.
- **P3-05:** Add CSRF token + Origin/Host checks on session-authenticated mutations, make logout POST, serve UI JS/CSS as static files, and apply a strict CSP compatible with the one-screen UI.

## Phase 10 — Corpus, deployment preparation, Owner gates and evidence

- Keep local fixtures separate from live data. Expand and guard the local fixture to 12–18 messages / 4–6 threads if useful for local shape tests, but never call it the live provider-backed corpus.
- Add guarded live Taskfile targets/scripts for: Neon PG18 preflight/migrations/health; Core and four separate Sprites provisioning/deploy/health; Core↔Agent/Provider/Notification/Inference smoke checks; Gmail OAuth/retrieval/send or no-send; Box file/version verification; Pinecone index/namespace/metadata verification; provider-backed corpus prep/verification; golden path and four adversarial cases. Live targets fail closed and report `BLOCKED` with only setting names when credentials/config are missing.
- Keep Personal Agent always-on during the demo; document browser-only settings and per-worker credential separation in `docs/owner-setup-checklist.md`.
- Update `docs/remediation-register.md`, `docs/architecture.md`, `docs/runbook.md`, `docs/demo-corpus.md`, and evidence index with final commands, counts and labels. Preserve existing evidence logs.

# Verification

Taskfile-first final lanes (all to be added/updated as needed):

- `task deps:verify fmt vet build`
- `task test` (hermetic)
- `task test:race`
- `task test:db` (disposable PostgreSQL 18)
- `task test:race:db`
- `task acceptance` (golden path, RLS, auth/membership negatives, evidence tampering, Flow recovery, Gmail UNKNOWN/no-send, webhook negatives, worker contract tests)
- `task security:test` (per-component credential/cross-impersonation matrix; add target)
- `task rls:test` (full-table NOBYPASSRLS matrix; add target or include in acceptance)
- `task admission:check` (only if P2-07 confirms required)
- `task live:preflight` and live health targets (must report `CONFIGURED`/`MISSING` only; never values)
- `task remediation:report` (generate final finding-by-finding evidence matrix)

Required results before claiming completion:

- P0-01 negative OAuth/membership tests pass.
- P0-02 cross-component token forgery/audience/operation/tenant/principal/expiry/tamper/rotation tests pass.
- P1-02 Gmail mailbox identity tests pass for both Gmail options.
- P1-03/P1-04 fabricated-passage, wrong page/section, hash/version, unknown/cross-tenant document, Box root escape, namespace manipulation, malformed/partial response and SOW hash mismatch tests pass.
- P1-05 recovery tests pass.
- P1-06 API v3 authorization negative tests pass; Stripe SaaS binding does not touch the Promise Ledger.
- P1-08 actual Flow/Effect UNKNOWN integration tests pass and UI shows the exact blocked message.
- P2-01/P2-03/P2-04/P2-06/P2-08/P3 regression tests pass.
- All results are labelled `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, or `NOT RUN`; local doubles never establish live provider success.
- Gmail Option A/B remains an unresolved Owner decision unless the Owner provides it; do not silently choose. The plan keeps live Gmail send disabled/fail-closed in the meantime and implements all Option-independent work.

# Context

`/home/chaschel/Documents/go/chase` is a Go-native Miniapp on published **Miniapp Studio v0.2.12**, module `github.com/pithomlabs/chase`, current commit `b2ccdcd6da03974c2534337436ea83e2b397192b`.

`plans/adv_review_prompt5.md` found 23 confirmed issues: Security **FAIL**, API v3 compliance **CONDITIONAL**, Jan 1 readiness **NOT READY**. `plans/review_prompt5.md` is the remediation authority and corrects the review where they differ:

- **Absolute zero-CLI for the Owner**: never request or display a credential, secret, token, DSN or key in a terminal, command, file, chat or log. Owner configuration is browser/dashboard or OAuth only.
- **Gmail Option A/B is an Owner decision** due **December 28, 2026 EOD Asia/Manila**. No answer was given during this planning exchange, so this plan implements all shared remediation and keeps live Gmail send fail-closed/disabled until the Owner explicitly decides; it will not claim Option A or B completion.
- **P1-02 Gmail mailbox identity and P2-02 retrieval are required under both Gmail options.**
- **Stripe is CHASE SaaS subscription billing only** — never Acme's freelancer invoice and never a Promise Ledger payment transition.
- **P0-02 must not become several shared symmetric secrets**: prefer Core-issued asymmetric, narrowly scoped tokens and distinct component identities.
- **P2-07 must be verified against actual v0.2.12 admission/deployment code before adding anything**.
- P1-02, P2-01, P2-02, P2-03, P2-04 are not deferrable; P1-01 and send-specific P1-08 depend on the Gmail decision.
- Do not modify Miniapp Studio, F1, or governing CHASE plans. Preserve existing owner files. Taskfile-first for repeatable operations; read-only inspection/Git are exempt.

# Implementation plan

## Phase 0 — Baseline, register, guards
- Verify actual Git state and Miniapp Studio/F1 integrity; preserve `plans/`.
- Create `docs/remediation-register.md` mapping every finding (`CHASE-P0-01`…`CHASE-P3-05`) to defect, fix location, regression test, Taskfile target, final status.
- Add disposable-DB guard to `scripts/test-db.sh` and test resets: refuse non-loopback or non-test databases; never reset hosted/Neon data.
- Guard `SeedDemo`: refuse synthetic Gmail/verified Box/SOW rows outside local mode (`CHASE_DB_MODE=local`).
- Create `docs/owner-setup-checklist.md` (browser-only setting name, origin, dashboard, recipient component, secret/non-secret, scope, rotation/revocation, verification); update `docs/runbook.md` to remove all Owner-terminal/CLI secret instructions.

## Phase 1 — P0-01 Owner-bound Google OIDC
Files: `internal/host/auth.go`, `host.go`, `config.go`, new `auth_test.go`, new migration `000002_security_integrity.up.sql`.
- Use `github.com/coreos/go-oidc/v3/oidc` + `golang.org/x/oauth2` for real Google issuer/JWKS/signature, `iss`, `aud`, `exp`, `nonce` verification.
- Add PKCE S256, random one-time state, nonce, browser-bound HttpOnly/Secure/SameSite state cookie; reject missing/expired/altered/replayed state.
- Add `chase_memberships.google_sub`; only verified `(email, sub, role=owner)` matching the pre-provisioned tenant Owner gets a session. Unknown Google accounts → 403; email/subject/tenant/issuer/audience/nonce mismatches reject.
- Keep session create/rotate/expire/revoke; login remains separate from Gmail OAuth.
- Tests: authorized Owner success; unknown email 403; wrong subject; email mismatch; missing/expired/tampered/replayed state; nonce mismatch; wrong issuer/audience; unregistered principal; revoked/expired session.

## Phase 2 — P0-02 Per-component asymmetric credentials
Files: `internal/security/service_token.go` (replace), new `core_token.go`/`component_auth.go`, `internal/host/{host.go,config.go}`, `internal/providers/{worker_http.go,worker_client.go}`, all `cmd/*/main.go`, `scripts/live-preflight.sh`, tests.
- Remove `CHASE_SERVICE_TOKEN_SECRET` everywhere.
- Core is sole authorization issuer using Ed25519 private key (`CHASE_CORE_SIGNING_KEY`, active `CHASE_CORE_SIGNING_KID`); workers/agent receive only public keys (`CHASE_CORE_PUBLIC_KEYS`).
- Token claims bind `iss`, exact `aud` (`chase-agent-poll`, `chase-agent-run`, `chase-provider-worker`, `chase-notification-worker`, `chase-inference-worker`), service subject, tenant, allowed operations, optional run ID, `iat`, `exp`, unique `jti`, key ID.
- Each component has its own inbound Ed25519 identity keypair for calls to Core (Core stores only public keys); no component can mint Core authorization or another component's identity. Agent never receives a Core signing key.
- Every worker enforces its operation allowlist; tenant comes only from verified token context, never request body.
- Negative tests: agent cannot mint; Notification cannot impersonate Provider; Provider cannot impersonate Core; Inference cannot impersonate another; wrong audience/operation/tenant/principal, expired, altered, replayed and rotated-key tokens rejected.

## Phase 3 — P1-02 + P2-02 Gmail mailbox identity and case context
Files: `internal/host/{auth.go,gmail.go}`, `internal/app/service.go`, `internal/store/repository.go`, migration 000002, tests.
- Bind Gmail OAuth state to Owner session, tenant, browser cookie; callback verifies returned Google `sub` and verified email against authorized Owner membership/mailbox; reject mismatch/expired/replayed/cross-tenant state.
- One mailbox per tenant; record mailbox identity, connection/token version, replacement, revocation; add CSRF-protected `POST /gmail/disconnect`; keep refresh tokens encrypted in Core only.
- Wire tenant-aware Gmail retrieval into agent context; associate messages to invoice/client/thread via trusted DB fields and bound retrieval per case — never a tenant-wide mailbox dump.
- Missing/disconnected/expired/revoked/empty required correspondence → real blocked state and run event, never empty success.
- UI shows genuine Gmail connection/sync state. Tests: wrong mailbox/subject, invalid/expired/replayed state, replacement, revocation, disconnected/empty blocking, bounded case scoping, no cross-tenant/cross-client leakage.

## Phase 4 — P1-03 + P1-04 evidence and Box/Pinecone
Files: `internal/app/service.go`, `internal/domain/rules.go`, `internal/host/api.go`, new shared `internal/pdftext/` (move PDF build/extract), `internal/providers/{types.go,live_backends.go,worker_http.go,local_backends.go}`, tests.
- Treat all Pinecone candidates, agent passages/pages/sections and `Verified:true` as untrusted. Core resolves `document_id` in `chase_documents`; requires tenant ownership, exact registered Box file/version/hash, trusted tenant-root ancestry, non-empty actual content hash equal to registered hash, page-preserving content extraction, passage occurrence in claimed page + section, and current document version. Only then create a server-issued `chase_evidence_refs` row.
- Apply the same strict Box `SHA256 == registered SOW/document hash` check to the governing SOW. Reject fabricated passage, wrong page/section, modified text, stale/wrong version, unknown/cross-tenant doc, SOW hash mismatch.
- Box live adapter: request carries trusted tenant root only; verify file/version/folder/parent metadata and full ancestor chain under root before download; validate upload destination under root; reject malformed/partial JSON and empty IDs.
- Pinecone live adapter/worker: derive namespace solely from verified tenant context (reject caller namespace); upsert/query tenant-filtered records preserving tenant, document, Box file/version, hash, chunk ID, page and section; validate every hit; malformed JSON/missing metadata is an error, never empty success.
- Tests exercise production request/adapter contracts via HTTP fakes: root escape, arbitrary upload folder, namespace manipulation, missing page/section, malformed/partial responses, all evidence tampering cases.

## Phase 5 — P1-06 + P2-05 governed Owner operations and Stripe SaaS scope
Files: `internal/app/{app.go,types.go,service.go}`, `internal/host/{api.go,seed.go}`, `internal/providers/{live_backends.go,local_backends.go,worker_http.go}`, migration 000002, tests.
- Dashboard reads route through registered API v3 `chase.dashboard.get` Query with explicit membership/Owner authorization.
- Register API v3 Commands `chase.gmail.sync` and `chase.stripe.checkout`; HTTP handlers call `execa.InvokeQuery/InvokeCommand`; no direct service calls for consequential operations. Enforce grants and tenant membership; negative-test non-member, wrong tenant, expired session, missing/revoked grant.
- Stripe remains CHASE SaaS subscription billing only: one configured product/price, tenant↔Stripe customer/subscription mapping, test-mode Checkout, persisted checkout/subscription reference, signed webhook, event-ID dedupe, known-tenant mapping, entitlement updates only.
- Never bind Stripe to Acme's invoice or update `chase_invoices.payment_state`/collection state from Stripe events; add a regression test proving a signed subscription event leaves the Acme invoice unpaid/disputed.
- Add tables `chase_stripe_customers`, `chase_stripe_checkouts`, `chase_entitlements`.

## Phase 6 — P1-05 Flow recovery topology
Files: `internal/host/host.go`, tests.
- Wire actual v0.2.12 APIs: `host.EnqueueResumeFor`, `execb.NewSweepWorker`, `execb.SweepPeriodicJob`, `execb.QueueSweep`, `execb.QueueResumes`, `execa.QueueFlows`.
- Replace no-op `EnqueueResume` with `host.EnqueueResumeFor(fencedRiverClient)`.
- Keep fenced D client for `FlowWorker`/`ResumeWorker`; add prescribed unfenced ops client for `SweepWorker`; register `execb.SweepPeriodicJob(river.PeriodicInterval(execb.SweepInterval))`; start/stop both clients cleanly and surface errors.
- Tests: approval expiry wakeup; restart with pending work; stuck/running redrive; failed resume enqueue reported; duplicate resume does not duplicate external effect; 24h approval reaches terminal state; cancellation/shutdown preserves pending work.

## Phase 7 — P1-08 + P2-01 Flow application, receipts, UNKNOWN
Files: `internal/app/{flow.go,service.go}`, `internal/store/repository.go`, `internal/providers/gmail.go`, `internal/host/host.go`, tests.
- Replace inline Flow SQL with `ApplyApprovalForWriter`/`RecordGmailResult` semantics: propagate Flow/tx context, check every error and `RowsAffected`, require exactly one approval consumption/state update, verify server digest, and record action/effect/receipt/audit atomically.
- Detect ambiguous Gmail outcomes in the real Flow/Effect path; persist `chase_external_actions.status='unknown'`, audit + run event, UI `gmail_outcome_unknown`, disable further approval/automatic retry, reconcile through authorized Gmail read where possible; otherwise keep UNKNOWN and escalate, never blind-resend.
- Validate effect result and all receipt fields before Completed; malformed/incomplete receipts never display success.
- Tests drive the real production Flow/Effect error path (not a manually inserted UNKNOWN row): provider accepted but response lost, timeout before acceptance, malformed response, replay/restart, reconcile failure, duplicate delivery with zero second Gmail call.

## Phase 8 — P2-03/P2-04/P2-06 worker and webhook contracts
- Notification Worker: only `kind="approval-needed"`, invoice reference only, fixed server-side template, recipient derived from trusted Core/Owner config; reject unknown fields/types; never customer collection mail.
- Inference Worker: closed request/response schema; bounded prompt bytes, context messages, generation tokens, response bytes and timeout; reject malformed/truncated/unknown/missing subject/body/oversized output with typed failure; no fabricated fallback; Core re-validates before proposal creation.
- Webhooks: Stripe resolves only via persisted checkout/customer/subscription mapping; Resend resolves only via known outbound notification/provider email ID; remove demo-tenant fallback; reject missing/unknown/foreign/mismatched resources; signed negative + dedupe tests.

## Phase 9 — P2-07/P2-08/P3 fixes
- **P2-07:** Inspect actual v0.2.12 `admit.Check`/`admit.Verify`/deploy bundle requirements for a Go-native API v3 Miniapp. Add smallest required `miniapp.json`/annotations/Taskfile admission check only if actually required; otherwise document exact evidence and N/A. Do not invent a framework workaround.
- **P2-08:** Migration 000002 adds composite tenant-consistent FKs/unique constraints across tenant-owned relationships; keep migration owner separate from runtime `NOBYPASSRLS` app role; exhaustive RLS test matrix across every tenant table for cross-tenant select/insert/update/delete/FK attempts; disposable-target guards; verify pooled connections never leak tenant context.
- **P3-01:** Strict JSON decode (non-empty where required, `DisallowUnknownFields`, trailing-token rejection) in host and workers.
- **P3-02:** Strict mailbox parsing + reject CR/LF/control chars before MIME construction in `GmailSendCapability`.
- **P3-03:** Add targeted app/store/cmd tests for all critical boundaries and OAuth/authz/unknown/recovery/browser-UI behavior where tooling exists; reconcile 31 top-level vs 36 test-event count with fresh evidence.
- **P3-04:** Atomic run-event sequence allocation; check all escalation updates and `RowsAffected`.
- **P3-05:** CSRF token + Origin/Host checks on session mutations; logout POST; serve UI JS/CSS statically with strict CSP compatible with the one-screen UI.

## Phase 10 — Corpus, deployment preparation, Owner gates, evidence
- Keep local fixtures separate from live data; expand local fixture to 12–18 messages / 4–6 threads if helpful, but never label it live.
- Add guarded live Taskfile targets/scripts: Neon PG18 preflight/migration/health; Core + four separate Sprites provisioning/deploy/health; Core↔Agent/Provider/Notification/Inference smoke; Gmail OAuth/retrieval/send or no-send; Box verification; Pinecone index/namespace/metadata verification; provider-backed corpus prep/verification; golden path + four adversarial cases. Live targets fail closed and report only `CONFIGURED`/`MISSING`/`INVALID` + setting names.
- Personal Agent remains always-on; document browser-only Owner setup and per-worker credential separation in `docs/owner-setup-checklist.md`.
- Keep `docs/remediation-register.md`, `docs/architecture.md`, `docs/runbook.md`, `docs/demo-corpus.md` and evidence index current; preserve existing evidence logs and correct the 36/31 test-count wording.

# Verification

Taskfile-first lanes to add/run:
- `task deps:verify fmt vet build`
- `task test` (hermetic), `task test:race`
- `task test:db`, `task test:race:db` (disposable PostgreSQL 18)
- `task acceptance` (golden path, RLS, auth/membership negatives, evidence tampering, Flow recovery, Gmail UNKNOWN/no-send, webhook negatives, worker contracts)
- `task security:test` (component credential/cross-impersonation matrix)
- `task rls:test` (full-table `NOBYPASSRLS` matrix)
- `task admission:check` only if P2-07 confirms required
- `task live:preflight` and live health targets (names only, never values)
- `task remediation:report` (finding-by-finding final matrix)

Required before claiming completion: P0-01 negative OAuth/membership tests; P0-02 cross-component token tests; P1-02 Gmail identity tests for both Gmail options; P1-03/P1-04 all evidence and Box/Pinecone contract tests; P1-05 recovery tests; P1-06 API authorization negatives; P1-08 real UNKNOWN Flow tests; P2-01/P2-03/P2-04/P2-06/P2-08/P3 regression tests; all results labelled `LOCAL PASS`, `LIVE PASS`, `BLOCKED` or `NOT RUN`, never a local double as live success.

The Gmail Option A/B owner gate remains outstanding; the plan keeps live Gmail send disabled/fail-closed until the Owner decides and implements all independent remediation.

Execute the approved CHASE remediation on `/home/chaschel/Documents/go/chase` without another planning cycle. Incorporate the final amendment: Phase 7 completes all shared P2-01 transaction/approval/receipt/validation/replay work regardless of the Gmail decision, while actual Gmail-send credential binding and send-specific ActionUnknown work remain disabled pending the Owner's Option A/B decision. Phase 10 prepares `docs/demo-corpus-delivery.md` and `docs/owner-setup-checklist.md` with the explicit Owner-browser-only Gmail corpus delivery section; the agent prepares and verifies the corpus but never sends it through the app or fabricates Gmail rows. Implement all approved P0/P1/P2/P3 work, preserve Miniapp Studio/F1/governing plans, keep all credential handling zero-CLI, and use Taskfile-first verification with honest LOCAL PASS/LIVE PASS/BLOCKED/NOT RUN labels.