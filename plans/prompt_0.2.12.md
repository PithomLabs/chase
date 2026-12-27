# Miniapp Studio v0.2.12 — G1 Framework Compatibility Remediation

## Mission

Resolve **G1 — Framework compatibility**, specifically **G-01: stale-`PENDING` ownership**, in Miniapp Studio and prepare the framework for an accepted v0.2.12 release.

This is an independent Miniapp Studio project. CHASE is being planned concurrently in a separate repository and workstream.

Do not modify CHASE, implement CHASE-specific behavior or introduce CHASE-specific contracts into Miniapp Studio.

The purpose of this work is to close the framework-level correctness issue that currently prevents applications such as CHASE from safely performing consequential Miniapp business writes.

## 1. Scope and constraints

Work exclusively in the Miniapp Studio repository.

Target: **Miniapp Studio v0.2.12**.

G-01 is the scope and release objective. Do not turn this into a general framework refactor or use it as an opportunity to add unrelated capabilities.

Preserve:
- Miniapp Studio's framework-only purpose.
- The existing Role 2a / Role 2b application model.
- API v3 contracts and existing durable execution mechanisms.
- Existing tenancy, authorization and transaction-policy boundaries.
- The framework freeze: no provider integrations, plugin loader, new workflow engine or application-specific business logic.
- PostgreSQL 18 as the release compatibility target.
- Taskfile-first and zero-CLI engineering workflow.

Do not modify the framework's public contracts unless the G-01 correction demonstrably requires it. If a public contract change is required, document the compatibility impact and versioning consequences before proceeding.

Do not bypass the defect using direct SQL from applications, private framework internals, a parallel effect engine or application-specific recovery logic.

## 2. Phase 0 — establish the actual baseline

Before editing:

1. Inspect the current repository, branch, working tree, local and remote refs, tags and latest main commit.
2. Verify the actual v0.2.11 state. Do not assume that a release candidate is an accepted release merely because it is visible on GitHub.
3. Read the canonical G1/G-01 definition, README, release documentation, framework contract manifest, relevant ADRs and implementation code.
4. Trace the exact `PENDING` lifecycle through acquisition, ownership, execution, renewal or expiry, completion, failure, cancellation, retry and recovery.
5. Identify the authoritative state store, transaction boundaries, concurrency controls and all code paths that can change ownership or finalize the operation.
6. Identify the existing tests and gaps that led to G-01 remaining open.

Produce a concise evidence report identifying:
- What `PENDING` represents in the actual implementation.
- How its current owner is identified.
- How stale ownership is detected.
- What currently prevents or permits reclamation.
- What happens when the original owner resumes after another owner has taken over.
- Whether any stale owner can still finalize or execute a consequential operation.
- The smallest framework-level correction that closes the defect.

Do not infer semantics from names alone. Trace the implementation.

If the actual repository contradicts release documentation, report the discrepancy and use the implementation plus canonical release policy as the basis for the remediation.

## 3. Required G-01 correctness semantics

The implementation must establish an unambiguous ownership and recovery model for `PENDING` operations.

At minimum, prove these invariants:

### Ownership

- Every active `PENDING` operation has one authoritative current owner.
- Ownership acquisition and ownership transfer are atomic.
- Two competing workers cannot both hold valid authority to finalize the same operation.
- A worker that has lost ownership cannot complete, mutate or otherwise finalize the operation.
- Ownership checks apply at the consequential state transition, not merely when work starts.

### Stale ownership and reclamation

- The framework has a defined and testable rule for determining when ownership is stale.
- A stale operation can be recovered without relying on an application to manipulate private framework state.
- Reclamation cannot create two valid owners.
- A previously stalled owner cannot resume and overwrite the state established by the new owner.
- Recovery remains safe under concurrent workers, process crashes and retries.

Use the smallest reliable mechanism supported by the existing framework and database contracts. Conditional state transitions, ownership generations or fencing tokens may be appropriate, but inspect the current architecture before choosing an implementation.

Do not add a general-purpose distributed-lock service or another execution engine.

### Consequential-operation safety

A stale ownership fix must not make uncertain external operations unsafe.

In particular:

- Do not repeat a consequential external action merely because the worker that initiated it disappeared.
- If an action may have succeeded but its result was not durably recorded, represent the outcome as uncertain and reconcile before another execution.
- Preserve existing record-once/replay guarantees where available.
- If the framework cannot establish whether an external action occurred, fail closed rather than blindly retrying.
- Read-only operations may retain their existing retry behavior, but must not gain accidental mutation authority.

Do not simply enable all mutating agent tools because G-01 is fixed. Verify the separate durable execution and record-once/replay requirements that govern those tools.

### Transactions and authorization

- Ownership changes and consequential state transitions must respect existing transaction and TxPolicy semantics.
- Authorization must be checked through the existing framework contracts.
- Tenant context must never be treated as authorization by itself.
- No stale owner may bypass authorization because it acquired ownership earlier.
- Failure, rollback and cancellation must leave a state that can be safely recovered.

## 4. Required adversarial tests

Build tests against the actual framework implementation. Use real PostgreSQL 18 for database-dependent concurrency and recovery tests.

At minimum, cover:

1. Normal acquisition and successful completion.
2. Two workers concurrently attempting to acquire the same `PENDING` operation.
3. A worker becoming stale and another worker safely reclaiming ownership.
4. The original worker resuming after ownership has transferred.
5. The stale original worker attempting to finalize after takeover.
6. A process crashing before performing the consequential action.
7. A process crashing after the external action may have occurred but before the result is durably recorded.
8. Duplicate requests and retries.
9. Concurrent renewal, expiry and ownership-transfer attempts.
10. Cancellation while ownership is changing.
11. Database transaction rollback during acquisition or finalization.
12. Multiple workers and processes racing over the same operation.
13. Repeated recovery attempts after partial failures.
14. Read-only operations retaining their intended behavior.
15. Mutating operations remaining disabled where record-once/replay requirements are not satisfied.

The critical adversarial test is:

**Worker A acquires ownership, becomes stale, Worker B takes ownership and proceeds, then Worker A resumes. Worker A must be unable to execute or finalize using its old ownership.**

Run the test repeatedly and under the race detector where applicable.

Use deterministic synchronization barriers rather than sleeps as the primary mechanism for concurrency tests.

Tests must prove outcomes through persisted state and observable execution evidence, not only mocked return values.

## 5. Implementation requirements

Implement the smallest correct framework-level remediation.

Requirements:
- Reuse existing API v3, durable execution, database and transaction-policy machinery.
- Keep ownership state authoritative and durable.
- Make state transitions conditional on the currently valid owner/version.
- Make retries and recovery idempotent.
- Preserve existing behavior for unrelated framework functionality.
- Preserve fail-closed behavior when ownership or external execution outcome is uncertain.
- Avoid introducing CHASE concepts or provider-specific behavior.
- Avoid schema migrations unless the implementation genuinely requires them. If required, make them reversible and test them against PostgreSQL 18.
- Document any unavoidable compatibility change.

Do not weaken tests or relax release gates to obtain a green result.

## 6. F1 is out of scope

F1 — operator session issuance — is not the CHASE framework compatibility blocker addressed by this work.

Do not bundle F1 remediation into G-01 merely because both appear in release-candidate documentation.

Only expand scope if direct code evidence proves an F1 dependency is inseparable from correctly implementing or testing G-01. If that happens, document the exact dependency and request an owner decision before expanding the work.

CHASE will implement its own persistent sessions using T1 `webauth` mechanics. Do not add CHASE-specific session functionality to Miniapp Studio.

## 7. Acceptance evidence

G-01 may be marked closed only when all of the following are true:

- The ownership and stale-recovery invariants are documented.
- The adversarial ownership-transfer test passes.
- A stale owner demonstrably cannot finalize after takeover.
- Concurrent acquisition and recovery tests pass against real PostgreSQL 18.
- Ambiguous external outcomes fail closed and are not blindly repeated.
- Existing API v3 and TxPolicy guarantees remain intact.
- Existing tests and regression suites pass.
- Race testing passes for the relevant concurrency paths.
- The release documentation and framework contract manifest accurately describe the behavior.
- Independent review finds no remaining path for stale ownership to authorize a consequential write.

Provide an evidence matrix mapping each G-01 invariant to:
- Implementation location.
- Test name.
- Test execution result.
- Evidence artifact.
- Acceptance conclusion.

Do not report G-01 as closed based solely on unit tests or documentation changes.

## 8. Validation and engineering workflow

Use the repository's Taskfile-first workflow.

All routine build, test, vet, race, database, validation and release-preparation operations must use documented, idempotent Taskfile tasks.

If a required task is missing, add or improve the Taskfile task. Do not work around it with ad hoc CLI commands.

Use the existing local Docker PostgreSQL 18 environment. Do not add a PostgreSQL 19 compatibility lane.

Run the appropriate:
- Formatting checks.
- Static analysis and vet.
- Build and full test suites.
- PostgreSQL 18 integration and concurrency tests.
- Race tests.
- Release-contract and manifest checks.
- Independent review.

Preserve existing database volumes and test isolation rules.

No Fly deployment is required to prove the database ownership invariant.

## 9. Version and release preparation

Prepare the framework for **v0.2.12**.

Update the appropriate:
- Release notes.
- Framework contract manifest.
- G1/G-01 status and acceptance evidence.
- ADR or design documentation, if needed.
- Tests and test evidence.
- Version and compatibility references.

Do not claim that v0.2.12 closes G-01 until the evidence matrix is complete and independently reviewed.

Prepare the release candidate and release checklist. Do not tag, publish or claim a completed release unless the required release gates have passed and the applicable owner authorization is present.

The final release must be traceable to its exact commit and tag.

## 10. Project separation and final report

This workstream must not:
- Modify the CHASE repository.
- Start CHASE implementation.
- Introduce CHASE-specific code or contracts.
- Change settled architecture unrelated to G-01.
- Silently resolve unrelated open framework gates.

At completion, report:

1. Baseline repository and release status.
2. Root cause of G-01, with implementation references.
3. Chosen remediation and why it is the smallest correct fix.
4. Files and contracts changed.
5. Adversarial test matrix and results.
6. PostgreSQL 18 and race-test evidence.
7. Independent review findings.
8. Remaining limitations or blockers.
9. v0.2.12 release readiness and exact commit.
10. Explicit G-01 verdict: PASS, FAIL or BLOCKED.

**Definition of done:** A released and accepted Miniapp Studio v0.2.12 closes G-01 with reproducible evidence and permits the consequential business-write behavior required by downstream applications, without weakening existing authorization, durability or external-action safety guarantees.
