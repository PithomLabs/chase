Context
The current task is to plan and implement the G-01 remediation for Miniapp Studio v0.2.12 (prompt9.md), using the genuine checkout at /home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11 and leaving the isolated agent-runtime-commit snapshot untouched. v0.2.11 is already published; this work must prepare v0.2.12 without breaking the published v0.2.11 public contract.

Verified baseline and root cause
The genuine checkout is on branch feat/v0.2.11-framework-freeze at v0.2.11 release record T 6817645a4c786d9befc383127287156489252c52; origin/main is 3a92249cc6c1cdba2941d073502ece7bf3b9a1f1 (merge of PR #29) with the same tree. There is no v0.2.12 branch, tag, or artifact yet.
G-01 is about the Kernel K5 effect-journal state PENDING = "PENDING" in kernel/journal/journal.go / kernel_effects, not the lowercase pending states in durable workflows, approvals, or grants.
The authoritative execution ownership store is Kernel K6 kernel_idempotency (generation, lease_until, claimed_at, completed, failed). K5 kernel_effects has no owner/generation column. The existing BUG-C adoption path allows an expired K6 claim to reclaim a never-started PENDING op only when Attempts == 0, but it does not close G-01.
Concrete stale-owner gaps:
kernel/minirun/effect.go: doEffectOwned calls unfenced s.Journal.BeginAttempt after K5 Open; a stale generation can mutate PENDING → ATTEMPTING after another worker has adopted ownership, or wedge the new adopter with ErrBadTransition. The PENDING branch also lacks the Attempts != 0 fail-closed check used by doEffectUnheld.
kernel/minirun/effect.go: AdoptAndDecideOwned creates a Fence but does not call Fence.Check before emitting effect.adopted or invoking outcomeFn; a stale owner observing ATTEMPTING can enter the attempt path.
runtime/fx/fx.go: execute discards the minirun.AttemptCtx and calls runAttemptLoop(ctx, ...) with the outer context. oneProviderTry does not check the K6 fence before call.Cap.Call at the provider boundary. A stale owner can therefore issue a provider call even though DecideAtomic later rejects finalization.
Existing tests cover expired-lease adoption and Fence.Check after adoption, but not the critical sequence: Worker A acquires, becomes stale, Worker B takes ownership and proceeds, then Worker A resumes and tries to begin/execute/finalize.
Implementation plan
1. Establish the v0.2.12 branch and baseline
In the genuine checkout:

Create a new branch from origin/main (3a92249...), leaving feat/v0.2.11-framework-freeze, tag objects, the isolated snapshot, and published v0.2.11 untouched.
Preserve existing v0.2.11 public contracts, including wireschema.SchemaV2/NodeV2/OfV2/ParseV2/ValidateV2/CompatibleV2/Marshal/Fingerprint. The production inventory shows only SchemaV2/NodeV2/OfV2/ValidateV2 and one internal byte-count use of Marshal; ParseV2, CompatibleV2, and Fingerprint have no non-test production callers. Removing them would be a breaking public API change in v0.2.12, so retain them and document the in-memory-only decision and call-site evidence rather than expanding them.
2. Fix atomic PENDING ownership fencing
2.1 Add an additive fenced-begin capability
Files:

kernel/minirun/atomic.go
kernel/minirun/minirun.go
kernel/pgstore/atomic.go
kernel/pgstore/effects.go
Changes:

Add an exported AtomicEffectBinder interface in kernel/minirun/atomic.go alongside the existing AtomicEffectDecider:
BeginAttemptAtomic(ctx context.Context, op Key, generation int64) (journal.Attempt, error)
Implement it on memoryDecider by locking the decider mutex, looking up the K6 claim, refusing completed || failed || generation mismatch with idempotency.ErrFenced, then calling the K5 begin transition.
Implement it on *pgstore.Store in kernel/pgstore/atomic.go using one tenant-armed transaction:
lock K6 kernel_idempotency row FOR UPDATE (K6 first, matching DecideAtomic lock order);
require row exists and !completed && !failed && generation == requested generation, else return idempotency.ErrNoClaim / idempotency.ErrFenced;
perform the existing K5 PENDING → ATTEMPTING transition and kernel_attempts insert inside the same transaction via a shared helper factored from JournalStore.BeginAttempt in kernel/pgstore/effects.go;
check RowsAffected() == 1 on the conditional K5 update; commit only after both K6 verification and K5 mutation succeed.
Keep journal.Store.BeginAttempt as the low-level unfenced K5 primitive for existing raw conformance tests; production minirun will require the fenced binder. doEffectOwned will type-assert s.Atomic to AtomicEffectBinder and fail closed if absent.
2.2 Enforce fencing in doEffectOwned and AdoptAndDecideOwned
File: kernel/minirun/effect.go

Changes:

In doEffectOwned, create the idempotency.Fence before journal access and check it before Journal.Open; ownership loss must stand down without creating or mutating K5 state.
In the StatePending branch, reject eff.Attempts != 0 with EffectInProgressError (same fail-closed safety proof as doEffectUnheld), then call BeginAttemptAtomic with kout.Generation instead of unfenced BeginAttempt.
If BeginAttemptAtomic returns idempotency.ErrFenced, return an ownership-loss error directly rather than mapping to EffectUnknownError, so a stale worker cannot trigger auto-reconciliation of another owner’s state.
In AdoptAndDecideOwned, call fence.Check(ctx) immediately after constructing the fence, before the effect.adopted audit event, renewal, or outcomeFn. A stale generation must not emit adoption evidence or invoke the attempt function.
Preserve existing terminal replay, authorization recheck, atomic decide, UNKNOWN quarantine, and read-only behavior.
3. Propagate the fenced attempt context through runtime/fx
File: runtime/fx/fx.go (and affected test call sites)

Changes:

Change the minirun.DoEffect attempt closure in execute to receive and use the provided minirun.AttemptCtx, rather than discarding it and passing the outer ctx:
run runAttemptLoop under the attempt context (so lease-loss cancellation reaches the K7 retry loop and provider call);
pass actx.Checker() into runAttemptLoop/oneProviderTry.
In oneProviderTry, check the fence:
at attempt entry, before budget/authorization side effects;
immediately before call.Cap.Call, after any budget reservation, releasing the reservation on fence loss;
on fence failure return a no-send result with the existing provider_calls=0 marker and do not call the provider.
Update the existing direct runAttemptLoop test call to the new signature. Preserve existing K7 retry, UNKNOWN reconciliation, keyless no-refire, and budget/credential behavior.
4. Add permanent adversarial tests and map all prompt9 invariants
Add tests in:

kernel/minirun/effect_pending_adopt_test.go
kernel/pgstore/pending_adopt_test.go
runtime/fx/fx_test.go / new runtime/fx/stale_owner_test.go
Required test cases and coverage mapping:

Prompt9 case	Implementation/test
1 normal acquisition/completion	Existing TestPendingAdoptExpired, TestPendingAdoptPostgres, plus new normal-A/B cases
2 two workers concurrently acquire	Existing TestPendingConcurrentAdopters / TestPendingConcurrentAdoptersPostgres
3 stale worker reclaim	New stale-owner tests plus existing adopt tests
4 original resumes after transfer	New critical test in memory and real PG: A blocks after claim, B adopts and runs, A resumes and must not begin or execute
5 stale original attempts finalize	New stale-owner tests plus existing CheckAtomicRace/stale-gen-refused and TestPauseBetweenVerifyAndDecide
6 crash before action	Existing TestPendingAdoptExpired / TestNoRowAdoptExpired and PG mirrors
7 crash after external action before durable result	Existing TestFxUnknownHeldNoResend, TestFxKeylessAdoptReentryHolds, TestFxKeylessKillAdoptHolds, TestFKillAmbiguousEffect
8 duplicate requests/retries	Existing K6/K5/fx duplicate suites
9 concurrent renewal/expiry/transfer	Existing renewal/fence suites plus new blocked-begin tests
10 cancellation while ownership changes	New cancellation-during-blocked-begin test plus existing cancel suites
11 transaction rollback during acquisition/finalization	Existing TestBundleHookErrorRollsBack; add TestBeginAttemptAtomicRollbackPostgres using a test seam after K6 verification to prove K5/K6 rollback
12 multiple workers/processes racing	Existing PG concurrency suites and kill/restart child-process tests, plus new A/B PG race test
13 repeated recovery after partial failures	Existing redrive/reconcile suites plus repeated stale-owner refusal assertions
14 read-only behavior	Existing TestLoadTxRefusesWrite, TestQueryCommitReadOnly, agent read tests
15 mutating ops disabled absent record-once	Existing runtime/execb durable-tool refusal tests; do not enable mutating agent tools
Concrete new test names to add (adapt to existing helper style; no sleeps as primary synchronization):

Memory: TestStaleOwnerCannotBeginPending, TestStaleOwnerCannotResumeAttempting, TestPendingBeginCanceledDuringTakeover
PostgreSQL: TestStalePendingOwnerCannotBeginPostgres, TestStaleAttemptingOwnerCannotResumePostgres, TestBeginAttemptAtomicRollbackPostgres
Runtime fx: TestProviderTryRefusesLostOwnership, TestFxStaleOwnerCannotCallProviderPostgres
Update scripts/kernel/shards.json for every new kernel/pgstore test, and update policy/conformance.json fencing references to include the new proof tests. Recalculate exact count pins in Taskfile.kernel.yml, Taskfile.runtime.yml, and any affected production code after actual runs.

5. Version, documentation, and G-01 release preparation
Create/update:

docs/release-v0.2.12.md:
target v0.2.12, G-01 root cause and fix, ownership model, accepted behavior changes, migration/rollback (no database migration), evidence references;
explicit limitation that the declarative MiniappSpec read-only gate (spec/validate.go rejecting draft/reversible/irreversible and externalWrites != "disabled") is not changed in this remediation because the prompt does not authorize a new MiniappSpec write policy vocabulary; record the exact owner decision needed before lifting it;
explicit note that published v0.2.11 wireschema.SchemaV2 public API remains intact and is documented as in-memory-only.
docs/architecture/freeze-guidance.md: add v0.2.12 freeze status and G-01 closure evidence/state while preserving v0.2.11 history; retain only bug/security/reliability/compat/doc fixes.
AGENTS.md, AGENTS_GUIDELINES.md, README.md, SKILLS.md: update current G-01 open/disabled statements only after tests pass; keep F1 open and untouched.
cmd/frameworkgen/main.go: update defaults to v0.2.12 and generate framework-contract/v0.2.12.json; keep v0.2.11 manifest unchanged.
modules.lock: regenerate canonically for v0.2.12 only after final content is fixed; do not hand-edit.
plans/v0.2.12/ (or equivalent release record): G-01 evidence matrix mapping each invariant to implementation location, test, result, artifact, and verdict; record exact R/T SHAs, commands, pass/skip/pkskip counts, PG18 and race evidence, and owner handoff.
Update policy/conformance.json and any API/export goldens that legitimately change (kernel/testdata/exports.txt for the additive AtomicEffectBinder API).
The compatibility proof for v0.2.12 should use the actual published v0.2.11 root module (sum already verified as h1:1lA3X6mszfzr/FNB/fL03wQLzc+SpQPKnoOwbBoU3Jo=) in addition to retaining the existing v0.2.10 baseline proof; do not claim nested v0.2.10/v0.2.11 tags that are not published.

6. Extension governance deliverables
Reuse and update the existing canonical docs added in v0.2.11:

docs/architecture/library-extensions.md — architecture specification for provider-neutral operations, contracts/adapters/credentials separation, SDK confinement, honest provider declarations, management-plane separation, ordinary independently versioned Go modules, and no plugin runtime.
docs/architecture/provider-integrations.go / provider-integrations.md — complete inventory of existing model providers (runtime/agent/providers.go), voice providers (runtime/voice), connector SDK categories (policy/boundary.go), t1/providerkit, and the absence of a production vector-store integration; classify each and record the incremental migration sequence.
Keep existing providers in place; do not remove any provider merely because it is a candidate for future extraction.
Update dependency-boundary tests/policy so provider SDKs remain forbidden in Studio core and are allowed in application/extension libraries:
reuse runtime/agent/eino_boundary_test.go, runtime/voice/voice_boundary_test.go, policy/provider_sdk_boundary_test.go, and policy/boundary.go;
verify the representative extension path is permitted without adding a new core capability;
because the owner did not authorize Milestone 2 implementation, record the representative extension as deferred while still delivering the architecture specification, inventory, public API inventory, and migration plan.
Public API inventory: document all frozen module surfaces and golden files in docs/release-v0.2.12.md (root spec/connector, wireschema standalone freeze; sdk; kernel; t1; runtime), including the new additive AtomicEffectBinder/BeginAttemptAtomic contract.
7. Final verification and R/T discipline
Before claiming completion:

Run focused tests and all full gates on a clean R in the genuine checkout, with external evidence under /home/chaschel/Documents/go/worktrees/v0212-evidence/clean-R (or equivalent):
go test ./wireschema -count=1
cd runtime && go test ./agent ./execb -count=1
task kernel:test, task runtime:test, task runtime:test:db
cd runtime && go test -race ./... -count=1
task release:gates:hermetic
task release:gates:db
task framework:check
task release:gates:ci-parity
task policy:check, task sdk:test, task release:catalogue-lock
task release:compat:v0210 and the new published-v0.2.11 compatibility check if added
go run ./cmd/frameworkgen -root . -release v0.2.12 -check
task release:modules-lock:verify -- --release v0.2.12
task release:staged-consumer at clean T
Commit implementation/tests/docs as new R, regenerate framework-contract/v0.2.12.json with source_commit = R, regenerate modules.lock canonically, commit metadata/reports as new T with no implementation changes.
Re-run clean-T compatibility, staged-consumer, hermetic release umbrella, PostgreSQL release DB gate, CI parity, framework check, manifest check, and module-lock verification. Store T-named logs outside T so T stays immutable.
Do not tag, publish, push, or claim v0.2.12 released without explicit owner authorization and all gate results. If something fails, stop and report FAIL/BLOCKED rather than weakening checks.
Explicitly verify and report:
stale Worker A cannot begin a PENDING op after Worker B adopts;
stale Worker A cannot invoke an attempt or finalize after takeover;
ambiguous external outcomes remain UNKNOWN and are not blindly repeated;
no provider SDK was added to core;
isolated snapshot remains unchanged.