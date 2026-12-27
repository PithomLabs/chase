Context
This is the G-01 remediation for Miniapp Studio v0.2.12 (prompt9.md). It must run in the genuine checkout at /home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11, leaving the isolated agent-runtime-commit snapshot untouched. The current genuine checkout is at v0.2.11 release record 6817645a4c786d9befc383127287156489252c52; origin/main is 3a92249cc6c1cdba2941d073502ece7bf3b9a1f1 with the same tree.

The verified root cause is in the Kernel K5/K6 effect path:

kernel_effects stores K5 state PENDING = "PENDING" in kernel/journal/journal.go / kernel/pgstore/effects.go.
K6 ownership is stored separately in kernel_idempotency (generation, lease_until, claimed_at, completed, failed) in kernel/idempotency/idempotency.go and kernel/pgstore/pgstore.go.
kernel/minirun/effect.go (doEffectOwned) mutates PENDING → ATTEMPTING via unfenced Journal.BeginAttempt; a stale generation can mutate K5 after another worker adopts ownership or wedge the new adopter.
AdoptAndDecideOwned creates a Fence but never checks it before emitting effect.adopted or invoking outcomeFn.
runtime/fx/fx.go discards the provided minirun.AttemptCtx and passes the outer context to runAttemptLoop; oneProviderTry does not check the K6 fence immediately before call.Cap.Call. A stale owner can therefore issue a provider call even though finalization is later rejected.
Existing tests cover expired-lease adoption and a post-adoption Fence.Check, but not: Worker A acquires, becomes stale, Worker B adopts and proceeds, then Worker A resumes and attempts to begin/execute/finalize.
v0.2.11's actual wireschema surface is SchemaV2, NodeV2, OfV2, and ValidateV2 for in-memory agent tool descriptions. ParseV2 and CompatibleV2 are already absent; Parse, Compatible, Marshal, and Fingerprint are the v1 Schema API. The plan preserves that published surface exactly and does not reintroduce removed v2 parser/compatibility functions.

Implementation plan
1. Branch and baseline
Create a new branch from origin/main (3a92249...) in the genuine checkout, leaving feat/v0.2.11-framework-freeze, the v0.2.11 tags/T, and the isolated snapshot untouched.
Preserve v0.2.11 public APIs and persisted v1 schema bytes.
Use Taskfile targets for all routine build/test/race/database/validation/release steps.
2. Atomic K5 ownership guards
2.1 Atomic fenced begin in Postgres
Files:

kernel/minirun/atomic.go
kernel/pgstore/atomic.go
kernel/pgstore/effects.go
Add an additive AtomicEffectBinder interface in kernel/minirun/atomic.go:
BeginAttemptAtomic(ctx context.Context, op Key, generation int64) (journal.Attempt, error)
Implement BeginAttemptAtomic on *pgstore.Store in kernel/pgstore/atomic.go:
validate op and positive generation;
open one tenant-armed transaction;
lock K6 kernel_idempotency row FOR UPDATE first (matching DecideAtomic K6→K5 lock order);
require the row exists and !completed && !failed && generation == requested;
call a shared beginAttemptTx helper factored from JournalStore.BeginAttempt in kernel/pgstore/effects.go to perform the K5 PENDING → ATTEMPTING update and kernel_attempts insert in the same transaction;
require RowsAffected() == 1 on the conditional K5 update;
commit only after both K6 verification and K5 writes succeed.
Keep journal.Store.BeginAttempt as the low-level raw K5 primitive; production minirun requires the fenced binder and fails closed if absent.
2.2 In-memory binder synchronization
The memory path must not use a separate decider mutex around separate K6 and K5 calls, because idempotency.Memory.Adopt uses the K6 store's own mutex and can interleave between lookup and K5 mutation.

Files:

kernel/idempotency/idempotency.go
kernel/minirun/atomic.go
kernel/kerneltest test wrappers as needed
Changes:

Add an exported GenerationGuard interface and implement func (m *Memory) WithGeneration(ctx context.Context, k Key, generation int64, fn func() error) error on idempotency.Memory. The method locks m.mu once, verifies the K6 record exists, is undecided, and has the requested generation, then runs fn while holding that same mutex.
memoryDecider.BeginAttemptAtomic uses WithGeneration so concurrent Adopt/Renew cannot change generation between the check and K5 BeginAttempt.
memoryDecider.DecideAtomic also uses WithGeneration so memory tests establish stale-finalization safety, not just Postgres tests.
If Stores.Idempotency does not implement GenerationGuard, the memory decider fails closed with an explicit error.
Update kernel/kerneltest wrappers around idempotency.Store (renewFailStore, renewCountStore, delayRenewStore, delayIdempotencyStore) to forward WithGeneration when the wrapped store supports it. This keeps existing fence/delay tests exercising the real memory path.
Keep the decider's existing serialization as needed, but the K6 store lock must be the lock held across check plus K5 transition.
2.3 Enforce fencing in doEffectOwned and AdoptAndDecideOwned
File: kernel/minirun/effect.go

In doEffectOwned:
create the idempotency.Fence before journal access and check it before Journal.Open; ownership loss must stand down without creating or mutating K5 state;
in the StatePending branch, reject eff.Attempts != 0 with EffectInProgressError (same proof as doEffectUnheld);
call BeginAttemptAtomic(ctx, spec.Op, kout.Generation) instead of unfenced BeginAttempt;
on idempotency.ErrFenced, return an ownership-loss error directly rather than mapping to EffectUnknownError so a stale worker cannot trigger auto-reconciliation of another owner's state;
preserve the post-begin fence check, renewal loop, authorization recheck, and atomic decide.
In AdoptAndDecideOwned:
call fence.Check(ctx) immediately after constructing the fence, before effect.adopted, renewal, or outcomeFn;
stale generations must not emit adoption evidence or invoke the attempt function.
Preserve existing terminal replay, UNKNOWN quarantine, read-only behavior, and DecideAtomic checks.
3. Propagate the attempt context and fence into runtime/fx
File: runtime/fx/fx.go

Change the minirun.DoEffect attempt closure in execute to receive and use minirun.AttemptCtx instead of discarding it:
pass the attempt context into runAttemptLoop so lease-loss cancellation reaches the K7 loop and the provider call;
pass actx.Checker() into runAttemptLoop / oneProviderTry.
In oneProviderTry:
check the fence at attempt entry, before budget/authorization side effects;
check the fence again immediately before call.Cap.Call, after any budget reservation;
on fence loss return a no-send result with the existing provider_calls=0 marker and do not invoke the provider.
If fence loss occurs after a budget reservation and the attempt context is already canceled, release the reservation using a bounded detached cleanup context (context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second) or equivalent consistent with existing record-decision cleanup). Do not reuse the canceled attempt context for cleanup.
Update direct test callers of runAttemptLoop to the new signature. Preserve K7 retry, keyless no-refire, UNKNOWN reconciliation, and budget/credential behavior.
4. Permanent adversarial tests
Add tests in:

kernel/minirun/effect_pending_adopt_test.go
kernel/pgstore/pending_adopt_test.go
runtime/fx/fx_test.go and/or a new runtime/fx/stale_owner_test.go
New focused tests (names may be adapted to existing style):

Memory:
TestStaleOwnerCannotBeginPending — A holds generation 1, is paused before fenced begin; B adopts generation 2 and runs; A resumes and must not begin/execute/finalize.
TestStaleAttemptingOwnerCannotResume — A holds generation 1 and observes ATTEMPTING after B owns generation 2; A must not emit adoption audit or invoke its attempt function.
TestPendingBeginCanceledDuringTakeover — cancellation while ownership is changing leaves safe recoverable state and executes nothing stale.
PostgreSQL 18:
TestStalePendingOwnerCannotBeginPostgres — real PG, deterministic barrier: A claims generation 1 and blocks inside BeginAttemptAtomic; B adopts generation 2 and confirms; A resumes and is refused; assert A attempts 0, B attempts 1, persisted K5 confirmed, K6 generation 2.
TestStaleAttemptingOwnerCannotResumePostgres — A holds generation 1 while B owns generation 2 and has begun; A observes ATTEMPTING, must be refused before attempt/adoption audit; persisted state unchanged by A.
TestBeginAttemptAtomicRollbackPostgres — inject failure after the K5 state update and kernel_attempts insert but before commit; assert K5 remains PENDING with zero attempts and K6 ownership (generation, completed/failed, lease) is unchanged; then clear the fault and complete successfully.
Runtime fx:
TestProviderTryRefusesLostOwnership — a failing checker at entry and between reservation and provider call yields zero Cap.Call invocations and the no-send marker.
TestProviderTryFenceLossReleasesReservation — fence loss after a budget reservation with an already-canceled attempt context still releases the reservation via a non-canceled bounded cleanup context; assert the reservation authority observed Release once with a live context.
Optional PG test TestFxStaleOwnerCannotCallProviderPostgres for the full driver/capability path if the test harness permits deterministic blocking without sleeps.
The test matrix must explicitly map all 15 prompt9 cases to the implementation location, test name, execution result, evidence artifact, and conclusion in plans/v0.2.12/ (or equivalent release evidence):

1 normal acquisition/completion; 2 concurrent acquisition; 3 stale reclaim; 4 original resumes after transfer; 5 stale finalize; 6 crash before action; 7 crash after external action before durable result; 8 duplicate/retry; 9 concurrent renewal/expiry/transfer; 10 cancellation during ownership change; 11 transaction rollback during acquisition/finalization; 12 multiple workers/processes racing; 13 repeated recovery after partial failures; 14 read-only behavior; 15 mutating operations disabled where record-once/replay is absent.

Update scripts/kernel/shards.json with every new kernel/pgstore test name. Update policy/conformance.json fencing references if applicable. Recalculate exact count pins in Taskfile.kernel.yml, Taskfile.runtime.yml, and any affected Taskfile after actual runs.

5. Version, docs, and G-01 release preparation
Create/update:

docs/release-v0.2.12.md:
v0.2.12 target, G-01 root cause and fix, ownership/fencing model, accepted behavior changes, no database migration, migration/rollback guidance;
explicit note that the declarative MiniappSpec read-only gates (spec/validate.go rejecting draft/reversible/irreversible and non-disabled externalWrites) are unchanged because no new MiniappSpec write-policy vocabulary was authorized; record this as an owner decision, not a silent expansion;
explicit note that v0.2.11's actual wireschema API (SchemaV2, NodeV2, OfV2, ValidateV2 only; v1 Parse/Compatible/Marshal/Fingerprint) is preserved and not expanded;
public API inventory and module family references.
docs/architecture/freeze-guidance.md: add v0.2.12 freeze status/G-01 closure state while preserving v0.2.11 history; only bug/security/reliability/compat/doc fixes.
AGENTS.md, AGENTS_GUIDELINES.md, README.md, and SKILLS.md: update current G-01 open/disabled statements only after tests pass; leave F1 open and untouched.
cmd/frameworkgen/main.go: update defaults to v0.2.12 and generate framework-contract/v0.2.12.json; keep v0.2.11.json.
modules.lock: regenerate canonically for v0.2.12 after final content is fixed; never hand-edit.
plans/v0.2.12/ release record: adversarial matrix, exact R/T SHAs, commands, counts, PG18/race evidence, owner handoff, and post-publication verification checklist.
Update kernel/testdata/exports.txt for the additive exported APIs (AtomicEffectBinder and any new idempotency GenerationGuard/Memory.WithGeneration).
Compatibility evidence:

retain the existing published-v0.2.10 proof;
add/parameterize a published-v0.2.11 root-module proof using the actual released module (sum h1:1lA3X6mszfzr/FNB/fL03wQLzc+SpQPKnoOwbBoU3Jo=) because v0.2.11 is now the previous public release;
do not invent tags for unpublished nested modules; label root-only proof clearly.
6. Extension governance deliverables
Reuse and update the existing v0.2.11 docs:

docs/architecture/library-extensions.md — architecture specification: provider-neutral operations, contracts/adapters/credentials separation, SDK confinement, honest provider declarations, management-plane separation, ordinary independently versioned Go modules, and no plugin loader/control plane/global registration.
docs/architecture/provider-integrations.md — complete inventory of:
six model providers in runtime/agent/providers.go;
Deepgram and ElevenLabs in runtime/voice;
connector SDK categories in policy/boundary.go;
t1/providerkit and the absence of a production vector-store integration. Classify each integration and record the incremental migration sequence. Preserve all current providers; do not remove any provider.
Keep dependency-boundary tests/policy:
runtime/agent/eino_boundary_test.go;
runtime/voice/voice_boundary_test.go;
policy/provider_sdk_boundary_test.go;
policy/boundary.go. Ensure vendor SDKs are forbidden in Studio core and allowed in application/extension library paths.
Deliver the architecture specification, provider inventory, public API inventory, and migration plan. The representative extension implementation and provider migration are explicitly deferred (not silently claimed complete).
7. Verification
All routine verification must use Taskfile targets. On clean new R and clean new T, run:

task kernel:test
task kernel:test:db against a disposable local PostgreSQL 18 instance (existing KERNEL_PG18_TEST_URL/KERNEL_TEST_DATABASE_URL contract; no PG19 lane)
task runtime:test
task runtime:test:db
task runtime:test:race (add this target if absent)
task release:gates:hermetic
task release:gates:db
task framework:check
task release:gates:ci-parity
task release:catalogue-lock
task release:compat:v0210 and the published-v0.2.11 compatibility proof
task release:modules-lock:verify -- --release v0.2.12
task release:staged-consumer on clean T, with evidence outside T
go run ./cmd/frameworkgen -root . -release v0.2.12 -check via a Taskfile target if no existing target covers it
Also add focused Taskfile targets if needed for the new G-01 kernel/minirun/PG tests so focused evidence is Taskfile-first. All evidence logs must record exact target SHA, clean tree state, command, exit code, and pass/skip/pkskip counts. Never report an unrun lane as PASS.

Before finishing:

Commit implementation/tests/docs as new R.
Generate framework-contract/v0.2.12.json with source_commit = R and canonical modules.lock.
Commit metadata/reports only as new T (no implementation changes).
Verify the merged/release tree is exactly T before any tags or publication.
No tag, publish, push, or v0.2.12 release claim without separate owner authorization; report G-01 as PASS only if the adversarial transfer tests, PG18 concurrency, race tests, compatibility proof, and full gates all pass.