## Plan basis

I’ve incorporated `plans/plan6_prompt6.md` as the latest authority on top of `plans/prompt6.1.md` and `plans/adv_review_prompt6.md`. I will treat the later, stricter decisions in `plan6_prompt6.md` as controlling where the two reviewers differed.

Current baseline: commit `7d18f19`, branch `main`, local PG18 suite passing (**57 top-level tests / 100 pass events, 0 failures/skips**), race suite passing, Miniapp Studio unchanged, F1 untouched. Live Fly/Neon/OAuth/Gmail/Box/Pinecone/Stripe/Resend/model gates remain **BLOCKED / NOT RUN**. **Gmail Option A/B is the only unresolved product decision.**

I am in Plan mode and have not modified any files. No structural blockers remain in the plan.

---

## 1. Agreed implementation principles

1. **Zero Owner CLI:** the Owner uses browser OAuth/consent, vendor dashboards, chat decisions, and the CHASE browser UI only. Coding-agent actions run through Taskfile targets and authenticated platform APIs. No secret, key, DSN, or token is ever requested from or printed to the Owner.
2. **Maximal engine, minimal interface:** the one-screen UI must present ordinary business language: mailbox connection, client/invoice, what CHASE found, supporting evidence, recommendation and rationale, current state, and exact approval. It must not expose Sprites, Role 2a/2b, workers, API v3, or database infrastructure. Include clear first-run, empty, error, reconnect, and blocked states.
3. **Convergence over re-confirmation:** sync, retrieval, evidence verification, progress updates, and recovery should be automatic. Human confirmation is reserved for real ambiguity, authorization, and consequential decisions. Ambiguous Gmail thread-to-case mapping may require a one-time Owner confirmation, not repeated classification.
4. **Gmail Option A/B gating:** implement all shared fixes now; keep `CHASE_GMAIL_SEND_MODE=disabled` and refuse live send until the Owner explicitly chooses. Plan both branches and never silently select one.
5. **Review-only discipline:** no source edits until the implementation agent runs; preserve owner planning files and all existing evidence.

---

## 2. Implementation work packages and order

### Phase 0 — Baseline, schema, and migration foundation

- Add migration `000003` (name finalized during implementation) for:
  - trusted Gmail thread-to-case bindings;
  - run-bound evidence references (`run_id` or equivalent integrity link);
  - Core-issued token replay records (`chase_token_nonces`/JTI table) for database-backed verification;
  - any additional constraints/indexes required for case binding and replay protection.
- Add RLS/forced policies, composite tenant-consistent FKs where new tenant-owned tables are introduced, and migration-safe defaults for existing rows.
- Add configuration support for separate `CHASE_MIGRATION_DATABASE_URL` and runtime `CHASE_DATABASE_URL`; migrations use the owner pool, runtime uses the non-privileged app pool.
- Add startup fail-closed check: runtime role must be `NOBYPASSRLS`, non-superuser, and not owner of protected CHASE tables. Tests must prove Core refuses startup with a privileged/owner runtime URL.
- Preserve local disposable-DB guards and existing migration order.

### Phase 1 — A1: Browser sign-in and authorized UI state

Files: `internal/host/api.go`, `internal/host/ui/app.js`, `internal/host/ui/index.html`, host auth/UI tests.

- Split session validation from Owner-membership validation.
- Return **401** for missing/invalid session and **403** for authenticated-but-non-member or unauthorized-owner access.
- UI displays the “Sign in with Google” link on 401, a clear permission/reconnect state on 403, and does not expose internal details.
- Apply the same status semantics consistently to Owner API routes.
- Tests:
  - `GET /api/dashboard` without cookie returns 401 and UI shows sign-in state.
  - Non-member session returns 403 with permission message.
  - Owner session succeeds.
  - Add the smallest browser/DOM smoke test using existing local Chrome/Playwright tooling if workable; otherwise add a minimal local harness and document the Owner-browser acceptance gate. No Owner CLI.
- Update the UI’s first-run, empty, error, and reconnect states as part of this phase, keeping ordinary business language.

### Phase 2 — A2/A4: Gmail retrieval, deterministic case binding, and retry-safe sync

Files: `internal/host/gmail.go`, `internal/host/host.go`, `internal/app/service.go`, `internal/app/app.go`, `internal/host/api.go`, `internal/store/repository.go`, providers/UI/tests.

- Add a trusted case-binding model, e.g. `chase_gmail_thread_bindings` keyed by tenant and Gmail thread, with client/invoice IDs, binding state, source, confirmation actor/time, and RLS/FKs.
- Bind from trusted thread-to-case association first; supplement with configured client/invoice identity matching. Do not rely on sender identity alone and never accept an agent-supplied case classification.
- For the demo corpus:
  - messages/threads with an unambiguous trusted case match bind automatically to the Acme/INV-001 case;
  - distractor threads (logo project, wire/PO-2025-44 thread) are stored but remain unbound and excluded from Role 2a and case dashboard context;
  - ambiguous or unmapped threads remain excluded until a one-time Owner confirmation in the UI (or a trusted case-binding action), which is recorded/audited and reused automatically thereafter.
- Store `client_id`/`invoice_id`/thread binding atomically with inserted messages where the binding is already trusted.
- Wire the real Core Gmail reader / case-aware `FetchGmail` into `AgentContext`; no agent run should see tenant-wide mail.
- Change `handleAgentDraft` and dashboard correspondence queries to case-scoped retrieval only.
- Add Gmail UI controls/status for Connect Gmail, mailbox state, Sync, and one-time ambiguous-thread confirmation. Keep the one-screen four-state UI; do not add unrelated pages.
- Add `SyncID`/idempotency nonce input to `/api/gmail/sync`; logical key becomes `gmail-sync:<nonce>`. UI generates a fresh nonce per intentional “Sync” click; server generates a fallback nonce if absent so retries converge but a new sync actually fetches.
- Apply the equivalent retry-safe nonce pattern to Stripe checkout instead of the constant logical key.
- Tests:
  - live-shaped Gmail sync produces case-associated messages that `AgentContext` returns;
  - other-client/distractor messages are excluded;
  - no case-scoped messages returns `gmail_no_correspondence`, not empty success;
  - two syncs with new messages between fetch the new messages;
  - one-time ambiguous-thread confirmation persists and is reused;
  - cross-tenant/cross-client isolation.

### Phase 3 — A3: Server-issued evidence only at the draft boundary

Files: `internal/host/api.go`, `internal/app/service.go`, `internal/domain/rules.go`, `internal/store/repository.go`, `internal/agent/client.go`, tests.

- Change `AgentDraftInput` to accept server-issued evidence IDs only (e.g. `evidence_ids`). Ignore or reject caller-supplied passage/page/section/Verified/ContentHash fields.
- Resolve IDs through `chase_evidence_refs` with tenant, run, and document checks.
- Re-verify resolved evidence against Box content/page/hash before building the Inference prompt; never use agent-supplied prose from the request.
- Update `SearchEvidence` to persist run-bound server refs; update `SubmitProposal` to resolve/re-verify run-bound refs and enforce governing SOW Box SHA256 equality.
- Add HTTP-level tests:
  - fabricated passage with valid metadata cannot pass `/internal/agent/draft`;
  - unknown/foreign/other-run evidence ID returns a typed error and never calls Inference;
  - wrong page/section/hash/version rejected;
  - SOW hash mismatch rejected at proposal boundary;
  - agent-supplied `Verified:true` has no authority.

### Phase 4 — A5/A6: Identity provisioning, JTI replay protection, and worker contract cleanup

Files: `internal/security/service_token.go`, `internal/host/api.go`, `internal/providers/worker_http.go`, worker mains, `cmd/chase-agent/main.go`, `scripts/live-preflight.sh`, docs, tests.

- Adopt **A5 Option 2**:
  - remove worker inbound private-key requirements and dead `CHASE_PROVIDER_PRIVATE_KEY`/`CHASE_NOTIFICATION_PRIVATE_KEY`/`CHASE_INFERENCE_PRIVATE_KEY` checklist/preflight entries;
  - workers accept Core-issued, audience/operation/tenant-scoped bearer tokens with replay protection;
  - retain only the Core signing key and Agent component identity key.
- Add atomic JTI replay protection:
  - Core run-token verification uses the database-backed replay table in the Core host process;
  - provider/notification/inference workers use an atomic per-process TTL replay guard because they intentionally have no database credentials; document the single-instance demo topology and the limitation if workers are later horizontally scaled.
  - reject same JTI within expiry on every protected endpoint.
- Add replay tests for `/v1/box/verify`, `/v1/pinecone/query`, `/v1/stripe/checkout`, `/internal/agent/context`, `/internal/agent/draft`, and `/internal/agent/proposal`.
- Add agent-run, zero-CLI key-provisioning Taskfile path (e.g. `task keys:provision` / `task owner:keys:generate`) that:
  - detects authenticated `fly` CLI context, then `FLY_API_TOKEN` readable by the coding agent, otherwise offers a one-time browser-mediated `task owner:fly-auth`;
  - generates/installs only the required Core and Agent identities via authenticated Fly API/CLI;
  - never prints private key values; reports only setting names and statuses;
  - updates `scripts/live-preflight.sh` to report exactly `CONFIGURED` / `MISSING` / `INVALID`, with key-format/length validation and no value disclosure;
  - documents rotation/revocation as platform/browser actions.
- Update `docs/architecture.md`, `README.md`, and owner checklist to match the actual identity model.

### Phase 5 — B1/B2: Gmail UNKNOWN/reconciliation and disconnect authorization

Files: `internal/providers/gmail.go`, `internal/app/flow_tx.go`, `internal/app/flow.go`, `internal/host/gmail.go`, `internal/host/auth.go`, tests.

- B2: add `ownerMembership` check to `POST /gmail/disconnect`; add outsider and revoked-membership negative tests.
- B1 full shared correctness fix (live send remains Option A gated):
  - record UNKNOWN only when error classification is `OutcomeUnknown`;
  - treat definite 4xx as not-applied with safe retry behavior;
  - validate Gmail response requires both `id` and `threadId` before success;
  - treat missing-thread-ID success/partial responses as ambiguous rather than pending-success;
  - `Reconcile` returns `EffectID`, provider message ID, and thread ID;
  - allow `recordGmailResultTx` to transition `unknown → applied` only from an authoritative reconcile result with complete receipt/audit; no other unapproved transitions;
  - preserve duplicate prevention and single-use approval behavior.
- Add Flow-level tests for 4xx/not-applied, missing `threadId`, malformed 200/UNKNOWN, reconcile-applied transition, reconcile-still-unknown, restart mid-reconcile, and no duplicate provider call.
- Keep `CHASE_GMAIL_SEND_MODE=disabled` default and approval refusal until Owner decides.

### Phase 6 — C1/C2: Zero-CLI documentation and database-role separation

Files: `docs/runbook.md`, `docs/owner-setup-checklist.md`, `docs/owner-action-checklist.md`, `README.md`, `docs/demo-corpus.md`, `scripts/live-preflight.sh`, `internal/host/host.go`, `internal/host/config.go`, tests.

- Rewrite runbook/checklist to separate clearly:
  - **coding-agent Taskfile operations**;
  - **browser-only Owner actions**.
- Remove every Owner-terminal/CLI instruction (`task live:preflight`, `task test`, etc.) from Owner-facing sections. Do not ask Owner to run Taskfile targets.
- Keep Taskfile commands documented as coding-agent operations.
- Change preflight output to exactly `CONFIGURED` / `MISSING` / `INVALID` with format checks and no secret values.
- Reconcile `docs/demo-corpus.md` with the Owner-browser delivery packet; remove stale “future live seed task” wording.
- Add a small documentation lint test for forbidden Owner-CLI patterns if practical.
- Add `CHASE_MIGRATION_DATABASE_URL`; migrations run via migration-owner pool, runtime uses `CHASE_DATABASE_URL` app role; startup fails closed when runtime role is superuser/BYPASSRLS/table owner.
- Add tests for startup refusal with privileged runtime URL, runtime role behavior, and migration owner separation.
- Update owner checklist with both DSNs as Neon browser-dashboard actions; automate Neon provisioning where authenticated platform APIs support it, otherwise explicitly mark as Owner browser action. No CLI/password copying.

### Phase 7 — UI polish, browser acceptance, and UX

- Enhance the existing one-screen UI without adding pages:
  - mailbox connect/status/sync and reconnect guidance;
  - client/invoice context;
  - clear “what CHASE found / why / evidence” presentation;
  - state clarity for working, needs decision, blocked, completed;
  - exact recipient/subject/body/digest warning and approval controls when enabled;
  - one-time ambiguous-thread mapping confirmation if required;
  - ordinary business language; no internal architecture terms.
- Use existing local browser tooling if available: `/usr/bin/google-chrome`, Node, and Playwright cache are present in this environment. Add the smallest safe browser smoke harness if usable; otherwise add a minimal harness and require documented Owner-browser acceptance. Do not add unnecessary dependencies.
- Update `docs/owner-setup-checklist.md` with concrete browser acceptance steps and expected visual state per step.

### Phase 8 — Verification and live/Owner gates

Run after code fixes, before requesting live work:

1. `task deps:verify fmt vet build`
2. `task test`
3. `task test:race`
4. `task test:db`
5. `task test:race:db`
6. `task security:test` (including JTI replay and cross-component negatives)
7. `task rls:test` (including migration/runtime role separation)
8. `task acceptance` (golden path, four adversarial cases, NEW-01..06 coverage)
9. `task corpus:verify` (local fixtures only)
10. Browser smoke harness / documented Owner-browser acceptance.

Only after these pass locally and Owner authorizes:

- Owner chooses **Option A or B** in chat.
- Owner completes browser-only dashboard/OAuth actions (Google Cloud, Fly, Neon, Box, Pinecone, Stripe test, Resend, model provider).
- Owner delivers the 14-message/5-thread corpus through Gmail browser UI only after A2/A4 land; coding agent retrieves/verifies through Core and records `LIVE PASS` only after real retrieval.
- Owner authorizes deployment; coding agent deploys Core + four separated services through approved Taskfile/platform path.
- Live verification: OIDC login, Gmail connect/retrieval/case scoping, Box/Pinecone evidence, Inference/Notification/Stripe, Option A send or Option B no-send, four adversarial cases, browser acceptance, rehearsal.
- Option A requires explicit bounded Core-owned Gmail transport implementation and live credential proof before send; Option B requires truthful blocked/no-send behavior and no fake receipt.

---

## 3. Explicitly retained constraints

- Do not modify Miniapp Studio or F1.
- Do not modify `plans/` files or governing owner plans; implementation only in source/docs/tests/Taskfile/scripts as authorized by the plan.
- Do not commit? The implementation prompt/plan implies coding agent may edit; this planning session remains read-only. When implementation begins, follow repository workflow and do not touch owner planning files.
- No live provisioning, deployment, Gmail send, Stripe checkout, Resend send, corpus delivery, or external mutation until Owner authorizes.
- Do not choose Gmail Option A/B; keep `CHASE_GMAIL_SEND_MODE=disabled` until explicit Owner decision.
- Keep `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, `NOT RUN` labels truthful.

---

## 4. Remaining confirmation before commissioning

The only product decision still reserved to the Owner is **Gmail Option A vs Option B**. All shared work above depends only on approval of this plan. If you want the plan persisted, I can write it to the permitted Plan-mode location `/home/chaschel/.opencode/plan` once you confirm; I have not modified `plans/` or any repository files in this planning session.
