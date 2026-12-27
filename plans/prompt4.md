# Independent adversarial review — Miniapp Studio v0.2.12 G-01

## Role

Act as an independent senior Go/PostgreSQL security and concurrency reviewer. Your responsibility is to challenge the implementation and its evidence, not to help the author obtain a PASS.

This is a **read-only review**. Do not modify source files, tests, documentation, Taskfiles, manifests, Git refs, branches, tags, or releases. Do not push or publish anything.

Do not rely on the implementation report's conclusions. Verify them against the actual repository, commit history, source code, tests, and evidence logs.

## 1. Exact review target

Repository: `github.com/PithomLabs/miniapp-studio`

Genuine checkout:
`/home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11`

Base:
`3a92249cc6c1cdba2941d073502ece7bf3b9a1f1`

Branch:
`feat/v0.2.12-g01-pending-ownership`

Final implementation commit R:
`990c4c23b4d38bef175046acfc9a43af772fbaaf`

Final release-record commit T:
`b7908b1142733347ea29c09eb0617a000a412ba3`

Review the actual diff from base to R and the metadata-only changes from R to T. Verify their ancestry and tree relationship yourself.

Do not access or modify the isolated `agent-runtime-commit` snapshot. Published v0.2.11 commits and tags must remain untouched.

## 2. Primary security invariant

G-01 concerns stale ownership of Kernel K5 `PENDING` effect records when K6 `kernel_idempotency` ownership changes.

The critical adversarial sequence is:

1. Worker A acquires K6 generation 1.
2. A pauses at a strategically chosen point.
3. Its lease expires.
4. Worker B takes ownership at generation 2.
5. A resumes.
6. A must not mutate K5, emit misleading adoption evidence, invoke a provider, or finalize an outcome under stale ownership.

The review must establish that this invariant holds across PostgreSQL 18 and memory implementations, including crashes, cancellation, concurrent recovery, and ambiguous provider outcomes.

## 3. Highest-priority adversarial review

### A. PostgreSQL advisory-lock serialization

Challenge the replacement of the long-held K6 row lock with a transaction-scoped advisory send lock.

Verify:

- `WithSendPermit` and `IdempotencyStore.Adopt` acquire exactly the same advisory lock for the same effect identity.
- The key construction is deterministic and includes the complete tenant/namespace/operation identity.
- Every relevant ownership-transfer path uses the same serialization mechanism.
- Lock acquisition happens before the corresponding K6 ownership mutation.
- Lock ordering cannot introduce a deadlock with K6 row operations, K5 transitions, authorization, or finalization.
- The permit is transaction-scoped and released on success, callback failure, cancellation, panic, rollback, connection failure, and process termination.
- A failed lock acquisition cannot execute the callback.
- Advisory-lock collisions, malformed identities, and transaction reuse cannot create an unsafe bypass.

In particular, establish whether any alternative ownership-transfer path can change generation without acquiring the advisory lock.

### B. Lease freshness and renewal

Inspect the actual SQL and transaction boundaries.

Verify:

- Entry validation uses `clock_timestamp()` rather than transaction-start `now()` for lease freshness.
- The permit refuses an expired lease or mismatched/terminal generation.
- The lease refresh occurs transactionally before permit release.
- The refresh is conditional on the same generation and undecided K6 state.
- Healthy `Renew` continues during a long-running provider call and does not contend with the advisory permit.
- Permit cleanup and lease refresh cannot silently be skipped after cancellation.
- Detached cleanup contexts have explicit bounds.
- A failed refresh or commit cannot be misreported as successful ownership retention.

Challenge the boundary cases: lease expires during permit acquisition, renewal races with refresh, cancellation occurs during cleanup, and the database becomes unavailable after the external call.

### C. Memory synchronization parity

Verify that:

- `Memory.WithSendPermit` acquires the per-key permit before validating generation.
- `Memory.Adopt` acquires the same permit before advancing generation.
- Entry validation checks generation, terminal state, and lease freshness.
- Lease refresh happens before releasing the permit.
- `WithGeneration` holds the actual K6 memory-store mutex across the generation check and K5 transition.
- No lock-order inversion exists between the per-key permit and `m.mu`.
- `Fence.Check` and `Lookup` remain usable without deadlock inside callbacks.
- Test wrappers forward all required guard and permit methods.
- Missing guard/permit capabilities fail closed.

Do not accept tests that merely serialize the decider while leaving K6 `Adopt` free to interleave.

### D. Atomic K5/K6 ownership transitions

Inspect `AtomicEffectBinder` and `BeginAttemptAtomic`.

Verify:

- PostgreSQL takes K6 before K5.
- K6 existence, generation, and terminality are checked inside the transaction.
- K5 `PENDING → ATTEMPTING` and attempt insertion are in that same transaction.
- The conditional K5 update checks `RowsAffected() == 1`.
- Failure after K5 writes but before commit rolls back correctly.
- Memory implements equivalent generation-guarded behavior.
- `doEffectOwned` checks ownership before journal access.
- Nonzero attempts on a PENDING effect fail closed.
- `idempotency.ErrFenced` is not converted into an UNKNOWN/reconciliation path that could act on another worker's state.
- `AdoptAndDecideOwned` cannot emit `effect.adopted` or invoke its callback before ownership is established.
- Stale workers cannot finalize through `DecideAtomic`.

### E. Actual provider boundary and ambiguity

Trace the entire call path through:

- `AttemptCtx.WithSendPermit`
- native `AttemptHTTP`
- `runtime/fx.execute`
- `runAttemptLoop`
- `oneProviderTry`
- `call.Cap.Call`

Verify:

- The actual external provider invocation occurs inside the permit, not merely a fence check before it.
- The supplied AttemptCtx reaches the K7 retry loop and provider call.
- No alternative direct provider-call path bypasses the permit.
- Nested permit handling cannot accidentally release ownership early or deadlock.
- Missing permit capability fails before budget reservation or provider work.
- Reservation cleanup on pre-send refusal happens exactly once using a bounded detached context.
- Once a provider call may have begun, failures in permit commit/reporting produce UNKNOWN/ambiguous outcomes, never `provider_calls=0` or a false no-send classification.
- Provider success followed by permit commit failure is not incorrectly treated as confirmed.
- Existing provider-key and record-once guarantees are honored during recovery.

Challenge both orderings:

1. A acquires the permit first; B attempts takeover.
2. B adopts first; A attempts to acquire the permit.

Also examine a process crash after the provider applies an operation but before the permit transaction commits or the durable K5 outcome is recorded.

Keyless operations must not blindly re-fire. Provider-idempotent operations may only retry under the same EffectID and the actual declared provider guarantee.

### F. Adoption audit and callback atomicity

Independently inspect the correction that places adoption audit and callback invocation under the ownership/send permit.

Verify that:

- No stale worker can emit an adoption audit after B takes ownership.
- B cannot adopt between A's ownership verification and the protected callback.
- Audit failure prevents unsafe callback execution where required.
- Callback errors and permit cleanup errors preserve the distinction between no-send and possibly-sent.
- A successful callback followed by permit failure remains ambiguous.

### G. Release and compatibility integrity

Verify these specific boundaries:

- No database migration or persisted schema change was introduced.
- v0.2.11 public APIs and persisted v1 schema bytes remain compatible.
- The actual v0.2.11 `wireschema` surface is preserved: `SchemaV2`, `NodeV2`, `OfV2`, `ValidateV2`; removed `ParseV2` and `CompatibleV2` are not restored.
- Historical framework manifests and `policy/testdata/exports.txt` were not unintentionally changed.
- `policy/conformance.json` was reverted if its historical change was unnecessary.
- `scripts/release/frozen-allow.txt` authorizes only the owner-approved G-01 kernel paths.
- Compatibility scripts actually use the published v0.2.10 and v0.2.11 root modules, with truthful labels and evidence locations.
- Frameworkgen, v0.2.12 contract manifest, modules.lock, export golden, shard membership, shard durations, and Taskfile count pins agree with the final tree.
- F1, CHASE, MiniappSpec's separate read-only gate, and deferred provider-extension work were not silently expanded.

## 4. Evidence audit

The implementation report identifies evidence under:

`/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-R/`

and:

`/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-T/`

Inspect the actual logs and artifacts. Do not accept a summary table as proof.

Verify that the evidence is bound to the exact R/T SHAs, that the working tree was clean, that commands exited successfully, and that pass/skip/pkskip counts match their actual output.

Pay particular attention to:

- `task kernel:test`
- `task kernel:test:db` — all 66 PostgreSQL 18 shard tests
- `task runtime:test`
- `task runtime:test:db`
- `task runtime:test:race`
- `task release:gates:hermetic`
- `task release:gates:db`
- `task framework:check`
- `task release:gates:ci-parity`
- v0.2.10 and v0.2.11 published-root compatibility
- module-lock verification
- staged-consumer verification

Check whether the final T is genuinely metadata/report-only relative to R and whether all final-T checks were run against that exact T.

Do not report a lane as PASS when the relevant evidence is absent, stale, incomplete, or belongs to an earlier commit.

You may run targeted read-only review tests with disposable PostgreSQL 18 resources if needed. Do not modify tracked files or overwrite existing evidence.

## 5. Existing adversarial test claims to challenge

Inspect the actual test code, not just test names.

Important tests include:

- `TestStaleOwnerCannotBeginPending`
- `TestStaleOwnerCannotFinalizeAfterTakeover`
- `TestStaleOwnerCannotResumeAttempting`
- `TestStalePendingOwnerCannotBeginPostgres`
- `TestStaleAttemptingOwnerCannotResumePostgres`
- `TestBeginAttemptAtomicRollbackPostgres`
- `TestSendPermitBlocksTakeoverAndRenewalStaysHealthyPostgres`
- `TestSendPermitHeldBeyondLeaseThirdPostgres`
- `TestTakeoverCannotRaceBetweenPermitAndCallbackPostgres`
- `TestStaleOwnerCannotAcquireSendPermitAfterTakeoverPostgres`
- `TestWithSendPermitBlocksTakeoverAndRefreshesLeasePostgres`
- `TestNativeHTTPPermitCommitFailureIsAmbiguous`
- `TestDirectWithSendPermitCommitFailureIsAmbiguous`
- `TestProviderTryPermitCommitFailureIsAmbiguous`
- `TestProviderTryPermitRefusalReleasesReservation`
- `TestProviderTryNilPermitFailsClosedWithoutReservation`

Identify missing interleavings, weak assertions, tests that only validate mocks, sleeps used instead of deterministic barriers, and tests that cannot reproduce the stated race.

A test passing is not sufficient if its setup cannot exercise the relevant interleaving.

## 6. Required review output

Return a concise but evidence-backed report with:

### Verdict
One of:
- **PASS** — no material blocker found in the scoped review.
- **PASS WITH NON-BLOCKING FINDINGS** — no material G-01 blocker, but list required follow-up.
- **BLOCKED** — one or more material correctness, security, compatibility, or evidence defects remain.

### Findings
For each finding include:
- Severity: critical / high / medium / low.
- Exact file and line or SQL statement.
- Concrete adversarial execution sequence.
- Why the current implementation/test does not prevent it.
- Reproducible evidence or a deterministic test needed.
- Smallest safe correction.

Do not invent findings. Do not suppress a genuine issue to preserve the reported PASS.

### Invariant coverage
Provide a compact matrix mapping each critical invariant to:
- implementation location;
- strongest test;
- whether evidence was inspected or independently reproduced;
- verdict.

### Release/evidence assessment
Explicitly distinguish:
- code correctness;
- test coverage;
- verified test execution;
- compatibility proof;
- final R/T integrity;
- external acceptance NOT RUN.

### Final recommendation
State whether the owner can safely authorize the next release step. Do not push, tag, publish, or modify the repository.

## Review principle

This is not a style review or a general redesign exercise. Keep the review narrowly focused on whether stale workers can mutate K5, emit adoption evidence, call providers, or finalize effects after ownership transfer—and whether the final release evidence actually proves the required guarantees.

The existing report says G-01 core PASS. Treat that as a claim to verify, not as your expected conclusion.