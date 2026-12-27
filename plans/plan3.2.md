Context
This is the G-01 remediation for Miniapp Studio v0.2.12. Work will be in the genuine checkout at /home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11, on a new branch from origin/main 3a92249cc6c1cdba2941d073502ece7bf3b9a1f1; the isolated agent-runtime-commit snapshot stays untouched.

G-01 is the stale-ownership defect in the Kernel K5/K6 effect path:

K5 kernel_effects stores PENDING = "PENDING" (kernel/journal/journal.go, kernel/pgstore/effects.go).
K6 kernel_idempotency is the ownership authority (generation, lease_until, claimed_at, completed, failed).
kernel/minirun/effect.go:doEffectOwned calls unfenced Journal.BeginAttempt and does not recheck Attempts != 0 in the PENDING branch.
kernel/minirun/effect.go:AdoptAndDecideOwned creates a Fence but does not check it before effect.adopted or outcomeFn.
runtime/fx/fx.go discards the supplied minirun.AttemptCtx and passes the outer context to runAttemptLoop; there is no durable send permit at Cap.Call.
The prior plan’s final fence check immediately before Cap.Call was still racy: Worker A could pass the check, pause, let B adopt generation 2, then resume and call the provider. The corrected plan below closes that gap with durable send serialization using PostgreSQL row locking on the K6 ownership row and a matching per-key in-memory permit for tests. Takeover (K6 Adopt) contends on the same permit, so a worker cannot become stale while a send permit is held. If a process crashes while holding a permit, the durable pre-send evidence prevents blind re-execution: keyless operations reconcile or quarantine as UNKNOWN; key-honoring operations retry only under the same EffectID.

The actual v0.2.11 wireschema surface is preserved exactly: SchemaV2, NodeV2, OfV2, ValidateV2 are the in-memory tool-description API. ParseV2 and CompatibleV2 are already absent and will not be reintroduced. Parse, Compatible, Marshal, and Fingerprint remain the v1 Schema API. The package will not be added to the historical policy/testdata/exports.txt golden, which would invalidate historical v0.2.0/v0.2.3 manifests; its existing standalone v0.2.11 export freeze remains intact.

Implementation plan
1. Branch and baseline
Create a new branch from origin/main (3a92249...) in the genuine checkout.
Preserve v0.2.11 public APIs, all persisted v1 schema bytes, and all v0.2.11 release artifacts/tags.
Keep CHASE and F1 out of scope.
All routine verification uses Taskfile targets. Add focused Taskfile targets if a required G-01 command has no target.
2. Atomic K6↔K5 ownership transitions
2.1 Fenced PENDING → ATTEMPTING in PostgreSQL
Files:

kernel/minirun/atomic.go
kernel/pgstore/atomic.go
kernel/pgstore/effects.go
Changes:

Add a small exported AtomicEffectBinder interface to kernel/minirun:
BeginAttemptAtomic(ctx context.Context, op Key, generation int64) (journal.Attempt, error)
Implement it on *pgstore.Store using one tenant-armed transaction:
Lock K6 kernel_idempotency row FOR UPDATE first (same K6→K5 order as DecideAtomic).
Refuse if the row is absent, decided, or generation != requested.
Run a shared beginAttemptTx helper factored from JournalStore.BeginAttempt in kernel/pgstore/effects.go to lock/check K5 and write the PENDING → ATTEMPTING update plus kernel_attempts insert.
Verify RowsAffected() == 1 on the conditional K5 update.
Commit only after K6 verification and K5 writes succeed.
Keep journal.Store.BeginAttempt as the low-level raw K5 primitive; production minirun requires the fenced binder and fails closed if Stores.Atomic does not implement it.
2.2 In-memory synchronization
Files:

kernel/idempotency/idempotency.go
kernel/minirun/atomic.go
kernel/kerneltest wrappers as required
Changes:

Implement func (m *Memory) WithGeneration(ctx context.Context, k Key, generation int64, fn func() error) error. It locks the same m.mu used by Memory.Adopt and Memory.Renew, verifies the record is present, undecided, and has the requested generation, then runs fn while holding that lock.
memoryDecider.BeginAttemptAtomic and memoryDecider.DecideAtomic both run through WithGeneration. This makes K5 transition and K6 generation checks atomic on the memory backend as well as Postgres.
Implement a per-key in-memory send permit:
func (m *Memory) WithSendPermit(ctx context.Context, k Key, generation int64, fn func(context.Context) error) error
Memory.Adopt acquires the same per-key permit before changing generation. It therefore blocks while a send permit is held, exactly as PostgreSQL Adopt blocks on the locked K6 row.
The per-key permit mutex must be separate from m.mu so an attempt inside the permit can still call Fence.Check/Lookup without deadlock.
Update the kernel/kerneltest idempotency.Store wrappers that replace Stores.Idempotency to forward WithGeneration and WithSendPermit to the underlying store. If a wrapper lacks the capability, fail closed with an explicit error.
Update any custom AtomicEffectDecider test stubs (for example cancelDecideStub in kernel/minirun/effect_detach_test.go) with the new binder method.
2.3 Enforce fencing in doEffectOwned and AdoptAndDecideOwned
File: kernel/minirun/effect.go

In doEffectOwned:
create the fence before journal access and check it before Journal.Open;
reject eff.Attempts != 0 in the PENDING branch with EffectInProgressError;
call BeginAttemptAtomic(ctx, spec.Op, kout.Generation) instead of BeginAttempt;
return an ownership-loss error on idempotency.ErrFenced rather than converting it to EffectUnknownError, so a stale worker cannot trigger reconciliation of another owner’s state;
preserve the post-begin fence check, renewal loop, authorization recheck, and atomic decide.
In AdoptAndDecideOwned:
construct the fence and call fence.Check(ctx) before the effect.adopted audit, renewal, or outcomeFn;
a stale generation must produce no adoption audit and no attempt invocation.
Preserve terminal replay, UNKNOWN quarantine, read-only behavior, and DecideAtomic.
3. Durable send permit at the provider boundary
This resolves the check-then-call race rejected in the previous plan.

3.1 Permit contract
Files:

kernel/minirun/atomic.go
kernel/minirun/context.go
kernel/minirun/effect.go
kernel/pgstore/atomic.go
runtime/fx/fx.go
Add an additive interface in kernel/minirun:


type AtomicEffectSender interface {
    WithSendPermit(ctx context.Context, op Key, generation int64, fn func(context.Context) error) error
}
Implementations:

PostgreSQL (*pgstore.Store.WithSendPermit):
open one tenant-armed transaction;
lock the kernel_idempotency row FOR UPDATE;
verify the row exists, is undecided, and generation equals the owner generation;
execute fn(ctx) while that row lock is held;
roll back/commit with a bounded detached context, returning the callback result or permit error.
While held, K6 Adopt and other ownership changes contend on the same row lock and cannot transfer ownership or issue another provider call.
A plain K6 Lookup/Fence.Check from inside the call does not take a conflicting row lock and remains usable.
Memory (memoryDecider.WithSendPermit):
verify the K6 generation and acquire the per-key send permit described in §2.2;
Memory.Adopt must acquire the same per-key permit, so a takeover cannot run while the permit is held;
do not hold m.mu across fn, so Fence.Check inside the attempt cannot deadlock.
3.2 Wire the permit into the actual send
In kernel/minirun/context.go:
store the sender, op, and generation in unexported AttemptCtx fields when newAttemptCtx is built;
in attemptHTTP.Do, acquire WithSendPermit around the actual HTTP round trip and release it after the response/body handling;
if no sender is configured, fail closed rather than sending without a permit.
Do not add a new exported AttemptCtx method; the sealed-surface test in kernel/kerneltest/surface_test.go must remain unchanged.
In runtime/fx/fx.go:
in execute, pass actx (and its fence/generation) into runAttemptLoop instead of discarding it;
obtain the generation from actx.Checker() via the existing idempotency.Fence.Generation() method (type assertion; no new AttemptCtx API);
in oneProviderTry, after authorization, budget checks, and reservation, invoke call.Cap.Call inside AtomicEffectSender.WithSendPermit(ctx, op, generation, ...);
if permit acquisition fails, release any reservation using a bounded detached cleanup context (context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)) and return a no-send result with provider_calls=0;
if the provider call has begun and permit release/reporting fails, do not mark it no-send; return an ambiguous outcome.
Use the AttemptCtx as the context for the K7 loop and provider call so lease-loss cancellation is effective.
Keep existing runtime/fx behavior for confirmed replay, unknown reconciliation, keyless re-call gate, budgets, credentials, and AttemptCtx cancellation.
3.3 Recovery semantics
If Worker A crashes while holding a send permit, the PostgreSQL transaction rolls back and releases the row lock. The durable pre-send authorization record remains.
Recovery must not treat that as permission to blindly resend:
NoProviderIdempotency operations remain on the existing fail-closed/UNKNOWN reconciliation path (no automatic re-call).
ProviderHonorsEffectID operations may re-issue only the same EffectID under the existing record-once/replay contract.
If the outcome cannot be established, state remains UNKNOWN/quarantined and is not blindly retried.
No new migration is required for the ownership/permit mechanism; K6 generation already exists. If a PostgreSQL locking helper or test seam is needed, keep it in the existing pgstore transaction patterns.
4. Permanent adversarial tests
Add tests in:

kernel/minirun/effect_pending_adopt_test.go
kernel/pgstore/pending_adopt_test.go
runtime/fx/fx_test.go and/or runtime/fx/stale_owner_test.go
Required deterministic tests (barriers, not sleeps, as the primary synchronization; real PostgreSQL 18 for DB-dependent and race cases):

Memory stale begin: Worker A claims generation 1 and pauses inside the fenced begin; Worker B adopts generation 2 and runs; A resumes and must fail without writing K5 or executing an attempt.
Memory stale resume: A holds generation 1 and observes ATTEMPTING after B owns generation 2; A must not emit adoption audit, invoke its attempt function, or finalize.
Memory cancellation during transfer: cancel A while ownership is changing; no stale mutation or execution occurs; state remains recoverable.
PostgreSQL stale begin: A claims generation 1 and blocks inside BeginAttemptAtomic; B adopts generation 2 and completes; A resumes and is refused. Assert persisted K5 CONFIRMED, A attempts 0, B attempts 1, K6 generation 2.
PostgreSQL stale resume: A holds generation 1 while B owns generation 2 and has begun ATTEMPTING; A resumes, must be refused before adoption audit/attempt. Assert persisted state and audit show no A execution.
PostgreSQL rollback after K5 writes: Inject failure after the K5 state update and kernel_attempts insert but before commit in BeginAttemptAtomic; assert K5 remains PENDING with zero attempts and K6 generation/completed/failed/lease remain unchanged; clear the fault and verify a successful retry.
Runtime fx send permit race (the reviewer’s required test):
Add a package-private test seam in runtime/fx immediately before call.Cap.Call.
Worker A runs through Execute or the driver attempt path, passes the ownership check, acquires the send permit, and pauses at the seam before invoking Cap.Call.
Worker B attempts to adopt/take over the same effect while A is paused. Assert B remains blocked or refused, generation remains A’s generation, B makes zero provider calls, and no second permit is issued.
Release A. Assert A invokes the provider exactly once under its still-valid generation, completes, and B replays without a second call.
Also cover the opposite ordering: B adopts before A acquires the permit; A’s permit acquisition fails and A makes zero provider calls.
Runtime fx reservation cleanup: On permit refusal after a budget reservation, with the attempt context already canceled, assert the reservation authority receives exactly one Release on a non-canceled bounded cleanup context and zero provider calls occur.
Attempt context propagation: A canceled/lease-lost AttemptCtx stops the K7 loop and prevents provider calls.
Map the remaining prompt9 scenarios to existing suites and new tests: normal completion, concurrent adoption, crash before action, crash after possible external action, duplicates/retries, renewal/expiry races, multiple workers/processes, repeated recovery, read-only operations, and durable/mutating agent-tool refusal.
Update scripts/kernel/shards.json for every new kernel/pgstore test. Update policy/conformance.json fencing references where appropriate. Update Taskfile.kernel.yml, Taskfile.runtime.yml, and any runtime DB count pins from actual runs (all three dimensions: pass, skip, pkskip).

5. v0.2.12 versioning, docs, and contracts
Create/update:

docs/release-v0.2.12.md:
G-01 ownership model, stale detection (lease_until + generation), atomic BeginAttemptAtomic, prefetch/permit semantics, recovery/UNKNOWN behavior;
no database migration, no persisted schema change;
public API additions and compatibility notes (AtomicEffectBinder, AtomicEffectSender, GenerationGuard/Memory.WithGeneration/Memory.WithSendPermit); this is additive, not a removal;
explicit note that wireschema.SchemaV2/NodeV2/OfV2/ValidateV2 are the complete published in-memory v2 surface and no v2 parser/compat API is restored;
explicit owner decision needed for spec/validate.go’s remaining read-only G-01 gate (effectRisk draft/reversible/irreversible and externalWrites != "disabled"), which this remediation does not silently open;
known NOT RUN lanes (hosted Fly/Neon, live provider/voice, official v0.2.12 proxy/sumdb until published).
plans/v0.2.12/g01-evidence-matrix.md:
one row per G-01 invariant: implementation location, test name, execution result, evidence artifact, conclusion;
explicit 15-case prompt9 coverage matrix;
explicit final G-01 verdict.
docs/architecture/freeze-guidance.md, AGENTS_FRAMEWORK.md, README.md, AGENTS.md, AGENTS_GUIDELINES.md, SKILLS.md: update G-01 status wording only after all tests and independent review pass; F1 stays open and untouched.
cmd/frameworkgen/main.go: update defaults to v0.2.12; generate framework-contract/v0.2.12.json with source_commit = final R; keep v0.2.11 manifest untouched.
modules.lock: regenerate canonically for v0.2.12 after final content.
policy/conformance.json and kernel/testdata/exports.txt (regenerate via the documented export-freeze command after reviewing the additive API diff).
6. Required verification (Taskfile-first)
On clean R and clean T, with logs outside the immutable release tree:

task kernel:test
task kernel:test:db against a disposable local PostgreSQL 18 instance via KERNEL_PG18_TEST_URL/KERNEL_TEST_DATABASE_URL
task runtime:test
task runtime:test:db
task runtime:test:race (add this Taskfile target if absent)
task release:gates:hermetic
task release:gates:db
task framework:check
task release:gates:ci-parity
task release:catalogue-lock
task release:compat:v0210 and a published-v0.2.11 compatibility proof (add/parameterize a Taskfile target using the actual published v0.2.11 root module sum h1:1lA3X6mszfzr/FNB/fL03wQLzc+SpQPKnoOwbBoU3Jo=)
task release:modules-lock:verify -- --release v0.2.12
task release:staged-consumer at clean T, using external STAGED_CONSUMER_EVIDENCE_DIR
Every reported result must include exact command, exit code, target SHA, clean tree state, and all three count dimensions. No unrun lane may be reported as PASS. Independent review of the final R must find no remaining stale-ownership path before G-01 is called closed.

Out of scope
CHASE code or CHASE-specific contracts.
F1 operator session issuance.
New provider integrations, plugin loader, workflow engine, or general framework expansion.
Durable mutation replay / enabling mutating agent tools.
Changes to v0.2.11 release commits or tags; publication/tagging of v0.2.12 without separate owner authorization.