# Technical Writeup — CHASE Dynamic Benchmark Corpus

## What the plan does

Replaces three divergent, hardcoded sources of demo scenario data with a single versioned benchmark corpus, adds a deterministic local scoring harness, and makes the whole pipeline authorable by files alone.

**Before:**
- `internal/host/corpus.go:CorpusManifest()` — hardcoded Go literal (14 messages, 5 conversations, 4 documents) with `CorpusManifestHash()` over the JSON bytes
- `internal/evidence/corpus.go:DemoMessages()` — a *divergent* 6-message fixture the local pipeline actually reads
- `docs/demo-corpus-delivery.md` — human-readable packet, the source of truth by convention only

Three sources, one scenario, no enforcement that they agree.

**After:**
- `benchmarks/scenarios/acme-invoice-dispute/` — `scenario.yaml`, `manifest.yaml`, `corpus.lock`, `correspondence/*.md`, `documents/*.md`, `evaluation/*.yaml`
- One `internal/benchmark` loader (go:embed + YAML) → typed runtime view → sender automation, local pipeline, benchmark harness all consume it
- `task benchmark:verify` runs the deterministic harness and prints `BENCHMARK PASS`

---

## Why we need it — five concrete reasons

### 1. Reproducibility of the demo claim

The current corpus has no cryptographic identity. Nothing prevents `CorpusManifest()` from drifting from `DemoMessages()` from `demo-corpus-delivery.md`. The plan introduces `corpus.lock` — a deterministic SHA-256 over sorted relative paths + bytes — verified on every load. If the corpus changes, the lock mismatches and the run refuses. That is the RAG-benchmark discipline: same inputs, same outputs, byte-identical.

**What it buys:** a judge who sees `BENCHMARK PASS` on a specific commit + corpus digest can reproduce it exactly. A judge who wants to inspect the scenario can read the files. Neither the code nor the demo can silently change.

### 2. Single source of truth

Removing the hardcoded literal and the divergent 6-message fixture eliminates the highest-likelihood silent-failure mode in the current tree: the sender automation and the local pipeline could produce different results and only a careful reading would catch it. The plan's success criterion #1 is explicit: "a consistency test proves files == behavior."

**What it buys:** no ambiguity about what the demo is. The corpus IS the demo. Reviewers, judges, and the coding agent all read the same files.

### 3. Runtime/evaluation isolation — structurally enforced

The current design has `evaluation/` (expected behavior, adversarial cases) conceptually separated from runtime but not structurally. The plan makes it structural: runtime packages cannot load `evaluation/` (a test enforces this), the loader's runtime view never includes expected-behavior or relevance labels.

**What it buys:** the Personal Agent cannot "cheat" by reading the answer key. This is the same discipline as RAG benchmarks — gold labels live outside the model's reachable context. Without structural enforcement, a future refactor could quietly break the boundary.

### 4. Generality — the framework, not just Acme

The plan adds a second minimal scenario (different client, invoice, 2 conversations, 1 distractor) that runs through the same loader and runner. A grep gate enforces that the runner and loader contain no scenario-specific literals — no `"INV-001"`, no hardcoded 14/5/4/4 counts.

**What it buys:** the benchmark engine becomes reusable. Other users (or other verticals) author new scenarios as files only — no Go code. The Acme scenario is the reference instance, not the product.

This is the customizable-framework requirement from `prompt8.1.md` — the benchmark should be as generic as Miniapp Studio itself, and the only way to prove that is to run two scenarios through one code path with zero hardcoded Acme constants.

### 5. Box and Pinecone as load-bearing sponsors

The plan makes the benchmark exercise real Box/Pinecone semantics — documents with file/version/hash provenance, Pinecone as discovery, Core verifying source identity against Box before relying on evidence. Pinecone is never treated as the authoritative store.

**What it buys:** the sponsor integrations become central to the demo narrative, not decorative. Judges who care about *how* Box and Pinecone are used will see real semantics: Pinecone finds candidate evidence, Box proves what it says, Core decides. The benchmark forces this contract to be exercised on every run, not just on demo day.

---

## Why the specific design choices

**`benchmarks/scenarios/<name>/` not `demo-corpus/`** — the path names the concept (benchmark, not demo), supports multiple scenarios, and makes the general structure obvious to a new author.

**`corpus.lock` as a separate file, not a manifest field** — a self-referential hash inside `manifest.yaml` cannot be computed (the hash depends on the manifest, which depends on the hash). A separate lock file solves the circularity: hash everything except the lock, write the lock.

**Declarative YAML selecting from a typed Go assertion registry** — not an expression DSL, not executable plugins. The five capability assertions (`evidence_cited`, `distractor_excluded`, `invoice_state_equals`, `abstained_with_reason`, `source_version_verified`, `tenant_isolation_enforced`) are typed Go functions. A scenario author writes YAML that names which assertions apply to which case; they don't write logic. Adding a *new capability* means one small Go function; adding a *new scenario* means files only.

**Benchmark adapter feeds domain refs, not `chase_gmail_messages`** — the plan explicitly forbids inserting synthetic rows into the Gmail table. This preserves the honesty boundary: Gmail rows always represent real Gmail delivery (or their absence). The benchmark adapter feeds the same domain-level correspondence ref layer that dashboard/binding use, so CHASE's pipeline runs identically — but the provenance is `benchmark`, not `gmail_live`.

**Option 1 scope: benchmark files + adapter + harness only** — does not touch the pending approval/deploy workstream, does not touch live Gmail/Box/Pinecone paths, does not touch Miniapp Studio/F1, does not touch the R1–R10 fixes. Lands as its own commit(s) after `a9b2b8e`.

---

## What it does not do (non-goals)

- **No live benchmark execution** — the harness runs locally against fakes seeded from scenario documents. Live Gmail/Box/Pinecone execution is a separate path (`GMAIL LIVE PASS`, `END-TO-END LIVE PASS`) that depends on the pending deployment.
- **No live Box/Pinecone changes** — the live seeding paths are unchanged.
- **No executable plugins** — scenarios are files + config; capability extension is a code change in a typed registry.
- **No expression DSL** — deliberately. The typed Go assertion registry is expressive enough for the demo's five capabilities; an expression language would be a framework inside a framework.
- **No blind-evaluation corpus** — that's post-Jan-1.

---

## Risk surface

**The one real risk:** `CorpusManifestHash()` derivation changes. If any live corpus rows already exist with the old hash, they become orphaned. The plan explicitly verifies "no live delivery rows exist to orphan" at step 4 — safe because the deployment is pending. This is a sequencing constraint, not a design concern.

**Second risk:** golden-harness determinism. The benchmark runner must reuse the existing deterministic local pipeline (local fakes for Inference/Box/Pinecone), not the live inference worker. If a test accidentally wires the live path, results vary by model output and the benchmark is no longer reproducible. The plan calls this out in "Approach."

**Third risk:** the second minimal scenario could over-fit. If the second scenario is designed to mirror Acme's structure exactly (same shape, different names), it doesn't prove generality — it proves the loader handles two configurations of the same shape. The test must include at least one structurally different case (different number of threads, different direction distribution, or a scenario without a governing SOW to exercise `abstained_with_reason` differently).

---

## Why this is the right thing to build now

The pending workstream — plan-bound approval, live Fly/Neon deployment, Gmail OAuth, corpus delivery — is *blocked on Owner browser actions and live credentials*. The benchmark corpus work is **independent of that**. It ships as its own commit, runs its own tests, and does not depend on the live environment.

That means:
1. The benchmark can land immediately while the Owner completes browser setup.
2. Once the corpus is canonical, the live corpus delivery through Gmail is *simpler* — the sender automation reads the canonical scenario, not a divergent Go literal.
3. When the live demo runs, `END-TO-END LIVE PASS` becomes a matter of executing a path whose deterministic shadow (`BENCHMARK PASS`) is already proven. The live run only needs to prove provider integration; the logic is already covered.

---

## One-sentence summary

**The benchmark corpus turns the demo scenario from three divergent hardcoded sources into one versioned, hash-locked, schema-validated, scenario-generic set of files — so the demo is reproducible (RAG-benchmark discipline), the Box/Pinecone integrations are load-bearing rather than decorative, the Personal Agent cannot cheat because evaluation is structurally isolated from runtime, and the whole pipeline is provably extensible to new scenarios by files alone — without touching the pending deployment workstream, Miniapp Studio, F1, or the R1–R10 fixes that are already locally verified.**