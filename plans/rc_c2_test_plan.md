# C2 Test-Evidence Correction Plan — manufacture a genuinely RUNNING workflow

Status: PLAN ONLY. Per focused reinspection (`plans/todo.md`):
production fix PASS (`fca418c`), C1/C3/ProviderIDFor PASS retained;
gate blocked only on regression-test evidence accuracy. Test-only
correction — no production code changes. Digest remains gated
until this passes a final focused check.

## Verified finding

- `tdurable.Runtime.Create` initializes `StatusPending`
  (`t1/durable/runtime.go` Create → `Status: StatusPending`); the
  regression test never resumes or transitions it, so it proves
  cancellation from PENDING while its comments (and
  `plans/rc_corrections_inspection_prompt.md`) claim RUNNING.
- The intended CAS transition exists and is role-compatible:
  `PGStore.CompareAndSwapStatus(ctx, tenant, id, fence, from, to)`
  runs in a tenant-armed tx (`beginTenantTx`); `Cancel` itself CASes
  from `[Pending Running Waiting Held]` → `StatusCanceled`.
- Qualification accepted: the test runtime's audit dependency
  (`KS.Sink()`) comes from the golden-world host pool. `Cancel`
  uses it only for best-effort audit events; the durable workflow
  store and the safety-critical cancellation CAS are role-backed.
  Wording must not claim every dependency was role-backed.

## Correction (test + prompt wording only)

In `TestSweepExecRefResolutionUnderRLSRole`
(`internal/host/email_sweep_test.go`):

1. After `roleRT.Create`, read the workflow via
   `roleStore.GetWorkflow` and CAS `Pending → Running` using its
   fence: `roleStore.CompareAndSwapStatus(ctx, tenant, wfID,
   wf.Fence, []tdurable.Status{tdurable.StatusPending},
   tdurable.StatusRunning)` — executed on the role-backed store,
   so the transition itself also runs under the restricted role.
2. Assert `StatusRunning` via `GetWorkflow` immediately before the
   sweep (explicit evidence, not comment claim).
3. Keep the existing post-sweep `StatusCanceled` assertion — now
   it proves the RUNNING → CANCELED CAS under the restricted role.
4. Reword the test doc-comments and the inspection-prompt follow-up
   section: "manufactures a RUNNING workflow (Pending→Running CAS
   via the role-backed store)"; scope the role-backed claim to
   pool + durable store + runtime CAS, noting the audit sink
   remains the golden host's (best-effort audit only).

No production files change (`internal/host/gmail.go` untouched).

## Gates

- PG18: `TestSweepExecRefResolutionUnderRLSRole` + all `TestSweep*`
  host tests; race detector on the same subset; `go vet`.
- One commit (test + prompt wording), pushed for a final focused
  check of the corrected evidence only.

## After PASS

Resume the approved sequence unchanged: single combined digest
(RC + 000008 + 000009 + mode flip) → Owner signature → deploy →
canary → observed Step 0 reconciliation before any recording.
