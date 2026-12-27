## deepseek

# CHASE — Remediation Prompt for Demo Readiness (Post-Review `7d18f19`)

## Mission

Act on `plans/adv_review_prompt6.md` (23 findings verified, 10 new defects, live demo **NOT READY**) and drive CHASE to **demo-ready** by January 1. Do not re-review, do not redesign, do not modify Miniapp Studio or F1.

**Scope authority:** `plans/adv_review_prompt6.md` findings and the prior remediation authority `plans/review_prompt5.md`. Where the review labels a finding `PARTIAL` or `NEW`, treat it as not-closed and fix the root cause.

**Zero-CLI is absolute.** Never request, display, or instruct the Owner to use a CLI, terminal, or paste a secret. Owner actions are browser/dashboard/OAuth only. Taskfile-first governs repeatable operations; read-only inspection and Git are exempt.

**Gmail Option A/B remains Owner-pending** (deadline passed — still unresolved). Keep live Gmail send fail-closed/disabled until the Owner decides. Implement all shared work; do not silently choose A or B.

---

## CATEGORY A — Demo-blocking code fixes (coding agent, fix today)

Fix in this order. Each unblocks the next.

### A1 — NEW-01 (P1): Browser sign-in is broken
**File:** `internal/host/api.go:157-162` (`handleDashboard`), `internal/host/api.go:146-155` (`sessionOwner`), `internal/host/ui/app.js:149-164` (`refresh`).
**Bug:** unauthenticated `/api/dashboard` returns 403; UI only handles 401. Owner opens `/` in a fresh browser and sees a generic error instead of the sign-in link.
**Fix:**
- Return **401** for missing/invalid session; preserve **403** for authenticated-but-non-member / unauthorized-owner.
- Split `session` check from `ownerMembership` check in `sessionOwner` so the correct status is produced.
- UI must render the "Sign in with Google" link on 401 and the permission error on 403.
- Add test: `GET /api/dashboard` without cookie returns 401. Add browser/DOM test if tooling exists, otherwise note Owner browser verification.

### A2 — NEW-02 (P1): Live Gmail retrieval is broken and not case-scoped
**Files:** `internal/host/gmail.go:85-115` (`SyncGmail`), `internal/store/repository.go:202-228` (`InsertGmailMessage`/`ListGmailMessagesForCase`), `internal/host/host.go:242-245` (missing `FetchGmail` wiring), `internal/host/api.go:477-493` (`handleAgentDraft` uses tenant-wide list), `internal/app/service.go:127-133` (dashboard tenant-wide list).
**Bug:** live `SyncGmail` writes empty `ClientID`/`InvoiceID`, so `ListGmailMessagesForCase` returns zero rows after corpus delivery. Draft/dashboard leak tenant-wide messages. `Service.FetchGmail` never wired.
**Fix:**
- Associate fetched messages with trusted case identity (client_id + invoice_id + thread ref) during sync or via a controlled case-binding step (never trust agent-supplied case).
- Persist `client_id`/`invoice_id` in the same trusted transaction that inserts the message.
- Wire a real case-aware reader or `FetchGmail` callback into `AgentContext`.
- Change `handleAgentDraft` and dashboard to use `ListGmailMessagesForCase` — never `ListGmailMessages`.
- Add tests: live-shaped sync → AgentContext returns case messages; distractor/other-client messages excluded; no case-scoped messages → blocked state (`gmail_no_correspondence`), not empty success.

### A3 — NEW-03 (P1): Agent draft endpoint trusts agent-supplied `Verified:true` evidence
**Files:** `internal/host/api.go:452-503` (`handleAgentDraft`), `internal/domain/rules.go:65-103` (`ValidateEvidence`).
**Bug:** draft endpoint validates agent-supplied `EvidenceRefs` via `ValidateEvidence` (checks metadata + `Verified:true` boolean only) and inserts `ev.Passage` into the inference prompt. Fabricated passage with valid metadata passes.
**Fix:**
- Change `AgentDraftInput` to accept **server-issued evidence IDs** (`chase_evidence_refs.id`) only. Ignore caller-supplied `Passage`/`Page`/`Section`/`Verified`/`ContentHash`.
- Core resolves each ID via `GetEvidenceRefs` with tenant/run/document checks, re-verifies source against Box content/page/hash, then builds the inference prompt from resolved passages.
- Any ID not in `chase_evidence_refs` for this tenant/run → typed error.
- Add HTTP-level test: fabricate a passage with valid metadata → `/internal/agent/draft` returns typed error and does not call Inference. Also add SOW hash mismatch test at the proposal boundary.

### A4 — NEW-04 (P2, demo-blocking): Gmail sync is permanently deduped
**File:** `internal/app/app.go:214-231` (`GmailSyncOp` — constant `LogicalKey: "gmail-sync"`), `internal/app/app.go:233-236` (Stripe checkout — same issue).
**Bug:** after the first `/api/gmail/sync`, subsequent calls return cached result and never call `SyncGmail`. After Owner delivers 14 messages, second sync is a no-op.
**Fix:**
- Make sync retry-safe without permanent dedupe: either (a) execution with client-supplied idempotency nonce for one intentional sync, or (b) a governed Job/read that does not cache results.
- Same pattern for Stripe checkout (multiple checkouts/retries allowed).
- Add API-level test: two syncs with new messages between → second retrieves new messages.

### A5 — NEW-08 (P1): No browser-compatible key generation path
**Files:** `docs/owner-setup-checklist.md:35-42,66`, `cmd/chase-agent/main.go:20-38` (requires `CHASE_AGENT_PRIVATE_KEY`), `internal/host/config.go:65-72`, worker mains (`cmd/chase-provider-worker/main.go:20-24` etc. — no worker private-key handling despite checklist entries).
**Bug:** Owner cannot generate Ed25519 keys through Fly dashboard (no generation UI). Checklist asks Owner to supply worker private keys that worker binaries never read. This violates the zero-CLI rule.
**Fix (pick one, document it):**
- **Option 1:** Provide an **agent-run Taskfile target** (`task owner:keys:generate` — runs in coding agent's context, writes keys to platform-appropriate storage or outputs only names and signs via Fly API; **never prints private key values**; uses `fly secrets set` via authenticated agent, not Owner CLI). Document as agent-run, not Owner-run.
- **Option 2:** Remove the requirement that workers hold inbound private keys (they accept Core-issued bearer tokens with replay protection per A6). Remove dead worker private-key checklist entries. Update `docs/owner-setup-checklist.md` to accurately reflect which settings are Core-public-key config only.
- **Either way:** validate key formats in `scripts/live-preflight.sh` (`CONFIGURED`/`MISSING`/`INVALID`); document rotation/revocation as browser/platform actions; ensure no private key is printed anywhere.

### A6 — NEW-07 (P2, security hardening, do before live deploy)
**Files:** `internal/security/service_token.go:216-270` (`CoreTokenVerifier.Verify` — no JTI consumption), `internal/host/api.go:368-377` (run claims), `internal/providers/worker_http.go:78-87` (worker claim verify).
**Bug:** Core-issued tokens (2-min provider, 5-min agent-run) can be replayed. Only agent poll component tokens use the nonce table.
**Fix:**
- Add atomic **JTI consumption** for all Core-issued tokens: a `chase_token_nonces` table (or framework-supported replay guard) checked at verify time; reject same `jti` within `exp`.
- Add replay tests: same valid token twice to `/v1/box/verify`, `/v1/pinecone/query`, `/v1/stripe/checkout`, `/internal/agent/context`, `/draft`, `/proposal` → second call rejected.
- Either implement worker inbound identity (if Option 1 in A5) or document that workers accept Core-issued bearer tokens only and validate A5 Option 2 removes the dead entries.

---

## CATEGORY B — Correctness/safety fixes (coding agent, needed for demo credibility)

### B1 — NEW-05 (P2, Option-A-only impact): UNKNOWN/reconcile misclassifies and cannot resolve
**Files:** `internal/providers/gmail.go:88-156`, `internal/app/flow_tx.go:98-112`, `internal/host/gmail.go:128-155`.
**Bug:** Every non-2xx (including definite 400/401/403/404) is marked `unknown`. Missing `threadId` on 200 passes capability but fails later leaving `pending`. `Reconcile` cannot transition `unknown → applied`. `Reconcile` returns applied without `EffectID`.
**Fix:**
- Call `recordUnknown` **only** when `ClassifyProviderError` returns `OutcomeUnknown`. Definite 4xx → `not_applied` with safe retry policy.
- Capability validates required response fields (`id` AND `threadId`) before returning success.
- `recordGmailResultTx` allows authoritative reconcile to transition `unknown → applied` with complete `EffectID` + receipt + audit; no other transition.
- `Reconcile` populates `EffectID` and thread ID before returning applied.
- Add Flow tests: 4xx (not applied), missing threadId (ambiguous), malformed 200 (unknown), reconcile-applied (transition), reconcile-unknown (stay), restart mid-reconcile.

### B2 — NEW-06 (P2, easy fix): `POST /gmail/disconnect` lacks owner-membership check
**File:** `internal/host/auth.go:408-432`.
**Fix:** Add `ownerMembership` check (same as `handleGmailConnect` at `auth.go:264-273`). Add outsider/revoked-membership negative tests.

### B3 — Acknowledge/defer (documented, not fixed): P1-05 recovery tests only exercise `Sweep.Work` directly
**Action:** Add test coverage for periodic scheduling startup/shutdown, stuck-workflow redrive, failed-enqueue reporting — or explicitly note as `NOT VERIFIED` on the demo gate rather than claiming `LOCAL PASS`. Do not change the wiring (it exists).

---

## CATEGORY C — Zero-CLI/process/documentation fixes (coding agent)

### C1 — NEW-09 (P2): Owner docs still instruct CLI/owner-terminal use
**Files:** `docs/runbook.md:1,24-32`, `docs/owner-setup-checklist.md:9,33,102`, `README.md:46-61`, `scripts/live-preflight.sh:6-13,39-43`, `docs/demo-corpus.md:32`.
**Fix:**
- Rewrite `docs/runbook.md` and `docs/owner-setup-checklist.md` to clearly separate **coding-agent Taskfile operations** from **browser-only Owner actions**. Remove every line that instructs the Owner to run `task live:preflight`, `task test`, or anything else in a terminal.
- `scripts/live-preflight.sh` — change vocabulary to exactly `CONFIGURED` / `MISSING` / `INVALID` (not `present`). Add format validation for keys (e.g., base64-parseable, expected length; never print values).
- Update `README.md` to label Taskfile commands as coding-agent operations.
- Reconcile `docs/demo-corpus.md:32` (stale "future live seed task") with `docs/demo-corpus-delivery.md` (Owner browser delivery). Remove stale wording.
- Add a documentation lint test (optional but recommended) that greps for forbidden Owner-CLI instruction patterns (`owner-terminal`, `Owner runs task`, `run the following command`) and fails.

### C2 — NEW-10 (P2, needs Owner Neon dashboard action): Migration-owner/runtime-role separation
**Files:** `internal/host/host.go:117-188` (single pool), `internal/host/config.go:15-24,52-90` (single DSN).
**Fix (coding agent):**
- Add a **separate migration owner DSN** (`CHASE_MIGRATION_DATABASE_URL`) distinct from runtime `CHASE_DATABASE_URL`. Migrations run with owner role; runtime pool uses `NOBYPASSRLS` app role.
- Startup self-check: verify runtime role is not `BYPASSRLS` and not table owner; fail closed if so.
- Add test: Core refuses to start when runtime URL is a superuser or `BYPASSRLS` role.
- Update `docs/owner-setup-checklist.md` (after C1) to list both DSNs as Owner browser/Neon-dashboard actions — never CLI.
**Owner action:** In Neon dashboard, confirm two roles — migration owner (used for migrations) and runtime `NOBYPASSRLS` app role.

---

## CATEGORY D — Owner-reserved actions (human intervention, browser-only, do not ask for CLI)

The coding agent cannot perform these. Each is a **browser/dashboard/OAuth/decision** interaction. The coding agent should produce a `docs/owner-action-checklist.md` listing these in order, and prompt the Owner in chat when each is needed.

### D1 — Gmail Option A/B decision (deadline passed — required now)
Reply in chat:
- **Option A** — real approved Gmail send via temporary bounded Core-owned transport exception (with written post-demo migration commitment). Requires B1 fix first.
- **Option B** — reduced no-send demo. Live send stays disabled; UI truthfully shows blocked state.

The coding agent will not proceed with live send until this is explicitly stated.

### D2 — Google Cloud Console (browser)
- Create/confirm OAuth client; add approved redirect URIs (`CHASE_OIDC_REDIRECT_URL`, `CHASE_GMAIL_REDIRECT_URL`).
- Enable Gmail API.
- Add Owner Google account as test user while in testing mode.
- Authorize Owner mailbox OAuth consent.

### D3 — Fly dashboard (browser)
- Set the required protected settings via the approved path from A5 (never copy keys via CLI).
- Core: `CHASE_CORE_SIGNING_KEY`, `CHASE_CORE_SIGNING_KID`, `CHASE_CORE_PUBLIC_KEYS`.
- Agent: its own identity key (per A5 decision).
- Workers: only Core public keys + their own approved config.
- Confirm five services: Core Machine, Personal Agent (always-on), Provider Worker, Notification Worker, Inference Worker.

### D4 — Neon dashboard (browser)
- Confirm `CHASE_DATABASE_URL` (runtime role, `NOBYPASSRLS`) and `CHASE_MIGRATION_DATABASE_URL` (owner role) are set with the correct separation (per C2).

### D5 — Box dashboard (browser)
- Authorize the approved app/token; confirm `BOX_TENANT_ROOT_FOLDER_ID` and the four documents (governing SOW, rate card, invoice, delivery acceptance). Confirm exact file IDs.

### D6 — Pinecone dashboard (browser)
- Confirm index host, API key, and that namespaces are server-derived (do not choose namespaces in requests).

### D7 — Stripe test dashboard (browser)
- Create one CHASE SaaS product/price; set test webhook endpoint and `STRIPE_WEBHOOK_SECRET`. Never link to Acme invoice.

### D8 — Resend dashboard (browser)
- Verify sender domain, `RESEND_API_KEY`, `RESEND_WEBHOOK_SECRET`.

### D9 — Model provider dashboard (browser)
- Set `INFERENCE_BASE_URL`, `INFERENCE_API_KEY`, `INFERENCE_MODEL` for the constrained Inference Worker.

### D10 — Corpus delivery (browser, after A2/A4 fixes)
- Review `docs/demo-corpus-delivery.md` (14 messages / 5 threads).
- Authorize delivery in chat.
- Send the 14 messages from the controlled sender accounts via Gmail's normal browser UI in the stated order.
- Confirm delivery complete in chat.
- The coding agent then runs Core Gmail read/sync and verifies real Gmail IDs/threads/timestamps/case-scoping; records `LIVE PASS` only after actual retrieval.

### D11 — Deployment authorization (chat)
- After all code fixes and config, coding agent asks: "May I deploy Core and four workers?"
- Owner replies yes.
- Coding agent runs the provision/deploy Taskfile targets.

### D12 — Final approval (Option A only)
- Owner reviews exact recipient, subject, body, evidence, digest in CHASE dashboard; approves in browser.

---

## Verification plan (after code fixes, before live)

Run in this order. All via Taskfile targets; never raw CLI by Owner.

1. `task deps:verify fmt vet build` — green.
2. `task test`, `task test:race` — hermetic.
3. `task test:db`, `task test:race:db` — disposable PG18.
4. `task security:test` — replay + cross-component + new JTI tests.
5. `task rls:test` — full matrix, including new `CHASE_MIGRATION_DATABASE_URL` separation check.
6. `task acceptance` — golden path + four adversarial + NEW-01/02/03/04/05/06 tests.
7. `task corpus:verify` — local fixtures only.
8. After Owner actions: `task live:preflight` (must report CONFIGURED/MISSING/INVALID — no values), then Owner-authorized live deployment/retrieval/adversarial/browser-rehearsal.

Labels: `LOCAL PASS`, `LIVE PASS`, `BLOCKED`, `NOT RUN`. Never label a local double as live.

---

## Priority order for the coding agent

1. **NEW-01** (browser sign-in) — 30 min, unblocks Owner's first browser action.
2. **NEW-02** (Gmail retrieval case-wiring) — 2–3 hrs, unblocks corpus retrieval.
3. **NEW-03** (draft evidence trust) — 1–2 hrs, core trust claim.
4. **NEW-04** (sync dedupe) — 1 hr, unblocks corpus refresh after delivery.
5. **NEW-08** (key provisioning path) — 2–3 hrs, blocks live deploy under zero-CLI.
6. **NEW-06** (disconnect auth) — 15 min.
7. **NEW-07** (JTI replay) — 2 hrs, before live deploy.
8. **NEW-05** (UNKNOWN/reconcile) — 2 hrs, Option A only (defer if B chosen but implement shared parts).
9. **NEW-09** (docs/zero-CLI cleanup) — 1 hr.
10. **NEW-10** (DB role separation) — 1–2 hrs code + Owner Neon dashboard confirmation.

**Total coding-agent time: ~14–16 hours** before live work.

**Owner actions (browser, ~45 minutes)** interleave between coding-agent steps: D1 decision first, then D2–D9 dashboard configuration in parallel while coding agent fixes A/B, then D10 corpus delivery after A2/A4, then D11 deployment, D12 approval.

---

## What "demo-ready" means

- Owner opens CHASE in a browser, signs in with Google (Owner-bound, membership-checked), connects Gmail, sees case-scoped correspondence, runs the agent, reviews verified evidence with exact passage + Box file/version/page, sees the digest, approves exact payload, and — under Option A — the real Gmail send lands in the receiver inbox with `Authorization: Bearer <token>` and a receipt. Under Option B — the UI honestly shows sending is disabled and never fakes a Completed receipt.
- Tenant B cannot retrieve Tenant A's messages, evidence, invoice, or approval.
- Fabricated evidence is rejected at the draft boundary.
- Replayed tokens are rejected.
- Second `/api/gmail/sync` after new messages actually fetches them.
- Owner sees no CLI, no terminal, no pasted secrets, anywhere.

Anything less is not demo-ready.



## chatgpt

The re-review changes the priority: **CHASE is locally test-green, but it is not browser-demo-ready or live-demo-ready.** The immediate blockers are not general polish. They are the broken Owner sign-in path, Gmail messages not reaching the correct case context, an evidence-verification bypass in drafting, incomplete production database-role separation, and the lack of a safe key-provisioning path. The review also identifies remaining workflow-recovery and send-reconciliation defects.&#x20;

adv_review_prompt6(1).md

adv_review_prompt6(1).md



The prompt below orders work by demo impact, makes the Owner-only decisions explicit, and prevents the coding agent from treating unavailable credentials or human approvals as implementation tasks it can silently assume.

**My recommendation on execution:** have the coding agent start with P0-A through P0-D, then P1-A and P1-B. Those determine whether the Owner can enter the application, whether the agent receives the right real correspondence, whether its evidence can be trusted, and whether tenant isolation and service identity are defensible. The Gmail A/B decision is the one immediate human decision; the rest of the Owner's browser actions should be collected only when the corresponding code paths are ready.