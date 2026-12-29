# C2 RLS Correction Plan — tenant-scoped exec-ref resolution in the sweep

Status: PLAN ONLY. Per focused reinspection (`plans/todo.md`):
C1 PASS, C3 PASS, ProviderIDFor PASS; C2 BLOCKED on one P1.
No digest until this correction + regression test pass a focused
reinspection. Single follow-up commit; no other scope reopened.

## Verified finding

- Studio v0.2.12 migration `runtime/execa/migrations/000007_rls.sql`
  enables **and forces** RLS on `miniapp_exec_refs` with policy
  `tenant_id = current_setting('app.tenant_id', true)`.
- `sweepCancelWorkflow` (C2, `internal/host/gmail.go`) resolves the
  exec ref with a bare `h.Pool.QueryRow` — no `app.tenant_id` armed.
  Under the production `NOBYPASSRLS` runtime role (CHASE already
  tests this posture in `plan6_test.go` / `adversarial_test.go` /
  `live_migrate_test.go`) the row is invisible → `pgx.ErrNoRows` →
  every non-empty exec ref fails fencing → recovery never proceeds
  in production. Golden tests run as superuser (`LocalDB`), so they
  cannot see it.

## Fix (one seam)

Wrap the resolution query in the existing
`store.InTenantReadTx(ctx, h.Pool, tenantID, ...)` helper, which
arms `app.tenant_id` via `set_config(..., true)` inside a read-only
transaction — exactly the architect-prescribed shape. No other
behavior changes: resolution failure still aborts the candidate
(no search/finalize), sweep error aggregation unchanged.

## Regression test (`TestSweepExecRefResolutionUnderRLSRole`)

Following the established `adversarial_test.go` pattern
(role + grants + userinfo-swapped `pgxpool`):

1. Golden world driven to a completed send (real exec ref,
   terminal workflow).
2. Reset the action to the Step 0 shape (legacy UNKNOWN, no
   provider IDs; fake Gmail search would find it) with the
   fake-transport legacy reconciler installed.
3. Create role `chase_sweep_rls_test` (`LOGIN`, `NOSUPERUSER`,
   `NOBYPASSRLS`) via the superuser pool; grant schema USAGE +
   table/sequence DML on `public` (same grants as the adversarial
   pattern).
4. **Negative control**: a bare role-pool query for the exec ref
   without tenant context returns `pgx.ErrNoRows` — proves RLS is
   actually enforced in the test (not vacuous).
5. Swap `h.Pool` to the role pool and run
   `SweepStaleGmailAttempts`: expect the ref to resolve under RLS,
   fence to confirm (terminal workflow), and the action to
   finalize `applied` with the found provider IDs. Restore the
   original pool afterwards (deferred), close the role pool.
6. Cleanup: drop the test role (after revoking its grants via the
   superuser pool) — the test DB is disposable regardless.

## Sequence

1. One commit: fix + regression test.
2. Focused tests (`TestSweep*` under PG18), then full suite + race
   on host (the change is tiny but the gate discipline stands).
3. Push; send the single commit for focused reinspection
   (update `plans/rc_corrections_inspection_prompt.md` scope note
   or a short follow-up prompt in the handoff message).
4. On PASS: single combined digest (RC + 000008 + 000009 + mode
   flip) → Owner signature → deploy → canary → Step 0
   reconciliation observed before any recording.

## Risks

- `InTenantReadTx` opens a read-only tx per fence — negligible
  (bounded by sweep candidate LIMITs).
- If `miniapp_exec_refs` resolution ever needs cross-tenant reads
  (it does not — refs are tenant-owned), revisit; current shape
  stays tenant-scoped by construction.
