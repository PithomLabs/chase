I've confirmed the commit chain: `a9b2b8e → 597a9bb → ea2773e → af97ce2` = HEAD. Working tree has two untracked files; the acceptance log is the excluded artifact (prompt9.md is this review prompt itself). Let me start reading the core review targets.



Good. Key observations so far: embed only covers `schema templates scenarios` (not benchmarks-eval), loader validates locks v2 separating id/revision/digest. Now let me read the eval package, seed, corpus DB, migration, and Gmail files in parallel.


Now let me read the migration, store/corpus.go, host corpus.go, domain models, and api.go in parallel.


The repo has advanced to HEAD af97ce2 (beyond the plan-6.2 state I saw earlier). Let me find migration 000006 and read current gmail.go, api.go, and the eval structural test.


Migration 000006 wasn't found at internal/migrations. Let me locate it and read the API, runner test, loader test, and eval YAML files.


Migration 000006 isn't at the expected path despite appearing in the diffstat. Let me locate it and read the remaining key files.


Found it at `internal/store/migrations/`. Let me read both migration files plus the contract test, runner test, and eval YAMLs.


Migration 000006 adds nullable columns with only a non-unique index — no unique constraint. Let me read the runner test, eval YAMLs, and scenario files.


Rich findings. Now let me read the eval YAMLs, scenario files, and loader.go to verify assertions and generality claims.


Now let me read loader.go fully, the golden world setup, and the local provider ops to check determinism and provenance concerns.


Loader is rigorous. Now let me check local provider determinism, golden world setup, inv900 scenario, and Taskfile benchmark tasks.


The grep/glob defaulted to the kilo worktree, not the chase repo. Let me re-run with the correct path.


Let me find the golden world test setup, read test-db.sh, and list host test files.


Excellent. Found the concurrency TOCTOU in `EnsureCorpusRun` (no unique constraint, racy SELECT-then-INSERT). Now let me read the evidence package, corpus engine test, and adversarial test.


Engine tests are thorough (14 sends, threading, no-dup rerun, reconcile-before-retry). Now let me read the evidence package and adversarial test.


I now have a thorough understanding. Let me verify the tests actually pass against PG18 and read the remaining R5/RLS test files.


b1_test.go and rls_test.go are excellent (R5/R6 maintained). Now let me attribute findings to specific commits by examining what each commit introduced.


Attribution is now clear. Let me verify the key tests actually pass against PG18. I'll run the benchmark, corpus, and R5 test suites.


Migration v6 applies cleanly and inv900 passes. Let me confirm all benchmark/determinism/structural tests passed with a summary.


All host tests pass. Let me run the corpus store/engine, R5, and provider contract tests specifically.


All tests pass (66.9s for host suite). Let me verify commit integrity — check the committed evidence logs in af97ce2 for secrets and confirm the excluded acceptance log is uncommitted.


Let me confirm whether the benchmark evidence logs are committed in af97ce2 (they don't appear as untracked, so they should be tracked).


I now have complete, independently verified evidence. All tests pass against a disposable PostgreSQL 18, migration v6 applies cleanly, and I've confirmed the TOCTOU race. Here is my final adversarial review report.

---

# CHASE — Independent Adversarial Review: Commits 597a9bb → ea2773e → af97ce2

**Scope:** Cumulative change from base `a9b2b8e` through `af97ce2` (HEAD), read-only. Repository `/home/chaschel/Documents/go/chase`.

## Commit Integrity (verified)

- Parent chain: `a9b2b8e → 597a9bb → ea2773e → af97ce2 = HEAD`, correctly ordered. No remotes (all local).
- Per-commit workstreams match their messages:
  - `597a9bb` — canonical corpus, loader, runner, Gmail automation (acme scenario, 14 messages, embed.go, corpus.go, gmail.go, api.go, models.go).
  - `ea2773e` — scenario identity, lock v2, generalized seeding, determinism, provider contracts (inv900 scenario, loader.go lock v2, result.go, store/corpus.go EnsureCorpusRun, migration 000006, seed.go, contract_conformance_test.go).
  - `af97ce2` — `governing_evidence_missing` vs `governing_sow_ambiguous` distinction (models.go, api.go, adversarial_test.go, rules_test.go).
- No secrets/credentials/private keys committed (scanned committed evidence logs — clean).
- **Artifact hygiene:** `af97ce2` commits 6 generated benchmark evidence logs into `plans/evidence/` (`benchmark-determinism-*`, `benchmark-contracts-*`, `benchmark-generality-*`). These are generated artifacts committed to the repo — minor hygiene concern, no secrets.
- The intentionally excluded `plans/evidence/acceptance-20261228T021533Z.log` is **untracked/uncommitted** (preserved). `plans/prompt9.md` is this review prompt (also untracked).

## Independent Verification Performed

- `go build ./...` ✓ (exit 0)
- `./scripts/test-db.sh` against a **disposable PostgreSQL 18 container** (migration v6 applies cleanly):
  - Benchmark/structural/determinism suite: PASS (`TestBenchmarkScenarioAcmeInvoiceDispute`, `TestBenchmarkScenarioInv900MissingGoverning`, `TestBenchmarkDeterminismDoubleRun`, `TestNormalizeSnapshotClassification`, `TestStructuralSeparation`, `TestScenarioRevisionIntegrity`)
  - Corpus store/engine suite: PASS (`TestCorpusStoreSenderConnectionsAndRun`, `TestCorpusRunRevisionConflict`, `TestCorpusHistoricalNullIdentityAndRLS`, `TestCorpusEngineSendsThreadsAndSkipsApplied`, `TestCorpusEngineReconcilesUnknownBeforeRetry`)
  - R5 framework post-call suite: PASS (`TestGmail4xxIsNotApplied`, `TestGmailMissingThreadIDIsAmbiguousUnknown`, `TestGmailUnknownReconcilesToAppliedWithCompleteReceipt`, `TestOptionAGmailSendInjectsCoreOwnedAuthorizationHeader`, `TestOptionAGmailTokenRefreshFailureIsNotApplied`, `TestGmailRestartMidReconcileResumesWithoutBlindResend`)
  - RLS full matrix (37 tables): PASS (`TestFullTenantRLSMatrix`, `TestTenantRLSIsolation`)
  - Provider contracts: PASS (`TestLocalBoxContract`, `TestLocalPineconeContract`, `TestProductionAdapterContractErrors`)
- **All green results are LOCAL PASS** — Box/Pinecone/Gmail are exercised against `httptest` local fakes and fake transports, not live providers.

---

## Findings Summary

| ID | Severity | Commit | File/line | Guarantee affected |
|---|---|---|---|---|
| F-01 | MAJOR | ea2773e | `internal/store/corpus.go:120-152`; `internal/store/migrations/000006_scenario_identity.up.sql:9-16` | Scenario identity fail-closed / data integrity |
| F-02 | MINOR | ea2773e | `internal/host/benchmark_runner_test.go:87`; `internal/benchmarkeval/result.go:40` | Deterministic result digest reproducibility |
| F-03 | MINOR | af97ce2 | `plans/evidence/benchmark-*.log` (6 committed files) | Commit hygiene — no generated artifacts |
| F-04 | INFORMATIONAL | 597a9bb | `internal/benchmark/loader.go:284-339` | Scenario schema completeness |
| F-05 | INFORMATIONAL | ea2773e | `internal/host/corpus.go:602` | Code clarity (discarded content_digest) |
| F-06 | INFORMATIONAL | ea2773e | `internal/host/b1_test.go:127-139` | Test robustness (timing-based assertion) |

Only **F-01** is a confirmed defect that breaks a stated guarantee. F-02 is a latent reproducibility risk. The rest are hygiene/observations.

---

## Detailed Findings

### F-01 — MAJOR / CONFIRMED — TOCTOU race in EnsureCorpusRun allows duplicate scenario identity with divergent digests

**File/line:** `internal/store/corpus.go:120-152` (introduced in `ea2773e`); migration `internal/store/migrations/000006_scenario_identity.up.sql:9-16`.

**Guarantee affected:** "Same ID+revision with different bytes is rejected fail-closed. Historical rows are never rewritten." (README §Scenario identity; store/corpus.go:74-78 doc comment on `ErrScenarioRevisionConflict`.)

**Failure mechanism:** `EnsureCorpusRun` checks for a conflicting existing row with a plain `SELECT ... WHERE tenant_id=$1 AND scenario_id=$2 AND scenario_revision=$3` (corpus.go:129-131), then inserts with `ON CONFLICT (tenant_id, effect_id) DO NOTHING` (corpus.go:145). The check and insert are **not atomic**, and migration 000006 creates only a **non-unique** index `chase_corpus_sends_identity_idx(tenant_id, scenario_id, scenario_revision)` — no `UNIQUE` constraint. Two concurrent `EnsureCorpusRun` calls for the same `(scenario_id, scenario_revision)` with different `manifest_hash` values can both observe "no existing row," then both insert successfully, leaving two rows with the same identity triple but different content digests. The fail-closed guarantee is violated under concurrency.

**Reproduction:** Call `EnsureCorpusRun` concurrently from two goroutines with identical `ScenarioID`/`ScenarioRevision` but different `manifest_hash` (e.g. "digest-aaa" vs "digest-bbb"), same `effect_id` prefix is not required since conflict key is `(tenant_id, effect_id)` and seeds can use distinct effect IDs. Both inserts succeed; querying `chase_corpus_sends` shows two rows, same `scenario_id`/`scenario_revision`, different `manifest_hash`.

**Consequence:** Data integrity — a scenario revision becomes associated with two different content digests, breaking the identity/digest separation the migration was designed to enforce. Downstream delivery/audit rows are ambiguous about which scenario bytes they represent.

**Why existing tests missed it:** `TestCorpusRunRevisionConflict` (corpus_db_test.go:133) tests the conflict **sequentially** (second call returns conflict). No concurrent invocation test exists. Migration adds no unique constraint to enforce at the DB level.

**Recommendation:** Add a `UNIQUE` index/constraint on `(tenant_id, scenario_id, scenario_revision)` (partial, excluding NULLs for historical rows) in migration 000006, and make `EnsureCorpusRun` rely on a single atomic `INSERT ... ON CONFLICT` that inspects the existing digest, or wrap the check+insert in `SERIALIZABLE` / an advisory lock. Do not implement during this review.

---

### F-02 — MINOR / POTENTIAL — Benchmark digest may be nondeterministic due to unordered binding query

**File/line:** `internal/host/benchmark_runner_test.go:87-98` (`benchmarkObserved`); `internal/benchmarkeval/result.go:40` (`bound_conversations` is a stable digest field).

**Guarantee affected:** "BENCHMARK PASS is reproducible" / "two executions really run against independent equivalent worlds" (README §Deterministic execution).

**Failure mechanism:** `benchmarkObserved` populates `obs.BoundConversations` from `SELECT thread_id FROM chase_gmail_thread_bindings WHERE tenant_id=$1 AND invoice_id=$2` with **no `ORDER BY`**. Row return order depends on physical storage/index scan order, not insertion order. `bound_conversations` is a **stable** field fed into `BuildSnapshot` → `NormalizeSnapshot` → SHA-256 digest. If Postgres returns bindings in a different order across reset worlds, the digest differs even though the business result is identical.

**Consequence:** False nondeterminism failures (or, conversely, false confidence if order happens to be stable in the current environment). The determinism test currently passes only because insertion order coincides with scan order in the test DB — not by guarantee.

**Recommendation:** Add `ORDER BY thread_id` (or sort the slice in Go before building the snapshot) so `bound_conversations` is deterministic.

---

### F-03 — MINOR / CONFIRMED — Generated benchmark evidence logs committed to repository

**File/line:** `plans/evidence/benchmark-determinism-20261228T071140Z.log`, `benchmark-determinism-20261228T072423Z.log`, `benchmark-contracts-20261228T071155Z.log`, `benchmark-contracts-20261228T072438Z.log`, `benchmark-generality-20261228T071200Z.log`, `benchmark-generality-20261228T072444Z.log` — all committed in `af97ce2`.

**Guarantee affected:** Commit integrity — "No unrelated files, generated artifacts ... were committed" (review scope §4).

**Failure mechanism:** `af97ce2` (and the working tree) contains generated `Taskfile`-produced evidence logs inside the committed tree. These are reproducible test output, not source. No secrets were found in them (scan for password/secret/token/dsn/private-key returned clean).

**Consequence:** Repository pollution with regeneratable artifacts; risk that future evidence logs accidentally contain secrets or PII.

**Recommendation:** Add `plans/evidence/*.log` to `.gitignore`; keep evidence logs out of commits (the excluded `acceptance-...log` is already untracked — consistent).

---

### F-04 — INFORMATIONAL — Loader does not validate `governing_sow_id` references an actual governing document

**File/line:** `internal/benchmark/loader.go:284-339` (`validateScenarioFile`, introduced `597a9bb`).

**Guarantee affected:** Scenario schema validation rejects inconsistent data.

**Failure mechanism:** `validateScenarioFile` validates IDs, emails, amounts, currency, dates, sender roles, receiver — but never checks that `sf.GoverningSOWID` corresponds to a document with `relationship == governing_sow`, or that any governing_sow document exists. A scenario can declare a dangling `governing_sow_id`; the inconsistency only surfaces at runtime in `SeedDemo` (which synthesizes `sow-<client>` when empty).

**Consequence:** Data-authoring errors surface late (at seed/run time) rather than at load time.

**Recommendation:** In `validateScenarioFile` or `loadDocuments`, require that if `GoverningSOWID` is non-empty, a document with that ID and `relationship == governing_sow` exists.

---

### F-05 — INFORMATIONAL — `content_digest` discarded in handleCorpusSend

**File/line:** `internal/host/corpus.go:602` (`scenarioID, scenarioRevision, _ := CorpusScenarioIdentity()`).

**Guarantee affected:** None functional — the manifest_hash (content digest) is still used as `manifest_hash` and recorded in audit (corpus.go:618). Pure clarity/minor.

---

### F-06 — INFORMATIONAL — Timing-based assertion in R5 ambiguous-thread test

**File/line:** `internal/host/b1_test.go:127-139` (`TestGmailMissingThreadIDIsAmbiguousUnknown` loops 5s waiting for `gmailReconcileHits > 0`, then sleeps 400ms to assert no resend).

**Guarantee affected:** Test robustness (R5 UNKNOWN/no-blind-retry).

**Failure mechanism:** Relies on wall-clock sleeps and a hit counter rather than deterministic state assertions. Passes locally but is timing-sensitive.

---

## Verification Matrix

| Guarantee | Classification | Evidence |
|---|---|---|
| Scenario identity fail-closed (sequential) | VERIFIED | `TestCorpusRunRevisionConflict`, `TestScenarioRevisionIntegrity`, loader `VerifiedLock` |
| Scenario identity fail-closed (concurrent) | **FAILED** (F-01) | No unique constraint; racy SELECT-then-INSERT; no concurrency test |
| Historical NULL identity preserved | VERIFIED | `TestCorpusHistoricalNullIdentityAndRLS` |
| RLS tenant isolation (37 tables) | VERIFIED | `TestFullTenantRLSMatrix`, `TestTenantRLSIsolation` |
| R5 UNKNOWN / no blind retry / restart recovery | VERIFIED | `b1_test.go` (4xx→not_applied, missing thread→unknown+reconcile, malformed→reconcile-to-applied, restart→no resend) |
| Option A authenticated send | VERIFIED (LOCAL PASS only) | `TestOptionAGmailSendInjectsCoreOwnedAuthorizationHeader` vs httptest mock returning `test-access-token` — NOT live Google |
| Deterministic digest reproducibility | VERIFIED (current env) / POTENTIAL (F-02) | `TestBenchmarkDeterminismDoubleRun` passes; unordered binding query (F-02) |
| Structural eval/runtime separation | VERIFIED | `TestStructuralSeparation` (embed excludes eval; no runtime source imports benchmarkeval) |
| Box/Pinecone contracts (local + fake transport) | VERIFIED (LOCAL only) | `contract_conformance_test.go` — local adapters + httptest production adapters; live `NOT RUN` |
| Acme ≠ INV-900 (generality) | VERIFIED | `TestBenchmarkScenarioInv900MissingGoverning` — different tenant/client/invoice/currency/due date, same generic path |
| R1–R10 maintained | VERIFIED | b1_test.go + rls_test.go + golden tests carry forward Plan 6.2 guarantees |

## Unverifiable Items (NOT VERIFIED)

- **Live Gmail:** Option A send against real Google (OAuth consent, token exchange, `gmail.users.messages.send`). All local tests use `httptest` returning `test-access-token` / `gmail-sent-1`.
- **Live Box:** Core verifying an original Box document vs trusting Pinecone metadata. Only `LocalBoxOps` fake + `httptest` 500/error cases.
- **Live Pinecone:** Semantic query, wrong-tenant filtering, stale versions. Only `LocalPineconeOps` token-hash fake + `httptest` empty-matches.
- **Live Fly/Neon provisioning:** Not in scope of these three commits; no credentials, never run.
- Live provider behavior is explicitly documented as `NOT RUN` per `docs/benchmark-live-conformance.md`.

## Commit-by-Commit Assessment

- **597a9bb (Prompt8 foundation):** Sound. Canonical corpus + loader + sender validation + Gmail thread binding are well-structured. Loader validation is rigorous (direction, sender_role, seq contiguity, manifest/files parity, lock v1). No defects found in this commit itself.
- **ea2773e (Prompt8.2 hardening):** Mostly sound — lock v2, `VerifiedLock`, `ErrScenarioRevisionConflict`, determinism snapshot, structural separation, generalized seeding all well-designed. **Contains F-01** (the TOCTOU race in `EnsureCorpusRun` + missing unique constraint in migration 000006) and **F-02** (unordered binding query).
- **af97ce2 (Abstention correction):** Sound and minimal. Correctly splits `ErrNoGoverningSOW → governing_evidence_missing` and `ErrAmbiguousGoverningSOW → governing_sow_ambiguous` across `models.go`/`api.go`/`adversarial_test.go`/`rules_test.go`. `TestBenchmarkAmbiguousGoverningSOWStillAmbiguous` confirms two active verified SOWs → ambiguous, not missing. **Contains F-03** (committed generated evidence logs).

**Cumulative interaction:** The three commits compose cleanly — the abstention correction (af97ce2) builds on the identity/seeding (ea2773e) which builds on the corpus foundation (597a9bb). No cross-commit conflicts. The single blocker to safe use is F-01 (concurrency data integrity).

---

## A. Executive Verdict

**NEEDS-REWORK**

The code is well-architected and the R1–R10 / scenario-identity / determinism / isolation guarantees are genuinely implemented and locally verified. However, **F-01 is a confirmed MAJOR data-integrity defect**: concurrent `EnsureCorpusRun` calls can produce duplicate scenario-identity rows with divergent digests because the conflict check is non-atomic and migration 000006 lacks a unique constraint. This directly contradicts the "fail-closed" scenario-identity guarantee and prevents safe push/deployment until fixed (add a unique index on `(tenant_id, scenario_id, scenario_revision)` and/or atomic check-then-insert). F-02 (latent digest nondeterminism) and F-03 (committed generated artifacts) should also be addressed. Once F-01 is fixed, the commits are safe to retain.

## B–G are covered above (findings, detailed reasoning, verification matrix, unverifiable items). Final recommendation below.

## G. Final Recommendation

**Safe to retain, but do NOT push or proceed to live deployment until:**
1. Fix F-01: add `UNIQUE` index on `chase_corpus_sends(tenant_id, scenario_id, scenario_revision)` (partial for non-NULL) in migration 000006 and make `EnsureCorpusRun`'s check-then-insert atomic (single `INSERT ... ON CONFLICT` digest comparison or `SERIALIZABLE`/advisory lock). Add a concurrent-invocation regression test.
2. Fix F-02: `ORDER BY thread_id` in `benchmarkObserved`'s bindings query (or sort in Go) so `bound_conversations` is digest-deterministic.
3. Fix F-03: `git rm --cached` the six committed `plans/evidence/benchmark-*.log` files and add `plans/evidence/*.log` to `.gitignore`.

All other guarantees (R1–R10, identity fail-closed sequentially, RLS, UNKNOWN recovery, Option-A local path, eval/runtime separation, generality) are **VERIFIED LOCALLY** and the implementation is of high quality. Local provider contracts are genuinely tested against real adapter implementations behind fake transports — but live Gmail/Box/Pinecone remain `NOT RUN` and must be verified separately before any live demonstration.