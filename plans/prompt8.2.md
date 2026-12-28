I would treat this as a separate **benchmark reliability and generality hardening increment**, building on the completed implementation rather than rebuilding it.

The prompt below addresses the underlying identity, determinism, generality, and provider-verification issues while preserving the existing work and pending deployment.

# CHASE — Benchmark Reliability, Generality & Provider Contract Hardening

## Objective

Harden the newly implemented CHASE dynamic benchmark corpus so it is genuinely reproducible, extensible, and trustworthy.

Address the underlying design risks, not just their symptoms:

1. Separate scenario identity, revision identity, and content integrity.
2. Make deterministic benchmark execution an architectural property.
3. Prove generality using structurally different scenarios, not merely different names and counts.
4. Make Box and Pinecone provider contracts meaningful and independently verifiable.
5. Preserve strict runtime/evaluation isolation.
6. Preserve the completed Gmail sender automation and benchmark implementation.

This is a follow-up increment to the completed benchmark implementation. Do not rebuild or casually refactor working components.

## 1. Mandatory operating rules

Follow AGENTS.md, AGENTS_ZERO_CLI.md, AGENTS_TODO.md, the Taskfile-first workflow, and existing CHASE architecture.

Zero-CLI:

- The coding agent performs all investigation, implementation, testing, and local verification.
- Never ask the Owner to execute terminal commands, edit files, create configuration files, or paste logs.
- Never request or expose credentials.
- Owner-only authorization remains human-controlled.

Before implementation:

- Inspect the actual working tree, branch, HEAD, uncommitted changes, and completed benchmark implementation.
- Preserve all existing uncommitted work. Do not reset, stash, overwrite, or discard it.
- Inspect the implementation of `internal/benchmark`, `internal/benchmarkeval`, the root `benchmarks` package, sender automation, corpus lock, benchmark runner, local SeedDemo path, and provider adapters.
- Verify the existing second scenario actually exercises the benchmark runner, not only the scenario loader.
- Inspect every use of the previous `CorpusManifestHash()` and scenario digest references.
- Inspect whether any persistent database records or sender-delivery records depend on the old manifest hash.
- Record the actual base commit and current working-tree state.

Do not:

- Modify Miniapp Studio or F1.
- Reopen R1–R10 or the selected Option A Gmail transport.
- Change Role 2a/Role 2b boundaries.
- Give the Personal Agent database or provider credentials.
- Put synthetic records into `chase_gmail_messages`.
- Expose evaluation material to runtime packages or agent tools.
- Run live Gmail sending, live Box/Pinecone mutations, live Neon migrations, or deployment.
- Consume or alter the separate pending approval/deployment workstream or its approval digest.
- Introduce a custom expression language, executable scenario plugins, or a benchmark-authoring UI.

## 2. Separate scenario identity from content integrity

### Problem

A content digest and a scenario's logical identity are different concepts.

Changing scenario contents must not invalidate historical records or orphan delivery attempts. A digest must prove integrity, not serve as the sole permanent identity of a scenario.

### Required design

Introduce three distinct fields:

- `scenario_id`: stable logical identity, such as `acme-invoice-dispute`.
- `scenario_revision`: explicitly versioned immutable revision.
- `content_digest`: SHA-256 of the exact canonical contents of that revision.

Represent the identity as:

`scenario_id + scenario_revision + content_digest`

For example:

`acme-invoice-dispute / revision 1 / sha256:...`

The canonical scenario metadata and `corpus.lock` must agree on scenario ID and revision.

The lock must record:

- Lock/schema version.
- Scenario ID.
- Scenario revision.
- Digest algorithm.
- Content digest.

Compute the digest from deterministically sorted relative paths and exact file bytes, excluding `corpus.lock` itself.

### Lifecycle rules

1. An existing scenario revision is immutable.
2. Changing any canonical file requires creating a new revision.
3. The same scenario ID and revision must never be accepted with different contents.
4. Repeated loading of the same revision must produce the same identity.
5. Historical benchmark runs and Gmail delivery records must retain the exact scenario revision and content digest they used.
6. The digest must not be the only foreign-key or historical lookup identity.
7. A new revision must not rewrite historical delivery records.

Inspect the current schema and code before choosing database changes.

If historical records refer to the previous hash:

- Preserve those references.
- Introduce an explicit compatibility or revision mapping.
- Do not rewrite historical provenance merely to match the new scheme.

If no persistent records depend on the old hash, document the verified evidence and transition cleanly.

Do not invent an orphaning risk or assume the absence of records without checking.

Add tests for:

- Same scenario/revision/same contents.
- Same scenario/revision/changed contents.
- New revision with changed contents.
- Historical record lookup after a new revision.
- Repeated hash verification.
- Corrupted or missing lock.

## 3. Make deterministic execution an architectural property

### Problem

A golden-harness test passing once does not prove deterministic execution.

Clock dependence, random IDs, model calls, nondeterministic retrieval ordering, environment-dependent behavior, network access, and uncontrolled fallback behavior can all invalidate reproducibility.

### Required design

The benchmark runner must explicitly receive deterministic dependencies.

Provide controlled interfaces for:

- Clock.
- ID generation.
- Inference.
- Correspondence source.
- Document retrieval.
- Semantic retrieval.
- Execution ordering where ordering affects results.

Use deterministic implementations for every benchmark dependency.

The deterministic benchmark MUST NOT:

- Invoke the live inference provider.
- Invoke live Gmail, Box, or Pinecone APIs.
- Fall back to live providers when local dependencies fail.
- Consume production provider credentials.
- Depend on uncontrolled wall-clock timestamps or random IDs.
- Depend on unstable map iteration or unspecified ordering.

Use the existing deterministic Core pipeline and local-only execution design. Refactor the existing local SeedDemo path only where necessary to make scenario seeding genuinely scenario-driven.

The SeedDemo entry point must receive the loaded scenario/runtime view, not recover Acme-specific values from hidden fixtures or defaults.

Preserve its non-local-database refusal and the guarantee that benchmark execution does not insert synthetic Gmail rows.

### Deterministic retrieval

Ensure:

- Candidate ordering is stable.
- Tie-breaking is explicitly deterministic.
- Chunk identity is stable.
- Ranking output has deterministic ordering.
- Metadata and source-version selection are reproducible.
- Missing or invalid metadata fails closed.

### Repeated execution proof

Run the same scenario twice using identical configuration and injected dependencies.

Normalize the results and calculate a deterministic result digest.

The result digest must include relevant stable information such as:

- Scenario ID/revision/content digest.
- Benchmark runner/evaluator version.
- Assertion outcomes.
- Evidence source identities.
- Retrieval rankings.
- Final domain state.

Exclude volatile values such as execution duration and wall-clock timestamps from the deterministic result digest. Retain such operational measurements separately.

Both executions must produce identical normalized results and result digests.

If they differ, the benchmark must fail with a useful explanation.

Add a test that deliberately introduces nondeterministic behavior and proves the detector catches it.

Do not make this test-dependent guarantee rely only on manually running the benchmark twice.

## 4. Prove real scenario generality

### Problem

Two differently named scenarios with similar structures do not prove a genuinely dynamic framework.

The second scenario must exercise different structural and business conditions.

### Existing reference scenario

Preserve:

`benchmarks/scenarios/acme-invoice-dispute/`

It remains the reference scenario with:

- 14 correspondence records.
- Five logical conversations.
- Four documents.
- Existing invoice dispute and unsupported-payment scenario.
- Existing evaluation criteria.

Do not change its canonical message bodies merely to make tests easier.

### Second scenario

Preserve the existing `INV-900` test scenario, but strengthen it where necessary.

The second scenario should have:

- A different client and invoice.
- A different number of messages.
- A different number of conversations.
- A different direction distribution between participants.
- A structurally different document set.
- A missing or unavailable governing agreement.
- An expected abstention outcome with a clear reason.

It must exercise `abstained_with_reason` without relying on Acme-specific assumptions.

The second scenario must pass through the same:

- Scenario loader.
- Schema validation.
- Corpus integrity verification.
- Runtime view.
- Benchmark adapter.
- Core pipeline.
- Typed assertion registry.
- Result normalizer and scoring engine.

Do not settle for loader-only testing.

### Generality tests

Prove that the generic engine supports:

- Variable correspondence counts.
- Variable conversation counts.
- Variable document counts.
- Different sender-role distributions.
- Optional and missing documents.
- Different case and invoice identifiers.
- Different source relationships.
- Different evaluation assertion selections.

The engine must not require hardcoded Acme message counts, document counts, conversation names, invoice IDs, or business terms.

Add static checks for scenario-specific literals, but treat them as supplementary evidence.

The actual proof is successful end-to-end execution of structurally different scenarios through the identical generic code path.

Adding an ordinary scenario must require files and configuration only, not Go code.

Adding a genuinely new evaluation capability may require a new typed Go assertion implementation.

Keep the existing no-expression-DSL and no-executable-plugin decisions.

## 5. Strengthen Box and Pinecone contracts

### Core principle

Pinecone discovers candidate evidence.

Box provides authoritative document content and provenance.

CHASE Core verifies the original source and decides whether the evidence is applicable.

A Pinecone result is never authoritative proof by itself.

### Pinecone contract

Inspect the current adapter and ensure its contract supports:

- Semantic query execution.
- Tenant/case scoping.
- Stable logical document and correspondence identifiers.
- Chunk identity.
- Source type.
- Corpus revision and digest where relevant.
- Box file/version identity for document chunks.
- Source provenance.
- Deterministic candidate ordering in benchmark mode.

Verify that retrieved candidates preserve metadata all the way to Core.

Pinecone must not become a replacement document repository.

Add tests covering:

- Semantically phrased queries that differ from the wording in source documents.
- Relevant evidence retrieval.
- Distractor retrieval and rejection.
- Missing metadata.
- Wrong tenant or case metadata.
- Stale source-version metadata.
- Duplicate chunk identities.
- Unstable retrieval ordering.
- No-result behavior.

For deterministic local tests, use a scenario-seeded Pinecone adapter implementing the same contract.

Be explicit that this proves local application behavior and provider-contract compatibility, not live Pinecone search quality.

### Box contract

Verify that Core can resolve and retrieve the authoritative source corresponding to a Pinecone result.

Every document evidence result must preserve:

- Logical document ID.
- Actual Box file identity where available.
- Exact version identity.
- Content hash.
- Chunk identity.
- Page or section.
- Retrieved passage.

Core must independently verify:

- The source exists.
- The requested version matches.
- The content hash matches.
- The cited passage belongs to that exact source version.
- The source is within the authorized tenant root.
- The evidence is applicable to the current case.

Add tests for:

- Correct version and content hash.
- Stale version.
- Changed content under an old hash.
- Missing source.
- Incorrect page or section.
- Passage not present in the original source.
- Cross-tenant file reference.
- Invalid descendant/root authorization.
- Unverifiable source.

Never allow a fabricated Pinecone passage to become contractual evidence.

### Shared provider conformance

Where supported by existing architecture, create reusable contract-test suites for the Box and Pinecone interfaces.

The same contract tests should run against:

- Deterministic benchmark adapters.
- Existing production adapter implementations in isolated tests.

Do not add live provider calls to the benchmark runner.

Do not execute live Box or Pinecone mutations in this increment.

Prepare a separate documented live conformance checklist that can later verify actual provider behavior after authorization.

Clearly distinguish:

- Local deterministic provider-contract tests.
- Production adapter unit/contract tests.
- Actual live provider verification.

Never report a local fake as proof of live Box or Pinecone behavior.

## 6. Preserve evaluation/runtime isolation

The completed separation is an important architectural invariant.

Keep:

- `benchmarks/scenarios/` as canonical runtime-safe corpus.
- Root `benchmarks` embed package restricted to runtime corpus.
- `internal/benchmark` as runtime-safe loader and adapter.
- `benchmarks-eval/` outside the embedded runtime corpus.
- `internal/benchmarkeval` as evaluation-only ground-truth loader, runner, and typed assertion registry.

No evaluation artifacts may enter:

- CHASE Core binaries.
- Personal Agent binaries.
- Runtime embedded filesystems.
- Agent prompts, tools, or tool responses.
- Runtime APIs or benchmark adapter metadata.

Preserve and strengthen `TestStructuralSeparation`.

Test both:

1. No evaluation files are embedded in the runtime package.
2. No non-test runtime source imports the evaluator or accesses evaluation files.

The evaluator must remain executable through the dedicated benchmark command or development/test tooling, not from the Core runtime.

Do not move evaluation material back under the embedded runtime corpus.

## 7. Preserve Gmail automation and thread-binding fix

The canonical sender automation now loads the reference scenario through the shared loader.

Preserve:

- Sender-role resolution from the scenario manifest.
- Actual sender addresses from verified environment configuration.
- OAuth identity binding.
- Sender role separation.
- Exact canonical message content.
- Exact message ordering.
- Gmail threading support.
- Durable per-message attempts.
- Message-ID reconciliation after UNKNOWN outcomes.
- No blind retries.
- Explicit Owner approval before new delivery.

The matcher fix in `internal/host/gmail.go` must remain covered by regression tests.

Specifically test:

- Relevant messages containing ordinary negation or contrast language do not cause their valid conversation to be excluded.
- Explicit invoice-exclusion language still excludes unrelated conversations.
- Distractor exclusion remains correct.
- Case binding remains correct for the canonical scenario and the second scenario.

Do not broaden or weaken matching heuristics merely to make benchmark assertions pass.

Do not run live Gmail sending.

## 8. Benchmark results and truthfulness

Preserve the existing typed Go assertion registry.

Preserve the five benchmark capabilities and all four mandatory adversarial cases.

Every benchmark result must identify:

- Scenario ID.
- Scenario revision.
- Corpus digest.
- Runner/evaluator version.
- Assertion registry version.
- Execution mode.
- Provider adapter mode.
- Normalized result digest.

Keep result statuses distinct:

- `BENCHMARK PASS`: deterministic scenario execution and assertions pass using local controlled adapters.
- `LOCAL CONTRACT PASS`: local provider-contract tests pass.
- `PRODUCTION ADAPTER TEST PASS`: production adapter tests pass without claiming live provider execution.
- `GMAIL LIVE PASS`: actual Gmail messages have been retrieved and verified.
- `END-TO-END LIVE PASS`: actual Gmail, Box, Pinecone, and Core execution has been independently verified.

A deterministic fake does not prove live Box/Pinecone functionality.

Do not combine these labels into a generic PASS.

## 9. Taskfile and workflow integration

Follow existing Taskfile conventions.

Add or extend the narrowest appropriate targets, for example:

- `task benchmark:verify`
- `task benchmark:determinism`
- `task benchmark:contracts`
- `task benchmark:generality`

Use the repository's established naming and dependency conventions where different.

Include appropriate checks in the normal local verification gate.

All tasks must:

- Use the local PostgreSQL 18 workflow.
- Refuse non-local database targets for benchmark seeding.
- Be safe to repeat.
- Preserve existing evidence.
- Capture versioned, self-generated evidence.
- Avoid credentials in logs.
- Report exact failures.
- Never mark skipped or unexecuted checks PASS.

Do not introduce a second status tracker.

## 10. Verification requirements

Run the affected test suites and full required local gates.

At minimum:

A. Scenario identity:

- Scenario ID/revision/digest tests.
- Revision immutability tests.
- Historical reference compatibility tests.
- Lock corruption and mismatch tests.

B. Determinism:

- Repeated execution and normalized digest comparison.
- Injected clock/ID tests.
- Stable ranking and tie-breaking.
- No-live-dependency tests.
- Nondeterminism detector test.

C. Generality:

- Full Acme benchmark.
- Full structurally different INV-900 benchmark.
- Variable corpus shape tests.
- Missing-governing-evidence abstention.

D. Provider contracts:

- Pinecone discovery/metadata tests.
- Box source/version/hash verification tests.
- Cross-tenant rejection.
- Stale or unverifiable evidence rejection.

E. Security and architecture:

- Runtime/evaluation structural separation.
- No synthetic Gmail rows.
- Existing sender identity binding.
- Gmail thread matcher regression tests.
- Existing R1–R10 regression tests.

F. Repository gates:

- `task benchmark:verify`.
- Relevant benchmark-specific tests.
- `task verify`.
- Full PG18 host suite.
- Race tests for affected packages.
- Build and Taskfile validation.

Do not rely on prior test results for code changed in this increment.

Preserve exact result counts and versioned evidence paths.

## 11. Documentation

Update the benchmark authoring and architecture documentation.

Explain:

- Stable scenario ID versus immutable revision versus content digest.
- How to create a new scenario revision.
- How to add a structurally different scenario.
- How deterministic execution works.
- How retrieval ranking and result digests are normalized.
- How Box and Pinecone contracts operate.
- Why Pinecone results require Box source verification.
- What each PASS label actually proves.
- Why local adapters do not establish live provider performance.
- How the runtime/evaluation boundary is enforced.

Provide a minimal scenario-authoring example that requires only files and YAML configuration.

Do not describe the framework as proving live provider quality when only local adapter evidence exists.

## 12. Scope and completion

This increment is complete when:

1. Scenario identity, revision, and content digest have separate responsibilities.
2. Historical references cannot be silently orphaned by content changes.
3. Identical benchmark runs produce identical normalized result digests.
4. The second structurally different scenario passes the complete runner, not merely the loader.
5. No Acme-specific assumptions are required by the generic engine.
6. Box and Pinecone application contracts are explicitly tested.
7. Core verifies authoritative Box source content and provenance before relying on it.
8. Pinecone remains discovery-only.
9. Evaluation remains technically inaccessible to Core and the Personal Agent.
10. Gmail automation and its thread matcher fix remain correct.
11. Existing R1–R10 and Option A guarantees remain intact.
12. Benchmark result labels accurately distinguish local and live execution.
13. Required local PG18 and repository verification gates pass.

## 13. Delivery boundaries

Complete local implementation and verification autonomously.

Do not:

- Commit or push.
- Deploy.
- Run live Neon migrations.
- Send Gmail messages.
- Mutate Box or Pinecone resources.
- Change OAuth configuration.
- Consume or modify the pending Owner approval/deployment digest.
- Modify Miniapp Studio or F1.

Preserve the currently uncommitted benchmark implementation and all existing changes.

Do not stop for planning questions. Resolve implementation details using the existing accepted architecture and the decisions above. Escalate only genuine structural conflicts or human-held authorization requirements.

At completion, report:

- Actual base commit and working-tree state.
- Changed files and migrations.
- Scenario identity/revision design.
- Determinism evidence and repeated-run result digests.
- Full second-scenario runner results.
- Box/Pinecone contract coverage.
- Security and evaluation-isolation evidence.
- Regression and repository gate results.
- Remaining live-provider verification requirements.

Distinguish LOCAL PASS, BLOCKED, and NOT RUN honestly.

The goal is not merely a benchmark that passes Acme. The goal is a benchmark framework whose results remain trustworthy as other users create, revise, and evaluate substantially different business scenarios.

**Important sequencing:** this prompt does not authorize committing the existing uncommitted work, changing the approval digest, or proceeding with the live deployment. It hardens the benchmark independently.