The latest approval is consistent with the previous review. I would consolidate everything into the following implementation decisions, retaining the valid recommendations and correcting two assumptions that could otherwise compromise historical integrity.

APPROVED — PROCEED

# CHASE Benchmark Hardening — Consolidated Implementation Approval

## 1. Approval and scope

Approved. Proceed with prompt8.2 as a separate benchmark reliability and generality hardening increment.

Preserve:

- Base commit `a9b2b8e` and all uncommitted prompt8 benchmark work.
- The existing Acme reference scenario and sender automation.
- The completed runtime/evaluation separation.
- R1–R10 fixes and selected Gmail Option A transport.
- Miniapp Studio and F1 unchanged.
- The pending approval/deployment workstream and digest `b91c09db…` untouched.

No commit, push, deployment, live migration, live Gmail sending, OAuth changes, or live Box/Pinecone mutations.

## 2. Scenario identity and historical integrity

Use the three-part identity:

- `scenario_id`
- `scenario_revision`
- `content_digest`

Upgrade `corpus.lock` to v2 with the lock version, scenario ID, revision, digest algorithm, and content digest.

The digest remains a content-integrity value, not the permanent scenario identity.

Important correction: the digest algorithm stays unchanged, but the Acme digest is preserved only if the exact bytes included in its hash remain unchanged. Renaming `version` to `revision` changes canonical file bytes and therefore may change the digest. Accept and record the newly computed digest; never weaken the hashing rules to preserve an old value.

Use additive migration 000006 for scenario identity columns in `chase_corpus_sends`.

Preserve historical rows without fabricated identity:

- Existing records with unknown scenario identity must remain explicitly unknown, preferably nullable identity columns.
- Every new record must provide the complete identity.
- Never rewrite historical manifest hashes, audit records, or delivery provenance.
- Verify whether existing records reference the old digest before changing its use.

### Stale-row conflict behavior

If `EnsureCorpusRun` finds an existing `(tenant_id, scenario_id, scenario_revision)` with a different content digest, fail closed with a clear scenario-revision conflict.

Never update the existing row. The author must create a new scenario revision.

Verify existing RLS and tenant-scoping policies remain effective after migration. Do not weaken or bypass them.

## 3. Generalized seeding and scenario support

Generalize `SeedDemo(ctx, scenario)` fully.

Tenant, client, invoice, documents, governing-document relationships, and correspondence must derive from the loaded scenario.

Acme and INV-900 must use the same loader, adapter, seeding path, Core pipeline, and typed assertion registry.

Acme's existing business behavior, document content, hashes, and binding outcomes must remain unchanged except for an explicitly explained digest change resulting from canonical metadata changes.

Retain Acme constants only as test-visible aliases whose values are asserted against scenario facts.

Support outbound correspondence when the sender role matches the scenario's declared recipient role.

INV-900 must be structurally different:

- Different client and invoice.
- Three messages across two conversations.
- Mixed inbound/outbound directions.
- Invoice and supporting rate note, without a governing SOW.
- Expected abstention specifically because governing contractual evidence is missing.

The abstention assertion must verify a meaningful reason such as `governing_evidence_missing`. An unrelated infrastructure or execution failure must not satisfy it.

Also verify the invoice remains unpaid and disputed.

## 4. Deterministic execution

Use runner-scoped dependency seams. Do not introduce a global Core dependency-injection refactor.

Control clock, identifiers, inference, retrieval ordering, and other sources of nondeterminism that affect benchmark results.

Benchmark mode must fail closed unless all providers are using approved local deterministic implementations.

### Fresh-world mechanism

Execute the same scenario twice in independently reset benchmark worlds.

Use a dedicated benchmark tenant and reset only its benchmark-owned state, including any Flow, effect, approval, and evidence records created by execution.

Prefer ordered, tenant-scoped cleanup in dependency order. Use table truncation only when a table is exclusively benchmark-owned and truncation cannot affect unrelated state.

Do not assume transaction rollback provides a fresh world unless the complete pipeline is proven transaction-bounded.

After each reset, reseed the scenario and run the full pipeline.

### Result digest

Build a canonical normalized result with a positive allowlist of stable fields.

Include:

- Scenario identity triple.
- Runner and assertion-registry versions.
- Assertion kinds and pass/fail outcomes.
- Bound logical conversations.
- Evidence source identities, versions, hashes, pages and sections.
- Retrieval rankings and stable logical source identities.
- Invoice and collection state.
- Semantically meaningful blocked reason.

Explicitly exclude volatile operational fields:

- Durations.
- Wall-clock timestamps.
- `created_at` and `updated_at`.
- Database-generated primary keys and UUIDs.
- Flow run IDs.
- Approval IDs.
- Evidence reference row IDs.
- Provider-generated message IDs.

Keep operational measurements in evidence logs, not the deterministic digest.

Unknown result fields must fail normalization until explicitly classified. Do not silently ignore fields that have not been assigned a stable or volatile classification.

Add tests proving:

- Two identical normalized results produce identical digests.
- Changes to stable fields produce a mismatch.
- Changes to explicitly volatile fields do not.
- Introducing an unclassified field fails closed.
- Deliberately injected jitter is detected by the end-to-end double-run test.

If pipeline nondeterminism cannot be addressed through runner-scoped seams, report the structural conflict. Do not weaken the digest or remove meaningful fields to manufacture a PASS.

## 5. Box and Pinecone contracts

Preserve the architecture:

**Pinecone discovers. Box substantiates. CHASE Core verifies and decides.**

### Pinecone

Test semantic discovery, relevant and distractor candidates, metadata integrity, tenant/case scoping, stale-version metadata, duplicate chunk IDs, stable ordering, and no-result behavior.

Pinecone results are candidates only, never authoritative evidence.

### Box

Test authoritative source resolution, exact file/version identity, content hash, page/section, passage verification, missing sources, stale versions, modified content, and tenant-root/descendant authorization.

Core must independently verify the original Box source before relying on a Pinecone passage.

Run shared conformance suites against:

- Local benchmark adapters.
- Production adapter implementations with fake HTTP transports.

Report separately:

- `LOCAL CONTRACT PASS`
- `PRODUCTION ADAPTER TEST PASS`

Actual live provider verification remains `NOT RUN` until separately authorized and executed.

## 6. Gmail and runtime security

Preserve the canonical scenario-backed sender automation, exact message content, OAuth identity binding, threading, durable attempts, UNKNOWN reconciliation, and duplicate prevention.

Retain the Gmail matcher regression fix.

Verify:

- Ordinary negation and contrast do not exclude relevant correspondence.
- Explicit invoice-exclusion language still excludes distractors.
- Acme and INV-900 bind correctly.

Never insert benchmark messages into `chase_gmail_messages`.

Preserve the structural separation:

- `internal/benchmark` is runtime-safe.
- `benchmarks-eval/` remains outside the embedded runtime corpus.
- `internal/benchmarkeval` remains evaluation-only.
- Core and Personal Agent binaries cannot embed or import evaluation data or evaluator code.

Extend `TestStructuralSeparation` as needed.

## 7. Tasks, evidence and verification

Add or extend:

- `task benchmark:determinism`
- `task benchmark:contracts`
- `task benchmark:generality`
- `task benchmark:verify`

Use existing Taskfile and self-capturing evidence conventions. Produce timestamped evidence under `plans/evidence/`, recording:

- Scenario identity triple.
- Runner and registry versions.
- Per-assertion outcomes.
- Both normalized result digests.
- Exact test results and exit status.

Verify existing RLS, migration compatibility, historical-row preservation, full Acme and INV-900 execution, provider contracts, Gmail matcher regressions, runtime/evaluation separation, and existing R1–R10 tests.

Run `task verify`, the full PostgreSQL 18 host suite, and affected race tests. Do not claim skipped, blocked, or unexecuted checks as PASS.

## 8. Completion and delivery boundaries

Complete implementation and verification autonomously.

Do not commit or push. Do not deploy, migrate live Neon, send Gmail messages, change OAuth configuration, mutate Box/Pinecone, or touch the pending Owner approval digest.

Report the actual base commit, working-tree changes, migration behavior, historical identity preservation, determinism results, both scenario results, provider-contract results, security evidence, and remaining live verification.

Distinguish LOCAL PASS, BLOCKED, and NOT RUN honestly.

**Execution principle:** preserve working behavior, fix underlying design weaknesses, and never weaken an invariant to obtain a green benchmark result.

**Final decision: approved.** The most important safeguards are the fresh-world isolation, explicit result-field allowlist, and fail-closed stale-revision handling. These make the benchmark's reproducibility and historical integrity enforceable rather than aspirational.