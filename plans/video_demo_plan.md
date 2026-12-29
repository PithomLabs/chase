# Video Demo Plan (REVISED) — Recurring cycle, sender-bound Resend send, live capture

Status: PLAN ONLY. Revised in full per `plans/video_demo_plan_review.md`
(V1/V2 approved; V3 restructured) and Owner decisions this session:
**(1) D8 is explicitly superseded** for customer sends via the
Notification Worker route; **(2) reconcile-first** for the Step 0
unknown send. No implementation until Owner approval of this revision.
OpenRouter remains deferred.

## Goal

Record the live golden path for Hackmas judges — Start review →
correspondence + Box verification → draft → exact-payload approval →
Approve & Send → Email receipt — with the send delivered by Resend
through the Notification Worker under a sender-bound approval, and
with Step 0's unresolved send reconciled before any new cycle is used
for recording.

## Success Criteria

- V1 recurring cycles: after an applied send, a newer run supersedes
  `completed` in derivation and UI; unknown-outcome actions still
  block with no retry path.
- Approval digest binds recipient, subject, body **and** sender
  identity + provider + delivery mode (both modes); any
  sender/mode configuration change after approval rejects the send.
- Customer send executes only in the Notification Worker via a narrow
  authenticated operation (digest + configured-From checks, no
  business logic, no Resend credential outside that worker's gateway).
- Resend outcomes preserve CHASE discipline: applied only on provider
 2xx with IDs; idempotency 409s and 5xx/transport → UNKNOWN (never
  proof of non-send); other 4xx → not-applied. Threading headers are
  preserved; Resend email ID and generated Message-ID are persisted.
- Step 0's unknown send is resolved by running code (sweep finalize /
  reconcile search), corroborated by the Owner's inbox check — or it
  stays UNKNOWN and recording does not proceed on this invoice.
- Full gates (PG18, race, gitleaks); architect re-inspection of the
  combined RC; one digest (incl. migration) before recording.

## Verified Current State (additions from review research)

- **D8 (locked, plans/plan2.1.md):** "Resend sends emails on behalf of
  CHASE. Gmail sends emails on behalf of the freelancer." Customer
  payment conversations = customer's connected Gmail; Resend =
  notifications only, exclusively in the Notification Worker with a
  domain-scoped sending key (prompt3.md). The prior V3 violated this.
- **Approval payload today** (`domain.ApprovalPayload`): tenant,
  owner, action, recipient, subject, body, invoice id/number/
  revision — no sender, provider, or mode. Digest is re-derived at
  dashboard, BindApproval, and applyApprovalTx from current config,
  so sender/mode binding plugs into existing re-verification.
- **Notification Worker** is already a synchronous HTTP service
  (`NotificationServer`, Core-token + replay auth, `POST
  /v1/resend/approval-needed`, gateway-attached Resend, no API key in
  env). The customer-send op follows this exact pattern.
- **Step 0 send outcome (live DB):** Gmail POST returned complete 2xx
  (`provider reported applied` attempt recorded 11:11+08 with
  provider/thread IDs) → Flow receipt never landed (workflow still
  `running`, attempts climbing past 22 at ~1/min, stuck at the Effect
  step with no step record)
  → at 11:24+08 the recovery sweep promoted the action
  pending→**unknown** and its upsert **overwrote the attempt's
  provider IDs with empty values**. The action row retains
  `effect_id`, so `capability.Reconcile` search by
  `rfc822msgid:chase-<effect_id>@chase.local` can still recover the
  provider IDs. Dashboard now derives blocked
  `gmail_outcome_unknown`. Root cause of the lost receipt is not yet
  isolated (suspects: effect-receipt persistence failure after a
  successful Call; pre-Call admission failure on redelivery turns —
  turns touch neither attempt nor logs).
- **Threading inputs today:** `GmailSendCapability` supports
  In-Reply-To/References/threadId, but the flow never populates them
  (sends are unthreaded), and ingest does not store inbound RFC
  Message-IDs (`chase_gmail_messages` has Gmail IDs only).
- **Sender identity sources:** Gmail mode = connected mailbox
  (`GmailConnection.MailboxEmail`); Resend mode = `RESEND_FROM`
  (pithomlabs.com domain, configured). UI completed branch still
  labels the receipt "Gmail receipt".

## Key Decisions

1. **V1 recurring-cycle derivation** (approved, unchanged): newer run
   supersedes Applied→completed; unknown-outcome precedence preserved.
2. **D8 supersession (Owner-decided):** customer sends may use Resend
   when mode=`resend`; recorded in `docs/decisions.md` (new) with
   scope/rationale. Gmail mailbox mode remains available and equally
   sender-bound. Resend remains notifications-only outside this mode.
3. **Route = Notification Worker narrow op** (reviewer-prescribed):
   `POST /v1/resend/customer-send`, existing Core-token+replay auth,
   operation `customer.send`. Worker recomputes the approval digest
   over the full payload, requires `payload.From` == its configured
   `RESEND_FROM` and `provider == "resend"`, then sends. No business
   decisions, no credentials in Core/Provider/Role 2a; the gateway
   credential posture is unchanged (sending_access domain-scoped key
   stays platform-side). Core-direct (prior V3-A) and Provider Worker
   (prior V3-B) routes are rejected.
4. **Sender-bound approval (both modes):** `ApprovalPayload` gains
   `From`, `Provider`, `Mode`; one derivation helper
   (`DeliveryBinding`) feeds creation, dashboard, BindApproval, and
   applyApprovalTx, so post-approval config drift mismatches the
   digest and rejects. Approval card shows From + provider/mode
   lines. `CHASE_GMAIL_SEND_MODE=resend` becomes a third
   send-enabled mode beside `option-a`/`local`.
5. **Outcome semantics:** worker returns typed outcome
   (applied/unknown/not_applied). Resend 409 (idempotent-concurrent
   or key-reuse-different-payload), 5xx, and transport failures →
   unknown; other 4xx → not-applied; 2xx with email ID → applied.
   Core transport maps outcomes to capability sentinels
   (`ErrProviderOutcomeUnknown` / `ErrProviderNotApplied` →
   `ClassifyProviderError`) so existing UNKNOWN/not-applied recorders
   remain authoritative. Idempotency-Key derives deterministically
   from (ActionID, PayloadDigest): retries of the same approved send
   reuse key+payload; distinct cycles differ (reviewer's V1 test).
6. **Threading:** migration adds `chase_gmail_messages.rfc822_message_id`
   (nullable); ingest parses Gmail metadata headers (re-sync backfills
   existing rows via upsert). Flow populates In-Reply-To/References
   from the latest case message (+ Gmail threadId in Gmail mode).
   Worker passes headers to Resend and best-effort retrieves the
   generated Message-ID; `flow_tx` applied-check becomes mode-aware
   (Resend: email ID + effect required, Message-ID persisted in the
   thread slot when retrieved, empty allowed with diagnostic).
7. **Reconciliation hardening:** sweep preserves provider IDs on
   promotion; provider_applied attempts finalize to **applied** via
   the shared receipt transaction instead of promoting to unknown;
   id-less unknowns with an effect_id are reconcile-searched by
   Message-ID each sweep (read-only) until found (finalize applied
   with `Reconciled=true`, already supported by `flow_tx`) or forever
   unknown. Capability Call outcomes get safe structured logging.
   Receipt-loss root-cause hunt (fault-injection test reproducing
   recorder-succeeded/receipt-lost) is an implementation task;
   recovery correctness must not depend on its outcome.
8. **Provider-neutral receipt:** completed UI label "Email receipt"
   (actual provider reference shown); Playwright asserts that text.

## Work Plan

### Commit V1 — recurring-cycle derivation + completed-state Start review

As previously approved, plus the reviewer's identity test belongs to
the send layer (V3b): distinct approved cycles → distinct
ActionID/idempotency identities; same-send retries → identical
identity and payload.

### Commit V3a — sender-bound approval payload (both modes)

- `domain.ApprovalPayload` gains `From/Provider/Mode`;
  `ApprovalPayloadFor` takes a `DeliveryBinding{From, Provider,
  Mode}`; app derives it in one place from config + Gmail connection
  (`option-a` → gmail/MailboxEmail; `resend` → resend/RESEND_FROM;
  `local` → local/sentinel). All four callers updated (creation,
  dashboard, BindApproval, applyApprovalTx).
- `ApprovalView` + dashboard approval DTO gain from/provider/mode;
  UI approval card adds "From: … · via …" line; completed branch
  label → "Email receipt" (Decision 8).
- `docs/decisions.md` created: D8 supersession entry (scope: customer
  sends in `resend` mode via Notification Worker; Gmail mode retained;
  notifications unchanged).
- Tests: digest changes when From/provider/mode changes; dashboard
  blocks `approval_payload_changed` after config drift; apply path
  rejects drifted binding; golden-path digest expectations updated.

### Commit V3b — Notification Worker customer-send operation + Core transport

- `providers`: `ResendOps` gains generic customer send
  (`SendCustomerEmail`: from/to/subject/text/headers/idempotency-key
  → {email_id, message_id}); `LiveResendOps` implements Resend
  `POST /emails` (gateway base, `Idempotency-Key` header) + best-effort
  retrieve for Message-ID; `LocalResendOps` records. Outcome
  classification (Decision 5) in the worker handler.
- `NotificationServer`: `POST /v1/resend/customer-send` — existing
  token/replay auth, operation-tagged diagnostic logging (prompt19
  pattern), digest recompute + From/provider enforcement, typed
  outcome response. No other routes change.
- Core: `GmailSendCapability` gains a Resend transport (selected by
  mode) that forwards the capability request to the notification
  worker op and maps outcomes to applied/unknown/not-applied
  sentinels; flow populates ThreadID (Gmail mode) /
  In-Reply-To/References (both) from the latest case message;
  idempotency key = H(ActionID, PayloadDigest); `flow_tx` applied
  check mode-aware (Decision 6). `CHASE_GMAIL_SEND_MODE=resend`
  send-enabled in derivation and `GmailSendEnabled`.
- Tests: worker op auth/digest/from-mismatch rejections; 409→unknown,
  422→not-applied, 5xx→unknown mapping table; transport round-trip
  with httptest worker; distinct-cycle vs same-send retry identity
  test; golden send in resend mode (local fake) and Gmail mode
  (existing) both green.

### Commit V3c — threading ingest (migration + headers)

- Migration `000008`: `chase_gmail_messages.rfc822_message_id` nullable
  text. Ingest (Gmail fetch + corpus sync parse paths) extracts the
  RFC Message-ID header; upserts update the column on re-sync.
- Flow send request sets In-Reply-To/References from the latest case
  message when present (absent → omitted, never fabricated).
- Tests: header extraction against fake Gmail metadata responses;
  re-sync backfill; flow header propagation (Gmail + Resend fakes
  assert received headers).

### Commit V3d — sweep preserve/finalize/reconcile hardening

- `SweepStaleGmailAttempts`: candidate query carries provider IDs;
  promotion upsert preserves them. `provider_applied` attempts
  finalize applied through the shared receipt transaction (receipt
  row + audit) instead of unknown promotion. Id-less `unknown`
  actions with effect_id: reconcile-search via capability
  `Reconcile` (Message-ID derived from effect_id) each sweep until
  found (finalize `Reconciled=true`) — read-only provider calls,
  ≤ sweep cadence; never found ⇒ stays UNKNOWN.
- Capability Call outcome logging (safe fields: operation, class,
  status, effect presence — no payloads; the missing-receipt failure
  mode must leave a trace).
- Tests: sweep finalize-from-attempt (receipt row + applied action,
  ids preserved); sweep reconcile-found path with fake Gmail search;
  sweep id-clobber regression (ids survive promotion); existing
  recovery tests updated for the changed promotion semantics.

### RC gate → deploy → Step-0 reconciliation → recording

- Full PG18 + race (touched) + gitleaks. Architect re-inspection of
  the combined RC (prompt18 + prompt19 + V1 + V3a–d). Fresh digest →
  Owner signature → migrate (v8) → secrets (`CHASE_GMAIL_SEND_MODE=
  resend` for Core via existing secrets op; Owner confirms Resend
  domain verified in dashboard, browser-only) → deploy → verify
  (canary PASS) → sprite restart proof.
- Post-deploy, before any recording: agent monitors the sweep
  reconcile outcome for Step 0's action (DB read-only) beside the
  Owner's inbox check. Found ⇒ applied (invoice completes; V1 arms
  the recording cycle). Not found ⇒ UNKNOWN stands; recording on
  this invoice does not proceed — return to Owner/architect for the
  new-invoice decision rather than improvising.
- Recording: Commit V2 harness as previously approved (headed OIDC
  auth → storage state; headless take; captions; "Email receipt"
  assertion; `--no-approve` rehearsal; ≤3 attended takes; mp4
  post-production + Owner review). Pre-take: Gmail re-sync so
  threading headers exist for the case messages.

## Validation Plan

- Per-commit focused tests (above), then `./scripts/test-db.sh ./...`,
  race on app/host/providers/cmd, gitleaks.
- Highest-risk checks: (1) sender-binding drift rejection at both
  dashboard and apply time; (2) Resend 409 → UNKNOWN never
  not-applied (table test at worker + transport layers); (3) sweep
  finalize/reconcile paths with fake providers incl. Step-0-shaped
  fixture (provider_applied attempt, lost receipt, clobbered IDs →
  reconcile by effect Message-ID → applied receipt); (4) derivation
  unknown-action precedence unchanged.

## Risks / Open Questions

- Effect-receipt-loss root cause remains unisolated until V3d's
  fault-injection hunt; recovery no longer depends on the framework
  receipt (attempt evidence + reconcile search are authoritative),
  but the hunt must still explain turns that fail pre-Call.
- Resend Message-ID retrieve is best-effort: empty thread slot is
  acceptable in Resend mode (diagnostic recorded); subsequent-reply
  chaining then relies on In-Reply-To from the recipient's reply.
- Digest schema change invalidates any approval pending at deploy
  time (none exists; Step 0's is consumed).
- Reconcile search depends on Gmail indexing of the sent message by
  RFC Message-ID; eventual-consistency delay is absorbed by
  sweep-cadence retries, never by resending.

## Non-Goals

- Core-direct and Provider-Worker Resend routes (rejected above);
  no Resend credentials in Core, Provider, or Role 2a.
- No OpenRouter work (deferred), no prompt17 code, no durable-flow
  topology change, no UI redesign beyond From/via + receipt label.
- No blind resend of Step 0 under any outcome; UNKNOWN is preserved
  unless reconciliation proves application.
- No committed videos or auth state in git.
