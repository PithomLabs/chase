**G-01 approach: conditionally approved, but do not implement the plan exactly as written.** The core remediation is right; I found one structural flaw in the proposed in-memory atomicity and one inaccurate compatibility statement.

### **Source review**

I verified the live `main` branch is still at `3a92249cc6c1cdba2941d073502ece7bf3b9a1f1`, matching the plan’s stated baseline.

The four reported fault paths are present in the v0.2.11 source:

- [`doEffectOwned`](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/kernel/minirun/effect.go?utm_source=chatgpt.com) calls the unfenced K5 `BeginAttempt` before checking the K6 fence.
- [`AdoptAndDecideOwned`](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/kernel/minirun/effect.go?utm_source=chatgpt.com) emits the adoption audit and invokes the attempt function without first checking ownership.
- [`runtime/fx`](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/runtime/fx/fx.go?utm_source=chatgpt.com) discards `AttemptCtx` and invokes the K7 loop with the outer context; `oneProviderTry` has no K6 fence check immediately before `Cap.Call`.
- [`pgstore.DecideAtomic`](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/kernel/pgstore/atomic.go?utm_source=chatgpt.com) already establishes the correct K6-before-K5 locking pattern for the proposed PostgreSQL implementation.

### **Required corrections**

**1. Fix the memory binder’s synchronization model.**

The plan proposes protecting `memoryDecider.BeginAttemptAtomic` with the decider’s mutex, then looking up K6 and beginning K5. That does not make the operation atomic: `idempotency.Memory.Adopt` uses a separate mutex. It can increment the K6 generation after the lookup releases its lock but before the K5 transition.

That can leave the new owner observing `PENDING` while the stale owner transitions it to `ATTEMPTING`; the new owner then gets `ErrBadTransition` and can be left unable to proceed.

Use a generation-guarded critical-section operation on the in-memory K6 store, holding the same lock used by `Adopt` while the K5 transition executes. Apply the same coordination to memory `DecideAtomic` if the memory tests are intended to establish stale-finalization safety. Otherwise, explicitly limit that concurrency proof to PostgreSQL.

This is a real correction to the plan’s memory implementation, not merely a test enhancement.&#x20;

Pasted markdown(20261226-193110).md



**2. Correct the wireschema compatibility inventory.**

The actual v0.2.11 source has `SchemaV2`, `NodeV2`, `OfV2`, and `ValidateV2` for in-memory tool descriptions. It does **not** have `ParseV2` or `CompatibleV2`. `Parse`, `Compatible`, `Marshal`, and `Fingerprint` belong to the v1 `Schema` API.

Preserve the published surface exactly as it exists. Do not reintroduce the removed v2 parser or compatibility functions. See [`wireschema.go`](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/wireschema/wireschema.go?utm_source=chatgpt.com).

**3. Tighten two test and implementation details.**

- `BeginAttemptAtomic` reads and locks K6; it does not mutate K6. For the rollback test, inject failure after the K5 state update and attempt insert, then assert that the K5 writes rolled back and K6 ownership remained unchanged.&#x20;

  Pasted markdown(20261226-193110).md

- On fence loss, `AttemptCtx` may already be cancelled. A budget reservation release using that same context may fail. Use a bounded detached cleanup context for the release, and test that the reservation is actually released.

Also route direct Go commands in the final verification list through Taskfile targets, consistent with the project’s Taskfile-first workflow.&#x20;

Pasted markdown(20261226-193110).md



### **Execution status**

Blocked: local checkout unavailable

The specified `/home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11` checkout is not mounted in this session. I therefore did **not** create a branch, modify files, run tests, access PostgreSQL, or write anything to GitHub. The remote inspection was read-only. The isolated snapshot and published v0.2.11 have not been touched.

The next execution step is to expose the genuine checkout at the specified path. Implementation should start from the verified `main` SHA, incorporate the corrections above, and retain the plan’s R/T, PG18, compatibility, and release-authorization gates.