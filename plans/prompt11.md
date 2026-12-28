# Diagnosis and fix plan

## 1. Issue 2 — ranked hypotheses and read-only evidence

### Hypothesis 1 — `OpRunRequest` is permanently deduplicated by a constant logical key (**CONFIRMED root cause; highest priority**)

**Code path**

- `runSpec.LogicalKey` is always `"run:" + invoice_id` (`internal/app/app.go:96-99`), independent of click count or run state.
- `execa.InvokeCommand` fingerprints operation + input (`miniapp-studio/runtime@v0.2.12/execa/execa.go:374-381`).
- Before calling the handler, it looks up `(tenant, operation, logical_key)` in `miniapp_command_results`; when the fingerprint matches it returns the recorded result **without running the handler** (`execa.go:441-462`), then only inserts a row for new keys (`execa.go:499-514`).
- That table is intentionally retained as a tombstone and never deleted by the executor (`runtime@v0.2.12/execa/migrations/000001_command_results.sql:1-16`).
- `RequestRun` — the code that checks for an active run and otherwise inserts a new `chase_agent_runs` row — lives inside the command handler (`internal/app/service.go:224-244`). Therefore once the first Start-review request recorded `run_ceb46372f11bfc6a`, **every later click for the same invoice is served the cached result and `RequestRun` is never called again**.

This exactly matches the reported state: `run_ceb...` failed at 12:15, and no second `chase_agent_runs` row exists. The result is not visible as an error: the HTTP response is `200` with the old `run_id`, then `refresh()` redraws the same blocked state (`internal/host/ui/app.js:166-167,264-269,300-303`).

**Read-only database evidence that confirms or refutes it**

```sql
SELECT tenant_id, operation, logical_key, input_fingerprint, result, created_at
FROM miniapp_command_results
WHERE tenant_id = 'tenant-acme-demo'
  AND operation = 'chase.agent.run.request';

SELECT id, status, error_code, created_at
FROM chase_agent_runs
WHERE tenant_id = 'tenant-acme-demo'
ORDER BY created_at DESC;
```

Expected confirming result: one `miniapp_command_results` row with `logical_key = 'run:inv-acme-001'` whose result JSON contains `run_ceb46372f11bfc6a`, while `chase_agent_runs` has only that one run.

**Why the existing tests missed it**

- The browser regression test only verifies that the blocked DOM contains the text `"Start review"` (`internal/host/browser_test.go:124-134`); it never clicks the button and has no `/api/run-agent` handler (`internal/host/browser_test.go:56-73`).
- `ui_test.go` only checks for the guard string (`internal/host/ui_test.go:37-39`).
- Every backend test sends one `/api/run-agent` request per clean database; none tests a second intentional request after a failed run (`internal/host/golden_test.go:402-405`, `internal/host/remediation_test.go:63-65,264-266`, `internal/host/adversarial_test.go:56-58,344-346`, `internal/host/benchmark_runner_test.go:39-42`).

**Browser-only observation**

In Firefox DevTools → Network, click **Start review** and inspect `POST /api/run-agent`. If the response is `200` and its JSON contains the same old `run_id` (`run_ceb...`) rather than a new ID, Hypothesis 1 is confirmed.

---

### Hypothesis 2 — stale `/static/app.js` in Firefox or mixed old/new Core replicas (**HIGH likelihood contributing factor; must still be fixed**)

**Code evidence**

- HTML is served with `Cache-Control: no-store` (`internal/host/ui.go:17-25`), but CSS and JS handlers set no `Cache-Control`, `ETag`, or `Last-Modified` (`internal/host/ui.go:28-38`).
- The HTML references an unversioned `/static/app.js` URL (`internal/host/ui/index.html:21`).
- Therefore Firefox can keep an older `app.js` from its cache across a deploy; the old blocked-state script had no retry button at all. A second Core machine still serving the previous image during rollout would compound this, though if both machines in Fly show the same `deployment-...` image this part is refuted.

**Browser-only observation**

- In Firefox DevTools → Network, reload with cache disabled and inspect `/static/app.js` response headers: today they will lack `Cache-Control`.
- In DevTools → Sources open `app.js` and search for `reason !== 'paused' && reason !== 'gmail_outcome_unknown'`. If absent, the browser is running the old UI.
- Also verify the Owner actually sees **Start review** beneath **Needs attention**; if not, fix the cache headers before expecting any POST.

---

### Hypothesis 3 — CSRF/session failure across two replicas or a redeploy (**LOW; mostly refuted by design**)

**Code evidence**

- Sessions are stored in PostgreSQL, keyed by SHA-256 of the bearer token (`internal/store/session_store.go:40-95`; `chase_sessions` table in `internal/store/migrations/000001_chase_core.up.sql:246-255`).
- The CSRF token is stored inside the same DB-backed session values (`internal/host/auth.go:226-235`).
- `checkCSRF` compares the request header with the session's stored CSRF value (`internal/host/api.go:149-157`) and compares `Origin` against the configured public origin derived from the OAuth redirect URLs (`internal/host/api.go:115-128,158-172`).
- The cookie is `Secure`, `HttpOnly`, and `SameSite=Strict` (`miniapp-studio/t1@v0.2.12/webauth/webauth.go:164-177`).

Because sessions and CSRF values live in Neon rather than process memory, a Core redeploy or request landing on either replica should **not** invalidate them. This becomes a real possibility only if the session expired/was revoked, the cookie is missing, or the public-origin derivation is wrong.

**Read-only evidence**

```sql
SELECT principal, expires_at, created_at
FROM chase_sessions
WHERE principal = 'ask@pithomlabs.com'
ORDER BY created_at DESC;
```

Browser-only: DevTools → Network should show `POST /api/run-agent` with status `401`/`403` and a JSON error; DevTools → Application → Cookies should show `t1sess` with `Secure`, `HttpOnly`, `SameSite=Strict`, path `/`. A `403` `CSRF/origin validation failed` would appear only as an error div appended at the bottom of the page (`internal/host/ui/app.js:274`), which is easy to miss.

---

### Hypothesis 4 — dashboard state is not what the UI expects, or `RequestRun` fails before `CreateAgentRun` (**LOW; largely refuted unless Network shows it**)

**Code evidence**

- A failed latest run with an error code becomes `ui_state=blocked` with that reason (`internal/app/service.go:183-188`).
- The blocked UI renders Start review for every reason except `paused` and `gmail_outcome_unknown` (`internal/host/ui/app.js:264-269`).
- `RequestRun` refuses paused cases and otherwise creates a run unless the latest run is queued/claimed/running (`internal/app/service.go:224-244`).
- Given the reported DB state (invoice unpaid/disputed, Gmail connected, `run_ceb...` failed with `box_unverifiable`), the dashboard derivation should produce a visible button when new JS is loaded. A failure inside `RequestRun` would be visible as a non-200 POST and a bottom-of-page error.

**Read-only evidence**

```sql
SELECT id, payment_state, collection_state, pause_reason, revision
FROM chase_invoices
WHERE tenant_id = 'tenant-acme-demo' AND id = 'inv-acme-001';
```

Browser-only: DevTools → Network → `/api/dashboard` response should be `ui_state: "blocked"`, `blocked_reason: "box_unverifiable"`, and a non-empty `csrf_token` (`internal/host/api.go:205-224`). If `POST /api/run-agent` returns `500` or a bottom-of-page error says the case is paused, this hypothesis is confirmed.

---

## 2. Root-cause fix plan for Issue 2

### 2.1 Fresh per-click idempotency identity for Start review

Mirror the existing explicit-nonce pattern used for Gmail sync and Stripe checkout (`internal/host/api.go:312-322,356-377`; `internal/app/app.go:216-224,255-264`):

1. Add a required `RequestID string` field to `app.RunRequestInput` (`internal/app/types.go:47-54`).
2. Change `runSpec.LogicalKey` from `"run:" + in.InvoiceID` to:
   ```go
   "run:" + strings.TrimSpace(in.InvoiceID) + ":" + strings.TrimSpace(in.RequestID)
   ```
   (`internal/app/app.go:96-99`).
3. Validate missing/blank `request_id` in `handleRunAgent` **before** calling `execa.InvokeCommand`, returning `400` without invoking the command (`internal/host/api.go:227-248`), and repeat the check in the command handler as defense in depth.
4. In the UI, both Start review handlers generate a fresh `newRequestID()` per click (`internal/host/ui/app.js:37-40,166-167,264-269`) and send `{invoice_id: d.invoice.id, request_id: newRequestID()}`.
5. Leave `RequestRun`'s existing active-run check (`internal/app/service.go:232-235`) intact so two fresh clicks while a run is queued/claimed/running still converge on the active run without duplicating it. A fresh click after a failed run now reaches the handler and creates a new run.
6. Do **not** delete the legacy `miniapp_command_results` row for `run:inv-acme-001`; it is a tombstone. New requests use new keys and are unaffected.

No database migration is required. The active-run reuse check prevents duplicate runs if a second click arrives while the first run is active; the per-request nonce prevents replay of the old terminal command result.

### 2.2 Eliminate stale static assets

- Add `Cache-Control: no-store` (or `no-cache` with a content hash ETag) to `handleCSS` and `handleJS` in `internal/host/ui.go:28-38`, matching `handleUI` (`ui.go:24`). Simplest safe fix: `no-store` on both, since assets are embedded and tiny.
- Optionally version the asset URL in `internal/host/ui/index.html:21` using an embedded content hash; with `no-store`, stale script reuse is eliminated even without versioning.
- Also make the error from `showError` visibly placed near the action/card rather than only appended to the bottom (`internal/host/ui/app.js:274`); this is a usability improvement, not the root cause.

### 2.3 Tests

**Backend HTTP test (PostgreSQL 18 harness, e.g. `internal/host/plan6_test.go` or a new `run_retry_test.go` using `newGoldenWorld`):**

- `POST /api/run-agent` with `{invoice_id}` and no `request_id` → `400`, zero new `chase_agent_runs` rows.
- Same `request_id` submitted twice → one run row and one `miniapp_command_results` row (`logical_key = run:inv-acme-001:<id>`).
- Simulate a failed latest run (`box_unverifiable`) then POST with a **fresh** `request_id` → `200`, new distinct `run_id`, `chase_agent_runs` count increases, old cached result does not block it.
- Paused invoice still refuses; UI still hides Start review for paused and `gmail_outcome_unknown` (`internal/host/browser_test.go:136-153`).

**Browser/UI tests:**

- `internal/host/ui_test.go`: assert `app.js` contains `request_id` in both Start-review handlers and that `Cache-Control: no-store` is set on `/static/app.js` and `/static/app.css` in `TestUIHasStrictCSPAndStaticAssets` (`ui_test.go:47-60`).
- `internal/host/browser_test.go`: keep the existing blocked/paused/outcome-unknown DOM assertions (`browser_test.go:117-153`); extend the existing Playwright dry-run harness (`internal/host/browser_dryrun_test.go` / `scripts/browser-dryrun.cjs`) with a blocked-state scenario where Chrome clicks Start review, asserts a new run row is created, and asserts a second click sends a different `request_id`. This exercises the actual click → POST → new run path that the DOM-dump test cannot.

### 2.4 Live rollout

- Core code change requires a **fresh plan digest and Owner-signed approval** (`cmd/chase-provision/main.go:159-177`; the round-3 digest's operations are consumed).
- Because existing `deploy` checks that `migrations-ready` and `secrets-staged` markers match the current plan digest (`cmd/chase-provision/main.go:189-218,578-583`), the fresh approved sequence must rerun the idempotent `migrate` and `secrets` operations under the new digest before `deploy`.
- Owner browser-only verification after rollout: reload the page, click **Start review**, confirm a new run starts and a new `chase_agent_runs` row exists; no email is sent by this step.

---

## 3. Issue 1 — diagnosability root cause and fix proposal

### 3.1 Why the exact error is unrecoverable today

1. **Every Box failure is collapsed into `false, nil`.** `verifyCandidateForRun` treats all of these identically:
   - missing tenant root, unregistered/unverified document, or candidate/doc hash mismatch → `false, nil` (`internal/app/service.go:384-394`);
   - missing page/section/text → `false, nil` (`service.go:395-397`);
   - **any `s.Providers.BoxVerify` error or response mismatch** → `false, nil` (`service.go:398-405`);
   - passage extraction mismatch → `false, nil` (`service.go:406-408`).

   Only a database failure inserting an evidence ref returns a non-nil error (`service.go:422-424`).

2. **`SearchEvidence` returns a bare sentinel.** When no candidate verifies, it records a generic event and returns `ErrEvidenceUnverifiable` with no cause (`internal/app/service.go:369-371`). On a Pinecone query failure it wraps the raw provider error into `ErrNoEvidenceCandidate` (`service.go:344-346`), and it writes raw `err.Error()` to an event at `service.go:345` — that event is later rolled back, but if persisted it would risk leaking provider response content.

3. **The transaction rollback erases all verification progress events.** The handler runs `SearchEvidence` inside `store.InTenantTx` (`internal/host/api.go:559-562`); `InTenantTx` delegates to `pgutil.InTenantTx`, which rolls back on any callback error (`internal/host/api.go:562`; `miniapp-studio@v0.2.12/pgutil/tx.go:21-39`). Thus the events written inside `SearchEvidence` — `evidence.searching running` (`service.go:335,352`), candidate count, `evidence.verifying running` (`service.go:355`), and `box blocked` (`service.go:370`) — are all discarded. Only the later generic event survives.

4. **The handler persists only the generic user message.** `handleAgentEvidenceSearch` maps any `ErrEvidenceUnverifiable` to `BlockedBoxUnverifiable` without detail (`internal/host/api.go:564-568`), and `persistRunFailure` writes only `domain.BlockedMessage(code)` (`api.go:576-582`), which is the fixed string `"Box document unverifiable — source/version cross-check failed."` (`internal/domain/models.go:78-79`). That is the persisted event detail you observed.

5. **Failure persistence can itself be lost.** `persistRunFailure` uses the incoming `r.Context()` (`internal/host/api.go:567-568`), and `_ =` discards its error (`api.go:577`). If the agent's HTTP client hits its 45s timeout (`internal/agent/client.go:40-41`), the request context cancels, the failure write can fail, and the run can remain claimed/running instead of failing closed visibly.

6. **Raw provider errors are unsafe to log as-is.** `ProviderHTTPError.Error()` includes a truncated provider response body (`internal/providers/types.go:173-181`; `worker_client.go:50-55`), and provider worker handlers return `err.Error()` in HTTP bodies (`internal/providers/worker_http.go:152-155,239-242`). Any diagnosability fix must classify errors rather than persist/log raw strings.

### 3.2 Plausible transient modes for the 12:15 failure

All of these currently produce the same `box_unverifiable` outcome and are therefore indistinguishable today:

| Mode | Evidence in code | Detectable vs indistinguishable today |
|---|---|---|
| Provider Sprite cold start / auto-idle latency | Only the Agent Sprite is created with `--no-auto-idle`; provider/notification/inference pass `alwaysOn=false` (`cmd/chase-provision/main.go:439-448`; `internal/provisioning/provisioning.go:127-128`). Provider worker can be asleep after idle. | Indistinguishable: Core client timeout or worker error becomes `false, nil` at `service.go:402-404`. |
| Core→worker timeout or worker HTTP write timeout | Core provider client timeout is 15s (`internal/host/host.go:339-340`); provider worker server `WriteTimeout` is also 15s (`cmd/chase-provider-worker/main.go:73-76`); agent client request timeout 45s (`internal/agent/client.go:40-41`); Core HTTP server write timeout 60s (`internal/host/host.go:514-516`). | Indistinguishable when returned as `berr`. Worker timeout may return EOF/context error to Core. |
| Worker replay check latency/failure | Worker calls Core `/internal/service-token/consume` with a 10s HTTP client timeout (`internal/providers/token_replay.go:25-64`; called from `internal/providers/worker_http.go:78-96`). | Indistinguishable; worker returns 401/error → Core `ProviderHTTPError`/error → discarded. |
| Box gateway metadata/content slowness or upstream 429/5xx | Each Box metadata/content request uses a 20s HTTP client (`internal/providers/live_backends.go:22,104-124,155-204`). `Verify` sequentially fetches metadata, walks ancestry folder-by-folder up to 32 levels, downloads content, then extracts PDF pages (`live_backends.go:127-153,172-204`). | Indistinguishable; any upstream 4xx/5xx becomes `ProviderHTTPError` (`live_backends.go:118-120,195-197`) discarded at `service.go:402-404`. |
| Box metadata/ancestry/content mismatch or PDF extraction failure | Worker returns errors like file outside root/incomplete metadata/extraction failed (`live_backends.go:175-203`). Deterministic, not transient. | Indistinguishable; all collapse to `false, nil`. |
| Stored document/candidate hash or passage mismatch | Checks at `service.go:387-397,402-408`. Deterministic verification failure. | Indistinguishable from transient provider failure; must remain fail-closed. |
| Pinecone query transport/HTTP error | `service.go:341-347` wraps raw error into `ErrNoEvidenceCandidate`; handler labels it `pinecone_no_candidate` (`api.go:564-566`), same as an empty result (`service.go:348-351`). Raw error event is rolled back. | Distinguishable from `box_unverifiable` at top level, but indistinguishable from genuinely zero candidates; raw details lost and raw error returned to agent. |

### 3.3 Diagnosability fix design

**A. Typed, safe verification outcomes (Core)**

Introduce a safe classification type, e.g. in `internal/app` (or `internal/domain`):

```go
type EvidenceCheckFailure struct {
    Stage  string // "pinecone_query", "box_fetch", "box_validation", "passage_validation"
    Code   string // safe enum, e.g. "timeout", "transport_error", "upstream_http_5xx",
                  // "upstream_http_4xx", "document_not_registered", "version_mismatch",
                  // "hash_mismatch", "outside_root", "extraction_failed", "passage_mismatch"
    Candidate int // 1-based index; no URLs, headers, bodies, or secrets
}
```

- Change `verifyCandidateForRun` (`internal/app/service.go:383-425`) to return a safe failure reason instead of `bool false` collapsing provider errors and validation failures together. Keep the invariant: **any failure means that candidate is rejected**; never insert an unverified evidence ref (`service.go:409-425`).
- Change `SearchEvidence` (`service.go:312-377`) to return a typed error implementing `errors.Is(err, ErrEvidenceUnverifiable)` and carrying a summary of safe `EvidenceCheckFailure` codes (ordered candidate failures). For Pinecone errors return a distinct typed error instead of `ErrNoEvidenceCandidate` with raw `%v`; do not write `err.Error()` into events (`service.go:345`).
- Add a small classification helper over provider errors:
  - `context.DeadlineExceeded`/`net.Error.Timeout()`/`os.IsTimeout` → `timeout`;
  - `net.Error`/`io.ErrUnexpectedEOF` → `transport_error`;
  - `*providers.ProviderHTTPError` → `upstream_http_5xx`/`upstream_http_4xx` based on status, with no body;
  - `*providers.ProviderAuthError` → `provider_auth` (safe).
  - Add typed sentinels in `internal/providers` for Box validation classes (root missing, metadata mismatch, outside root, extraction failure) rather than relying on string matching, and return them from `live_backends.go:155-204`.
- Do not include provider URLs, headers, response bodies, tokens, tenant IDs, or document content in the diagnostic record. A candidate ordinal + stage + enum code is enough to operate.

**B. Preserve safe diagnostics across the rollback boundary**

- In `handleAgentEvidenceSearch` (`internal/host/api.go:547-574`), after the `InTenantTx` rollback, extract the safe classification from the typed error and persist the failure **outside** the rolled-back transaction.
- Extend `persistRunFailure` (`api.go:576-582`) to accept a separate safe detail string, use a detached bounded context (e.g. `context.WithoutCancel` + 5s timeout), check/log its error safely, and write:
  - `fail` with the public reason code (`box_unverifiable` or new provider-unavailable code),
  - event with `step=evidence.verifying` for Box failures (currently it incorrectly reports `evidence.searching` at `api.go:568`),
  - event detail containing only the safe diagnostic, e.g. `verification failed: provider_timeout (candidate 1/4)`, not the raw provider error.
- Same classification/persistence fix for `SubmitProposal`'s Box verification path (`internal/app/service.go:602-608`) where `berr` is also discarded today.
- Add structured server log line in Core with safe fields (`run_id`, stage, code, attempt count, HTTP status class) — never raw `err.Error()` for provider errors. This gives operators `fly logs` visibility without secrets or provider internals.

**C. Distinct blocked reason vs generic mismatch**

Recommendation: yes, distinguish transient/external check failures from deterministic content mismatch in the run error code, while keeping the same fail-closed behavior and generic UI language:

- Existing `box_unverifiable` remains for deterministic verification failure: document missing/unverified, version/hash mismatch, tenant-root escape, passage/page/section mismatch.
- Add a new blocked reason (e.g. `evidence_check_unavailable`) for provider transport timeout/unreachable/5xx or worker replay failure **after bounded retries**; message e.g. `Supporting document check could not complete — try again.` This is business-friendly, does not leak provider internals, and keeps Start review available (only `paused` and `gmail_outcome_unknown` must hide it: `ui/app.js:264-269`).
- Keep `pinecone_no_candidate` for a successful query returning zero candidates; map Pinecone provider failures to `evidence_check_unavailable`.
- Add the new code/message to `domain.BlockedMessage` (`internal/domain/models.go:73-99`) and `blockedFallbacks` (`internal/host/ui/app.js:4-15`); update `adversarial_test.go` blocked-reason mapping and UI tests (`ui_test.go:16-27`) accordingly.
- Even if you choose not to add a new user-facing code, the safe diagnostic codes must still be persisted in run events/logs; but the new code makes the UI truthful that a transient check failed rather than falsely asserting source/version mismatch.

### 3.4 Timeouts and retries — justified changes + idempotency analysis

**Timeouts: yes, align them; current chain is internally inconsistent.**

- Core→provider client timeout is 15s (`host.go:340`) and worker `WriteTimeout` is 15s (`cmd/chase-provider-worker/main.go:74`), while the worker's replay check alone can consume up to 10s (`token_replay.go:32`) and Box verification makes **multiple sequential** 20s-timeout calls (`live_backends.go:22,127-204`). A normal successful direct Box verification measured 2.3–2.7s, but any cold start, gateway stall, or slow folder traversal can race both 15s deadlines.
- Recommended layering:
  1. **Eliminate provider Sprite cold-start**: make `chase-provider-worker` always-on (`--no-auto-idle`) in provisioning/deploy. Currently only the agent gets `alwaysOn=true` (`cmd/chase-provision/main.go:445`; `cmd/chase-provision/deploy.go:20-24`; `provisioning.go:127-128`). Existing Sprite would need an idempotent config update at deploy; this is a live provisioning change requiring a **fresh approval digest**.
  2. **Nested budgets below agent's 45s request timeout** (`agent/client.go:40-41`): e.g. Core provider request budget 25–30s, provider worker `WriteTimeout` slightly above it (e.g. 30–35s), and per-Box-call timeout reduced from 20s to roughly 8–10s so one stalled gateway call cannot consume the entire evidence-search budget. Keep the total search budget ≤ ~40s so the agent still receives the terminal failure and Core can persist it.
  3. Use explicit per-operation `context.WithTimeout` around a single Box candidate verification so retries/timeouts are bounded as a unit; do not let four candidates multiply an unbounded 20s timeout into 80s.

**Retries: yes for read-only evidence calls only, bounded, with fresh tokens.**

- `BoxVerify` is read-only (metadata/ancestry/content GETs, `live_backends.go:104-204`). `PineconeQuery` is a read-only search POST (`live_backends.go:384-405`). Retrying these with backoff is safe: they have no external business effect and produce no durable side effects.
- Retries **must not** reuse the Core service token: each provider call mints a new token in `ProviderClient.doJSON` via `tokenFor` (`worker_client.go:31-33,39-46`), and the worker durably consumes the token JTI via `/internal/service-token/consume` (`worker_http.go:78-96`; replay implemented in `internal/providers/token_replay.go:25-64`). Retry at the `ProviderClient` read-only method (or app verification wrapper) so `doJSON` signs a fresh token per attempt; reusing the same token would trip replay protection.
- Retry policy: at most 2 total attempts for transient timeout / transport reset / HTTP 502/503/504 (and 429 only if bounded) with short jittered backoff; never retry deterministic 400/401/403/404, validation mismatches, passage/hash failures, or malformed success. On exhaustion return `evidence_check_unavailable` with attempt count.
- **Do not** add blind retries to non-read-only paths: `StripeCheckout` creates a checkout session (`live_backends.go:484-515`), Resend sends email (`live_backends.go:558-585`), and Gmail send is Flow/Effect controlled (`internal/providers/gmail.go`; approval Flow wiring in `internal/host/host.go:370-405`). Those need provider idempotency/effect semantics and must remain outside this retry helper.
- `SubmitProposal` also calls `BoxVerify` (`internal/app/service.go:602-608`), which is read-only; it may use the same read-only bounded retry without bypassing proposal validation or creating effects.
- Even with retries, fail-closed semantics unchanged: only `box.Verified` with matching file/version/SHA and passage/page/section passes (`service.go:402-408,409-425`); zero verified candidates still returns `ErrEvidenceUnverifiable` / provider-unavailable and never creates a proposal.

---

## 4. Verification steps, Owner actions, and approval impact

### Issue 2 verification

**Local / coding-agent:**

1. Unit/HTTP test: missing `request_id` → `400`; same nonce twice → one run/one command-result row; failed latest run + fresh nonce → second `chase_agent_runs` row and new run ID; paused still refused and UI hides button; `gmail_outcome_unknown` still hides button.
2. `ui_test.go`: assert static JS/CSS `Cache-Control: no-store` and `request_id` in both Start-review handlers.
3. Existing Playwright/real-Core browser dry run (`internal/host/browser_dryrun_test.go`, `scripts/browser-dryrun.cjs`) with a blocked state: click Start review, verify a new run row and distinct `request_id`; run full local gates (`task test`, `task test:race`, `task test:race:db`, `task security:test`, `task rls:test`, `task config:test`, `task corpus:verify`, `task admission:check`).

**Live:**

- Fresh `owner:live:plan` → Owner browser approval at localhost approval page → rerun authorized `migrate`, `secrets`, `deploy` under new digest (marker digest binding in `cmd/chase-provision/main.go:201-218,578-583`). No email is sent by this.
- Owner browser-only verification: reload **https://chase-core.fly.dev**; confirm **Start review** appears under **Needs attention**; click once; in DevTools Network observe `POST /api/run-agent` returning a **new** `run_id`; confirm UI transitions into running/progress rather than staying idle. If still stale UI, check `app.js` response has `Cache-Control: no-store` and hard-reload once with cache disabled.

### Issue 1 verification

**Local / coding-agent:**

1. Add tests with a fake provider returning timeout, transport error, HTTP 502 with a sentinel body, and deterministic Box/hash/passage mismatches:
   - run ends `failed` with correct blocked reason;
   - deterministic mismatch maps to `box_unverifiable` and provider is called once (no retry);
   - transient failure after bounded retry maps to `evidence_check_unavailable`;
   - persisted run event contains safe code/attempt count and **never** the sentinel body/URL/token;
   - `SearchEvidence` failure event persists after rollback even when request context is near cancellation;
   - retry succeeds on second attempt and proves two fresh Core tokens were minted (replay checker accepts both distinct JTIs; reusing one would fail).
2. Test Pinecone provider failure vs zero candidates distinction and ensure response to agent contains no raw provider body.
3. Re-run existing success-path golden/browser flows and full local gate suites.

**Live:**

- New Core/provider-worker deploy requires a **fresh plan digest + Owner-signed approval**; if provider worker always-on/timeout config changes, include those provisioning/deploy operations. Old round-3 digest operations are consumed.
- Owner browser-only verification: after deploy, click **Start review**; if provider check succeeds, the run proceeds to the approval view; if a transient failure still occurs after retries, the UI shows a distinct, truthful “check could not complete — try again” state (or at minimum the run event/operator log records the safe cause), with no unverified evidence accepted and no email sent.

### Approval-gate summary

- **Issue 2 code + UI deploy** → fresh Owner-signed plan digest required; no email send; Owner action is browser reload + Start review.
- **Issue 1 code deploy (and optional provider Sprite always-on/timeout config changes)** → fresh Owner-signed plan digest required; rerun idempotent migration/secrets under new digest before deploy; Owner action is browser Start review. Final customer-facing Gmail send still requires the separate exact-payload Owner approval in CHASE UI.
