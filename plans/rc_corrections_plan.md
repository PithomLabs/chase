# RC Corrections Plan — retention fail-closed, cancel-to-recover, worker version check

Status: PLAN ONLY. Per architect inspection (`plans/todo.md`,
APPROVED WITH CORRECTIONS — NOT YET DIGEST-READY) on RC through
`c33b41a`. No implementation until Owner approval. Scope: the three
required corrections + the one non-blocking error-propagation item
(implemented here; same seams). No new digest until focused
architect inspection of these changes passes.

## Verified findings (re-checked against code)

1. **Retention guard fails open.** `deliveryFirstAttemptAt`
   (`internal/host/emaildelivery.go`) maps every DB error to
   "no previous attempt"; the capability then skips the check
   (`ferr == nil && exists && age > ret`) and dispatches. The only
   timestamp source is the post-call applied recorder — a crash
   between provider acceptance and that write leaves no anchor.
   Boundary is `>` not `>=`.
2. **Cancellation failure is swallowed.** `sweepCancelWorkflow`
   logs and returns nothing; legacy reconcile searches anyway and
   finalize paths cancel only *after* finalizing. The Step 0 sweep
   test uses a deliberately nonexistent exec ref and expects success.
3. **Worker never checks ProviderVersion.** `customer.send`
   verifies provider/mode/From/digest/idempotency-key but not the
   approved `resend:v1` against its supported version.
4. Non-blocking: `deliveryProviderIDFor` suppresses DB errors;
   capability `Reconcile` ignores them (`providerID, _ =`).

No CHASE-readable pre-call attempt timestamp exists on the Studio
durable Runtime (checked `t1/durable` API), so correction 1 uses a
CHASE-owned durable anchor instead of a Kernel record.

## Fix C1 (P0) — fail-closed retention with pre-dispatch anchor

- **Migration 000009**: extend `chase_gmail_send_attempts` outcome
  CHECK to include `'initiated'` (drop/re-add constraint; additive
  in effect, no data change). Down restores the 3-value check.
- **Store**: `InsertSendAttemptInitiated(ctx, db, tenantID, actionID,
  effectID)` — INSERT outcome=`initiated`, detail=`pre-dispatch
  retention anchor`, `ON CONFLICT DO NOTHING` so `created_at` is
  the immutable first-dispatch time (existing upserts never touch
  `created_at`).
- **Capability** (`emaildelivery_capability.go`), only for adapters
  with finite retention:
  1. `FirstAttemptAt` error → fail closed: record UNKNOWN
     (best-effort), return `ErrEmailOutcomeUnknown`, **no dispatch**.
  2. exists && `age >= retention` → UNKNOWN, no dispatch
     (conservative boundary; clock is injected in tests).
  3. !exists → `RecordInitiated` **before** `Adapter.Send`;
     recorder error → fail closed UNKNOWN, no dispatch.
  4. Finite-retention adapter with no `FirstAttemptAt`/
     `RecordInitiated` wired → fail closed (misconfiguration must
     not dispatch). Local adapter (retention 0) skips all of this.
- **Host**: `deliveryFirstAttemptAt` distinguishes
  `pgx.ErrNoRows` (→ not-exists) from real errors (propagated);
  `recordDeliveryInitiated` inserts via the store func inside the
  tenant tx; wire both into the capability.
- **Sweep**: Phase 1 candidate query adds `'initiated'`; an aged
  initiated-only action promotes to UNKNOWN through the existing
  branch (crash-before/after-dispatch is indistinguishable —
  conservative UNKNOWN, never blind resend) and fences its workflow
  per C2. Within-retention initiated rows are untouched.
- **Tests** (architect-required three + ordering):
  - lookup failure → zero adapter calls, UNKNOWN sentinel;
  - crash shape: initiated row present, applied recorder never ran;
    retry beyond retention → zero further calls; within retention →
    dispatch proceeds (provider dedups by key);
  - ordering probe: initiated recorder invoked strictly before
    `Adapter.Send` (shared event log in fake);
  - boundary: age == retention exactly → no dispatch;
  - host-level: golden resend-mode attempt row shows `created_at`
    anchored before outcome flips to provider_applied.

## Fix C2 (P1) — cancellation must fence before recovery proceeds

- `sweepCancelWorkflow` returns `error`: nil only when the runtime
  confirms (successful CAS cancel, or workflow already terminal —
  `tdurable.Cancel` is idempotent-nil on terminal states);
  missing workflow / store errors propagate.
- Callers abort the recovery step on cancel error — **before**
  searching Gmail and **before** finalizing:
  - `sweepLegacyUnknown`: cancel → search → finalize (search and
    finalize skipped entirely on cancel failure);
  - `sweepPendingAttempt`: cancel first, then finalize/promote.
- Sweep aggregates per-candidate failures: other candidates still
  process (each independently fenced), but the sweep returns a
  joined error so the River job retries the unfenced remainder.
- Empty execRef remains a no-op success only when the approval
  genuinely has no workflow (pre-flow approvals); a non-empty ref
  that cannot be confirmed fenced always aborts.
- **Tests**:
  - cancel failure (bogus exec ref): legacy action stays UNKNOWN,
    reconcile search hits = 0, sweep returns error;
  - cancel failure on finalize path: provider_applied action stays
    pending, no receipt written, sweep returns error;
  - existing Step 0 test updated to the real golden workflow ref
    (terminal-completed → Cancel confirms nil → finalize proceeds),
    replacing the nonexistent-ref expectation.

## Fix C3 (P1) — worker verifies approved adapter version

- `NotificationServer.CustomerAdapterVersion` field; main sets it
  from `providers.ResendAdapterVersion`; golden test server sets
  `resend:v1`. Handler compares `req.ProviderVersion` after the
  provider/mode check, before From/digest: mismatch → 422
  `provider_version_mismatch` (new worker code message), no adapter
  invocation. Empty server version fails closed (503) for
  `customer.send` only; approval-needed unaffected.
- **Test**: version-mismatched valid-digest request → 422 and zero
  provider sends (extend `TestNotificationWorkerCustomerSendGuards`).

## Non-blocking — ProviderIDFor error propagation

- `deliveryProviderIDFor`: `pgx.ErrNoRows` → `("", nil)`; other
  errors propagate. Capability `Reconcile`: lookup error → return
  UNKNOWN + wrapped error **without** calling the adapter (storage
  outage stays distinguishable from a genuinely missing provider
  ID; outcome remains UNKNOWN, never applied/not-applied).

## Sequence and gates

1. Commits: `fix(email)` C1 (+000009), `fix(recovery)` C2,
   `fix(worker)` C3 + ProviderIDFor propagation (C1/C3 may land in
   one commit each; keep C2 separate for focused inspection).
2. Focused tests above; then full PG18 suite, race on
   host/providers, vet, gitleaks.
3. Push; focused architect inspection of the correction diffs only
   (per verdict, no broad re-review).
4. On approval: single fresh digest (combined RC + 000008 + 000009
   + mode flip) → Owner signature → deploy → Box canary +
   Notification Worker config checks + Step 0 reconciliation
   observed (applied required before any recording).

## Risks / notes

- 000009 down-migration fails if `initiated` rows exist (documented
  in the down file; forward-only in practice).
- Cancel-before-finalize adds one runtime round-trip per sweep
  candidate; bounded by existing LIMIT 100 phases.
- Initiated-anchor insert happens once per action (PK conflict
  no-op afterwards); negligible write cost.
