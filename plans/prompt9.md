I recommend an **independent hostile senior-engineer review of all three commits as one system**, with separate attribution of findings to each commit. The reviewer must not assume the reported green tests prove the architecture is correct.

Use this prompt:

## **Adversarial code review prompt**

```plaintext
# CHASE — Independent Adversarial Review
# Dynamic Benchmark, Reliability and Generality

## 1. Role

Act as an independent principal engineer and hostile security/
reliability reviewer.

Your job is to find defects, not validate the implementation
team's claims.

Assume:
- The implementation may contain subtle correctness defects.
- Passing tests may prove only the behavior the authors expected.
- Mocks may conceal production adapter failures.
- Security boundaries may be correct in ordinary execution
  but fail under concurrency, retries, malformed input,
  or unexpected lifecycle transitions.
- Documentation may claim stronger guarantees than the
  implementation actually provides.

Do not implement fixes.

Do not approve based on test counts or implementation summaries.

Inspect the actual committed source, tests, migrations, documentation,
and execution evidence independently.

## 2. Exact review scope

Review these three ordered commits:

1. 597a9bb — Prompt8 foundation
   Canonical corpus, loader, runner, Gmail sender automation.

2. ea2773e — Prompt8.2 hardening
   Scenario identity, lock v2, migration 000006, generalized
   seeding, INV-900, determinism, Box/Pinecone contracts.

3. af97ce2 — Abstention correction
   governing_evidence_missing, tightened ground truth,
   two-SOW ambiguity regression, supporting documentation.

Review the cumulative change from base a9b2b8e through af97ce2.

Inspect the commit history, parent relationships, actual commit
trees, and final working tree.

The reported working tree contains one intentionally excluded
uncommitted artifact:

plans/evidence/acceptance-20261228T021533Z.log

Do not modify, stage, delete, or include this artifact.

Do not modify source files, tests, migrations, documentation,
evidence, Git history, or configuration.

Do not commit or push.

Do not deploy, run live migrations, send Gmail messages, or
mutate live Box/Pinecone resources.

Do not touch the pending approval digest b91c09db....

Miniapp Studio and F1 are outside scope.

## 3. Review principles

- Review the code, not the authors' explanation.
- Trace important behaviors from entry point to persistence
  and external effect.
- Verify invariants across components, not only individual functions.
- Challenge assumptions in tests and mocks.
- Identify concurrency and failure-recovery defects.
- Distinguish genuine security guarantees from conventions.
- Verify that the benchmark cannot accidentally use live providers.
- Do not confuse production-adapter tests with live provider proof.
- Do not propose architectural expansion unless a concrete
  defect requires it.
- Do not report speculative style preferences as findings.

Use exact file paths and line numbers for every finding.

Severity:
- BLOCKER: security, data integrity, authorization or fundamental
  correctness defect that prevents safe use.
- CRITICAL: major failure of a central product guarantee.
- MAJOR: material functional, reliability, isolation or
  reproducibility defect.
- MINOR: localized issue with limited impact.
- INFORMATIONAL: non-blocking observation or future concern.

## 4. Commit integrity and change-scope review

Verify:

- The three commits are ordered and have the expected parent chain.
- Each commit contains the intended workstream.
- No implementation files were accidentally omitted.
- No unrelated files, generated artifacts, secrets, credentials,
  private keys, or environment contents were committed.
- The final committed tree contains the verified implementation.
- No intermediate reconstruction lost or reintroduced changes.
- The intentionally excluded acceptance log remains uncommitted.
- Documentation and evidence correspond to the actual commits.

Identify findings by introducing commit:
597a9bb, ea2773e, af97ce2, or pre-existing baseline.

## 5. Canonical corpus and loader

Investigate:

- Whether the 14 correspondence records have exactly one
  authoritative source.
- Whether sender automation and benchmark execution really
  consume the same canonical scenario.
- Whether scenario schema validation rejects malformed,
  incomplete, inconsistent, or unsupported data.
- Whether the loader handles optional fields and variable
  numbers of messages, conversations and documents.
- Whether correspondence direction and sender-role validation
  are correct for inbound and outbound messages.
- Whether ordering and logical conversation relationships
  are deterministic.
- Whether scenario-specific assumptions remain hidden in
  loaders, adapters, seeding, assertions or UI code.
- Whether corpus-lock verification can be bypassed.
- Whether path traversal, malformed YAML, duplicate IDs,
  invalid relationships or ambiguous metadata can cause
  unsafe or inconsistent loading.
- Whether embedded runtime files contain only approved
  runtime corpus material.

Verify Acme and INV-900 are genuinely different scenarios,
not merely renamed variations.

## 6. Scenario identity and migration 000006

Treat this as a high-risk area.

Verify that these concepts remain separate:

- scenario_id
- scenario_revision
- content_digest

Investigate:

- Lock v2 parsing and validation.
- Digest computation over the exact canonical bytes.
- Path sorting, byte stability and lock self-exclusion.
- Same ID/revision with changed content.
- New revision with changed content.
- Missing, corrupted or inconsistent locks.
- Historical records with unknown identity.
- New records requiring complete identity.
- Historical manifest hashes and audit records.
- Tenant-scoped scenario uniqueness.
- Concurrent EnsureCorpusRun calls.
- Transaction atomicity and race conditions.
- Stale revision conflicts under concurrent requests.
- Migration from populated and empty databases.
- Up/down migration correctness.
- Index correctness and uniqueness assumptions.
- Preservation of RLS policies.

Specifically challenge the claim that historical rows are never
rewritten. Inspect actual SQL and transaction paths.

A nullable identity column must not become a route around the
complete-identity requirement for new records.

An existing scenario revision with a different digest must fail
closed. It must never be silently updated.

## 7. Generalized seeding and domain correctness

Inspect SeedDemo(ctx, scenario) end to end.

Verify that all scenario-specific facts derive from the loaded
scenario rather than hidden Acme constants.

Challenge:

- Tenant and client creation.
- Invoice amount, currency, due date and state.
- Document relationships.
- Governing SOW resolution.
- Correspondence creation and direction.
- Sender/recipient identity resolution.
- Local Box/Pinecone fixture creation.
- Repeat seeding and idempotency.
- Partial failures and cleanup.
- Cross-tenant access.
- Database transaction boundaries.

Verify Acme remains behaviorally equivalent.

Verify INV-900 exercises the same generic path with different
structural characteristics.

No synthetic benchmark message may be inserted into
chase_gmail_messages.

The benchmark adapter must feed the domain-level correspondence
interface without impersonating Gmail.

## 8. Runtime/evaluation isolation

Treat this as a security boundary.

Verify:

- Root benchmarks embedding contains runtime corpus only.
- Evaluation files reside outside embedded runtime assets.
- internal/benchmark remains runtime-safe.
- internal/benchmarkeval is evaluation-only.
- No production source imports the evaluator.
- Core and Personal Agent binaries cannot embed evaluation data.
- Agent tools and APIs cannot expose expected answers or
  relevance labels.
- Runtime metadata does not leak hidden evaluation information.
- Structural tests actually inspect the dependency/build boundary
  rather than merely inspecting a returned runtime view.

Attempt to identify an indirect path through generated assets,
test helpers, embed patterns, package dependencies, or API
responses that could expose evaluation material.

## 9. Determinism and result digest

Challenge the claim that BENCHMARK PASS is reproducible.

Investigate every source of nondeterminism on the actual
benchmark execution path:

- Wall-clock time.
- Random ID generation.
- Database-generated identifiers.
- Map iteration.
- Retrieval ordering and tie-breaking.
- Chunk ordering.
- Model/inference calls.
- Provider fallback.
- Flow execution.
- Approval and evidence creation.
- Concurrent database operations.
- Cleanup and reseeding between fresh worlds.

Verify the runner cannot construct or invoke live providers
in benchmark mode.

Inspect fresh-world isolation. Determine whether the reset
actually removes all state created by the first run, including
records created outside the obvious transaction.

Inspect the normalized result digest:

- Are all business-significant fields included?
- Are volatile fields explicitly classified?
- Can new fields be silently ignored?
- Could removing a significant field cause false equality?
- Are evidence identities and source versions preserved?
- Are assertion outcomes stable and unambiguous?

Challenge whether two executions really run against independent
equivalent worlds.

Verify that deliberate jitter is detected end to end, not
merely by a unit test of the normalizer.

Reproduce failures where feasible.

## 10. Box and Pinecone provider contracts

These integrations are central to CHASE's differentiation.

### Pinecone

Verify that Pinecone is discovery-only.

Challenge:
- Tenant and case metadata filtering.
- Wrong-tenant results.
- Stale Box versions.
- Missing or corrupted metadata.
- Duplicate chunk IDs.
- Stable ranking and ordering.
- No-result behavior.
- Distractor retrieval and rejection.
- Semantic query behavior.
- Metadata propagation through Provider Worker to Core.

Determine whether local adapter tests actually exercise
the same semantic contract as the production adapter.

### Box

Verify:
- Exact file identity.
- Exact version identity.
- Content-hash verification.
- Page and section attribution.
- Passage membership in the original content.
- Stale-version rejection.
- Changed content under an old hash.
- Missing documents.
- Cross-tenant file access.
- Tenant root and descendant enforcement.

Challenge whether Core independently verifies the original
Box document or merely trusts Pinecone metadata.

A retrieved Pinecone passage must never become authoritative
contractual evidence without original-source verification.

### Production adapter tests

Verify that fake HTTP transports exercise real production
adapter implementations, including request construction,
response validation, error paths, authentication boundaries,
timeouts and malformed responses.

Identify behavior covered only by mocks.

Do not call these tests live provider verification.

## 11. Gmail automation and thread binding

Inspect the complete sending and retrieval lifecycle.

Challenge:

- Sender identity binding.
- Client sender allowlist.
- Distractor/AP sender separation.
- Receiver identity.
- OAuth callback binding.
- Thread creation and reply linkage.
- Subject and In-Reply-To/References handling.
- Exact canonical message content.
- Durable per-message send attempts.
- UNKNOWN outcome handling.
- Message-ID reconciliation.
- Duplicate prevention.
- Resume behavior.
- Concurrent send requests.
- Changed scenario revision after previous delivery.
- Approval payload binding.

Inspect the thread matcher fix carefully.

Verify:
- Ordinary negation and contrast language does not exclude
  relevant conversations.
- Explicit invoice-exclusion language still excludes distractors.
- Thread 1 through Thread 5 bind correctly.
- INV-900 binds its billing conversation and excludes its
  distractor conversation.

Look for false positives and false negatives beyond the
specific regression examples.

Do not weaken the R1 case-binding security guarantees.

## 12. Governing evidence semantics

Verify the distinct domain errors:

- ErrNoGoverningSOW →
  governing_evidence_missing
- ErrAmbiguousGoverningSOW →
  governing_sow_ambiguous

Challenge every mapping, API response, UI fallback,
ground-truth assertion and test expectation.

Verify:
- No governing SOW produces the missing-evidence reason.
- Multiple genuinely applicable and indistinguishable
  governing SOWs produce the ambiguity reason.
- A governing SOW outside the applicable date window does
  not count as an applicable candidate.
- Unverified or unrelated documents cannot satisfy governing
  evidence requirements.
- INV-900 abstains for the intended semantic reason.
- The Acme missing-evidence adversarial case asserts the
  specific expected reason.
- Neither benchmark accepts arbitrary blocked reasons.

A generic infrastructure failure must never satisfy an
abstention assertion.

## 13. Existing security and architecture guarantees

Recheck the relevant R1–R10 guarantees against this cumulative
change.

In particular:
- Gmail case binding.
- Callback identity binding.
- Nonce and replay protection.
- Durable effect handling.
- UNKNOWN reconciliation.
- Runtime DB-role and RLS guarantees.
- Worker-mode fail-closed behavior.
- OAuth revocation and credential custody.
- Approval context and exact-payload binding.
- No unauthorized provider access.
- Role 2a proposal-only boundary.
- Role 2b Core authority.

Check that benchmark additions have not created an alternative
path around existing controls.

Do not expand the review into unrelated Miniapp Studio/F1 work.

## 14. Taskfiles, verification and evidence

Inspect:
- benchmark:verify
- benchmark:determinism
- benchmark:contracts
- benchmark:generality
- task verify
- PostgreSQL 18 host suite
- affected race tests
- evidence capture scripts

Verify that tasks select local databases safely and refuse
non-local targets where required.

Inspect evidence generation and secret redaction.

A passing task must represent actually executed checks.
A skipped, blocked or incomplete check must not be reported
as PASS.

Re-run the narrowest relevant tests for suspected findings.
Do not modify source files to make tests pass.

## 15. Required adversarial scenarios

Independently reason through and, where feasible, test:

A. A scenario is edited without incrementing its revision.

B. Two concurrent runs attempt to create the same scenario
   revision with different content digests.

C. A historical delivery record has unknown scenario identity.

D. A new revision is created while an older delivery is pending.

E. Benchmark reset leaves Flow/effect records from the first run.

F. The first and second runs return the same digest despite
   different stable evidence.

G. A new assertion result field is added without normalization
   classification.

H. Pinecone returns a valid-looking passage from another tenant.

I. Pinecone returns a passage from an old Box version.

J. Box returns changed content under a previously recorded hash.

K. Gmail returns a successful send response but the durable
   receipt is missing.

L. A relevant email contains ordinary negation language.

M. Two applicable governing SOWs exist.

N. No governing SOW exists.

O. INV-900 is evaluated with its expected-answer material
   accidentally made available to the runtime.

P. A malformed or malicious scenario file attempts to escape
   the intended embedded corpus directory.

Q. A user attempts to seed a benchmark against a non-local
   database.

## 16. Required deliverable

Produce an independent review report.

### A. Executive verdict

Choose exactly one:

- APPROVE
- APPROVE WITH NON-BLOCKING FINDINGS
- NEEDS-REWORK
- REJECT

### B. Findings summary

For every finding include:

| Field | Required content |
|---|---|
| ID | Unique finding identifier |
| Severity | BLOCKER / CRITICAL / MAJOR / MINOR / INFORMATIONAL |
| Commit | Introducing commit |
| File/line | Exact location |
| Guarantee affected | Specific architectural or product invariant |
| Failure mechanism | How it actually breaks |
| Reproduction | Test, trace, or concrete scenario |
| Consequence | Security, data integrity or business impact |
| Recommendation | Underlying correction, not a workaround |

Do not report a concern as a confirmed defect without evidence.
Clearly distinguish confirmed defects from plausible risks.

### C. Detailed findings

Provide full reasoning for every BLOCKER, CRITICAL and MAJOR finding.

Explain why existing tests failed to catch the problem.

### D. Commit-by-commit assessment

Assess separately:
- 597a9bb
- ea2773e
- af97ce2

Then assess their cumulative interaction.

### E. Verification matrix

For every major guarantee report:
- VERIFIED
- FAILED
- PARTIALLY VERIFIED
- NOT VERIFIED

Cite the exact source, test and evidence supporting the classification.

### F. Unverifiable items

Explicitly list anything that cannot be independently verified locally,
particularly actual live Gmail, Box and Pinecone behavior.

### G. Final recommendation

State whether the three commits are safe to retain and whether
any specific changes are required before pushing or proceeding
to live deployment.

Do not assume that because commits already exist on main,
they are approved for push or deployment.

## 17. Absolute review boundary

This is a read-only adversarial review.

Do not:
- Fix findings.
- Edit files.
- Stage or unstage files.
- Commit or amend commits.
- Push.
- Deploy.
- Run live migrations.
- Send Gmail messages.
- Mutate Box or Pinecone.
- Change OAuth configuration.
- Change the pending approval digest.
- Delete or overwrite evidence.

Preserve the only uncommitted excluded acceptance log.

If a finding requires a code change, report it with precise
file/line evidence and a recommended correction. Do not implement it.

The objective is to determine whether CHASE's benchmark
identity, reproducibility, generality, provider verification,
business correctness and security guarantees survive hostile
independent scrutiny.
```

**My recommendation:** require the reviewer to issue a verdict on both the three commits individually and their cumulative behavior. The most important attack surfaces are concurrent scenario identity conflicts, fresh-world determinism, Pinecone-to-Box provenance verification, and whether the benchmark adapter can bypass the live system's security controls.