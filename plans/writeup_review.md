I would address the risks by correcting the underlying design assumptions, not by adding more checks around the existing implementation.

The three risks in the technical writeup are real: corpus identity changes, benchmark nondeterminism, and false confidence in generality.&#x20;

writeup(4).md



I would make the following changes to the implementation plan.

## **1. Corpus hash changes: separate identity from integrity**

**Underlying problem:** The current design uses `CorpusManifestHash()` as both a representation of corpus contents and an identifier associated with sender automation. Those are different responsibilities.

A content change should not silently invalidate historical delivery records or change the identity of a scenario.

I would introduce three distinct concepts:

| Identity          | Purpose                                                 |
| ----------------- | ------------------------------------------------------- |
| Scenario ID       | Permanent logical identity, e.g. `acme-invoice-dispute` |
| Scenario revision | Explicit version of the scenario                        |
| Content digest    | SHA-256 proving the exact contents of that revision     |

The resulting identity is:

```plaintext
acme-invoice-dispute
    revision: 1
    digest: sha256:...
```

Implementation requirements:

- Use the scenario ID and revision for stable database and delivery references.
- Use the digest for integrity verification and reproducibility.
- Never use the digest as the only primary identity for durable records.
- Treat changed corpus contents as a new immutable revision.
- Preserve historical delivery records and their original corpus digest.
- Reject attempts to reuse an existing revision with different contents.

For the existing `a9b2b8e` implementation, inspect all uses of the old hash, not just its definition. Verify whether any persistent records reference it. If none exist, transition safely. If they do, implement an explicit compatibility mapping rather than orphaning them.

This eliminates the underlying coupling rather than merely checking that no rows exist today.

## **2. Determinism: make nondeterminism impossible inside benchmark execution**

**Underlying problem:** Reusing the existing golden harness is not sufficient if live model calls, clocks, random identifiers, network access, or environment-dependent behavior can enter the execution path.

I would make the benchmark runner explicitly dependency-driven.

**Canonical scenario + fixed corpus digest**

**Generic benchmark runner**

Fixed clock · deterministic IDs · controlled execution order

**Local Box adapter**

Deterministic source and version verification

**Local Pinecone adapter**

Deterministic candidate retrieval and metadata

**Existing deterministic Core pipeline**

No live inference or provider connectivity

**Typed assertions and reproducible results**

The important part is that these are controlled implementations of the actual provider contracts, not arbitrary mocks that bypass the behavior being tested.

I would enforce:

- No live inference provider in benchmark mode.
- No live Box, Pinecone or Gmail credentials.
- Injected clock and deterministic identifier generation.
- Stable retrieval ordering and tie-breaking.
- Explicit failure behavior for missing or invalid provider responses.
- No fallback from a failed fake to a live provider.

Run the identical scenario twice and compare normalized execution results and score digests. Any unexplained difference is a benchmark failure.

This proves repeatability, not merely that tests happen to pass once.

## **3. Generality: test different business structures, not different names**

**Underlying problem:** Two scenarios with identical structural shapes prove that the loader accepts two configurations. They don't prove that the engine understands different scenarios.

I would deliberately make the second scenario structurally different.

For example:

| Dimension           | Acme reference                      | Second scenario                    |
| ------------------- | ----------------------------------- | ---------------------------------- |
| Business            | Design consultancy                  | Independent software contractor    |
| Correspondence      | 5 conversations                     | 2 conversations                    |
| Messages            | 14                                  | Different, smaller count           |
| Evidence            | SOW, rate card, invoice, acceptance | Invoice and partial acceptance     |
| Governing agreement | Available                           | Missing                            |
| Expected outcome    | Evidence-backed dispute response    | Abstention due to missing evidence |

The second scenario must exercise a different direction distribution, different document relationships, and an abstention path.

Then add three levels of proof:

1. Both scenarios pass through exactly the same loader, runner, and assertion registry.
2. Structural tests verify that the generic engine contains no Acme-specific assumptions.
3. Schema and loader tests exercise variable counts, optional documents, missing relationships, and different conversation structures.

The grep gate is useful, but it is not the proof. Successful execution against genuinely different scenario structures is the proof.

## **4. One additional issue: Box and Pinecone credibility**

I would also correct an important limitation in the writeup.

The proposed local benchmark uses deterministic Box and Pinecone fakes. That demonstrates the integration contracts, but it does **not** prove actual Box or Pinecone provider performance.&#x20;

writeup(4).md



I would keep the distinction explicit:

- Local benchmark: proves retrieval logic, evidence verification contracts, and reproducibility.
- Live Box/Pinecone lane: proves actual provider connectivity, indexing, retrieval, metadata preservation, and source verification.
- Integrated demonstration: proves the real provider results reach Core and produce the expected decisions.

To prevent superficial integrations, design provider contract-conformance tests around the same scenarios. Live provider results must be independently verified; fake-provider results must never receive a live status.

This is how Box and Pinecone become genuinely important to the benchmark rather than just appearing in its architecture diagram.

## **5. Additional architectural safeguard: evaluation isolation**

I would retain the previously agreed correction:

- `internal/benchmark`: scenario loader, schema validation and runtime adapter.
- `internal/benchmarkeval`: ground-truth loader, runner and typed assertions.
- `benchmarks-eval/`: evaluation files physically outside the embedded runtime corpus.

The Core and Personal Agent must not embed or import evaluation material. The separation should be enforced by build structure and dependency tests, not just by conventions.

## **Acceptance criteria I would add**

| Risk                    | Required proof                                                              |
| ----------------------- | --------------------------------------------------------------------------- |
| Hash migration          | Historical identities remain valid; changed contents require a new revision |
| Nondeterminism          | Repeated execution produces identical normalized results and score digest   |
| Hardcoded assumptions   | Structurally different second scenario passes unchanged generic engine      |
| Evaluation leakage      | Runtime build cannot import or access evaluation material                   |
| Fake/live confusion     | Provider provenance and result statuses cannot be conflated                 |
| Provider superficiality | Contract tests verify discovery, source resolution and provenance           |

**My recommendation:** incorporate these as design invariants in the plan before implementation. Don't expand into live benchmark execution, a custom expression language, or an elaborate benchmark-authoring UI.

The bigger opportunity is to build something that can eventually support an arbitrary receivables scenario, not merely reproduce the Acme demonstration. The benchmark should remain trustworthy even as users add scenarios, documents, correspondence, and evaluation capabilities.