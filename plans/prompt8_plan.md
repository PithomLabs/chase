# CHASE dynamic benchmark corpus — implementation plan

Derived from `plans/prompt8.md` (consolidated benchmark proposal) and
`plans/prompt8.1.md` (Option 1 + customizable-framework requirement),
with open choices settled by Owner Q&A. Nothing in this plan is
implemented yet; this file is the agreement to execute.

## Goal

Make a versioned, schema-driven benchmark corpus the canonical source
for the demo scenario, keep the committed Gmail sender automation
intact by having it consume that corpus, and add a deterministic local
benchmark runner that scores the five capabilities and four adversarial
cases. The benchmark engine must be reusable: other users can author
new scenarios as files only — no Go code, no hardcoded Acme constants.

## Success Criteria

1. `benchmarks/scenarios/acme-invoice-dispute/` is the single source of
   truth for the 14 messages, 5 logical conversations, and 4 documents.
   The hardcoded Go manifest and the divergent 6-message `DemoMessages`
   fixture are gone; a consistency test proves files == behavior.
2. Sender automation loads the reference scenario through the shared
   loader; live sending behavior, threading, durable attempts, and
   identity binding are unchanged (existing corpus tests pass against
   the loader-backed manifest).
3. `task benchmark:verify` runs the deterministic harness locally and
   prints `BENCHMARK PASS` only when every assertion in the scenario's
   `evaluation/` passes, including the four adversarial cases.
4. A second, minimal synthetic scenario (different names, counts, and
   thread structure, test-only) runs through the same loader/runner —
   proving no Acme/14/5/4/4 hardcoding.
5. Runtime/evaluation isolation is structural: runtime packages cannot
   load `evaluation/`; a test enforces that the loader's runtime view
   never includes expected-behavior or relevance labels.
6. No synthetic benchmark rows are ever written to
   `chase_gmail_messages`; live Gmail/Box/Pinecone paths and the pending
   approval/deployment workstream are untouched. Miniapp Studio/F1
   untouched. `task verify` and the PG-backed host suite pass.

## Settled decisions (Owner Q&A)

- **Scope: Option 1.** Canonical files + benchmark adapter + deterministic
  harness now. Live Box/Pinecone/Gmail benchmark execution stays out;
  the pending approval/migration/deploy workstream proceeds separately.
- **Canonical source:** `benchmarks/scenarios/acme-invoice-dispute/`
  (prompt8.1 layout supersedes prompt8's root `demo-corpus/`). Go loads
  files via `go:embed` + one shared loader; `corpus.lock` holds the
  deterministic content hash (sorted paths + bytes), verified on load.
- **Sender automation binding:** loads the reference scenario's manifest
  via the same loader. Per-message sender roles come from the scenario;
  actual addresses still come from env config
  (`CHASE_CLIENT_SENDER_EMAILS`, receiver mailbox). The hardcoded
  `CorpusManifest()` literal is deleted.
- **Harness depth:** deterministic state assertions over the Core
  pipeline with local fakes (existing golden-harness pattern). No live
  model in the benchmark verdict; live-model/integrated execution
  remains the separate demo path.
- **Scoring shape:** declarative YAML selects from a versioned registry
  of typed Go assertion kinds — `evidence_cited`,
  `distractor_excluded`, `invoice_state_equals`,
  `abstained_with_reason`, `source_version_verified`,
  `tenant_isolation_enforced`. New scenario = configuration only; new
  capability = one small typed assertion added to the registry. No
  expression language.
- **Generality proof:** second minimal scenario in tests.
- **Authoring contract:** ordinary scenarios are files + config only
  (`benchmarks/schema/`, `benchmarks/templates/`). No executable
  plugins in this increment.

## Current-state facts (verified in repo)

- `a9b2b8e` on `main` (not pushed) contains sender automation with the
  manifest hardcoded in `internal/host/corpus.go:CorpusManifest()` and
  hash `CorpusManifestHash()` over the JSON literal. No live corpus
  rows exist yet (deploy pending), so changing hash derivation now
  orphans nothing.
- `docs/demo-corpus-delivery.md` is today's packet: exact 14 messages
  plus expected relationships/behavior "kept outside agent runtime
  context".
- `internal/evidence/corpus.go` has `DemoDocuments()`/`DemoChunks()`
  (4 docs: SOW, rate card, invoice, delivery acceptance; Box
  file/version + content hash provenance) and a divergent 6-message
  `DemoMessages()` fixture. `cmd/chase-core -verify-corpus` prints
  their counts (`task corpus:verify`).
- Correspondence ingestion: `Host.SyncGmail` (`internal/host/gmail.go`)
  writes `chase_gmail_messages`; dashboard/binding read domain refs
  (`internal/app/service.go` dispute messages + `BindGmailThread`).
  The benchmark adapter must feed that domain ref layer directly —
  never insert fake provider rows.
- The four adversarial cases already exist as requirements in
  `docs/demo-corpus.md` (unverified payment claim; missing/unverifiable
  governing evidence; draft changed after approval; cross-tenant
  access) and are partly covered by golden/plan6 tests today.
- YAML libraries are already in the module graph (`gopkg.in/yaml.v3`,
  `go.yaml.in/yaml/v4` indirect); the loader will use one directly.

## Approach

New `internal/benchmark` package owns: scenario loading + schema
validation, `corpus.lock` hashing/verification, the runtime view
(case facts, correspondence refs, documents with provenance), the
benchmark adapter (runtime view → domain correspondence refs +
local Box/Pinecone fakes seeded from scenario documents), and the
runner + assertion registry. `internal/host` corpus automation and
`internal/evidence` migrate onto the loader; `evaluation/` is read
only inside `internal/benchmark` runner code and tests.

Documents are authored as Markdown in the scenario dir and rendered
to text-native PDFs through the existing `internal/evidence/pdf.go`
at local-load time, preserving page/section provenance identical to
today's fixtures. Live Box seeding paths are not modified.

## Steps

1. **Schema + templates** (`benchmarks/schema/`, `benchmarks/templates/`):
   JSON/YAML schema for `scenario.yaml`, `manifest.yaml`, correspondence
   front matter, `expected-behavior.yaml`, `adversarial-cases.yaml`;
   a minimal author template. Validation errors are exact and local.
2. **Loader + lock** (`internal/benchmark`): embed `benchmarks/`, parse
   and schema-validate a scenario, compute/verify `corpus.lock`
   (deterministic over sorted relative paths + file bytes, excluding
   the lock itself). Stable logical IDs (`msg-001…`, conversation
   groups) — never invented Gmail IDs. Unit tests: schema failures,
   lock mismatch, hash stability.
3. **Author the Acme reference scenario**: move the exact 14 bodies/
   subjects/order from `docs/demo-corpus-delivery.md` into
   `correspondence/*.md` (YAML front matter: id, conversation group,
   sender role, direction, subject), the 4 documents into
   `documents/*.md` (text moved verbatim from `DemoDocuments`
   fixtures), relationships/recipient/sender-roles into
   `manifest.yaml`, expected relationships + five-capability outcomes
   into `evaluation/expected-behavior.yaml`, and the four adversarial
   cases into `evaluation/adversarial-cases.yaml` (typed assertions +
   scenario mutations such as withheld governing document).
4. **Rewire sender automation**: `CorpusManifest()` is replaced by the
   loader's reference-scenario view; `CorpusManifestHash()` becomes the
   lock hash. Adapt `internal/host/corpus*.go` call sites and tests
   (exact-content test now asserts loader output equals scenario files
   and packet values). Confirm no live delivery rows exist to orphan.
5. **Replace local fixtures**: `DemoDocuments`/`DemoChunks` derive from
   the scenario documents; `DemoMessages` is deleted in favor of the
   benchmark adapter's runtime refs. Update `-verify-corpus` output to
   canonical counts (documents=4, messages=14) via the loader.
6. **Benchmark adapter + runner**: feed runtime refs through the same
   domain path the dashboard/binding use (no `chase_gmail_messages`
   inserts — assert row count stays zero for benchmark tenants);
   seed local Box/Pinecone fakes from scenario documents; run the
   existing deterministic agent pipeline (golden-harness pattern);
   evaluate typed assertions; print per-capability results and
   `BENCHMARK PASS`/`BENCHMARK FAIL` with the failing assertion kinds.
   Wire `task benchmark:verify`.
7. **Generality proof**: add the minimal second scenario under test
   data (different client, invoice, 2 conversations, 1 distractor);
   loader + runner tests execute it end-to-end. Grep gate: runner and
   loader contain no scenario-specific literals (no "INV-001", no
   counts 14/5/4 as constants).
8. **Docs**: `docs/demo-corpus-delivery.md` becomes a pointer to the
   canonical scenario (automation exception text retained); update
   `docs/demo-corpus.md`; add `benchmarks/README.md` authoring guide
   (customize a scenario by files only). Keep the excluded 491 KB
   evidence log out of source commits, per prior decision.

## Validation Plan

- `go test ./internal/benchmark/...` — loader/schema/lock unit tests;
  runtime-view isolation test (evaluation data absent).
- PG-backed: `TEST_CHASE_DATABASE_URL=… go test ./internal/benchmark/ ./internal/host/ -run 'Benchmark|Corpus|Sender|Golden'` — the
  adapter ingests the canonical scenario through the existing
  local-fixture seed path (SeedDemo: synthetic, refused on non-local
  DBs) and the runner asserts the pipeline inserts no additional
  `chase_gmail_messages` rows during the run; the live provider sync
  path remains the only source of Gmail-provenance records. Five
  capabilities asserted; four adversarial cases pass (payment claim
  leaves `payment_state=unpaid`; withheld evidence abstains; tampered
  draft invalidates approval; cross-tenant reads leak nothing).
  (Amended during implementation to match the existing ingestion seam;
  evaluation-isolation structure follows `plans/prompt8_plan_review.md`.)
- `task benchmark:verify` → `BENCHMARK PASS` (Acme) and second-scenario
  result; deliberate mutation check (flip one expected value → FAIL).
- `task verify` and full PG host suite green; existing corpus
  engine/sender tests green against loader-backed manifest.
- Manual (cannot automate): none required for this increment; live
  `GMAIL LIVE PASS` remains gated on the separate deploy + Owner
  consent/send workstream.

## Risks / Non-goals / Open questions

- Non-goals: live benchmark execution, live Box/Pinecone changes,
  executable plugins, expression DSL, blind-evaluation corpus,
  Miniapp Studio/F1 changes, credential-boundary changes.
- Risk: hash switch (`CorpusManifestHash`) — safe only because no live
  corpus rows exist; step 4 must re-verify that before rewiring.
- Risk: golden-harness determinism — runner must reuse the existing
  deterministic local pipeline, not the live inference worker.
- Sequencing: independent of the pending approval/deploy; do not block
  or consume that digest. Land as its own commit(s) after `a9b2b8e`.
- Open questions: none remaining — scope, canon, binding, harness
  depth, scoring shape, and generality proof were settled in Q&A
  (prompt8.1 + `docs/todo_plan.md` update + final round).
