I would address all six findings, but **F-01 deserves a deeper correction than simply adding a unique index**. `chase_corpus_sends` appears to represent delivery/run records, and multiple explicitly authorized deliveries may legitimately use the same scenario revision.

The better design is to separate immutable scenario-revision identity from individual delivery records.

Here is the implementation prompt.

## **CHASE — Adversarial Review Remediation**

```plaintext
# CHASE — Root-Cause Remediation of Adversarial Review Findings

## Objective

Address all confirmed findings from the independent review of:

597a9bb
ea2773e
af97ce2

Base: a9b2b8e

The purpose is to correct underlying data-integrity, concurrency,
determinism, schema-validation, evidence-management, and testing
weaknesses.

Do not implement superficial patches that merely make the
current tests pass.

Preserve the established CHASE architecture and all previously
verified guarantees.

## 1. Operating boundaries

Follow AGENTS.md, AGENTS_ZERO_CLI.md, AGENTS_TODO.md and
Taskfile-first conventions.

The coding agent performs all implementation and verification.

Preserve all existing user work and untracked artifacts.
Inspect the actual Git status before modifying anything.

Do not:
- Rewrite or amend existing commits.
- Commit or push.
- Deploy or run live migrations.
- Send Gmail messages.
- Mutate live Box or Pinecone resources.
- Change Google OAuth configuration.
- Touch approval digest b91c09db...
- Modify Miniapp Studio or F1.
- Reopen R1-R10 or Option A.

Complete the fixes as a separate, uncommitted increment.
Present the final diff and evidence for a separate commit decision.

## 2. F-01 — Fix scenario identity concurrency at the data-model level

Severity: MAJOR / confirmed.

Finding:
EnsureCorpusRun performs a SELECT-then-INSERT conflict check.
Migration 000006 has a non-unique index on:

(tenant_id, scenario_id, scenario_revision)

Concurrent calls with different content digests can both observe
no existing row and insert conflicting identities.

The stated guarantee is that the same tenant/scenario/revision
cannot have different content digests.

### Important architectural decision

Do NOT blindly add a UNIQUE constraint to
chase_corpus_sends.

First establish its actual cardinality and lifecycle.

A scenario revision represents an immutable business-data
definition. A corpus send represents an individual delivery/run.

Multiple explicitly authorized deliveries may legitimately use
the same scenario revision.

These are different domain entities and must not be conflated.

### Required underlying design

Evaluate introducing a dedicated immutable scenario-revision
registry, for example:

chase_scenario_revisions

Its logical identity is:

(tenant_id, scenario_id, scenario_revision)

It stores:
- content_digest
- digest_algorithm
- creation metadata

Enforce a database-level UNIQUE or PRIMARY KEY constraint on
the complete tenant/scenario/revision identity.

Preserve chase_corpus_sends as the individual delivery/run
record. Multiple delivery records may reference the same
immutable scenario revision.

Use an appropriate composite foreign key or equivalent
database-enforced relationship.

Historical records with unknown scenario identity must remain
nullable and untouched.

### Atomic registration and conflict handling

Refactor EnsureCorpusRun into one transactionally consistent
operation.

The transaction must:

1. Validate the supplied complete scenario identity.
2. Attempt to register the immutable scenario revision.
3. Use the database uniqueness constraint to serialize
   concurrent registration.
4. Retrieve and verify the existing digest when the identity
   already exists.
5. Return ErrScenarioRevisionConflict when the same revision
   has a different digest.
6. Create or retrieve the individual delivery record.
7. Verify the delivery idempotency key is not being reused
   with a different identity or payload.
8. Commit only after all identity and delivery checks succeed.

Do not rely exclusively on application-level mutexes,
SELECT-then-INSERT, or advisory locking without a database
uniqueness guarantee.

Inspect isolation-level and retry behavior for concurrent
transactions.

A conflicting registration must never silently succeed.

### Concurrency tests

Use independent PostgreSQL connections and synchronization
barriers, not sequential test calls.

Test:

A. Two concurrent registrations:
   Same tenant/scenario/revision, different digests.
   Exactly one digest is accepted; the other receives
   ErrScenarioRevisionConflict.

B. Two concurrent registrations:
   Same tenant/scenario/revision, identical digest.
   Both resolve to the same immutable revision identity.

C. Same scenario revision, different explicitly authorized
   delivery IDs.
   Both delivery records may exist, but share the same digest.

D. Same effect/delivery ID, different identity or digest.
   Must fail closed rather than return an apparent idempotent
   success.

E. Repeated registration after restart.
   Must preserve identity and historical records.

F. Tenant isolation.
   Two tenants cannot observe or overwrite one another's
   scenario revision records.

Verify concurrency behavior under the actual PostgreSQL 18
test workflow.

### Migration

Use a new additive migration if required.

Do not rewrite migration 000006 or historical rows.

Preserve RLS and tenant scoping.

Test migration against:
- Empty database.
- Database containing historical NULL-identity rows.
- Database containing new identity-bearing rows.
- Upgrade and down-migration behavior.

Verify that existing send and retry semantics remain intact.

## 3. F-02 — Make benchmark result ordering canonical

Severity: MINOR / confirmed design weakness.

Finding:
benchmarkObserved obtains bound conversations from a query
without ORDER BY. The resulting collection enters the stable
result digest.

The database does not promise row order without explicit
ordering.

### Required correction

Define whether bound_conversations is semantically an unordered
set or an ordered sequence.

If it represents a set:

- Canonicalize it in Go before building the result snapshot.
- Sort by stable logical thread ID using deterministic
  byte-order semantics.
- Reject unexpected duplicates or handle them according
  to an explicitly defined domain rule.
- Add SQL ORDER BY as an additional optimization/consistency
  measure, not the sole determinism guarantee.

Apply the same discipline to every other collection that
contributes to the result digest.

Do not sort fields whose ordering has actual business meaning.

### Tests

Create identical logical worlds with different insertion orders.

Prove:
- Query results normalize identically.
- Bound conversations have identical canonical ordering.
- Result digests match.
- A meaningful change in conversation membership changes
  the digest.

The normalizer must remain the final authority for canonical
result representation.

## 4. F-03 — Establish a deliberate evidence-artifact policy

Severity: MINOR / confirmed repository-hygiene issue.

Finding:
Six generated benchmark execution logs were committed as part
of af97ce2.

The issue is not simply that files end in .log. The underlying
problem is the lack of an explicit distinction between
durable verification evidence and transient generated output.

### Required correction

Define three artifact classes:

A. Source:
   Code, tests, schemas, documentation, migrations.

B. Durable verification summaries:
   Small, sanitized, reviewable records identifying:
   - Commit SHA.
   - Scenario ID/revision/digest.
   - Verification task and exit status.
   - Test counts and outcomes.
   - Runner and assertion-registry versions.
   - Result digests.
   - Evidence log references.

C. Raw execution transcripts:
   Full generated command output, potentially containing
   unnecessary environment or operational details.

Raw transcripts must be self-capturing, versioned and
secret-scanned, but should not be committed by default.

Store raw transcripts in a dedicated generated-evidence
location with a targeted .gitignore rule.

Retain durable, concise verification summaries in the
repository where required by the evidence-governance policy.

For the six already committed logs:
- Do not rewrite existing Git history.
- Preserve local copies.
- Remove raw generated transcripts from the current tracked
  tree only after confirming their durable evidence summaries
  are preserved.
- Do not globally ignore all plans/evidence content.
- Do not delete plans, review records, or curated evidence.

Keep the intentionally excluded 491 KB acceptance log excluded.

Scan committed and newly generated evidence for secrets and
sensitive operational data.

Do not introduce another status tracker.

## 5. F-04 — Enforce referential integrity in scenario loading

Severity: INFORMATIONAL / confirmed validation gap.

Finding:
The loader accepts a non-empty governing_sow_id without proving
that it identifies an actual document whose relationship is
governing_sow.

SeedDemo also has a fallback that synthesizes a SOW row ID
when the scenario omits it.

These behaviors conceal malformed scenario relationships.

### Required underlying correction

Make scenario relationship semantics explicit.

At load time:

- If governing_sow_id is specified, require exactly one
  corresponding document with relationship governing_sow.
- Reject dangling references.
- Reject references to documents with another relationship.
- Validate all document and case relationship references.
- Reject duplicate logical document IDs.
- Validate relationship cardinality and consistency.

For a scenario with no governing SOW:

- Represent absence explicitly.
- Do not synthesize a governing SOW ID.
- Do not create a fabricated governing SOW database record.
- Preserve the absence through SeedDemo and the Core pipeline.
- Allow the domain resolver to return ErrNoGoverningSOW.

For ambiguity scenarios, represent genuinely applicable
governing candidates explicitly, including their relevant
effective dates and verification state.

Remove implicit business defaults that conceal missing
authoritative evidence.

Tests must cover:
- Valid exact reference.
- Missing reference.
- Dangling reference.
- Wrong relationship type.
- Duplicate IDs.
- No governing SOW.
- Multiple applicable governing SOWs.
- Non-applicable agreements outside the effective date window.

Acme and INV-900 must retain their intended behavior.

## 6. F-05 — Use one canonical scenario identity value

Severity: INFORMATIONAL / clarity and consistency concern.

Finding:
handleCorpusSend obtains the scenario ID and revision while
discarding the digest returned by CorpusScenarioIdentity(),
even though the content digest is separately propagated through
manifest_hash.

This creates two apparent sources for the same identity.

### Required correction

Introduce or standardize a typed identity value:

ScenarioIdentity {
    ScenarioID
    Revision
    DigestAlgorithm
    ContentDigest
}

The identity must originate from the successfully loaded and
verified scenario.

Pass the same immutable identity through:

- Corpus send handling.
- EnsureCorpusRun.
- Audit records.
- Dashboard corpus projection.
- Benchmark result records.
- Historical delivery lookups.

Do not independently recompute identity or retrieve the
digest from an unrelated source at different call sites.

Clarify the role of the legacy CorpusManifestHash() API.
Retain it only where compatibility requires it, and make it
delegate to the canonical identity value.

Remove discarded identity fields and redundant identity
construction.

Add tests proving that the exact verified scenario digest
appears consistently in persistence, audit and projections.

## 7. F-06 — Replace timing-based R5 tests with deterministic coordination

Severity: INFORMATIONAL / test robustness.

Finding:
TestGmailMissingThreadIDIsAmbiguousUnknown relies on waiting
for a timeout and sleeping 400ms before checking that no resend
occurred.

This is a timing-based assumption rather than a deterministic
proof of the retry invariant.

### Required correction

Use explicit synchronization around the fake Gmail provider
and reconciliation path.

For example:

1. Fake provider records the initial send attempt.
2. Fake provider signals that the ambiguous outcome has
   been reached.
3. Reconciliation signals when it starts.
4. A test-controlled channel blocks reconciliation.
5. While reconciliation is blocked, assert that no second
   send request occurs.
6. Release reconciliation.
7. Assert that the durable UNKNOWN outcome is reconciled
   correctly.
8. Assert that no duplicate message is sent.

Use context deadlines only as deadlock safeguards, not as the
proof of correct timing.

Prefer channels, barriers, injected clocks, and explicit
state assertions.

Do not add arbitrary sleeps or production-only hooks just to
make the test pass.

Preserve the production R5 guarantees:
- Definite 4xx means not applied where established.
- Ambiguous outcomes become UNKNOWN.
- Reconciliation precedes retry.
- No blind resend.
- Restart recovery remains correct.

Add regression coverage for the existing restart and
post-call failure scenarios.

## 8. Cross-finding consistency review

After fixing the findings, inspect the interactions:

- Scenario registry and delivery idempotency.
- Scenario revision changes during pending deliveries.
- Audit identity consistency.
- Benchmark reset and durable Flow/effect records.
- Historical identity rows and RLS.
- Loader validation and generalized seeding.
- Canonical result ordering and determinism.
- Evaluation/runtime isolation.
- Gmail retries and corpus revision identity.

An individual finding is not closed merely because its
specific test passes. Verify that the correction preserves
the guarantees of adjacent components.

## 9. Verification

Run focused regression tests for each finding.

Then run:

- Migration tests against PostgreSQL 18.
- Concurrent scenario-registration tests.
- Historical identity and RLS tests.
- Benchmark loader/schema tests.
- Acme and INV-900 complete benchmark runs.
- Determinism double-run tests.
- Box/Pinecone contract suites.
- Gmail sender and matcher tests.
- R5 UNKNOWN/reconciliation tests.
- Affected race tests.
- task benchmark:verify
- task benchmark:determinism
- task benchmark:contracts
- task benchmark:generality
- task verify
- Full PostgreSQL 18 host suite.

Use actual repository targets and approved database bindings.
Never invent endpoints or credentials.

All evidence must be versioned and self-captured according to
repository policy.

Never report skipped or unexecuted tests as PASS.

## 10. Final report

Provide a finding-by-finding remediation matrix:

| Finding | Root cause | Correction | Regression proof | Status |
|---|---|---|---|---|
| F-01 | Identity/run cardinality and race | | | |
| F-02 | Unspecified ordering | | | |
| F-03 | Artifact-policy ambiguity | | | |
| F-04 | Missing relationship validation | | | |
| F-05 | Duplicated identity propagation | | | |
| F-06 | Timing-dependent test | | | |

Also report:
- New migrations and schema changes.
- Concurrency behavior and test results.
- Historical row preservation.
- RLS results.
- Benchmark result digests.
- Gmail retry regression results.
- Changed files and working-tree status.
- New and retained evidence.
- Remaining NOT RUN live-provider checks.

Distinguish fixed defects from intentional design decisions.

## 11. Delivery boundary

Implementation and local verification only.

Do not commit, push, deploy, run live migrations, send Gmail,
mutate Box/Pinecone, change OAuth configuration, or touch
approval digest b91c09db....

Preserve the three existing commits and all user work.

Do not stop for planning questions. Resolve details using
the existing architecture and the requirements above.

Escalate only genuine structural conflicts.

The goal is to make the underlying guarantees true under
concurrency, retries, malformed scenarios, historical data,
and future extension—not merely to make the current review
findings disappear.
```

### **One particularly important architectural distinction**

**Immutable scenario revision registry**

One record per tenant + scenario + revision. It establishes which exact content digest that revision represents.

**Corpus delivery records**

Multiple explicitly authorized send/run records can reference that same immutable revision, each with its own effect identity and delivery lifecycle.

This is the key to fixing F-01 without accidentally breaking legitimate repeat deliveries. It separates **what the scenario is** from **how many times it has been executed**.

The rest of the prompt applies the same principle: fix the underlying data model, canonicalization, validation and synchronization—not just the six observed symptoms.