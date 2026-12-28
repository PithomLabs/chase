# Prompt 9.1 remediation report — adversarial review F-01…F-06

State: implemented as a separate **uncommitted** increment on top of
`af97ce2` (history preserved: `597a9bb`, `ea2773e`, `af97ce2` untouched).
No commit, push, deploy, live migration, or provider mutation.
Approval digest `b91c09db…` untouched. Live Box/Pinecone/Gmail remain
NOT RUN.

## Remediation matrix

| Finding | Root cause | Correction | Regression proof | Status |
|---|---|---|---|---|
| F-01 MAJOR | `EnsureCorpusRun` check-then-insert TOCTOU; migration 000006 non-unique index lets concurrent divergent digests coexist for one revision | Migration 000007: `chase_scenario_revisions` registry (PK = tenant+scenario+revision), composite FK from `chase_corpus_sends`, both-or-none identity CHECK. `EnsureCorpusRun` atomically registers (`INSERT … ON CONFLICT DO NOTHING` + RETURNING/SELECT compare of digest+algorithm → `ErrScenarioRevisionConflict`), then per-seed insert/compare of generation/seq/thread (`ErrCorpusDeliveryConflict`) | Barrier-released concurrency suite A–F on independent pool connections (`corpus_concurrency_test.go`): identical-run convergence, conflicting-digest single winner + zero loser sends, contradictory generation/seq/thread single-winner, incomplete-identity rejection before writes + SQL CHECK/FK violations; populated down/up test (`migration_registry_test.go`); existing sequential conflict + historical-NULL + RLS tests green | Fixed |
| F-02 MINOR | `benchmarkObserved` bindings query unordered; `bound_conversations` is a stable digest field (Go sort in `BuildSnapshot` mitigated but was undocumented; no duplicate rule or insertion-order proof) | `ORDER BY thread_id` in the runner query; set semantics documented in `result.go`; `NormalizeSnapshot` rejects duplicate bound conversations fail-closed; `ListCorpusSends` now `ORDER BY seq, effect_id` | Unit duplicate-rejection tests; `TestBenchmarkBoundConversationsCanonicalOrder` (delete + reverse-reinsert → identical digest; remove member → different digest); Acme/INV-900 result digests unchanged (`b26b2297…`, `03f6ddaa…`) | Fixed |
| F-03 MINOR | Six generated benchmark transcripts committed to git | `plans/evidence/raw/` gitignored; six benchmark logs preserved locally under `raw/` and removed from the tracked tree (`git rm --cached`, no history rewrite); the excluded acceptance log moved under the same raw policy; benchmark tasks (`verify|determinism|contracts|generality`) capture raw logs to `raw/` and generate tracked summaries via `scripts/benchmark-evidence.sh` (HEAD SHA, lock triples, exit status, PASS/FAIL counts, result digests, secrets scan that fails generation on a hit) | Four summaries generated this increment (`plans/evidence/summaries/`); secrets scan clean over summaries + raw logs; `git status` shows logs ignored under `raw/`, summaries trackable; HEAD still `af97ce2` | Fixed |
| F-04 INFO | Loader never validated `governing_sow_id` against loaded documents; `SeedDemo` synthesized `sow-<client_id>` when absent; template/testdata carried governing documents with no declaration | `validateGoverningReference` in the loader (runs before lock verification): at most one `governing_sow` document; declared ID must not dangle and must not name a wrong-relationship document; governing document without declaration rejected; explicit absence (no document + no ID) loads. `SeedDemo` inserts the governing row iff `GoverningSOWID` non-empty — synthesis fallback deleted. Template + testdata declare `governing_sow_id` (`doc-example` / `doc-agreement`); locks regenerated (embedded scenario digests unchanged). Schema note corrected | `TestLoaderGoverningReferenceIntegrity` (7 cases: valid exact, dangling, wrong relationship, undeclared, explicit absence, multiple governing, duplicate IDs); Acme still `needs_approval`, INV-900 still abstains `governing_evidence_missing`, two-SOW DB ambiguity still `governing_sow_ambiguous` | Fixed |
| F-05 INFO (design) | Scenario identity traveled as loose strings; `handleCorpusSend` discarded the digest from the identity tuple | `domain.ScenarioIdentity{ScenarioID, Revision, DigestAlgorithm, ContentDigest}` with `Validate()`; originates from the loaded lock-verified scenario (`Scenario.Identity()`, algorithm captured at load); one value flows through send handling, store registration/stamping, audit, dashboard projection, and benchmark snapshot inputs; `CorpusManifestHash()` delegates to it; per-message seeds no longer carry identity fields | Persisted-row identity equality asserted in `TestCorpusStoreSenderConnectionsAndRun`; full host suite green; scenario content digests unchanged | Fixed |
| F-06 INFO | R5 ambiguous-thread test proved no-resend with wall-clock sleeps and a hit-counter poll | Golden Gmail fake gained nil-by-default hooks (`reconcileStarted` signal, `reconcileGate`, `reconcileDone`) on the reconcile/list handler; `TestGmailMissingThreadIDIsAmbiguousUnknown` rewritten: wait UNKNOWN (state), wait reconcile-started (deadline failsafe only), assert send hits == 1 at that deterministic point, release gate, assert terminal UNKNOWN + hits == 1. No sleeps as proof | `-count=5` spot check: 5/5 PASS; restart/post-call R5 scenarios unchanged and green in the full suite | Fixed |

Interpretation note (F-04): in the embedded Acme scenario,
`governing_sow_id: sow-acme-001` is the governing-SOW **row** ID
seeded from document `doc-sow`, not the document ID. The loader rule
therefore accepts a declared ID that matches the single governing
document's ID exactly (template/testdata style) **or** a distinct
row ID referencing that single governing document (Acme style), and
rejects dangling IDs, IDs naming a wrong-relationship document,
multiple governing documents, and undeclared governing documents.

## New migration

`000007_scenario_registry` (up/down): registry table with force-RLS
tenant policy (same pattern as 000005), `chase_corpus_sends_identity_complete`
CHECK `((scenario_id IS NULL) = (scenario_revision IS NULL))`, and
composite FK `(tenant_id, scenario_id, scenario_revision)` →
registry PK `ON DELETE CASCADE`. Historical both-NULL rows are
FK-exempt (MATCH SIMPLE) and byte-untouched. Down/up exercised
against populated data in `TestMigration000007DownUpPopulated`
(operator note: re-applying up requires identity-bearing sends to
have registry rows).

## Gates run on the final tree

- `task verify` — PASS (deps, fmt, vet, build, hermetic tests).
- `task verify:db` — PASS (full PostgreSQL 18 suite + race suite;
  host race segment 175.7s).
- `task benchmark:verify|determinism|contracts|generality` — all
  PASS; summaries written to `plans/evidence/summaries/`.
  Determinism digests unchanged: Acme
  `b26b2297b8a4ef52334d55c5beb25b6213126849bbbf6bd51ce6d9bfed3ac8cd`,
  INV-900
  `03f6ddaa5754a1731adb1f36637bbdfd8a50ece9e27f3254b680e145e936cacd`.
  F-02 canonicalization therefore did not change snapshot semantics.
- `task corpus:verify` — PASS (`documents=4 messages=14`).
- F-06 spot check `-count=5` — 5/5 PASS.
- Secrets scan over `plans/evidence/summaries/` + `plans/evidence/raw/` — clean.

## Changed files

New: `internal/store/migrations/000007_scenario_registry.{up,down}.sql`,
`internal/host/corpus_concurrency_test.go`,
`internal/host/migration_registry_test.go`,
`scripts/benchmark-evidence.sh`,
`plans/evidence/summaries/` (4 generated summaries),
this report.

Modified: `internal/domain/models.go` (F-05 type),
`internal/benchmark/loader.go` + `loader_test.go` (F-04, algorithm
capture), `internal/store/corpus.go` (F-01 atomic ensure, F-02
ordering), `internal/host/corpus.go` (typed identity threading),
`internal/host/seed.go` (fallback removal),
`internal/host/corpus_db_test.go` / `corpus_engine_test.go`
(new signatures), `internal/host/benchmark_runner_test.go` (F-02
query + canonical-order test), `internal/host/golden_test.go` +
`b1_test.go` (F-06 hooks + rewrite), `internal/benchmarkeval/result.go`
+ `result_test.go` (F-02 set semantics),
`benchmarks/schema/scenario.schema.yaml`,
`benchmarks/templates/minimal-scenario/{scenario.yaml,corpus.lock}`,
`internal/benchmark/testdata/minimal/{scenario.yaml,corpus.lock}`,
`Taskfile.yml`, `.gitignore`, `plans/evidence/README.md`.

Evidence: six benchmark logs preserved under `plans/evidence/raw/`
(untracked from git; deletions staged via `git rm --cached`, files
intact on disk); excluded acceptance log also under `raw/`.

## Remaining NOT RUN / open items

- Live Gmail/Box/Pinecone/Fly/Neon: NOT RUN (unchanged from prior
  increments). Live sender-consent + corpus-send in the UI and
  approval of digest `b91c09db…` remain Owner-gated steps.
- No commit made: the increment is ready for Owner review/commit
  instruction. Staged deletions for the six logs are part of the
  working-tree state above.
