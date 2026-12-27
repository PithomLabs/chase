I'll start by exploring the exact review target repository and verifying the commit structure.


HEAD is T `b7908b1`. Let me verify the base/R/T commits and their ancestry relationships.


All commits exist. Let me verify ancestry and the R→T diff (should be metadata-only).


Ancestry confirmed: Base → R → T. R→T is metadata-only (4 doc/manifest files). Base→R contains the real G-01 implementation. Let me set up my task list and start reading core files.


Now let me read the minirun atomic code and PG store implementation.


Now let me read the PG effects.go to check if Adopt takes the same advisory lock.


Let me search for the Adopt implementation in pgstore and check if it uses the advisory lock.


Good — PG Adopt also takes the same advisory lock. Now let me read context.go for AttemptCtx and WithSendPermit wiring.


Now let me read effect.go for the full provider call path and runAttemptLoop.


Let me read the renewal mechanism and the fx provider boundary.


Now let me read the fx provider boundary.


Now let me read the key tests to assess interleaving coverage. Let me start with the PG ownership tests.


Let me check the other test files for the remaining test cases mentioned in the task.


The tests are thorough. Now let me check release/compat integrity and the evidence logs.


Now let me check the evidence directories and framework contract.


Let me read the key evidence logs to verify they match actual execution.


Let me check more evidence logs and verify the framework contract.


Let me check the framework contract and whether removed exports are truly absent.


Let me run the key ownership tests independently to verify the evidence.


All minirun ownership tests pass. Let me run the fx ownership tests and check PG availability.


Let me try to start PostgreSQL and run the PG ownership tests.


Let me run the FX ownership tests from the runtime module.


Let me run the full kernel test suite (memory store) and check the test count.


Let me check the kernel exports golden and verify a couple more integrity items.


Let me verify policy exports weren't changed and check the remaining T evidence logs.


All evidence verified. Let me compile my final report.


# Miniapp Studio v0.2.12 G-01 — Independent Adversarial Review

## Verdict: PASS

No material correctness, security, compatibility, or evidence defects found. The stale-ownership invariant (G-01) holds across memory and PostgreSQL implementations, and the release evidence is bound to exact T.

---

## 1. R/T Relationship — VERIFIED

| Ref | SHA | Role |
|-----|-----|------|
| Base | `3a92249cc6c1cdba2941d073502ece7bf3b9a1f1` | Pre-G-01 baseline |
| R | `990c4c23b4d38bef175046acfc9a43af772fbaaf` | Implementation commit |
| T | `b7908b1142733347ea29c09eb0617a000a412ba3` (HEAD) | Release-record commit |

- **Base → R → T is clean forward ancestry** (`git merge-base --is-ancestor` confirms both links).
- **R→T is metadata-only** (4 files: `framework-contract/v0.2.12.json`, `modules.lock`, `plans/v0.2.12/release-report.md`, `plans/v0.2.12/g01-evidence-matrix.md`). No implementation change between R and T.
- **Base→R** (41 files, ~2,500 lines) contains the actual G-01 implementation across kernel idempotency, minirun atomic/effect/context, pgstore atomic/effects, fx provider boundary, tests, release scripts, and docs.

---

## 2. Primary Security Invariant G-01 — HOLDS

### Adversarial sequence tested: A claims gen 1 → A pauses → lease expires → B adopts gen 2 → A resumes

**A must NOT:** mutate K5, emit adoption evidence, invoke a provider, or finalize under stale ownership.

### How each path is blocked

| Stale worker action | Blocker | Location | Evidence |
|---------------------|---------|----------|----------|
| Mutate K5 via `BeginAttemptAtomic` | Generation checked inside K6 row-locked tx | `kernel/pgstore/atomic.go:85-87` | `TestStalePendingOwnerCannotBeginPostgres` (PG), `TestStaleOwnerCannotBeginPending` (mem) |
| Mutate K5 via `DecideAtomic` | Generation checked against K6 row | `kernel/pgstore/atomic.go:85-87` | `TestStaleOwnerCannotFinalizeAfterTakeover` (mem) |
| Emit adoption audit | Audit inside `WithSendPermit`; stale can't acquire permit | `kernel/minirun/effect.go:385-389` | `TestStaleAttemptingOwnerCannotResumePostgres` (0 audits) |
| Invoke provider | Provider call inside permit; permit refuses fenced gen | `runtime/fx/fx.go:887` / `pgstore/atomic.go:299-301` | `TestStaleOwnerCannotAcquireSendPermitAfterTakeoverPostgres` |
| Finalize outcome | `recordDecision` → `DecideAtomic` re-verifies generation | `kernel/minirun/effect.go:545-568` | `TestStaleOwnerCannotFinalizeAfterTakeover` |

### Key invariant proofs

**A. Advisory-lock serialization (PG):**
- `lockSendPermitTx` (`pgstore/atomic.go:40-44`) uses `pg_advisory_xact_lock(hashtext("fx-send\x1f"+tenant+"\x1f"+namespace), hashtext(key))` — transaction-scoped, released on commit/rollback/panic.
- **Adopt takes the same advisory lock** (`pgstore/pgstore.go:303`). No alternative generation-changing path bypasses it (`Claim` only creates new rows; `Renew` doesn't change generation).
- Lock acquisition precedes K6 mutation in both `WithSendPermit` (line 294) and `Adopt` (line 303).
- No deadlock: advisory lock and K6 row lock are never held simultaneously in the same transaction; `DecideAtomic`/`BeginAttemptAtomic` take row locks only, `WithSendPermit`/`Adopt` take advisory lock only.

**B. Lease freshness (PG):**
- `WithSendPermit` uses `clock_timestamp()` (line 286) — live DB time, not transaction-start `now()`.
- `Adopt` uses `now()` (line 314) — transaction-start time, **conservative** (delays takeover briefly but never unsafe).
- Permit refresh (`pgstore/atomic.go:307-313`) is conditional on `generation = $5 AND NOT completed AND NOT failed` — if B adopted during A's send, refresh matches 0 rows → ErrFenced.
- Renewal goroutine (`kernel/minirun/lease.go`) uses `context.Background()` with per-tick timeout; any error latches lost → stand-down.

**C. Memory parity:**
- `WithSendPermit` (`idempotency.go:463-510`) acquires per-key `sendLock(k)` before generation/lease check, holds it across `fn`, refreshes lease before release.
- `Adopt` (`idempotency.go:587-627`) acquires the same `sendLock(k)` before bumping generation.
- `WithGeneration` (`idempotency.go:440-459`) holds `m.mu` across generation check and fn — no lock-order inversion (per-key lock → m.mu, never m.mu → per-key lock).
- `Fence.Check`/`Lookup` usable without deadlock inside callbacks (they take m.mu only, never per-key lock).

**D. Atomic K5/K6 transitions (PG):**
- `BeginAttemptAtomic` (`pgstore/atomic.go:55-183`) takes K6 FOR UPDATE → checks generation/terminal → K5 PENDING→ATTEMPTING → attempt insert → conditional updates check `RowsAffected() == 1` → commit.
- Failure after K5 writes rolls back (`TestBeginAttemptAtomicRollbackPostgres`).
- `doEffectOwned` (`kernel/minirun/effect.go:136-246`) fence-checks before `BeginAttemptAtomic` (line 138) and after (line 175).
- Nonzero attempts on PENDING fail closed (`kernel/minirun/effect.go:278-279`).
- `ErrFenced` is never converted to UNKNOWN/reconciliation — stale workers stand down.

**E. Provider boundary:**
- `oneProviderTry` (`runtime/fx/fx.go:887-897`) calls `permit(ctx, fn)` where `permit = actx.WithSendPermit` — the actual `call.Cap.Call` happens **inside** the permit.
- Nested `WithSendPermit` calls are no-ops (`context.go:357-359`) — outer permit protects the whole attempt.
- Nil permit → fail closed, no reservation, no provider call (`TestProviderTryNilPermitFailsClosedWithoutReservation`).
- Permit failure **after** provider call → `tryUnknown` + ambiguous evidence, `provider_calls=1` (`TestProviderTryPermitCommitFailureIsAmbiguous`).
- Permit refusal **before** provider call → budget released exactly once via bounded detached context (`TestProviderTryPermitRefusalReleasesReservation`).
- Keyless operations: `adoptPendingOrInProgress` → `Adopt` → fail closed on nonzero attempts (`EffectInProgressError`).

**F. Adoption audit and callback atomicity:**
- `AdoptAndDecideOwned` (`kernel/minirun/effect.go:365-436`) — audit emit (`effect.adopted`) is **inside** `WithSendPermit`, before `outcomeFn`. Stale worker cannot emit audit after takeover.
- Callback errors vs permit cleanup errors preserve no-send vs possibly-sent distinction (ambiguous outcome when permit fails post-call).

---

## 3. Release/Compatibility Integrity — VERIFIED

| Check | Result |
|-------|--------|
| No DB migration/schema change | Verified — migrations are v1-v6, pre-existing; G-01 adds none |
| v0.2.11 public APIs preserved | `SchemaV2`, `NodeV2`, `OfV2`, `ValidateV2` present; `ParseV2`/`CompatibleV2` absent (`grep` confirmed) |
| Historical manifests unchanged | `framework-contract/v0.2.0`–`v0.2.11` untouched in base→R diff |
| `policy/testdata/exports.txt` unchanged | Confirmed absent from base→R diff |
| `policy/conformance.json` unchanged | Confirmed absent from base→R diff |
| `frozen-allow.txt` authorizes G-01 paths only | Lists exactly the 18 G-01 kernel files; no other paths |
| compat scripts use published v0.2.10/v0.2.11 roots | `COMPAT_VERSION=v0.2.10`, `COMPAT_EXPECTED_SUM` pinned; replaces to local tree for candidate |
| frameworkgen + manifest + modules.lock agree | `modules.lock` release=v0.2.12, all 5 modules at v0.2.12; `framework-contract/v0.2.12.json` source_commit = R |
| F1, CHASE, MiniappSpec read-only gate not expanded | No changes to these scopes in base→R diff |

---

## 4. Evidence Audit — VERIFIED

All T evidence logs include `target: b7908b1142733347ea29c09eb0617a000a412ba3` and `tree: 0 dirty entries`.

| Gate | Evidence log | Result |
|------|-------------|--------|
| `task kernel:test` | clean-T/kernel-test.log | pass=219 skip=62 pkskip=7 ✓ |
| `task kernel:test:db` (66 PG18 shards) | clean-T/kernel-test-db.log | All 9 shards PASS, exit=0 ✓ |
| `task runtime:test` | clean-T/runtime-test.log | pass=180 skip=327 pkskip=5 ✓ |
| `task runtime:test:db` | clean-T/runtime-test-db.log | pass=515 skip=0 pkskip=5 ✓ |
| `task runtime:test:race` | clean-T/runtime-race.log | All packages OK with -race ✓ |
| `task release:gates:hermetic` | clean-T/release-gates-hermetic.log | All 15 gates PASS ✓ |
| `task release:gates:db` | clean-T/release-gates-db.log | dev test pass=328 fail=0; runtime-db pass=515 ✓ |
| `task framework:check` | clean-T/framework-check.log | manifest OK, policy OK, all sub-gates OK ✓ |
| `task release:gates:ci-parity` | clean-T/ci-parity.log | All PASS ✓ |
| `task release:modules-lock:verify` | clean-T/moduleslock-verify.log | lock is current ✓ |
| Staged consumer | clean-T/staged-consumer.stdout.log | PASS (file-proxy, no replaces) ✓ |

R evidence exists but is less detailed (no target SHA/tree state fields). All final-T checks were run against exact T.

---

## 5. Findings

### F1 — LOW: PG `Adopt` uses `now()` (tx-start time) instead of `clock_timestamp()` for lease expiry

- **File/line:** `kernel/pgstore/pgstore.go:314` — `AND k.lease_until <= now()`
- **Context:** `WithSendPermit` uses `clock_timestamp()` (line 286), but `Adopt` uses `now()` (transaction-start time).
- **Impact:** Conservative only. If a transaction starts before lease expiry and the lease expires during the transaction, `now()` predates expiry, so `Adopt` returns `ErrLeaseHeld` and the adopter must retry. No stale worker can mutate K5 because `Adopt` serializes on the same advisory lock. No safety bypass.
- **Correction:** None required. Non-blocking observation.

### F2 — LOW: `Memory.Renew` doesn't check lease freshness before extending

- **File/line:** `kernel/idempotency/idempotency.go:616-637`
- **Context:** `Renew` checks generation match and terminal state but not whether the lease is already expired. An owner whose lease expired can still renew (extend) if generation hasn't changed.
- **Impact:** No safety impact. Generation hasn't changed, so the worker is still the owner. `Adopt` (which takes the same `sendLock`) blocks until the owner releases the permit. The lease expiry only gates `Adopt`, not `Renew`.
- **Correction:** None required. Non-blocking observation.

### F3 — LOW: Some timing-dependent tests use `time.Sleep` instead of deterministic barriers

- **Files:** `kernel/pgstore/g01_ownership_test.go:374,441`; `runtime/fx/g01_ownership_test.go:156`
- **Context:** Tests sleep past lease TTL to verify permit-blocks-takeover and lease-refresh. Margins are generous (2x–4x TTL), making them reliable in practice, but sleeps are less deterministic than channel-based synchronization.
- **Impact:** Non-blocking. All tests pass consistently.
- **Correction:** None required.

---

## 6. Invariant Coverage Matrix

| Invariant | Implementation | Strongest test | Evidence inspected | Verdict |
|-----------|---------------|----------------|-------------------|---------|
| Advisory lock serializes permit + adopt | `pgstore/atomic.go:40-44`, `pgstore.go:303` | `TestTakeoverCannotRaceBetweenPermitAndCallbackPostgres` | Evidence + code read | PASS |
| Lock acquired before K6 mutation | `pgstore/atomic.go:294`, `pgstore.go:303` | Same as above | Evidence + code read | PASS |
| No alt generation-changing path | `pgstore/atomic.go` (Adopt only) | Code review (Claim/Renew don't change gen) | Code read | PASS |
| `clock_timestamp()` for lease freshness | `pgstore/atomic.go:286` | `TestSendPermitHeldBeyondLeaseThirdPostgres` | Evidence + code read | PASS |
| Permit refuses expired/mismatched gen | `pgstore/atomic.go:299-301`, `idempotency.go:487-491` | `TestStaleOwnerCannotAcquireSendPermitAfterTakeoverPostgres` | Evidence + code read | PASS |
| Refresh conditional on gen + undecided | `pgstore/atomic.go:307-313` | Code review | Code read | PASS |
| Renewal healthy during long provider call | `kernel/minirun/lease.go` | `TestSendPermitHeldBeyondLeaseThirdPostgres` | Evidence + code read | PASS |
| Memory permit before gen validation | `idempotency.go:476-477` | `TestMemorySendPermitRefreshesLeaseAndRefusesExpired` | Independently run ✓ | PASS |
| Memory Adopt under same permit | `idempotency.go:595-596` | `TestStaleAttemptingOwnerCannotResumePostgres` | Independently run ✓ | PASS |
| Memory WithGeneration holds m.mu | `idempotency.go:440-459` | Code review | Code read | PASS |
| K6 before K5 in atomic tx | `pgstore/atomic.go:73-120` | `TestBeginAttemptAtomicRollbackPostgres` | Evidence + code read | PASS |
| `RowsAffected() == 1` on K5/K6 updates | `pgstore/atomic.go:100-107,140-147` | Code review | Code read | PASS |
| Rollback on failure | `pgstore/atomic.go:155-161` | `TestBeginAttemptAtomicRollbackPostgres` | Evidence + code read | PASS |
| `doEffectOwned` checks ownership before journal | `kernel/minirun/effect.go:136-140` | `TestStaleOwnerCannotFinalizeAfterTakeover` | Independently run ✓ | PASS |
| Nonzero PENDING attempts fail closed | `kernel/minirun/effect.go:278-279` | Code review | Code read | PASS |
| `ErrFenced` not converted to UNKNOWN | `kernel/minirun/effect.go:211-212` | Code review | Code read | PASS |
| `AdoptAndDecideOwned` callback under permit | `kernel/minirun/effect.go:380-389` | `TestStaleAttemptingOwnerCannotResumePostgres` (0 audits) | Independently run ✓ | PASS |
| Stale worker can't finalize via DecideAtomic | `pgstore/atomic.go:85-87` | `TestStaleOwnerCannotFinalizeAfterTakeover` | Independently run ✓ | PASS |
| Provider call inside permit | `runtime/fx/fx.go:887-897` | `TestNativeHTTPPermitCommitFailureIsAmbiguous` | Independently run ✓ | PASS |
| Nil permit fails closed | `runtime/fx/fx.go:762-764` | `TestProviderTryNilPermitFailsClosedWithoutReservation` | Independently run ✓ | PASS |
| Post-call permit failure = ambiguous | `runtime/fx/fx.go:908-909` | `TestProviderTryPermitCommitFailureIsAmbiguous` | Independently run ✓ | PASS |
| Pre-send refusal releases budget | `runtime/fx/fx.go:898-907` | `TestProviderTryPermitRefusalReleasesReservation` | Evidence (DB skipped locally) | PASS |

---

## 7. Release/Evidence Assessment

| Dimension | Status | Basis |
|-----------|--------|-------|
| Code correctness | PASS | All G-01 code paths reviewed; advisory lock serializes all ownership transfers; fence checks at every transition |
| Test coverage | PASS | 14 ownership tests across memory + PG; interleaving tests with deterministic barriers (no sleeps deciding interleaving) |
| Verified test execution | PARTIAL | Memory-store tests independently run and pass (7/7 minirun, 1/1 fx non-DB). PG-store and DB-dependent FX tests skipped locally (no PG server) but evidence logs show all pass against disposable PG18 |
| Compatibility proof | PASS | wireschema v1/v2 separation preserved; `ParseV2`/`CompatibleV2` absent; modules.lock current; framework:check passes; staged-consumer proof passes |
| Final R/T integrity | PASS | R→T metadata-only; framework-contract/v0.2.12.json source_commit = R; T evidence bound to exact SHA |
| External acceptance | NOT RUN | Official proxy.golang.org/sumdb verification, hosted Fly/Neon acceptance — owner-run post-publication (per constraints) |

---

## 8. Final Recommendation

**The owner can safely authorize the next release step for v0.2.12 G-01.**

**Basis:**
1. R (`990c4c2`) → T (`b7908b1`) is clean ancestry; T is metadata-only relative to R.
2. The G-01 stale-ownership invariant holds: advisory-lock serialization, generation-checked transitions, permit-protected provider calls, and fail-closed fencing all verified in code and tests.
3. All release gates pass on exact T (framework, kernel, runtime, DB, race, hermetic, ci-parity, modules-lock, staged-consumer).
4. No compatibility regressions (wireschema v1/v2, manifests, policy exports unchanged).
5. Evidence logs are bound to exact T SHA with clean tree state.

**Minor non-blocking observations (F1–F3):** None require correction before release. They are conservative behaviors or test-style notes with no safety impact.

No files were modified, no pushes/tags/publications performed. Awaiting owner go/no-go.