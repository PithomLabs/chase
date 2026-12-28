ONE STRUCTURAL CORRECTION REQUIRED

The plan is otherwise **approved**. Scope, extensibility, second-scenario generality proof, typed assertions, sender automation integration, and local-only execution are coherent.

There is one conflict with our previously approved evaluation-isolation requirement:

The plan places `evaluation/` inside the scenario directory, embeds the entire `benchmarks/` tree, and puts the runtime loader and evaluation runner in the same Go package.&#x20;

prompt8_plan(2).md

prompt8_plan(2).md



**Required correction before implementation:**

1. Put evaluation data outside the embedded runtime corpus, under `benchmarks-eval/scenarios/`.
2. Separate `internal/benchmark` (runtime-safe loader and adapter) from `internal/benchmarkeval` (ground-truth loader, runner and assertions).
3. Ensure neither CHASE Core nor the Personal Agent binary embeds or imports evaluation data or evaluator code.
4. Add a structural test proving this separation, not merely a test that the runtime view omits expected answers.

Everything else stands.

**Verdict: APPROVE WITH THIS REQUIRED CORRECTION.** No other structural blockers.