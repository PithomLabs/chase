# CHASE Plan 6.1 — Scoped Adversarial Re-Review

## A. Executive verdict

| Area | Verdict |
|---|---|
| **Remediation integrity** | **5 of 10 NEW findings verified fixed locally; 5 partial; 0 not fixed** |
| **P0 correctness** | **PASS locally** — P0-01 and P0-02 source plus independent tests pass; live Google/Fly identity remains **BLOCKED** |
| **Tenant isolation** | **PASS locally** — 24-table `NOBYPASSRLS` PostgreSQL 18 matrix passes; live Neon role configuration **NOT RUN** |
| **Gmail retrieval and case association** | **PARTIAL** — case-scoped retrieval and one-time Owner confirmation work, but deterministic auto-binding can mis-bind distractor threads |
| **Evidence integrity** | **PASS locally** — server-issued IDs, Box file/version/hash and passage/page/section verification pass |
| **Durable identity and replay protection** | **PASS locally** — Core PostgreSQL JTI consumption survives worker restart; I additionally verified it across Core restart |
| **Approval and effect safety** | **PARTIAL** — 4xx/UNKNOWN/reconcile tests pass; outcome-persistence error paths and Option A remain incomplete |
| **Browser/Owner usability** | **CONDITIONALLY READY** — real headless Chrome smoke passes against a stub API; live OAuth/Core browser acceptance **NOT RUN** |
| **Local verification** | **PASS** for the claimed counts, with one misleading Taskfile target and stale committed evidence |
| **January 1 live demo readiness** | **NOT READY** — live Owner gates and infrastructure are still unprovisioned; two local code defects should be fixed before rehearsal |

The claimed local test counts are reproducible:

- `task acceptance` — **81 top-level PASS, 133 PASS events, 0 FAIL, 0 SKIP**, exit 0
- `task security:test` — **19 PASS events**, exit 0
- `task rls:test` — **27 PASS events**, exit 0 (but see finding R6 below)
- `task test:race:db` — exit 0, no race warnings
- `task test` / `task test:race` — exit 0
- `go mod verify` — exit 0

---

## B. Implementation integrity

### Baseline and commits

- Required baseline: `7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04`
- Current HEAD: `fbb36d14fc0a69a7b30dee06967a9528d9c379d2`
- Commits since baseline:
  1. `ee30a58f1b0f3ef0f89860f92fd15a4f04f56e35` — parent `7d18f19…`; `fix: complete plan 6.1 demo readiness remediation`
  2. `fbb36d14fc0a69a7b30dee06967a9528d9c379d2` — parent `ee30a58…`; `docs: include owner planning files`

So the implementation is **two commits after baseline**, with the second adding only six plan/evidence files.

- Working tree: `main`, with one untracked Owner planning file `plans/roadmap.md` (mtime 20:22; not touched by this review).
- Miniapp Studio: clean at `b7908b1142733347ea29c09eb0617a000a412ba3`; F1 untouched.
- `plans/` changes: `fbb36d1` adds Owner planning files only; implementation commit `ee30a58` does not modify `plans/`.
- Diff size from baseline: **70 files changed, 10,179 insertions(+), 324 deletions(-)**; implementation commit alone: 55 files, 3,390 insertions(+), 324 deletions(-).
- Dependencies: no `go.mod`/`go.sum` changes between `7d18f19` and HEAD (`go mod verify` exit 0).

---

## C. Per-finding verification

| Finding | Claimed fix | Verified? | Notes |
|---|---|---|---|
| **NEW-01** | 401/403 split, UI handling, Chrome smoke | **VERIFIED FIXED LOCALLY** | `sessionOwner` in `internal/host/api.go:155-173` splits `webauth.ErrInvalidSession` (401) from membership/authorization errors (403). UI `app.js` handles 401 and 403 distinctly. `TestBrowserSmokeSignInPermissionAndCaseStates` runs real `/usr/bin/google-chrome --headless=new --dump-dom` and passes. Limitation: browser test uses a stub `http.ServeMux` API, not real Core/OAuth. Live sign-in **NOT RUN**. |
| **NEW-02** | Thread-to-case bindings, case-scoped AgentContext/draft/dashboard, one-time confirmation | **PARTIAL** | Migration `000003_demo_readiness.up.sql` creates `chase_gmail_thread_bindings`; `AgentContext` (`internal/app/service.go:249-307`) and draft/dashboard use `ListGmailMessagesForCase`; `FetchGmail` is wired; one-time Owner confirmation works and persists (`TestGmailAmbiguousThreadOneTimeOwnerConfirmationPersistsAndReuses`). **Defect R1** remains in `matchCaseThread`. Schema uses `thread_id`, `binding_source`, `confirmed_by`, `confirmed_at` (not the review’s illustrative `gmail_thread_id`, `binding_state`, `source`, `confirmation_actor`, `confirmation_time`). |
| **NEW-03** | `evidence_ids` only; server-issued run-bound refs; Box re-verification; SOW hash equality | **VERIFIED FIXED LOCALLY** | `AgentDraftInput` has only `EvidenceIDs`; strict decoder rejects `evidence_refs` (tested at HTTP boundary). `ResolveEvidenceForRun` (`internal/app/service.go:428-495`) verifies tenant/run/document, Box SHA/version, page/section/passage via `pdftext.VerifyPassage`. `SubmitProposal` re-resolves server refs and verifies SOW Box SHA256. `TestAgentDraftRejectsFabricatedAndCrossRunEvidenceWithoutInference` and `TestProposalUsesServerEvidenceAndRejectsSOWHashMismatch` pass. |
| **NEW-04** | Sync nonce per intentional click; same for Stripe; retries converge | **PARTIAL** | Explicit `sync_id` works: two syncs with new messages retrieve new mail and same nonce replays cached result (`TestGmailSyncAssociatesCaseAndNonceFetchesNewMessages`). **Defect R3**: when `sync_id`/`checkout_id` is absent, Core generates a fresh random nonce on every request, so retries do not converge. |
| **NEW-05** | Only `OutcomeUnknown` recorded UNKNOWN; 4xx not-applied; `id`+`threadId` required; Reconcile returns IDs; `unknown→applied` only on complete reconciled receipt | **PARTIAL** | Code and tests match these paths: `GmailSendCapability.Call` (`internal/providers/gmail.go:86-128`), `Reconcile` (`:130-173`), `recordGmailResultTx` (`internal/app/flow_tx.go:98-144`). Tests `TestGmail4xxIsNotAppliedFailsWithoutUnknownOrAutomaticRetry`, `TestGmailMissingThreadIDIsAmbiguousUnknown`, `TestGmailUnknownReconcilesToAppliedWithCompleteReceipt`, `TestGmailRestartMidReconcileResumesWithoutBlindResend` pass. Remaining gaps: **R4** (recorder errors swallowed / no EffectID on unknown/failed actions) and **R5** (framework-level post-call UNKNOWN outside the Gmail adapter callback is not recorded). |
| **NEW-06** | Disconnect requires Owner membership | **VERIFIED FIXED LOCALLY** | `handleGmailDisconnect` uses `sessionOwner` (`internal/host/auth.go:412-436`). `TestGmailDisconnectRequiresOwnerMembership` covers outsider, revoked member, and Owner success. |
| **NEW-07** | Durable Core-backed operation-scoped JTI replay, survives worker restart; no worker private keys | **VERIFIED FIXED LOCALLY** | `chase_token_nonces` is a forced-RLS PostgreSQL table; `ConsumeCoreTokenNonce` (`internal/store/token_nonce_store.go`) does atomic insert/conflict; Core run tokens consume in `runClaims` (`internal/host/api.go:421-441`); workers call Core `/internal/service-token/consume` through `HTTPReplayChecker` (`internal/providers/token_replay.go`). `TestWorkerTokenReplayDurableAcrossRestartAndOperationScoped` passes. I additionally ran a read-only overlay test that restarted Core and confirmed the old worker token still returned 401 (`TestReviewReplaySurvivesCoreRestart`). Every production worker main wires `NewHTTPReplayChecker` with its `CHASE_CORE_URL`. |
| **NEW-08** | Remove worker private keys; keygen/keys:provision/owner:fly-auth; safe preflight | **PARTIAL** | `cmd/chase-keygen`, `scripts/keys-provision.sh`, `task keys:provision`, `task owner:fly-auth` exist; worker mains no longer require private keys; `live-preflight.sh` reports 0 CONFIGURED / 37 MISSING / 0 INVALID with only names; key files are 0600 and test passes. Limitations: `task owner:fly-auth` simply runs `fly auth login`; headless/no-browser behavior and actual Fly secret import were not verified, so zero-CLI in a container still depends on `FLY_API_TOKEN` being available or a browser on the coding-agent machine. See R7 for default local modes. |
| **NEW-09** | Owner docs zero-CLI; preflight vocabulary; corpus wording reconciled | **VERIFIED FIXED LOCALLY (owner docs)** | Exact grep for `owner-terminal`, `Owner runs task`, `run the following command`, `export CHASE_`, `you must set in your terminal` found only prohibitions in the Owner docs, no CLI instructions. `TestOwnerDocsDoNotInstructOwnerCLI` passes. `docs/demo-corpus.md` points to the Owner-browser delivery packet. However committed `plans/evidence/live-preflight-v2.log` and `plans/evidence/README.md` are stale — see R10. |
| **NEW-10** | Separate migration/runtime DSNs; runtime `NOBYPASSRLS`/non-superuser/non-owner startup check; real Build tests | **PARTIAL** | `Host.Build` (`internal/host/host.go:138-162`) opens separate `MigrationDatabaseURL` and runtime pools and calls `store.VerifyRuntimeRole` (`internal/store/role_check.go:13-39`), which checks `rolsuper`, `rolbypassrls`, and `chase_%` table ownership. **Test gap R6**: the only role-check test calls `store.VerifyRuntimeRole` directly (`internal/host/plan6_test.go:675-739`), not `Host.Build`, and `task rls:test`’s `-run` pattern does not include that test. |

### Previously partial findings

| Finding | Status | Evidence |
|---|---|---|
| **P0-02** shared secret | **VERIFIED FIXED LOCALLY** | Shared `CHASE_SERVICE_TOKEN_SECRET` gone; Ed25519 Core issuer + public-only verifiers; per-component inbound identity. Live deployment/auth **BLOCKED**. |
| **P1-05** Flow recovery | **VERIFIED FIXED LOCALLY** | `Host.EnqueueResumeFor`, fenced `FlowWorker`/`ResumeWorker`, unfenced ops client with `SweepWorker`, and `SweepPeriodicJob` registered. Recovery tests (periodic registration, due expiry, stuck redrive, enqueue failure, restart) pass. Live recovery **NOT RUN**. |
| **P1-03** evidence verification | **VERIFIED FIXED LOCALLY** | `verifyCandidateForRun`/`ResolveEvidenceForRun` enforce registered doc, tenant, Box version/hash, page-preserving extraction, passage/page/section; SOW hash checked at proposal. Live Box **BLOCKED**. |
| **P1-04** Box/Pinecone adapters | **VERIFIED FIXED LOCALLY (contract tests)** | Live Box verifies tenant-root ancestry, strict metadata/upload JSON, page extraction; live Pinecone preserves page/section/chunk metadata, applies tenant filter, rejects malformed/partial/cross-tenant results. Live provider tests **BLOCKED**. |
| **P2-01** Flow hardening | **PARTIAL** | `applyApprovalTx` / `recordGmailResultTx` check `RowsAffected` and validate complete receipts. **`BindApproval` still uses `context.Background()`** at `internal/app/flow.go:41-42` (original P2-01 item), and R4/R5 remain in unknown-outcome persistence. |
| **P2-02** Gmail read wired | **PARTIAL** | Case-scoped `AgentContext`/draft/dashboard and disconnected/empty fail-closed behavior work (`TestAgentContextRequiresConnectedGmail`, `TestAgentContextReturnsNoCorrespondence...`). But R1 can auto-bind distractor threads. |
| **P2-08** DB integrity/RLS | **VERIFIED FIXED LOCALLY** | Migration `000002` composite tenant FKs; migration `000003` binding/token tables with RLS; `TestFullTenantRLSMatrix` exercises 24 tables under `NOBYPASSRLS` role, cross-tenant select/update/delete/insert/FK. Live Neon role proof **NOT RUN**. |
| **P1-08** Gmail UNKNOWN | **PARTIAL** | Local Flow/Effect tests cover malformed 200, missing threadId, reconcile-applied, restart; `ActionUnknown` and the exact blocked message are persisted. R4/R5 and the Option A live-send decision remain. |
| **P3-03** test-count reconciliation | **VERIFIED for current tree** | Independent runs confirm 81 top-level / 133 pass events on PG18; the old committed `plans/evidence/README.md` still reports 57/100 (R10). |

---

## D. New or remaining defects

### R1 — P1 — CONFIRMED: Gmail auto-binding can associate distractor threads with the case

**Location:** `internal/host/gmail.go:188-241` (`matchCaseThread`), called from `Host.SyncGmail` at `internal/host/gmail.go:102-154`.

**Violated invariant:** Distractor/unrelated threads must stay excluded from case context; a thread must be bound only on a trusted, candidate-specific case association.

**Mechanism:**
- If `CHASE_CLIENT_SENDER_EMAILS` contains a sender, the `!senderAllowed` branch (`lines 208-221`) allows that sender for **every** candidate (global `anyExtra`), not just the intended client.
- Any candidate with the generic word `"invoice"` (`lines 229-231`) gets a nonzero score; matches are never ranked, and any `signals > 0` appends the candidate (`lines 232-235`). With one client, any thread from a configured sender whose text mentions “invoice” is auto-bound; with multiple candidates sharing a sender, generic “invoice” makes the result ambiguous and blocks all auto-binding.
- Sender identity alone plus generic word matching is not enough when a client sender writes about a separate project that mentions an invoice.

**Reproduction (read-only overlay, no repo changes):** I added a temporary package test invoking the real `matchCaseThread` with one candidate (`Acme Studio`, `INV-001`, contact `billing@acme.test`), `ClientSenderEmails: billing@acme.test`, and a logo-project thread saying “unrelated to invoice INV-001.” It failed:

```text
=== RUN   TestReviewDistractorFromTrustedSenderMustNotBind
    zz_review_match_test.go:24: distractor thread was auto-bound to case: {ClientID:client-acme ClientName:Acme Studio ContactEmail:billing@acme.test InvoiceID:inv-acme-001 InvoiceNumber:INV-001}
--- FAIL: TestReviewDistractorFromTrustedSenderMustNotBind (0.00s)
```

**Why existing tests missed it:** The tests use separate sender addresses for distractors (`unrelated@example.test`) and have a single candidate; `TestGmailSyncAssociates...` never gives a trusted sender an unrelated thread.

**Minimal remediation:** Require candidate-specific participant/allowlist matching (do not pass a thread for every candidate merely because any configured sender participates), score candidates and require a unique strict winner, do not count the bare word “invoice” as a candidate-specific signal; add tests for distractor text from a trusted sender, two clients with the same sender, empty sender list, and mixed-sender threads.

### R2 — P2 — CONFIRMED: Gmail OAuth callback relies on email alone when membership `google_sub` is unset

**Location:** `internal/host/auth.go:362-373` (`handleGmailCallback`); seeded membership at `internal/host/seed.go:44-48` has no `google_sub`; first OIDC login binds `google_sub` only in `handleGoogleCallback`.

**Violated invariant:** Review guardrail: verify stable Google `sub` **and** verified email for both CHASE login and Gmail mailbox connection; do not rely on email alone.

**Mechanism:** `if m.GoogleSub != "" && m.GoogleSub != id.Subject` skips the subject check when the membership row has no stored subject. A pre-provisioned session (or any session created before an OIDC login binds the subject) can connect Gmail with a different Google subject presenting the same verified email; the callback does not persist the subject.

**Reproduction (read-only overlay):**
```text
=== RUN   TestReviewGmailCallbackRequiresSubWhenMembershipSubUnset
    zz_review_gmail_sub_test.go:26: Gmail callback accepted a different Google subject while membership google_sub is unset (status 302)
--- FAIL: TestReviewGmailCallbackRequiresSubWhenMembershipSubUnset (0.89s)
```

**Why existing tests missed it:** `TestGmailOAuthOwnerBindingAndDisconnect` tests a different email, not a different `sub` with the Owner email and an unbound membership.

**Minimal remediation:** Require the Owner membership’s `google_sub` to be present and equal the verified `id.Subject` on Gmail connection (or bind it only after an OIDC-authenticated session with the verified subject); add negative tests for empty/mismatched membership subject.

### R3 — P2 — CONFIRMED: Server fallback nonce defeats retry convergence for Gmail sync and Stripe checkout

**Location:** `internal/host/api.go:264-291` (`handleGmailSync`), `internal/host/api.go:317-342` (`handleStripeCheckout`), `internal/app/app.go` sync/Stripe `LogicalKey` fallbacks.

**Violated invariant:** Same request retried without a client nonce should converge; a new intentional sync should fetch new mail.

**Mechanism:** When the body omits `sync_id`/`checkout_id`, both HTTP handlers generate `randomHexOrTime()` per request. The command `LogicalName` therefore differs on every retry; the fallback does not converge.

**Reproduction (read-only overlay):** two `POST /api/gmail/sync` calls with `{}` produced two `miniapp_command_results` rows:
```text
zz_review_sync_test.go:29: two nonce-less /api/gmail/sync retries created 2 command results; server fallback did not converge
--- FAIL: TestReviewSyncFallbackRetryConverges (0.91s)
```

**Why tests missed it:** `TestGmailSyncAssociatesCaseAndNonceFetchesNewMessages` calls `h.SyncGmail` and `execa.InvokeCommand` directly with explicit `SyncID` values; it never exercises `/api/gmail/sync` with an omitted nonce.

**Minimal remediation:** Use a stable fallback nonce derived from the authenticated request/user intent (or reject a missing nonce), and remove `time.Now()` from `LogicalKey`; add HTTP-level tests for nonce omission, same-nonce retry, and fresh-nonce new fetch for both sync and Stripe.

### R4 — P2 — CONFIRMED: Gmail outcome persistence ignores DB errors and omits EffectID on UNKNOWN/FAILED actions

**Location:** `internal/host/gmail.go:255-317` (`recordGmailNotApplied`, `recordGmailUnknown`).

**Violated invariant:** Ambiguous outcomes must be durably persisted and visible; failures to persist must not be silently discarded.

**Mechanism:**
- Both methods call `_ = store.InTenantTx(...)` without returning/logging the error. If the action-row update or audit insert fails, the callback still returns, leaving `chase_external_actions.status = 'pending'` and the UI in `running` instead of `blocked`.
- `recordGmailUnknown`/`recordGmailNotApplied` derive `actionID = "act_" + req.ProposalID` and never write `effect_id`; only success (`recordGmailResultTx`) writes `resp.EffectID`. UNKNOWN and FAILED actions therefore lose the framework effect identity needed for reconciliation/audit. The `UnknownRecorder` signature has no effect ID even though `GmailSendCapability.Call` has `id sdk.EffectID`.

**Why tests missed it:** Fault injection only covers provider failures while DB writes succeed; tests assert final statuses, not recorder failure.

**Minimal remediation:** Return recorder errors / emit an explicit audit or error log, pass `sdk.EffectID` into the recorder and persist it, and add a DB fault-injection test proving an ambiguous outcome cannot silently stay pending.

### R5 — P2 — CONFIRMED: Framework-level UNKNOWN after a provider call is outside the Gmail adapter’s recorder

**Location:** `internal/providers/gmail.go:86-128` records UNKNOWN only for errors returned from `conn.Do` or malformed/non-2xx responses. `runtime/fx` can return `tryUnknown` after `Cap.Call` returned successfully if the durable send permit commit fails (`runtime/fx/fx.go` `oneProviderTry` permit-error path); in that case `GmailSendCapability.UnknownRecorder` is never called, so `chase_external_actions` stays `pending` and the dashboard stays “Running” even though the send may have occurred.

**Why tests missed it:** Local Gmail failure tests inject malformed responses inside `GmailSendCapability.Call`; none inject a framework post-call/permit failure.

**Minimal remediation:** Persist an ambiguous outcome at the Flow/framework boundary when `sdk.Effect` returns a non-definite unknown error (including post-call permit failures), not only from inside the adapter; or surface a framework event that Core records as `ActionUnknown`.

### R6 — P2 — CONFIRMED: `task rls:test` does not execute the runtime-role test, and that test calls the helper instead of `Host.Build`

**Location:** `Taskfile.yml:61`:
```yaml
- ./scripts/test-db.sh -v -run 'TestFullTenantRLSMatrix|TestTenantRLSIsolation|TestVerifyRuntimeRole|TestBuildRequiresSeparate'
```
The actual test is named `TestRuntimeRoleCheckFailsClosedForPrivilegedOrOwnerRuntime` (`internal/host/plan6_test.go:675-739`). It calls `store.VerifyRuntimeRole(ctx, pool, false)` directly at lines 679/706/736; it never calls `Host.Build`, so the startup check at `internal/host/host.go:159` is not behavior-tested. `task rls:test` output confirms the test is absent (27 pass events: `TestTenantRLSIsolation`, `TestBuildRequires…`, `TestFullTenantRLSMatrix` plus 24 table subtests).

**Minimal remediation:** Fix the `-run` expression to the actual test name, add an actual `Host.Build` startup-rejection test for superuser, `BYPASSRLS`, and table-owner runtime DSNs (with separate migration DSN), and test `rolinherit`/membership behavior if required.

### R7 — P2 — CONFIRMED: Worker binaries default to local fixture mode when mode variables are unset

**Location:** `cmd/chase-provider-worker/main.go:28-31`, `cmd/chase-notification-worker/main.go:26-29`, `cmd/chase-inference-worker/main.go:26-29`.

All three default `CHASE_*_MODE` to `"local"`, which uses in-memory fixtures/fake providers. A live deployment missing the mode setting silently starts a fixture backend (only a log line distinguishes it). This weakens the “fixture vs live” separation and can produce false local success if preflight is skipped.

**Minimal remediation:** Default to fail-closed/live in deployed binaries, or require an explicit `local` build/test flag and refuse `local` when running outside a test configuration.

### R8 — P3 — CONFIRMED: Gmail disconnect does not revoke the Google grant

**Location:** `internal/host/auth.go:412-436`. The handler clears encrypted refresh token, marks connection revoked, and audits locally, but never calls Google’s revocation endpoint. The external OAuth grant/refresh token remains valid at Google until separately revoked/expired.

**Minimal remediation:** Immediately before clearing custody, call the supported Google revocation endpoint with the decrypted refresh token (or document an Owner browser revocation step), record the result without logging the token, and add a local HTTP test.

### R9 — P3 — CONFIRMED: `BindApproval` still discards cancellation with `context.Background()`

**Location:** `internal/app/flow.go:41-44`. This was explicitly named in the prior P2-01 finding. The SDK `ApprovalReader` interface has no context, but the queries should use a bounded context (or carry one where the SDK permits) rather than an unbounded background context.

### R10 — P3 — CONFIRMED: Committed evidence is stale versus Plan 6.1

- `plans/evidence/README.md:15,33,44` still reports **57 top-level tests / 100 pass events**; independent current runs are **81 top-level / 133 pass events**.
- `plans/evidence/live-preflight-v2.log` contains **24 MISSING settings** from the pre-Plan-6.1 preflight; current `scripts/live-preflight.sh` with an empty env reports **0 CONFIGURED / 37 MISSING / 0 INVALID** (exit 1), matching `docs/plan6.1-verification.md:20`.
- `docs/remediation-register.md:64` cites `TestServiceTokenReplayIsDurableAndOperationScoped`, which does not exist in the repository; the actual replay tests are `TestAgentRunTokensReplayProtectedAndOperationScoped` and `TestWorkerTokenReplayDurableAcrossRestartAndOperationScoped`.

---

## E. Test quality audit

| Load-bearing test | Boundary exercised | Assessment |
|---|---|---|
| `TestOIDCLoginRequiresProvisionedOwnerAndValidState` | Real HTTP `/auth/google/login` + `/auth/google/callback`, DB state consumption, membership/subject checks; `fakeOIDCVerifier` replaces Google | Good HTTP boundary test; production go-oidc verifier separately covered by `TestGoogleOIDCVerifierPositiveAndNegative`; live Google not run |
| `TestGmailOAuthOwnerBindingAndDisconnect` | Real HTTP `/gmail/connect`, callback, disconnect; fake OIDC identity and token endpoint | Good for wrong email and Owner success; misses empty-`google_sub` wrong-subject case (R2) |
| `TestAgentDraftRejectsFabricatedAndCrossRunEvidenceWithoutInference` | Real HTTP `/internal/agent/draft`; DB-inserted server-issued ref row with fabricated passage; provider worker Box double | Exercises actual HTTP validation and Box re-verification; not just helper |
| `TestProposalUsesServerEvidenceAndRejectsSOWHashMismatch` | Real HTTP `/internal/agent/proposal`, server ref resolution and SOW hash check | Good; uses superuser fixture to insert server row directly |
| `TestWorkerTokenReplayDurableAcrossRestartAndOperationScoped` | Real ProviderServer HTTP endpoints twice; Core `/internal/service-token/consume`; worker server restarted | Good; verifies durable Core table. Notification/Inference endpoints not separately replayed |
| `TestAgentRunTokensReplayProtectedAndOperationScoped` | Real Core HTTP endpoints twice with same run token | Good; first responses may be non-200 due missing run, but second is always 401, proving replay gate |
| `TestBrowserSmokeSignInPermissionAndCaseStates` | Real headless Chrome `--dump-dom`; stub `http.ServeMux` returns 401/403/200 and serves real embedded UI assets | Real browser DOM/HTML escaping check, but **not** real Core/session/OAuth/DB. It is not a full browser E2E test |
| `TestGoldenPathRole2AAgentApprovalGmailSend` | Real Core host + PostgreSQL 18 + River/Flow/TxApproval + local HTTP doubles for Gmail/Box/Pinecone/Stripe/Resend/Inference | Strong local integration; not live provider proof |
| `TestGmailSyncAssociatesCaseAndNonceFetchesNewMessages` | Real `Host.SyncGmail` + real `execa.InvokeCommand` API v3 path against local Gmail fake | Good; does not test HTTP fallback nonce (R3) |
| `TestGmailUnknownOutcome...` / `b1_test.go` | Real Flow/Effect path with local Gmail double; 4xx, malformed 200, missing threadId, reconcile applied, restart | Good local coverage; missing recorder persistence fault injection (R4) and framework-level post-call unknown (R5) |
| `TestFullTenantRLSMatrix` | Real PostgreSQL 18, custom `NOBYPASSRLS` role, 24 tables, cross-tenant select/update/delete/insert/FK | Strong local proof; does not test role inheritance or hosted Neon privileges |
| `TestRuntimeRoleCheckFailsClosedForPrivilegedOrOwnerRuntime` | Calls `store.VerifyRuntimeRole` directly | **Helper-only**; does not start `Host.Build` (R6) and is not run by `task rls:test` |
| `TestConcurrentAddRunEventUsesAtomicSequence` | Real PG concurrent inserts | Good regression for P3-04 |

---

## F. Demo-readiness matrix

| Gate | Status | Evidence / remaining |
|---|---|---|
| Owner browser sign-in | **LOCAL PASS; LIVE BLOCKED** | OIDC verifier and callback tests pass; real Google consent and deployed Core **NOT RUN** |
| Gmail authorization and retrieval | **LOCAL PASS; LIVE BLOCKED** | Gmail callback identity, vault refresh, fake Gmail read/sync pass; R1/R2/R3 remain |
| Case binding and corpus | **PARTIAL; LIVE BLOCKED** | Synthetic tests pass; R1 binding defect; 14-message/5-thread corpus packet exists but Owner delivery **NOT RUN** |
| Evidence verification | **LOCAL PASS; LIVE BLOCKED** | Box/Pinecone adapter contract tests pass; real providers **NOT RUN** |
| Role 2a/Core trust boundary | **LOCAL PASS; LIVE BLOCKED** | Golden path and proposal/evidence tests pass; Fly topology **NOT RUN** |
| Token replay protection | **LOCAL PASS; LIVE BLOCKED** | Durable PG JTI table; worker and Core restart probes pass; live identity **NOT RUN** |
| Neon runtime-role separation | **PARTIAL** | `Host.Build` calls `VerifyRuntimeRole`; test is helper-only and omitted from `rls:test` (R6); live Neon roles **NOT RUN** |
| Box/Pinecone | **LOCAL PASS; LIVE BLOCKED** | Live-adapter contract tests pass; credentials absent |
| Inference Worker | **LOCAL PASS; LIVE BLOCKED** | Strict schema/limits and malformed-output tests pass |
| Approval/effect/reconciliation | **PARTIAL** | 4xx/unknown/reconcile/restart pass; R4/R5; Gmail Option A/B pending |
| Durable recovery | **LOCAL PASS; LIVE NOT RUN** | Periodic sweep registration, due expiry, stuck redrive, failed enqueue, restart pass |
| Browser usability | **CONDITIONALLY READY** | Chrome smoke against stub passes; real Core/OAuth/cookie browser test **NOT RUN** |
| Four mandatory adversarial cases | **LOCAL PASS; LIVE NOT RUN** | Payment claim, missing evidence, changed payload, cross-tenant tests pass locally |
| Gmail Option A/B | **BLOCKED (Owner)** | Default `CHASE_GMAIL_SEND_MODE=disabled`; Option A transport not implemented/verified |
| Final live rehearsal | **NOT RUN** | Requires Owner decisions, credentials, deployment, corpus, providers |

**Blocks demo today:**
1. R1 is a genuine case-context correctness defect that can contaminate the agent with distractor threads.
2. R3 means API retries without a client nonce do not converge as claimed.
3. R4/R5 leave ambiguous-send persistence incomplete in failure paths.
4. Option A live Gmail send is not implemented; `CHASE_GMAIL_SEND_MODE=option-a` enables approval but the Gmail send connection has no OAuth credential binding.

**Owner action required (browser/dashboard or chat only):**
- Choose Gmail Option A or Option B.
- Configure Google OAuth/OIDC and complete Gmail consent for the authorized Owner account.
- Configure Fly/Neon/Box/Pinecone/Stripe test/Resend/model settings through the approved browser/platform interfaces.
- Authorize the controlled 14-message/5-thread Gmail corpus delivery and send it through Gmail’s browser UI; then allow Core to retrieve and verify the real IDs/timestamps.
- Authorize deployment and any external test operations; make the final exact-payload approval in the CHASE UI.

**Coding-agent action still needed before live work:**
- Fix R1–R10 above, update `Taskfile.yml:61`, and regenerate committed evidence/counts.
- Add a real `Host.Build` runtime-role test; consider requiring explicit non-local modes in worker binaries.
- For Option A, implement and prove the bounded Core-owned Gmail transport/credential path.

---

## G. Direct answers

1. **Can the Owner use CHASE from a fresh browser with zero CLI?**  
   **Not yet proven live.** The UI/session/401/403 code and local headless-Chrome smoke work; the real Google OAuth, Fly deployment, and live Core are **BLOCKED/NOT RUN**. Owner setup is documented as browser-only with no CLI commands.

2. **Does real Gmail retrieval and repeated sync work correctly?**  
   **Locally, yes with a Gmail HTTP double; live no.** Case-scoped retrieval and explicit-nonce sync pass, but R1 can mis-bind distractor threads and R3 makes nonce-less retries non-convergent. Live Gmail is **BLOCKED** without Owner OAuth/credentials.

3. **Can the agent draft using only server-verified evidence?**  
   **Yes locally.** `/internal/agent/draft` accepts only server-issued evidence IDs, re-verifies Box hash/version/page/section/passage, and rejects fabricated/cross-run evidence; `SubmitProposal` re-verifies evidence and SOW hash. Live Box proof is **BLOCKED**.

4. **Is production tenant isolation actually enforced?**  
   **Locally yes under a real `NOBYPASSRLS` PostgreSQL 18 role.** The 24-table matrix passes, and `Host.Build` contains the production role check. The actual startup rejection test is missing, and live Neon role/privilege behavior is **NOT RUN**.

5. **Does replay protection survive restarts?**  
   **Yes locally.** Worker replay authority is Core’s durable `chase_token_nonces` table; worker restart is tested, and I additionally verified replay rejection after a Core restart. Live identity remains **BLOCKED**.

6. **Do approval and recovery workflows survive restarts?**  
   **Locally yes for the tested paths:** pending Flow/approval restart, periodic sweep registration, due expiry wakeup, stuck-workflow redrive, failed enqueue, and duplicate resume/no duplicate effect. Live Fly/Neon recovery is **NOT RUN**.

7. **Is the interface suitable for judges and actual freelancers?**  
   **Conditionally.** The one-screen UI uses ordinary business language, has the four states and six blocked messages, and passes real headless Chrome rendering with HTML escaping. It has not been tested against the real Core/OAuth/live data, and the browser smoke uses a stub API.

8. **What concretely prevents the live demonstration from running today?**  
   The live environment does not exist in this workspace: no Owner Google OAuth consent, no Fly/Neon deployment or provider credentials, no delivered provider-backed Gmail corpus, no live provider verification, and no Owner Gmail Option A/B decision. In addition, Option A live send transport is not yet implemented.

---

## H. Review limitations

- No live Google OAuth/OIDC login, Fly deployment, Neon connection/role, Gmail API, Box, Pinecone, Stripe, Resend, or model calls were run; no external credentials were available or requested.
- The headless Chrome smoke test uses a local stub HTTP API, not a deployed CHASE Core.
- The golden path uses local HTTP provider doubles and local Box/Pinecone fixtures; it does not establish live provider behavior.
- Browser-level DOM testing was limited to the repo’s headless Chrome test; no interactive browser session or real OAuth redirect was available.
- The untracked Owner file `plans/roadmap.md` was not modified or removed by this review.
