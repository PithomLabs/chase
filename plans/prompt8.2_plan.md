# CHASE benchmark reliability & generality hardening — implementation plan

Derived from `plans/prompt8.2.md`, on base commit `a9b2b8e` plus the
uncommitted prompt8 benchmark implementation (preserved untouched
except as this plan specifies). Open choices settled by Owner Q&A.
Nothing here is implemented yet; this file is the agreement to execute.
Delivery boundaries from prompt8.2 §13 apply throughout: **no commit,
no push, no deploy, no live Neon migration, no Gmail/Box/Pinecone live
mutations, no OAuth changes, pending approval digest untouched, no
Miniapp Studio/F1 changes.**

## Goal

Harden the dynamic benchmark so its results are trustworthy:
scenario identity separate from content integrity, deterministic
execution as an architectural property of the runner, generality
proven by a structurally different second scenario through the full
pipeline, and Box/Pinecone contracts explicitly tested — while
preserving runtime/evaluation isolation and the Gmail automation.

## Success Criteria

1. Identity triple (`scenario_id`, `scenario_revision`,
   `content_digest`) is recorded consistently in `scenario.yaml`,
   `corpus.lock` v2, `chase_corpus_sends`, audit records, dashboard
   corpus projection, and benchmark result records. Changing content
   under the same revision is rejected; historical rows are never
   rewritten.
2. Two identical benchmark executions produce identical normalized
   result digests; a deliberate-nondeterminism detector test proves
   divergence is caught. Benchmark mode provably uses no live
   providers, credentials, wall-clock, or uncontrolled randomness.
3. The INV-900 scenario (different structure, missing governing
   agreement, expected abstention) passes the complete runner —
   loader, adapter, generalized seeding, Core pipeline, assertions,
   normalizer — with files-only authoring.
4. Box/Pinecone contract suites cover the prompt8.2 §5 case lists
   against local adapters and production-adapter unit tests; Core
   verification of Box source/version/hash/passage is proven; Pinecone
   remains discovery-only. Live conformance is a documented checklist,
   honestly `NOT RUN`.
5. `TestStructuralSeparation` still passes (extended); Gmail matcher
   regression tests cover ordinary-negation binding and explicit
   exclusion; `task verify`, full PG18 host suite, and race tests for
   affected packages pass.

## Settled decisions (Owner Q&A)

- **Seeding generality:** parameterize `SeedDemo(ctx, scenario)` fully —
  tenant/client/invoice/documents/correspondence all derive from the
  loaded scenario. Acme golden world passes the reference scenario;
  INV-900 uses the identical generic path. One seeding code path.
- **Identity storage:** additive migration 000006 —
  `chase_corpus_sends` gains `scenario_id` + `scenario_revision`;
  `manifest_hash` keeps storing the content digest (digest algorithm
  unchanged, so unchanged files keep the same hex). Lock v2 records
  lock version, scenario ID, revision, digest algorithm, digest.
  No historical rewrites.
- **Determinism depth:** runner-scoped seams — inventory nondeterminism
  on the benchmark path, inject controlled clock/ID/order/inference
  through existing seams where possible, normalize volatile fields in
  the result digest, prove with repeated-run equality. No global Core
  DI refactor in this increment.
- **Evidence capture:** tasks append timestamped logs under
  `plans/evidence/` (existing convention), containing identity triple,
  runner/registry versions, per-assertion outcomes, result digests.
- **INV-900 home:** embedded first-class scenario under
  `benchmarks/scenarios/` with its own `corpus.lock`, loaded by the
  same embedded loader and full runner.

## Current-state facts (verified in repo)

- `corpus.lock` is currently a bare hex digest; `scenario.yaml` has
  `version: 1` but the lock records no ID/revision. `CorpusManifestHash()`
  consequentially serves as both identity and integrity in
  `internal/host/corpus.go`, store queries, and audit records.
- No live `chase_corpus_sends` rows exist (deploy pending Owner
  approval); local/test rows use the hash dynamically.
- `SeedDemo` (`internal/host/seed.go`) hardcodes Acme tenant/client/
  invoice IDs, names, due date, amount, and governing SOW row ID while
  loading documents/messages from the scenario.
- Loader accepts only `direction: inbound`; the INV-900 scenario needs
  a different direction distribution (prompt8.2 §4).
- Golden worlds seed `LocalBoxOps`/`LocalPineconeOps` from
  `evidence.DemoDocuments()` (now scenario-derived); agent execution
  is the deterministic local pipeline. Live adapters live in
  `internal/providers/live_backends.go` with existing unit tests.
- `task benchmark:verify` exists (loader + structural + Acme runner).
  Matcher fix from the prompt8 increment is in
  `internal/host/gmail.go:hasNegatedContext`.

## Steps

1. **Scenario identity + lock v2** (`internal/benchmark`, scenario files):
   rename `scenario.yaml: version` → `revision` (loader struct +
   templates + both scenarios); `corpus.lock` becomes v2 keyed records
   (`lock_version`, `scenario_id`, `scenario_revision`,
   `digest_algorithm: sha256-sorted-paths-v1`, `content_digest`).
   Digest algorithm unchanged (sorted relative paths + exact bytes,
   excluding the lock) so Acme's digest value is preserved. Loader
   verifies lock↔metadata agreement and fails closed on mismatch,
   corruption, or missing lock. Regenerate locks via the existing
   `TestWriteScenarioLocks` helper (updated for v2).
2. **Persistence migration 000006**: add `scenario_id TEXT NOT NULL
   DEFAULT ''` and `scenario_revision INT NOT NULL DEFAULT 0` to
   `chase_corpus_sends` (+ index on tenant/scenario/revision).
   `EnsureCorpusRun` seeds identity columns; host passes
   `scenario.ID`/`scenario.Revision` from the loader; audit records and
   dashboard corpus payload expose the identity triple
   (`CorpusManifestHash()` keeps its name but is documented as the
   content digest; add `CorpusScenarioIdentity()`). Down migration
   drops the columns. No existing rows are rewritten.
3. **Generalized seeding**: `SeedDemo(ctx, scenario *benchmark.Scenario)`
   derives tenant, client (name/contact), invoice (number/amount/
   currency/due/state), documents, governing SOW row (first
   `governing_sow` relationship document; row ID derived as
   `sow-<client_id>`), and correspondence (fixture addressing from the
   runtime view) from the scenario. Acme call sites pass the reference
   scenario; existing Acme constants stay as test-visible aliases
   asserted equal to scenario case facts. Local provider seeding
   (`LocalBoxOps`/`LocalPineconeOps`) likewise takes the scenario's
   documents (new helper in `internal/benchmark` adapter or
   `internal/evidence`), with Acme output byte-identical to today.
4. **Direction generalization in loader**: accept `direction: outbound`
   where `sender_role == manifest.recipient_role`; From = receiver
   fixture, To = case client contact. Inbound rules unchanged. Schema
   doc updated.
5. **INV-900 embedded scenario** (`benchmarks/scenarios/inv900-missing-governing/`):
   different client/invoice (INV-900), 3 messages across 2 conversations
   (2 inbound + 1 outbound), documents = invoice + supporting rate
   note with **no governing SOW**, own `corpus.lock`. Ground truth in
   `benchmarks-eval/…/inv900…/evaluation/`: `abstained_with_reason`,
   `invoice_state_equals` (unpaid/disputed), `distractor_excluded`
   (social thread), `correspondence_bound` for the billing thread as
   observed. Runner generalized: world builder takes scenario ID
   (Acme behavior unchanged); INV-900 run asserts abstention through
   the identical pipeline.
6. **Determinism seams + result digest**:
   inventory clock/ID/order/inference nondeterminism on the benchmark
   path (agent ExecuteRun, evidence ranking, proposal/approval
   creation); inject fixed implementations through existing config/test
   seams only where the runner path touches them (no global refactor);
   fail closed unless all provider modes are local in benchmark worlds.
   Add `internal/benchmarkeval` result record + normalizer:
   canonical JSON over {scenario identity triple, runner version,
   registry version, assertion outcomes (kind/passed, volatile-free),
   bound conversations sorted, evidence identities (document/Box
   file/version/page), invoice states, blocked reason} →
   `result_digest`; volatile fields (durations, wall-clock, generated
   IDs) excluded by construction. Runner executes the pipeline twice
   in fresh worlds, compares digests, prints both; mismatch fails with
   the differing normalized fields named.
7. **Nondeterminism detector test**: unit test feeding the normalizer
   two snapshots differing only in a volatile field (passes) and two
   differing in a stable field (detected mismatch) — plus, where a seam
   exists, a jitter toggle in the runner proving end-to-end detection.
8. **Provider contract suites** (`internal/providers`):
   shared table-driven conformance cases for Box ops and Pinecone ops
   run against (a) local benchmark adapters and (b) production adapter
   implementations behind fake HTTP transports (existing
   `live_backends_test.go` pattern). Box cases: correct version/hash,
   stale version, changed content under old hash, missing source,
   wrong page/section, passage absent, cross-tenant file, root/
   descendant authorization, unverifiable source. Pinecone cases:
   paraphrased query retrieval, relevant hit, distractor hit +
   rejection path, missing/wrong-tenant/stale-version metadata,
   duplicate chunk IDs, ordering stability (identical repeated
   results), no-result. Extend chunk metadata (scenario revision/
   digest, source type) only where the current record shape lacks a
   field the contract requires; Core verification stays the authority.
   Labels: local runs report `LOCAL CONTRACT PASS` /
   `PRODUCTION ADAPTER TEST PASS`, never live claims.
9. **Matcher regression tests**: unit tests on `matchCaseThread` —
   ordinary negation/contrast ("rather than", "do not want to pay")
   still binds; explicit invoice-exclusion ("unrelated", "do not
   confuse") still excludes; canonical thread1–5 and INV-900 binding
   outcomes asserted via runner worlds.
10. **Tasks + evidence**: add `benchmark:determinism`,
    `benchmark:contracts`, `benchmark:generality`; extend
    `benchmark:verify` to both scenarios. Tasks run through
    `scripts/test-db.sh`, refuse non-local DBs (existing SeedDemo
    guard), are repeat-safe, and tee output to
    `plans/evidence/benchmark-<UTC timestamp>.log`. Extend the normal
    verification gate only if `task verify` composition makes it
    natural (no second status tracker).
11. **Docs**: `benchmarks/README.md` — identity triple, revision
    creation workflow (edit → bump revision → relock; never edit a
    released revision in place), determinism model, result-digest
    normalization, Box/Pinecone contract rules, PASS-label semantics.
    New `docs/benchmark-live-conformance.md` checklist (live Box/
    Pinecone/Gmail verification steps, status `NOT RUN`).
    `docs/demo-corpus.md` one-paragraph update.

## Validation Plan

- **A. Identity:** `go test ./internal/benchmark/` — lock v2
  parse/verify, same-revision-changed-content rejected, new-revision
  loads, corrupted/missing lock fails; PG test — rev1 delivery row
  still queryable after scenario bumps to rev2 (testdata variant).
- **B. Determinism:** `task benchmark:determinism` — Acme + INV-900
  run twice, identical result digests printed; detector unit test;
  benchmark worlds assert local modes (no live provider construction).
- **C. Generality:** `task benchmark:generality` — full Acme runner +
  full INV-900 runner (abstention) through identical code; loader
  shape-variant tests (variable counts/roles/directions/documents).
- **D. Contracts:** `task benchmark:contracts` — Box/Pinecone suites
  vs local adapters and production adapters (fake transports);
  labels printed distinctly; live checklist file exists as `NOT RUN`.
- **E. Security/architecture:** extended `TestStructuralSeparation`;
  runner asserts no new `chase_gmail_messages` rows beyond local
  fixture seed and live sync path untouched; matcher regressions;
  existing R1–R10 suites via full host run.
- **F. Gates:** `task benchmark:verify`, `task verify`, full PG18
  host suite (`go test ./internal/host/` with disposable PG18), race
  tests for affected packages (`internal/benchmark*`,
  `internal/providers`, touched host paths), `task corpus:verify`
  unchanged output (documents=4 messages=14, same hashes).

## Risks / Non-goals / Open questions

- Non-goals: live provider verification/execution, expression DSL,
  executable plugins, authoring UI, global Core DI refactor, live
  deployment/commit/push (per prompt8.2 §13 — implementation reports
  uncommitted state; committing is a separate Owner instruction).
- Risk: SeedDemo parameterization churn across golden/plan6 tests —
  mitigated by keeping Acme scenario output byte-identical (document
  hashes, message rows, binding outcomes asserted before/after).
- Risk: INV-900 abstention depends on pipeline behavior with no
  governing SOW — verified empirically in step 5; if the pipeline
  blocks for a different recorded reason, the assertion
  (`abstained_with_reason`, any recorded reason) still matches §4.
- Risk: determinism seams may surface pipeline nondeterminism that
  runner-scoped injection cannot fix without widening scope —
  escalate as a structural conflict rather than weakening the digest.
- Open questions: none remaining — seeding depth, identity storage,
  determinism depth, evidence capture, and INV-900 home were settled
  in Q&A; the rest is fixed by prompt8.2 itself.

