The advisory-lock pivot and all review corrections are implemented and passing focused memory/PG18 tests. I’m launching a fresh independent review of the revised diff while I finish the v0.2.12 release documentation and evidence records.

The second review confirmed the core ownership mechanism. I’ve now corrected the remaining metadata, documentation, shard-duration, and budget-cleanup items and am rerunning the full kernel PG18 and runtime lanes.

All implementation, tests, and release documentation are ready for the new R commit. I’m committing R now, then running the complete clean-R matrix and refreshing T metadata from that exact SHA.

Clean-R kernel (hermetic + all 66 PG18 shard tests) and runtime (hermetic, race, PG18 `515/0/5`) are green at R `cfc6bd3`. I’m running the release umbrellas and both published-baseline compatibility proofs now.

The clean-R hermetic umbrella now passes every gate except `frozen-diff`, which correctly flags the G-01 changes under `kernel/`. Since you explicitly authorized G-01 kernel remediation, I’m recording that owner decision for only the changed kernel paths in the repository’s ADR-0010 allowlist, then I’ll establish the final R again and rerun the umbrella.

The G-01 changes are now recorded against the repository’s ADR-0010 frozen-path approval mechanism, with the owner decision scoped to the exact changed kernel files. New R is `72aa3beca5278ba457bebbfdeb64ba6195fa6b9b`; I’m binding T metadata to it now.

Final T is `1edbe183c584292623bc4910168e8bce0e0b3537` (R `72aa3beca5278ba457bebbfdeb64ba6195fa6b9b`). I’m running the full clean-T verification matrix and writing all evidence outside the release tree.

The staged-consumer script now defaults to v0.2.12 and uses release-neutral labels. That tooling fix is committed as new R `990c4c23b4d38bef175046acfc9a43af772fbaaf`; I’m refreshing the final T metadata and report against it.

Independent re-review now reports **G-01 core PASS** with no remaining code or release-script blocker. Final T is `b7908b1142733347ea29c09eb0617a000a412ba3`; I’m rerunning and recording the complete clean-T matrix against that exact tree.

All final-T checks except the composed `framework:check` have passed at T `b7908b1` (kernel `219/62/7`, kernel PG18 66/66, runtime `180/327/5`, runtime PG18 `515/0/5`, race, both compatibility baselines, hermetic umbrella all green, PG18 release gate, CI parity, module lock, staged consumer). I’m running the final composed `framework:check` now.

Implemented and verified the G-01 remediation for Miniapp Studio v0.2.12 in the genuine checkout. The isolated `agent-runtime-commit` snapshot and published v0.2.11 artifacts were not modified, and no v0.2.12 push, tag, or publication was performed.

## 1. Baseline and release status

- **Workspace:** `/home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11`
- **Authoritative base:** `origin/main` `3a92249cc6c1cdba2941d073502ece7bf3b9a1f1` (merged v0.2.11 release tree)
- **Final branch:** `feat/v0.2.12-g01-pending-ownership`
- **Final R:** `990c4c23b4d38bef175046acfc9a43af772fbaaf`
- **Final T:** `b7908b1142733347ea29c09eb0617a000a412ba3`
- **Tree state:** clean at T.
- **Published v0.2.11:** untouched. New v0.2.12 tags/release have not been created.

## 2. Root cause

G-01 is the K5 `PENDING` ownership gap between `kernel_effects` and K6 `kernel_idempotency`:

- `kernel/minirun/effect.go:doEffectOwned` called unfenced `Journal.BeginAttempt`; a stale K6 generation could mutate `PENDING → ATTEMPTING` after another worker adopted ownership, or wedge the new owner with `ErrBadTransition`.
- `doEffectOwned` did not recheck `eff.Attempts != 0` before beginning.
- `kernel/minirun/effect.go:AdoptAndDecideOwned` constructed a `Fence` but did not check it before `effect.adopted` or `outcomeFn`; a stale owner could emit adoption evidence and invoke an attempt.
- `runtime/fx/fx.go` discarded the supplied `minirun.AttemptCtx` and passed the outer context to `runAttemptLoop`; there was no durable ownership permit at `Cap.Call`. A bare pre-call fence check would still race with takeover.
- K1/K6 already had `generation`, `lease_until`, `Adopt`, `Renew`, and `DecideAtomic`; K5 `BeginAttempt` simply did not use them.

The earlier BUG-C adoption path (`Attempts == 0` proof, `adoptPendingOrInProgress`) existed but did not provide stale-owner fencing.

## 3. Remediation and why it is the smallest correct fix

The fix reuses the existing K6 generation/lease authority and PostgreSQL transaction machinery; no new table or migration is required.

### Atomic ownership at the K5 transition

- Added additive `minirun.AtomicEffectBinder`:
  - `BeginAttemptAtomic(ctx, op, generation)`
- `kernel/pgstore/atomic.go` implements it in one tenant transaction:
  1. lock the K6 `kernel_idempotency` row first;
  2. verify it exists, is undecided, and matches the requested generation;
  3. run the shared K5 `beginAttemptTx` from `kernel/pgstore/effects.go` to lock/check K5 and write `PENDING → ATTEMPTING` plus the `kernel_attempts` row;
  4. require one affected K5 row and commit only after both K6 and K5 succeed.
- Memory uses `idempotency.Memory.WithGeneration`, holding the same mutex used by `Adopt`/`Renew` across the generation check and K5 transition.
- `doEffectOwned` now checks the fence before journal access, rejects `PENDING` with nonzero attempts, and uses `BeginAttemptAtomic`. `AdoptAndDecideOwned` runs `effect.adopted` and the attempt callback under the ownership/send permit, with no stale-window check-then-act.

### Durable send serialization

- Added additive `minirun.AtomicEffectSender`:
  - `WithSendPermit(ctx, op, generation, lease, fn)`
- PostgreSQL `Store.WithSendPermit`:
  - acquires a transaction-scoped advisory lock on the effect identity (`"fx-send\x1f"+tenant+"\x1f"+namespace`, operation key);
  - `IdempotencyStore.Adopt` acquires the **same advisory lock** before changing generation;
  - checks the K6 row exists, is undecided, generation matches, and `lease_until > clock_timestamp()`;
  - invokes the provider callback while the permit is held;
  - before releasing, transactionally refreshes `lease_until = clock_timestamp() + lease` under the same generation;
  - uses bounded detached cleanup contexts for rollback/commit on every exit path.
- Healthy `Renew` does **not** take the send advisory lock, so renewal continues during long provider calls and does not falsely report ownership loss.
- Memory `WithSendPermit` acquires its per-key permit **before** checking generation, verifies the live lease on entry, refreshes the lease before release, and shares that permit with `Memory.Adopt`.
- `AttemptCtx.WithSendPermit` and `runtime/fx.oneProviderTry` wrap the actual provider invocation. Pre-send permit refusal releases budget reservations with a bounded detached context and marks `provider_calls=0`. If the provider call began and permit commit/reporting fails, the result is ambiguous and is never marked no-send.
- Native `AttemptHTTP` and direct `AttemptCtx.WithSendPermit` callbacks record post-send permit commit failure as ambiguous `UNKNOWN`.

### Preserved boundaries

- No database migration or persisted schema change.
- Published v0.2.11 `wireschema` surface preserved exactly: `SchemaV2`, `NodeV2`, `OfV2`, `ValidateV2`; `ParseV2`/`CompatibleV2` remain absent; v1 `Schema` retains `Parse`, `Compatible`, `Marshal`, `Fingerprint`.
- `spec/validate.go`’s separate read-only G-01 gate (`effectRisk` and `externalWrites`) was not silently changed; lifting it requires an owner-approved MiniappSpec write-policy vocabulary and is documented as a remaining limitation.
- F1 remains open and untouched.
- CHASE-specific code was not added.

## 4. Files and contracts changed

Core implementation:

- `kernel/idempotency/idempotency.go` — `GenerationGuard`, `SendPermitGuard`, `Memory.WithGeneration`, `Memory.WithSendPermit`, permit-aware `Adopt`, lease refresh.
- `kernel/minirun/atomic.go` — `AtomicEffectBinder`, `AtomicEffectSender`, memory decider implementations.
- `kernel/minirun/context.go` — `AttemptCtx.WithSendPermit`, nested-permit/ambiguity state, send-permit-wrapped `AttemptHTTP`.
- `kernel/minirun/effect.go` — fenced `doEffectOwned`, PENDING attempts guard, fenced `AdoptAndDecideOwned`, ownership-loss handling, attempt callback under permit.
- `kernel/minirun/lease.go` — retained standard renewal behavior (advisory permit does not contend with `Renew`).
- `kernel/pgstore/atomic.go` — `BeginAttemptAtomic`, `WithSendPermit`, `lockSendPermitTx`, rollback/commit cleanup, rollback test seam.
- `kernel/pgstore/effects.go` — shared `beginAttemptTx` and conditional-row check.
- `kernel/pgstore/pgstore.go` — `Adopt` acquires the same advisory send lock.
- `runtime/fx/fx.go` — AttemptCtx propagation, permit around `Cap.Call`, nil-permit fail-closed ordering, detached budget cleanup, ambiguity handling.
- `kernel/kerneltest/idempotency_guard.go` and wrappers — forward memory guards through test wrappers.
- `kernel/kerneltest/surface_test.go` — allows the reviewed additive `AttemptCtx.WithSendPermit` method.
- `kernel/testdata/exports.txt` — regenerated for additive exported APIs.

Permanent tests:

- `kernel/minirun/g01_ownership_test.go`
- `kernel/pgstore/g01_ownership_test.go`
- `runtime/fx/g01_ownership_test.go`
- Updated `kernel/minirun/effect_detach_test.go`, `kernel/pgstore/pending_adopt_test.go`, `kernel/kerneltest/{bounds,compose,fences,lifecycle}.go`, `runtime/fx/fx_test.go`.

Release/governance:

- `Taskfile.kernel.yml`, `Taskfile.runtime.yml`, `scripts/kernel/shards.json`, `scripts/kernel/shards-durations.json`
- `scripts/release/compat-v0210.sh`, `scripts/release/staged-consumer.sh`, `scripts/release/frozen-allow.txt`
- `cmd/frameworkgen/main.go`, `framework-contract/v0.2.12.json`, `modules.lock`
- `docs/release-v0.2.12.md`, `docs/architecture/freeze-guidance.md`
- `AGENTS.md`, `AGENTS_FRAMEWORK.md`, `AGENTS_GUIDELINES.md`, `README.md`, `SKILLS.md`
- `plans/v0.2.12/g01-evidence-matrix.md`, `plans/v0.2.12/release-report.md`

## 5. Adversarial test matrix

All 15 prompt9 cases are mapped in `plans/v0.2.12/g01-evidence-matrix.md`. Key proofs:

| Case / invariant | Test |
|---|---|
| Normal acquisition/completion | `TestPendingAdoptExpired`, `TestPendingAdoptPostgres`, `TestStalePendingOwnerCannotBeginPostgres` |
| Concurrent acquisition | `TestPendingConcurrentAdopters`, `TestPendingConcurrentAdoptersPostgres`, `TestDoEffectFences*/key-honoring-single-charge` |
| Stale reclaim | `TestStaleOwnerCannotBeginPending`, `TestStalePendingOwnerCannotBeginPostgres` |
| Original resumes after transfer | `TestStaleOwnerCannotBeginPending`, `TestStalePendingOwnerCannotBeginPostgres`, `TestSendPermitBlocksTakeoverAndRenewalStaysHealthyPostgres` |
| Stale finalize | `TestStaleOwnerCannotFinalizeAfterTakeover`, `TestStaleOwnerCannotResumeAttempting`, `TestStaleAttemptingOwnerCannotResumePostgres`, existing `CheckAtomicRace/stale-gen-refused` |
| Crash before action | `TestPendingAdoptExpired`, `TestNoRowAdoptExpired`, PG mirrors |
| Crash after possible external action | `TestFxUnknownHeldNoResend`, `TestFxKeylessAdoptReentryHolds`, `TestFxKeylessKillAdoptHolds`, `TestFKillAmbiguousEffect`, existing keyless-unknown tests |
| Duplicate/retry | Existing K5/K6/fx replay and retry suites |
| Concurrent renewal/expiry/transfer | `TestSendPermitHeldBeyondLeaseThirdPostgres`, `TestTakeoverCannotRaceBetweenPermitAndCallbackPostgres`, existing `TestPauseBetweenVerifyAndDecide` |
| Cancellation during transfer | `TestPendingBeginCanceledDuringTransfer`, `TestPendingBeginCanceledPostgres`, existing cancel lifecycle suite |
| Rollback during acquisition/finalization | `TestBeginAttemptAtomicRollbackPostgres` (failure after K5 update + attempt insert; asserts K5/K6 rollback; retry succeeds), existing `TestBundleHookErrorRollsBack` |
| Multiple workers/processes | New PG A/B tests plus existing PG concurrency and child-process kill tests |
| Repeated recovery | Existing redrive/reconcile suites plus repeated stale-owner refusal |
| Read-only behavior | Existing `TestLoadTxRefusesWrite`, `TestQueryCommitReadOnly`, read-capability tests |
| Mutating operations disabled without record-once | Existing agent durable-tool refusal suite |

Additional targeted proofs:

- `TestStaleOwnerCannotAcquireSendPermitAfterTakeoverPostgres` — when B adopts first, A cannot acquire a send permit or reach the provider callback.
- `TestWithSendPermitBlocksTakeoverAndRefreshesLeasePostgres` — permit blocks takeover; lease refresh precedes release.
- `TestTakeoverCannotRaceBetweenPermitAndCallbackPostgres` — takeover cannot slip into the check-to-audit/callback window.
- `TestNativeHTTPPermitCommitFailureIsAmbiguous`, `TestDirectWithSendPermitCommitFailureIsAmbiguous`, `TestProviderTryPermitCommitFailureIsAmbiguous` — provider success followed by permit commit failure is `UNKNOWN`/ambiguous, never no-send.
- `TestProviderTryPermitRefusalReleasesReservation` — canceled attempt context still releases reservation through a bounded detached cleanup context.
- `TestProviderTryNilPermitFailsClosedWithoutReservation` — nil permit returns before any reservation/provider work.

## 6. PostgreSQL 18 and race-test evidence

All final-T commands ran on clean T `b7908b1142733347ea29c09eb0617a000a412ba3`. Evidence is under `/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-T/`.

| Command | Result |
|---|---|
| `task kernel:test` | **PASS** — `pass=219 skip=62 pkskip=7`; exit 0 |
| `KERNEL_PG18_TEST_URL=<disposable PG18> task kernel:test:db` | **PASS** — `shard-guard: exact-set OK (66 tests, 9 shards)`; all 9 shards `exit=0`; exit 0 |
| `task runtime:test` | **PASS** — `pass=180 skip=327 pkskip=5`; exit 0 |
| `TEST_MINIAPP_DATABASE_URL=<disposable PG18> task runtime:test:db` | **PASS** — `pass=515 skip=0 pkskip=5`; exit 0 |
| `task runtime:test:race` | **PASS** — exit 0 |
| `EVIDENCE_DIR=<external> task release:gates:hermetic` | **PASS** — all 15 gates green including `frozen-diff`; exit 0 |
| `task release:gates:db -- --evidence-dir <external>` | **PASS** — root `pass=328 fail=0 skip=3`; runtime `pass=515 skip=0 pkskip=5`; exit 0 |
| `task framework:check` | **PASS** — exit 0 |
| `task release:gates:ci-parity` | **PASS** — exit 0 |
| `task release:compat:v0210` | **PASS** — actual published v0.2.10 root module, sum `h1:w3p3zSXq3puYwfbBym4iu5BkA4WWKuQCTqmVPAtKfhU=` |
| `task release:compat:v0211` | **PASS** — actual published v0.2.11 root module, sum `h1:1lA3X6mszfzr/FNB/fL03wQLzc+SpQPKnoOwbBoU3Jo=` |
| `task release:modules-lock:verify -- --release v0.2.12` | **PASS** — `moduleslock: lock is current` |
| `STAGED_CONSUMER_EVIDENCE_DIR=<external> task release:staged-consumer` | **PASS** — five staged v0.2.12 archives, empty caches, file GOPROXY, no `replace`; exit 0 |

`release:gates:hermetic` log: `/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-T/release-gates-hermetic.log`  
`framework:check` log: `/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-T/framework-check.log`  
Staged-consumer log: `/home/chaschel/Documents/go/worktrees/v0212-evidence/clean-T/staged-consumer/staged-consumer-v1.log`

The scoped `scripts/release/frozen-allow.txt` entry records the owner-authorized G-01 kernel paths; `frozen-diff` passes on final T.

## 7. Independent review

The first independent review found eight issues; all were corrected:

1. PostgreSQL permit lease refresh and entry check used transaction-start `now()`; changed to `clock_timestamp()`.
2. Direct `AttemptCtx.WithSendPermit` did not mark post-send permit commit failure ambiguous; fixed via `sendState`.
3. Check-then-act before adoption audit/attempt callback; both now run under the send permit.
4. Nil-permit branch could leak a budget reservation; check moved before reservation.
5. `BeginAttemptAtomic` cleanup used caller context; now bounded detached rollback/commit.
6. Historical manifests broke from `policy/conformance.json` edits; conformance file reverted unchanged.
7. Compatibility script labels/evidence paths and shard duration metadata were incomplete; fixed.
8. Stale row-lock comments were corrected and the kernel export golden regenerated.

Final independent re-review verdict: **G-01 core PASS; no remaining code or release-script blocker.** It required final clean-T evidence and the completed evidence matrix; both are now present.

## 8. Remaining limitations / NOT RUN

- `spec/validate.go` still requires G-01 read-only policy (`effectRisk` above read and `externalWrites != "disabled"` are rejected). Changing that needs an owner-approved MiniappSpec write-policy vocabulary and was not silently bundled into this fix.
- F1 operator session issuance remains open and out of scope.
- Hosted Fly/Neon acceptance and live provider/voice tests are **NOT RUN**; ElevenLabs streaming remains deferred.
- Official v0.2.12 `proxy.golang.org` / `sum.golang.org` verification is **NOT RUN** because v0.2.12 has not been tagged or published.
- Explicit lifecycle operations (`DoRetry`, `DoResolve`, `DoReconcile`) remain separately authorization-gated; worker effect ownership and sends are the K6-fenced scope documented in the release notes.
- No v0.2.12 push, PR, tag, or GitHub Release was performed.

## 9. v0.2.12 release readiness and exact commit

- **Ready for release-candidate authorization:** yes, on branch `feat/v0.2.12-g01-pending-ownership`.
- **Final verified R:** `990c4c23b4d38bef175046acfc9a43af772fbaaf`
- **Final release record T:** `b7908b1142733347ea29c09eb0617a000a412ba3`
- **T tree:** clean; generated metadata/report changes only relative to R.
- **Working tree:** clean.
- **Isolated review snapshot:** unchanged (`target_diff_sha256=4d13f6c7ef3569dcef14d27517380cf2f60705b010641eb1952309d49a34058a`).

## 10. Explicit G-01 verdict

**PASS** for the framework G-01 ownership remediation and its independent review.

The complete v0.2.12 release is **prepared and locally verified but not yet published**; tagging, pushing, and publication remain a separate owner-authorized action.