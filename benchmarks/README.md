# CHASE benchmark corpora

Versioned, schema-driven benchmark scenarios for CHASE. The Acme
invoice-dispute scenario is the reference benchmark; the engine is
generic — the runner hardcodes no client, invoice, message count,
thread count, document count, or adversarial-case count.

## Layout

```plaintext
benchmarks/
├── schema/        # runtime corpus contracts (scenario, manifest, correspondence)
├── templates/     # minimal-scenario skeleton to copy
└── scenarios/
    └── acme-invoice-dispute/
        ├── scenario.yaml      # initial case facts + fixture addressing (runtime-visible)
        ├── manifest.yaml      # conversation grouping + delivery metadata (no answers)
        ├── corpus.lock        # deterministic content hash of the scenario files
        ├── correspondence/    # msg-NNN.md: YAML front matter + exact body
        └── documents/         # *.md: YAML front matter + exact text ([[page-break]] between pages)

benchmarks-eval/               # ground truth — NEVER embedded in shipped binaries
└── scenarios/<id>/evaluation/
    ├── expected-behavior.yaml # typed assertions for the reference run
    └── adversarial-cases.yaml # typed assertions + mutations
benchmarks-eval/schema/        # evaluation file contracts
```

Runtime/evaluation isolation is structural (see the structural
correction in `plans/prompt8_plan_review.md`): `internal/benchmark`
loads only this `benchmarks/` tree; `internal/benchmarkeval` loads
the eval tree from disk. Neither CHASE Core nor the Personal Agent
binary embeds or imports evaluation data or evaluator code
(`TestStructuralSeparation` enforces it).

## Author a new scenario (files only, no Go code)

1. Copy `templates/minimal-scenario/` to `scenarios/<your-id>/`.
2. Edit `scenario.yaml` (case facts, sender roles with fixture
   addresses, receiver fixture address) per `schema/scenario.schema.yaml`.
3. Write `correspondence/msg-NNN.md` files: front matter `id`, `seq`
   (contiguous from 1), `conversation`, `sender_role`, `direction:
   inbound`, `subject`, `received_at` (RFC3339); body is the exact
   message text. Use stable logical IDs — never invented Gmail IDs.
4. Group messages into conversations in `manifest.yaml` (each message
   listed exactly once, in seq order; roles must match front matter).
5. Add source documents under `documents/*.md` (front matter carries
   Box folder/file/version provenance; separate pages with a line
   containing only `[[page-break]]`).
6. Regenerate the lock:
   `UPDATE_BENCHMARK_LOCK=1 go test ./internal/benchmark/ -run TestWriteScenarioLocks`
   (also covers the template and testdata roots). The loader refuses
   scenarios whose lock does not match their bytes.
7. Add ground truth under `benchmarks-eval/scenarios/<your-id>/evaluation/`:
   typed assertions (`internal/benchmarkeval.KnownKinds`) selecting
   outcomes such as `evidence_cited`, `distractor_excluded`,
   `invoice_state_equals`, `abstained_with_reason`,
   `source_version_verified`, `correspondence_bound`,
   `approval_stale_rejected`, `tenant_isolation_enforced`. New
   scenarios need configuration only; a genuinely new capability is
   one small typed assertion added to the Go registry.
8. Run `task benchmark:verify` (deterministic local harness; prints
   `BENCHMARK PASS` per scenario when every assertion passes).

## Execution paths

| Path | Input | Verdict |
|---|---|---|
| Deterministic benchmark | Versioned corpus, local fakes | `BENCHMARK PASS` |
| Live Gmail | Sender automation materializes the canonical correspondence into real Gmail | `GMAIL LIVE PASS` (separate workstream) |
| Integrated demonstration | Live Gmail + Box + Pinecone + Core | `END-TO-END LIVE PASS` (separate workstream) |

Synthetic benchmark messages are never presented as Gmail provider
records: the live ingestion path (`SyncGmail`) remains provider-only.
Local fixture seeding (`SeedDemo`) is explicitly synthetic, local-only,
and refuses non-local databases.


## Scenario identity (id / revision / digest)

Three distinct concepts, never conflated:

- `scenario_id` — stable logical identity (`scenario.yaml: id`).
- `scenario_revision` — explicitly versioned immutable revision
  (`scenario.yaml: revision`). A released revision's bytes never
  change; any canonical edit requires bumping the revision and
  regenerating `corpus.lock`.
- `content_digest` — SHA-256 over sorted relative paths + exact file
  bytes (excluding `corpus.lock`), recorded in lock v2 with the
  scenario ID, revision, and algorithm name. The digest proves
  integrity of one revision's bytes; it is not the scenario identity,
  and historical delivery records keep the triple they were written
  under (`chase_corpus_sends.scenario_id/scenario_revision` nullable
  for pre-identity rows; new rows always carry the full triple).
  Same ID+revision with different bytes is rejected fail-closed.

To revise a scenario: edit files → bump `revision` → regenerate locks
(`UPDATE_BENCHMARK_LOCK=1 go test ./internal/benchmark/ -run TestWriteScenarioLocks`).

## Deterministic execution

Benchmark worlds run only with local deterministic provider fakes
(live modes fail closed in the runner). Each execution produces a
normalized result snapshot classified by a positive allowlist:
stable fields (identity triple, runner/registry versions, assertion
outcomes, bound conversations, evidence source identities with
hashes/pages/sections, retrieval ranking, invoice states, blocked
reason) enter the result digest; volatile fields (durations,
timestamps, generated IDs) are recorded in evidence logs but excluded.
Unclassified fields fail normalization. `task benchmark:determinism`
runs each scenario twice in independently reset worlds and compares
digests. Box remains the authoritative source Core verifies against;
Pinecone is discovery-only — contract suites run as
`task benchmark:contracts` with distinct `LOCAL CONTRACT PASS` /
`PRODUCTION ADAPTER TEST PASS` labels, and live verification stays
`NOT RUN` per `docs/benchmark-live-conformance.md`.
