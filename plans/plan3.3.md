Context
This is the final G-01 remediation plan for Miniapp Studio v0.2.12. Work stays in /home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11 on a new branch from authoritative origin/main 3a92249cc6c1cdba2941d073502ece7bf3b9a1f1; the isolated agent-runtime-commit snapshot remains untouched.

The root cause remains the K5/K6 ownership gap:

K5 kernel_effects stores PENDING = "PENDING" (kernel/journal/journal.go, kernel/pgstore/effects.go).
K6 kernel_idempotency is the ownership authority (generation, lease_until, claimed_at, completed, failed).
kernel/minirun/effect.go:doEffectOwned calls unfenced Journal.BeginAttempt and does not recheck Attempts != 0 in the PENDING branch.
kernel/minirun/effect.go:AdoptAndDecideOwned never checks its Fence before effect.adopted or outcomeFn.
runtime/fx/fx.go discards the supplied minirun.AttemptCtx, so lease-loss cancellation never reaches the K7 loop/provider call.
The previous design’s final check immediately before Cap.Call was still racy. This revision adds durable send serialization with a PostgreSQL K6 row-lock permit, while explicitly coordinating lease renewal so an expected permit lock never causes a false ownership-loss verdict.

The actual v0.2.11 wireschema surface is preserved exactly: SchemaV2, NodeV2, OfV2, ValidateV2 are the in-memory tool-description API. ParseV2 and CompatibleV2 are already absent and will not be reintroduced; Parse, Compatible, Marshal, and Fingerprint remain the v1 Schema API. Historical framework manifests and policy/testdata/exports.txt remain untouched.

Implementation plan
1. Branch and baseline
Create a new branch from origin/main (3a92249...) in the genuine checkout.
Preserve v0.2.11 public APIs, persisted v1 schema bytes, and all published v0.2.11 artifacts/tags.
Leave CHASE and F1 out of scope.
Use Taskfile targets for all routine verification; add focused targets where needed.
2. Atomic K6↔K5 ownership transitions
2.1 Fenced PENDING → ATTEMPTING in PostgreSQL
Files:

kernel/minirun/atomic.go
kernel/pgstore/atomic.go
kernel/pgstore/effects.go
Changes:

Add an additive AtomicEffectBinder interface in kernel/minirun:
BeginAttemptAtomic(ctx context.Context, op Key, generation int64) (journal.Attempt, error)
Implement it on *pgstore.Store using one tenant-armed transaction:
lock K6 kernel_idempotency row FOR UPDATE first (K6→K5, same as DecideAtomic);
require row exists, !completed && !failed, and generation == requested;
run a shared beginAttemptTx helper factored from JournalStore.BeginAttempt in kernel/pgstore/effects.go to lock/check K5 and write the PENDING → ATTEMPTING update plus kernel_attempts insert;
require RowsAffected() == 1 on the conditional K5 update;
commit only after both K6 verification and K5 writes succeed.
Keep raw journal.Store.BeginAttempt as the low-level K5 primitive; production minirun requires the fenced binder and fails closed if Stores.Atomic does not implement it.
2.2 In-memory synchronization
Files:

kernel/idempotency/idempotency.go
kernel/minirun/atomic.go
kernel/kerneltest wrappers as needed
Changes:

Add func (m *Memory) WithGeneration(ctx context.Context, k Key, generation int64, fn func() error) error, locking the same m.mu used by Memory.Adopt and Memory.Renew, verifying the record exists, is undecided, and matches generation, then running fn while holding that lock.
memoryDecider.BeginAttemptAtomic and memoryDecider.DecideAtomic both use WithGeneration, so memory tests prove generation-guarded K5 transitions and stale-finalization safety, not only PostgreSQL.
Add a per-key send permit to idempotency.Memory:
func (m *Memory) WithSendPermit(ctx context.Context, k Key, generation int64, lease time.Duration, fn func(context.Context) error) error
Memory.Adopt acquires the same per-key permit before changing generation, so takeover blocks while a send permit is held.
The per-key permit is separate from m.mu, so Fence.Check/Lookup inside an attempt cannot deadlock.
If Stores.Idempotency does not implement the required guard/permit capability, fail closed explicitly.
Update kernel/kerneltest wrappers around idempotency.Store to forward the new WithGeneration/WithSendPermit methods to the underlying store.
2.3 Enforce fencing in doEffectOwned and AdoptAndDecideOwned
File: kernel/minirun/effect.go

In doEffectOwned:
construct the fence before journal access and check it before Journal.Open;
reject eff.Attempts != 0 in the PENDING branch with EffectInProgressError;
call BeginAttemptAtomic(ctx, spec.Op, kout.Generation) instead of BeginAttempt;
return an ownership-loss error on idempotency.ErrFenced rather than EffectUnknownError, preventing a stale worker from triggering reconciliation of another owner’s state;
preserve the post-begin fence check, renewal loop, authorization recheck, and atomic decide.
In AdoptAndDecideOwned:
construct the fence and call fence.Check(ctx) before effect.adopted, renewal, or outcomeFn;
a stale generation must emit no adoption audit and invoke no attempt.
Preserve terminal replay, UNKNOWN quarantine, read-only behavior, and DecideAtomic.
3. Durable send permit with renewal coordination
This closes the check-then-call race without breaking long-running provider calls.

3.1 Permit interface and PostgreSQL implementation
Files:

kernel/minirun/atomic.go
kernel/minirun/context.go
kernel/pgstore/atomic.go
Add:


type AtomicEffectSender interface {
    WithSendPermit(ctx context.Context, op Key, generation int64, lease time.Duration, fn func(context.Context) error) error
}
Implement (*pgstore.Store).WithSendPermit as one tenant-armed transaction:

Lock K6 kernel_idempotency row FOR UPDATE.
Verify the row exists, is undecided, generation matches, and the lease is still valid (lease_until > now()). If not, return a fenced error and do not call fn.
Execute fn(ctx) while the K6 row lock is held. K6 Adopt contends on this row lock and cannot transfer ownership or issue another provider call during the send.
Before releasing the row lock, refresh lease_until transactionally with set lease_until = now() + make_interval(secs => lease) under the same generation/undecided condition, using a bounded detached cleanup context so cancellation cannot skip cleanup.
Commit/rollback on every exit path with bounded detached cleanup; return both callback and permit errors honestly.
3.2 Suspend renewal while the permit is held
Files:

kernel/minirun/lease.go
kernel/minirun/effect.go
Changes:

Add a shared sendPermitGate (mutex/condition or channel gate) for one attempt:
AttemptCtx.WithSendPermit acquires the gate, runs the sender permit, and releases the gate in a defer;
startRenewal (effect attempts only) waits for the gate before issuing each Renew, using the stop channel/cancellation so Stop() remains bounded;
renewal does not start its ttl/3 RPC timeout until after it has acquired the gate;
therefore expected K6 row-lock contention from the worker’s own send permit is never interpreted as ownership loss.
Other startRenewal callers (tick/batch) remain ungated.
In doEffectOwned and AdoptAndDecideOwned, create one gate per attempt and pass it to both the renewer and AttemptCtx.
AttemptCtx stores the gate, sender, op, generation, and lease in unexported fields and exposes the additive method:
func (a AttemptCtx) WithSendPermit(ctx context.Context, fn func(context.Context) error) error
Update the sealed-surface expectation in kernel/kerneltest/surface_test.go for this reviewed additive method.
3.3 Native AttemptCtx.HTTP and runtime/fx provider calls
In kernel/minirun/context.go:
attemptHTTP.Do acquires the AttemptCtx send permit around the actual HTTP round trip and body handling;
if no sender/gate is configured, fail closed rather than sending without a permit.
In runtime/fx/fx.go:
change the minirun.DoEffect attempt closure to use the supplied minirun.AttemptCtx as the context for runAttemptLoop, so lease-loss cancellation reaches the K7 loop;
invoke call.Cap.Call inside actx.WithSendPermit(ctx, ...), after authorization, budget checks, and budget reservation;
if permit acquisition fails, release any reservation using a bounded detached cleanup context (context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)) and return a no-send result with provider_calls=0;
if the provider call has begun and permit release/reporting fails, treat the outcome as ambiguous (never no-send).
Remove any redundant pre-call fence.Check that would otherwise create a separate non-atomic gap; the permit acquisition is the authoritative ownership check at the send boundary.
3.4 Recovery semantics
If Worker A crashes while holding a permit, the PG transaction rolls back and releases the K6 row lock, but the durable pre-send authorization/attempt evidence remains.
Recovery must not blindly resend:
keyless/no-idempotency operations stay on the existing fail-closed/UNKNOWN reconcile path;
ProviderHonorsEffectID operations may retry only under the same EffectID per the existing record-once contract;
unresolved outcomes remain UNKNOWN/quarantined.
4. Permanent adversarial tests
Add tests in:

kernel/minirun/effect_pending_adopt_test.go
kernel/pgstore/pending_adopt_test.go
runtime/fx/fx_test.go and/or runtime/fx/stale_owner_test.go
Required tests (deterministic barriers; PG18 for DB/race tests):

Memory stale begin: A claims generation 1 and is paused in fenced begin; B adopts generation 2 and runs; A resumes and must not begin, mutate K5, or execute.
Memory stale resume: A holds generation 1 and observes ATTEMPTING after B owns generation 2; A must not emit adoption audit, invoke its attempt, or finalize.
Memory cancellation during transfer: cancellation while ownership is changing leaves safe recoverable state and no stale execution.
PostgreSQL stale begin: A blocks inside BeginAttemptAtomic; B adopts generation 2 and confirms; A resumes and is fenced. Assert persisted K5 confirmed, A attempts 0, B attempts 1, K6 generation 2.
PostgreSQL stale resume: A holds generation 1 while B owns generation 2 and has begun ATTEMPTING; A resumes, must fail before adoption audit/attempt. Assert persisted state and audit.
PostgreSQL rollback after K5 writes: Inject failure after the K5 state update and kernel_attempts insert but before commit in BeginAttemptAtomic; assert K5 remains PENDING with zero attempts and K6 generation/completed/failed/lease unchanged; clear fault and verify successful retry.
Runtime fx send-permit race (required deterministic scenario):
add a package-private beforeProviderCall test seam in runtime/fx immediately before call.Cap.Call;
Worker A acquires the send permit, pauses at the seam; Worker B attempts takeover over the same effect;
assert B is blocked/refused, generation does not advance, B makes zero provider calls, and no second permit is issued;
release A; assert A invokes the provider exactly once under its still-valid generation, completes, and B replays with no further call;
separately test the opposite ordering (B adopts before A acquires permit): A’s permit acquisition fails and A makes zero provider calls.
Renewal coordination test (new required correction): on PostgreSQL 18, run with a short controlled lease and hold A’s send permit longer than lease / 3 (through the barrier-held provider call). Assert:
A’s renewal does not falsely fail or cancel the attempt merely because the row lock is held;
B cannot adopt during the send;
A completes;
B subsequently replays without another provider call;
the K6 lease is refreshed when A’s permit releases.
Runtime fx reservation cleanup: If permit acquisition fails after a budget reservation while the attempt context is canceled, assert the authority receives exactly one Release using a bounded detached non-canceled cleanup context and zero provider calls occur.
Attempt context propagation: Lease loss/cancellation stops the K7 loop and prevents provider calls.
Existing suites mapped to remaining prompt9 cases: normal completion, concurrent adoption, crash before action, crash after possible external action, duplicates/retries, concurrent renewal/expiry/transfer, multiple workers/processes, repeated recovery, read-only behavior, and mutating-agent-tool refusal.
Update:

scripts/kernel/shards.json for every new kernel/pgstore test;
policy/conformance.json fencing references if appropriate;
Taskfile.kernel.yml count pins (pass, skip, pkskip) from actual runs;
Taskfile.runtime.yml count pins from actual runs.
5. v0.2.12 versioning, docs, and contracts
Create/update:

docs/release-v0.2.12.md:
G-01 ownership model, lease/generation staleness rule, atomic BeginAttemptAtomic, send-permit serialization and renewal coordination, UNKNOWN/reconcile behavior, no database migration, no persisted schema change;
additive public APIs (AtomicEffectBinder, AtomicEffectSender, GenerationGuard/Memory.WithGeneration/Memory.WithSendPermit, AttemptCtx.WithSendPermit) and compatibility impact;
exact v0.2.11 wireschema API preservation statement;
explicit owner decision needed for the remaining spec/validate.go read-only G-01 gate (effectRisk draft/reversible/irreversible and externalWrites != "disabled"), not silently opened;
known NOT RUN lanes (hosted Fly/Neon, live provider/voice, official v0.2.12 proxy/sumdb until publication).
plans/v0.2.12/g01-evidence-matrix.md: one row per G-01 invariant with implementation location, test name, execution result, evidence artifact, and acceptance conclusion; include all 15 prompt9 cases and final G-01 verdict.
Update G-01 status in AGENTS.md, AGENTS_GUIDELINES.md, README.md, SKILLS.md only after all tests and independent review pass; leave F1 open.
cmd/frameworkgen/main.go: defaults to v0.2.12; generate framework-contract/v0.2.12.json with source_commit = final R; keep v0.2.11 manifest untouched.
modules.lock: regenerate canonically for v0.2.12 at final content.
Regenerate kernel/testdata/exports.txt for the additive exported API, using the documented export-freeze command and reviewing the diff.
Preserve docs/architecture/freeze-guidance.md, docs/architecture/library-extensions.md, and docs/architecture/provider-integrations.md as the canonical freeze/extension references; update version/status references for v0.2.12 only.
6. Required Taskfile-first verification
On clean R and clean T, with logs outside the immutable release tree:

task kernel:test
task kernel:test:db against disposable local PostgreSQL 18 via KERNEL_PG18_TEST_URL/KERNEL_TEST_DATABASE_URL
task runtime:test
task runtime:test:db
task runtime:test:race (add target if absent)
task release:gates:hermetic
task release:gates:db
task framework:check
task release:gates:ci-parity
task release:catalogue-lock
task release:compat:v0210 plus a published-v0.2.11 compatibility proof using actual module sum h1:1lA3X6mszfzr/FNB/fL03wQLzc+SpQPKnoOwbBoU3Jo=
task release:modules-lock:verify -- --release v0.2.12
task release:staged-consumer at clean T with external STAGED_CONSUMER_EVIDENCE_DIR
Every result must record exact command, exit code, target SHA, clean tree state, and all three count dimensions (pass, skip, pkskip). No unrun lane may be reported as PASS.

Independent review of final R must find no remaining stale-ownership path before G-01 is called closed. No tag, push, or v0.2.12 publication occurs without separate owner authorization.