# Focused inspection request — RC corrections C1/C2/C3 (+ProviderIDFor)

Scope is ONLY the correction diffs on top of the approved RC
(`c33b41a`): `7f57fd3` (C1), `97dd0c1` (C2), `ea72cb2` (C3).
Per your verdict in `plans/todo.md`, a focused check of these diffs
suffices — no broad re-review unless a correction opens a new seam.
Plan of record: `plans/rc_corrections_plan.md`.

## Verify against your required fixes

1. **Retention that cannot fail open under crash-after-acceptance**
   (`internal/host/emaildelivery.go`,
   `internal/providers/emaildelivery_capability.go`,
   `internal/store/gmail_attempts.go`, migration 000009):
   - The initiated attempt row is written durably BEFORE the first
     provider dispatch; its `created_at` is never rewritten by
     later upserts.
   - Lookup error, anchor-write error, missing anchor mechanism,
     and age **>=** retention all refuse dispatch with UNKNOWN and
     zero provider calls (tests:
     `TestEmailDeliveryCapabilityRetentionFailsClosed`,
     boundary included; ordering probe initiated→send).
   - Crash shape covered: anchor exists, applied recorder never
     ran → within-retention retry may dispatch once more (same
     idempotency key); beyond retention it cannot.
2. **Cancellation that actually stops recovery**
   (`internal/host/gmail.go` sweep):
   - `sweepCancelWorkflow` resolves the opaque `v1:` exec ref via
     `miniapp_exec_refs` to the workflow logical key and returns
     error unless the runtime confirms the fence (cancel applied
     or already-terminal). Empty ref = no workflow.
   - Both sweep paths fence BEFORE searching/finalizing;
     unfenced candidates abort (no search hits, no receipt) and
     the sweep returns a joined error for River retry while other
     candidates still process.
   - Tests: `TestSweepCancelFailureBlocksLegacyReconcile`,
     `TestSweepCancelFailureBlocksFinalize`, Step 0 shape with the
     real terminal workflow finalizes.
3. **Worker adapter-version verification**
   (`internal/providers/worker_http.go` `customer.send`):
   `ProviderVersion` compared with the configured
   `CustomerAdapterVersion` (main sets `resend:v1`) before From/
   digest/adapter invocation; empty server version fails closed.
   Test: valid-digest v999 request rejected, zero provider sends.
4. **ProviderIDFor errors** (non-blocking item, implemented):
   host distinguishes `ErrNoRows` from storage failures;
   capability `Reconcile` aborts UNKNOWN+inconclusive without
   invoking the adapter on lookup failure.

## Gates at handoff

Full PostgreSQL 18 suite, race on host/providers, vet, gitleaks
(only the pre-existing FP) — results in the handoff message.

On APPROVED, the next step is one fresh Owner-signed digest
covering the combined RC + migrations 000008/000009 + the
`option-a`→`resend` secrets flip, then deploy → canary →
Step 0 reconciliation observed before any recording.

## Follow-up (C2 RLS blocker, commit fca418c)

Per the focused reinspection P1: `miniapp_exec_refs` resolution now
runs inside `store.InTenantReadTx` (tenant-armed read-only tx), so
the FORCE-RLS row is visible under the production `NOBYPASSRLS`
role. Regression test `TestSweepExecRefResolutionUnderRLSRole`
builds a restricted role pool AND a role-backed Flow runtime/store:
negative control (bare query → ErrNoRows), then sweep resolves the
ref, CAS-cancels a RUNNING workflow, and finalizes the Step 0
shape — all under the restricted role. The fixture manufactures
RUNNING honestly (Create → StatusPending, then a role-backed
Pending→Running CAS asserted before the sweep); the runtime's
best-effort audit sink remains the golden host's keystore — the
durable store and cancellation CAS are the role-backed parts.
C1/C3/ProviderIDFor untouched since their PASS.
