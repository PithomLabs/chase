# Video Demo Plan (REVISED v3) — EmailDelivery capability, Resend send, live capture

Status: PLAN ONLY. Revised per `plans/video_demo_plan_review.md`,
`plans/prompt20.md` (architect approval + EmailDelivery implementation
prompt), and Owner decisions this session: **D8 superseded** for
customer sends via the Notification Worker; **Resend-only for new
sends** (Gmail = legacy reconciliation only, in Core, behind a
separate interface; `option-a` removed as a send mode; no credential
relocation); **reconcile-first** for Step 0's unknown send. No
implementation until Owner approval of this revision. OpenRouter
remains deferred.

## Goal

Record the live golden path for Hackmas judges — Start review →
correspondence + Box verification → draft → exact-payload approval →
Approve & Send → Email receipt — where the send executes through a
provider-neutral **EmailDelivery** capability (Resend first adapter,
Notification Worker execution boundary), under a sender/provider-bound
approval, after Step 0's unresolved legacy Gmail send is reconciled.

## Success Criteria

- Business logic calls only EmailDelivery (`Call`/`Reconcile` neutral
  contract); no workflow, approval, or UI code names Gmail/Resend
  except adapter selection at bind/config time.
- Approval digest binds the complete delivery intent: From (+display),
  provider, mode, provider config/version, recipients incl. CC/BCC,
  subject, text/HTML body, deterministic RFC Message-ID, threading
  headers. Post-approval drift in any of these rejects the send.
- New sends exist only in `resend` (Notification Worker) and `local`
  modes. `option-a` creates no new sends; Gmail OAuth/vault code in
  Core is reachable only through the legacy reconciliation interface.
- Outcomes stay CHASE-disciplined per provider-documented semantics:
  applied only on provider acceptance with IDs; ambiguous (timeouts,
  Resend 409 idempotency cases, 5xx) → UNKNOWN, never blind resend;
  authoritative absence only → NOT_APPLIED; provider IDs and RFC
  Message-ID persisted on first availability and never overwritten
  with empties; a resumed flow finalizes an already-applied receipt
  without another provider call.
- Step 0 reconciled by running code (legacy `rfc822msgid:` search) or
  it stays UNKNOWN and recording does not proceed on this invoice.
- Adapter conformance suite passes for Resend + Local adapters;
  adding Postmark/SendGrid later is adapter + config only (documented).
- Full gates; architect inspection of the combined RC; one digest
  (incl. migration) before recording.

## Verified Current State

- **Capability today:** `providers.GmailSendCapability` (Studio
  `CapabilityMutatingEffect`, declaration `chase.providers.GmailSend*`,
  scope `chase.gmail.send`, `NoProviderIdempotency`) bound in Core via
  `execb.BindCapability` with an fx conn to `gmail.googleapis.com`.
  `Call` validates, builds RFC822 (Message-ID from request or
  `chase-<effect>@chase.local`, optional In-Reply-To/References/
  threadId), POSTs with a Core-minted OAuth token, records
  applied/unknown/not-applied via host recorders, and `Reconcile`
  already searches `rfc822msgid:` then GETs the message.
  `ClassifyProviderError` maps 400/401/403/404/429 → NotApplied,
  everything else → Unknown (429-as-not-applied is Gmail-specific
  today and must not leak into the neutral contract).
- **Flow:** `chase.gmail.send.flow` steps await_approval →
  apply_approval → send_gmail (Effect) → record_send_result (`flow_tx`
  receipt transaction; applied requires ProviderMessageID + ThreadID
  + EffectID). Step 0's v1 workflow is stuck at the Effect step
  (attempts climbing ~1/min, no step record, no logs): the provider
  reported applied (attempt recorded with IDs at 11:11+08), the
  receipt never landed, and the sweep later promoted the action to
  UNKNOWN while its upsert overwrote the attempt's provider IDs with
  empty values. The action row retains `effect_id`.
- **Approval payload today:** tenant/owner/action/recipient/subject/
  body/invoice fields only; digest re-derived at creation, dashboard,
  BindApproval, applyApprovalTx. Sender sources exist:
  `GmailConnection.MailboxEmail` (legacy), `RESEND_FROM` (pithomlabs.com).
- **Notification Worker:** synchronous HTTP service
  (`NotificationServer`, Core-token + replay auth,
  `POST /v1/resend/approval-needed`, `ResendOps` with the single
  `SendApprovalNeeded` method, gateway-attached credential — no API
  key in any env file). Provider Worker env has no Resend vars.
- **Threading inputs:** ingest stores Gmail IDs only (no RFC
  Message-ID); the flow never populates In-Reply-To/References/
  ThreadID today (sends are unthreaded new messages).
- **D8 superseded by Owner decision:** customer sends in `resend`
  mode via Notification Worker; documented in new `docs/decisions.md`.

## Key Decisions

1. **V1 recurring-cycle derivation** (approved, unchanged): newer run
   supersedes Applied→completed; unknown-outcome precedence preserved.
2. **EmailDelivery capability generalizes GmailSendCapability in place**
   (one Studio `CapabilityMutatingEffect`): neutral
   `EmailDeliveryRequest/Response` types in `providers`; declaration
   name/schema IDs become `chase.email.delivery` /
   `chase.providers.EmailDelivery*`; limits scope `chase.email.send`;
   declaration idempotency mode derived from the selected adapter at
   bind time. Flow definition versions once (v2); the stuck Step 0 v1
   workflow is disposed by reconciliation finalize + workflow cancel
   (Decision 7), never by resuming it into the new send path.
3. **Adapters behind the capability, selected by validated config:**
   `resend` (executes in Notification Worker via narrow op — Decision
   4), `local` (in-process fake preserving today's local observable
   behavior). Each adapter declares guarantees (idempotency support/
   retention, lookup/reconcile support, header/Message-ID behavior,
   error-classification table); unsupported features return explicit
   unsupported/inconclusive, never simulated success. Postmark/
   SendGrid are future adapters + config only (docs in E2).
4. **Notification Worker customer-send operation:**
   `POST /v1/resend/customer-send`, existing Core-token+replay auth,
   operation `customer.send`. Worker verifies: authenticated tenant
   context (from token claims, never body alone), recomputed digest
   over the full canonical payload, `From` == configured
   `RESEND_FROM`, provider/mode == resend. It makes no business
   decisions and holds the only Resend credential posture (gateway,
   domain-scoped sending_access key platform-side — none in Core,
   Provider, or Role 2a). Diagnostic logging per prompt19 pattern.
5. **Sender-bound approval (complete intent):** `ApprovalPayload`
   gains `From` (full configured sender incl. display name),
   `Provider`, `Mode`, `ProviderVersion` (adapter-declared config
   version const), `Cc`/`Bcc` (canonicalized empty), `HtmlBody`,
   `MessageID` (deterministic `chase-<proposalID>@<from-domain>`),
   `InReplyTo`, `References`. One `DeliveryBinding` derivation from
   validated config feeds creation/dashboard/BindApproval/apply;
   flow builds the delivery request **from the approved payload**,
   never re-derived. Approval card shows From + provider/mode.
   `option-a` is no longer a valid send mode (config validation;
   live value changes to `resend` via the deploy secrets op).
6. **Outcome/idempotency semantics per adapter, CHASE-disciplined:**
   adapter returns explicit outcome; Resend 409 (concurrent or
   key-reuse-different-payload) and 5xx/transport → UNKNOWN; other
   4xx → NOT_APPLIED per Resend's documented errors; 2xx+ID →
   APPLIED. Idempotency-Key = H(ActionID, PayloadDigest) — same
   approved send retries identically, distinct cycles differ
   (reviewer's test). UNKNOWN never auto-resends; inconclusive
   reconcile stays UNKNOWN. `flow_tx` applied-check becomes
   provider-aware: ProviderMessageID + EffectID required; ThreadID
   slot holds the RFC Message-ID (Resend, best-effort retrieve;
   empty allowed with diagnostic) or Gmail thread (legacy rows).
7. **Legacy Gmail reconciliation is a separate interface** (Owner
   decision): `LegacyGmailReconciler` in Core wraps the existing
   OAuth/token + `rfc822msgid:` search/GET logic, used only by the
   sweep recovery path for pre-existing Gmail effects (Step 0). It is
   NOT an EmailDelivery adapter and cannot send. Sweep hardening:
   preserve provider IDs on promotion; finalize `provider_applied`
   attempts to applied via the shared receipt transaction; id-less
   UNKNOWNs with effect_id reconcile-search each sweep until found
   (finalize `Reconciled=true`, supported by `flow_tx`) or forever
   UNKNOWN; finalize also cancels the stuck legacy workflow.
   Capability Call outcomes get safe structured logging; the
   receipt-loss root-cause hunt (fault injection) is an E4 task —
   recovery must not depend on its outcome.
8. **Threading ingest:** migration v8 adds nullable
   `chase_gmail_messages.rfc822_message_id`; ingest parses the RFC
   Message-ID header (re-sync backfills); flow sets
   In-Reply-To/References from the latest case message (absent →
   omitted, never fabricated) for both modes.
9. **Provider-neutral UI:** completed label "Email receipt" showing
   actual provider + reference; approval card shows From/via;
   Playwright asserts neutral text. Acceptance ≠ inbox delivery
   anywhere in UI or plan language.

## Work Plan

### Commit V1 — recurring-cycle derivation + completed-state Start review

As approved previously (derivation gate + UI start button + tests).

### Commit E1 — sender-bound approval v2 + D8 supersession record

- `domain.ApprovalPayload` gains the Decision-5 fields;
  `ApprovalPayloadFor` takes `DeliveryBinding` (From/Provider/Mode/
  ProviderVersion derived once from validated config + adapter
  consts; MessageID/InReplyTo/References/Cc/Bcc/HtmlBody canonicalized
  by the same constructor). All digest callers updated.
- `ApprovalView`/dashboard DTO + UI card: From/via lines; completed
  label → "Email receipt" (Decision 9).
- `docs/decisions.md`: D8 supersession + EmailDelivery boundary +
  Gmail-reconcile-only entry.
- Tests: drift in any bound field (sender, provider, mode, version,
  cc/bcc/html, Message-ID, headers) invalidates digest at dashboard
  and apply; golden digest expectations updated.

### Commit E2 — EmailDelivery capability + Resend/Local adapters + worker op

- `providers`: neutral `EmailDeliveryRequest/Response` (+ outcome
  enum, provider IDs, Message-ID, provider request ID, accepted-at,
  sanitized class); `EmailDeliveryCapability` generalizes today's
  capability (recorders retyped to neutral req/resp; outcome logging);
  adapter interface `{Send, Reconcile, Guarantees}` with Resend
  (Notification Worker HTTP transport) and Local (in-process fake)
  implementations; `ClassifyProviderError` split so Gmail-specific
  status mapping stays in the legacy reconciler, EmailDelivery maps
  adapter outcomes explicitly (incl. `ErrProviderOutcomeUnknown` /
  `ErrProviderNotApplied` sentinels where transport-level).
- Notification Worker: `POST /v1/resend/customer-send` per Decision 4;
  `ResendOps.SendCustomerEmail` (Live: `POST /emails` + Idempotency-Key
  + header passthrough + best-effort Message-ID retrieve; Local:
  records). Worker outcome mapping per Decision 6, diagnostic logging.
- `option-a` send path removed: mode validation accepts only
  `resend`/`local` for new sends (legacy value fails validation until
  secrets op flips it — deploy runbook order covers this);
  GmailSendCapability's send logic moves behind
  `LegacyGmailReconciler` (search/get only, same OAuth plumbing).
- Flow: declaration `chase.email.delivery` v2; request built from the
  approved payload verbatim; `flow_tx` applied-check provider-aware.
- `docs/emaildelivery-adapters.md`: adapter contract + how to add
  Postmark/SendGrid (guarantees declaration, conformance suite).
- Tests: conformance suite (shared across Resend-fake + Local):
  applied shape/IDs, 409→UNKNOWN, timeout→UNKNOWN, 4xx→NOT_APPLIED,
  unsupported reconcile→inconclusive, no credential leakage;
  identity tests (same-send retry vs distinct cycle); worker
  auth/digest/From rejections; config-drift rejection; golden send
  in resend + local modes.

### Commit E3 — threading ingest

- Migration `000008` (`rfc822_message_id` nullable); ingest header
  extraction in Gmail fetch + corpus sync; upsert backfill on re-sync.
- Flow populates In-Reply-To/References; Gmail `threadId` is never
  set on new sends (it died with the `option-a` send path).
- Tests: header parsing vs fake Gmail metadata; re-sync backfill;
  header propagation asserted at Resend fake + flow level.

### Commit E4 — sweep preserve/finalize/reconcile + capability logging

- Per Decision 7: ID-preserving promotion; `provider_applied`
  finalize-through-receipt; UNKNOWN reconcile-search loop via
  `LegacyGmailReconciler` (Step 0 fixture: applied attempt, lost
  receipt, clobbered IDs → found → applied receipt + workflow
  cancel); Call outcome logging.
- Receipt-loss fault-injection hunt: reproduce
  recorder-succeeded/receipt-lost in a test double, isolate whether
  framework receipt persistence or pre-Call admission drops the turn;
  fix at the CHASE seam if ours, document if Studio-side (no kernel
  changes either way).
- Tests: recovery suite updated for finalize-instead-of-promote;
  ID-survival regression; reconcile found/absent/inconclusive cases.

### RC gate → deploy → Step-0 reconciliation → recording

- Full PG18 + race (touched) + gitleaks; architect inspection of the
  combined RC (prompt18 + prompt19 + V1 + E1–E4); digest → Owner
  signature → migrate (v8) → secrets (`CHASE_GMAIL_SEND_MODE=resend`;
  Owner confirms Resend domain verified, browser-only) → deploy →
  verify (canary PASS) → restart proof.
- Post-deploy: sweep legacy-reconciles Step 0 (agent monitors DB
  read-only; workflow canceled on finalize). Found ⇒ applied ⇒ V1
  arms the recording cycle. Not found ⇒ UNKNOWN stands; recording on
  this invoice does not proceed — return to Owner/architect.
- Recording (Commit V2 harness, as approved): headed OIDC auth →
  storage state; headless attended take with captions; "Email
  receipt" assertion; `--no-approve` rehearsal; ≤3 takes; mp4
  post-production + Owner review. Pre-take Gmail re-sync backfills
  threading headers.

## Validation Plan

- Per-commit focused tests, then `./scripts/test-db.sh ./...`, race
  on app/host/providers/cmd/notification-worker, gitleaks.
- Highest-risk checks: (1) drift rejection at dashboard + apply +
  worker layers; (2) Resend 409→UNKNOWN at worker and transport
  layers (never NOT_APPLIED); (3) Step-0-shaped recovery fixture
  end-to-end (finalize + cancel, no resend); (4) option-a config now
  fails send-mode validation loudly pre-deploy (runbook order).

## Risks / Open Questions

- Flow v2 adoption: the stuck v1 Step 0 workflow must never resume
  into v2 send logic — finalize+cancel in E4 handles the found case;
  the not-found case leaves it looping harmlessly (action UNKNOWN
  blocks the invoice regardless) with a documented operator cancel.
- Resend Message-ID retrieve availability is best-effort; empty
  thread slot in Resend mode is accepted with diagnostic (Decision 6).
- Receipt-loss root cause may sit in Studio effect persistence;
  E4's hunt decides fix locus without kernel changes (CHASE-side
  logging/recovery covers the failure mode either way).
- Digest v2 invalidates approvals pending at deploy (none exist).

## Non-Goals

- No Postmark/SendGrid adapters (contract + docs only), no
  Core-direct or Provider-Worker Resend routes, no Gmail credential
  relocation, no inbound-ingest rewrite beyond the Message-ID column.
- No OpenRouter work (deferred), no prompt17 code, no new runtime
  roles or workflow engine, no committed videos/auth state.
- No blind resend of Step 0 or any UNKNOWN under any outcome.
