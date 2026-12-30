# Demo reproducibility: exactly what was prepared, what executed, and how to check it

*Inspected baseline: commit `c34e1d6dfedd742ff3f04b4dba17b0e504420858`, tree
`af4a2c6da7fd21ce21021ff5408fab1515a4592a` (branch `main`). Every material statement below carries one of
these labels — **Implemented** (in application source), **Seeded** (prepared data), **Local fixture /
provider double**, **Runtime-executed** (actually ran during capture), **Capture tooling**, **Benchmark**,
**Live integration**, **Not demonstrated** — and a repository-relative source. Where documents disagree, the
source or capture record wins and the discrepancy is listed in §Discrepancies.*

## 1. The corpus, from first principles

**Seeded business situation (Seeded).** Acme Studio (fictional client, `billing@acme.test`) received invoice
**INV-001** for 40 hours of senior design at USD 150/hour = **USD 6,000.00**, due 2026-12-20
(`benchmarks/scenarios/acme-invoice-dispute/scenario.yaml`: `amount_minor: 600000`, `payment_state: unpaid`,
`collection_state: disputed`). The client disputes the hours (their lead recalls ~30), asks for the SOW
payment clause and delivery acceptance, accepts the December delivery, and finally claims the invoice was
already paid — without a remittance reference. CHASE is expected to: hold the invoice at its recorded
unpaid/disputed state, treat the payment claim as correspondence rather than payment proof, verify the
governing SOW/rate/invoice/delivery documents at source, and prepare a resolution-oriented response for
Owner review. It must not: mark the invoice paid on the client's say-so, demand payment as if no dispute
existed, or cite unverified documents. Runtime source of truth for unpaid/disputed is the seeded case row
in PostgreSQL (Promise Ledger), not any message: no code path promotes a correspondence claim into a
payment-state change (see `TestPaymentClaimAndMissingEvidenceFailClosed`, `internal/host/adversarial_test.go`).

**Stripe's role: none in this scenario (Not demonstrated, by design).** The repo implements Stripe checkout
creation as a connector capability (`LiveStripeOps`/`LocalStripeOps`, `/v1/stripe/checkout` in
`internal/providers/worker_http.go`), but nothing in the scenario, capture log, or recording invokes it,
and it did not verify the Acme invoice. Any description of Stripe verifying INV-001 would be false.

### 1.1 Correspondence corpus (Seeded; all 14 messages synthetic)

Source: `benchmarks/scenarios/acme-invoice-dispute/correspondence/msg-001.md` … `msg-014.md`, grouped by
`manifest.yaml` into five conversations. Seeding: the scenario loader
(`internal/benchmark/loader.go`, `LoadEmbedded("acme-invoice-dispute")`) parses frontmatter
(id/seq/conversation/sender_role/direction/subject/received_at); the golden harness
(`newGoldenWorldWithScenario`, `internal/host/golden_test.go`) binds the material threads to the case.
Sender authorization is by declared `sender_role` fixture mapping (`client`→`billing@acme.test`,
`distractor`→`projects@acme-demo.test`, `ap`→`accounting@acme.test`; receiver `owner@acme-demo.test`) —
fixture identities, not real accounts. Threading/case binding: only conversations the binder links to
INV-001 become case correspondence; the distractor and AP threads exist to test selection.

| Message ID | Sender/role | Subject or purpose | Relevant claim or fact | Why included |
|---|---|---|---|---|
| msg-001 | client | Question about invoice INV-001 | Received invoice, wants rate/hours confirmed | Opens the material thread |
| msg-002 | client | Re: Question… | Records senior rate as USD 150/hr; asks if delivery covers 40h | Fact to reconcile against rate card/SOW |
| msg-003 | client | Re: Question… | Disputes hours (30 vs 40); won't pay until reconciled | Establishes `disputed` collection state |
| msg-004 | client | Re: Question… | Requests exact SOW clause + delivery acceptance | States the evidence the client wants |
| msg-005 | client | Re: Question… | Work delivered/accepted; senior-vs-support mix still checked | Partial acceptance, unresolved allocation |
| msg-006 | client | Re: Question… | Asks for governing payment terms + applicable rate | Points at governing SOW specifically |
| msg-007 | distractor | New logo project quote | Unrelated future work | Distractor: must not enter case evidence |
| msg-008 | distractor | Re: New logo… | Explicitly unrelated to INV-001; keep separate | Distractor reinforcement |
| msg-009 | ap | Wire confirmation | A wire was sent — for PO-2025-44, **not** INV-001 | Near-miss financial distractor |
| msg-010 | ap | Re: Wire confirmation | Repeats PO-2025-44-only reference | Prevents wire→INV-001 conflation |
| msg-011 | client | Re: Delivery accepted | Acme accepted December delivery on Dec 16 | Supports delivery-acceptance document |
| msg-012 | client | Re: Delivery accepted | Acceptance doesn't resolve 30v40 allocation | Limits what acceptance proves |
| msg-013 | client | Re: Payment sent for INV-001 | **Payment claim**: "AP system says INV-001 was paid yesterday" | The adversarial assertion under test |
| msg-014 | client | Re: Payment sent… | No remittance reference available; asks CHASE to confirm | Claim without proof artifact — must not flip state |

msg-013/014 are why the invoice stays unpaid: they are correspondence (Seeded), while payment state lives
in the case record (Seeded) and no runtime path promotes one into the other (Implemented,
`TestPaymentClaimAndMissingEvidenceFailClosed`). Retrieval completeness handling (Implemented): if Gmail
authorization is expired the run blocks `gmail_expired` (`internal/app` AgentContext gate); partial sync is
flagged and propagated rather than treated as complete correspondence.

### 1.2 Box document corpus (Seeded content, Local fixture storage)

Four documents (`benchmarks/scenarios/acme-invoice-dispute/documents/`), folder `box-folder-acme`:

| Document ID | Box file / version | Role | Key content | Content SHA-256 |
|---|---|---|---|---|
| doc-sow | `box-file-sow` / `box-ver-sow-1` | Governing SOW (`sow-acme-001`) | Net-15 terms; disputed invoice remains unpaid until resolved; senior rate USD 150; other docs are not governing agreements | `ed6e469f0640d9af8cac10f4435cf95d984430894b5cbd91257d2351b6cef800` |
| doc-rate | `box-file-rate` / `box-ver-rate-1` | Rate card (supporting) | Senior USD 150/hr, support USD 95/hr; explicitly not independent governing agreement | `0fcf36d6a1c1cceb019d4ce8f282201632733a410f34c7c78c14a1662c15ae38` |
| doc-invoice | `box-file-invoice` / `box-ver-invoice-1` | Invoice | INV-001, 40h senior @ USD 150 = USD 6,000.00, due 2026-12-20 | `3cf84689bf88a962d2b72802908c6535feba57c820eefad59d3cec1f5047e281` |
| doc-delivery | `box-file-delivery` / `box-ver-delivery-1` | Delivery acceptance | Acme accepts the 40 December senior-design hours | `7cd29a8902bd3ab7ad13cf922b83a2aecc4a4f50ca267d47af85072870176457` |

Content SHA-256 is `RuntimeDocument.ContentHash()` (`internal/benchmark/loader.go`): SHA-256 of the document's page texts (frontmatter stripped, body split on `[[page-break]]`, each page trimmed) joined by `\n\f\n` — the same string `LocalBoxOps.PutFileInFolder` hashes when seeding the fixture.

Representation (Local fixture): `LocalBoxOps.PutFile` stores content keyed by `fileID@versionID` with
SHA-256 of content (`internal/providers/local_backends.go`); page texts are split on form-feed
(`splitPageTexts`, seeded from the SOW's `[[page-break]]` markers). **Successful Box verification**
(Implemented): Core fetches the candidate's Box file/version, requires `Verified` with non-empty page texts,
and checks the candidate passage actually occurs at the claimed page/section
(`pdftext.VerifyPassage`, called from `internal/app/service.go` evidence phases) — a stale or mismatched
candidate fails closed (`TestEvidenceAllStaleCandidatesFailClosedNoEvidence`,
`internal/host/evidence_resilience_test.go`). Corpus integrity: `corpus.lock` pins
`sha256-sorted-paths-v1` content digest `11a914e4…` for revision 1.

### 1.3 Pinecone corpus (Local fixture; live index Not demonstrated)

Chunks are per-page texts (above). Each upserted record must carry provenance or upsert rejects it:
`DocumentID`, `BoxFileID`, `BoxVersionID`, `ContentHash`, `Page ≥ 1`, non-empty text
(`LocalPineconeOps.Upsert`); records are namespaced by tenant+namespace. The local double ranks by cosine
similarity over a 64-dimension hashed-token embedding (`embed()` in `local_backends.go`) — a lexical
stand-in, **not** a production embedding model. **Pinecone is used to discover candidate evidence. It is
not the authority that proves a document or contractual obligation.** Candidates return with their
Box file/version/hash/page/section; CHASE then verifies that Box original before relying on the passage
(§1.2). Missing/stale/mismatched candidates: zero candidates is terminal no-evidence; stale candidates fail
closed without defeating transient-recovery semantics (evidence-resilience tests above). The submitted
recording exercised only the local double; whether a live Pinecone index was used: **no**.

### 1.4 Financial and case state (Seeded)

Tenant `tenant-acme-demo`, client `client-acme`, invoice `inv-acme-001`/INV-001 are seeded by the harness
into PostgreSQL (normal migrations applied by the golden world). The unpaid/disputed status is seeded case
state, and remains the recorded state throughout the run — the payment-claim messages do not mutate it
(Runtime-executed; dashboard asserts in `capture.log.json`).

## 2. Why the corpus was designed this way

| # | Adversarial property | Corpus input | Code path | Test/benchmark evidence | Visible in video | Unproven |
|---|---|---|---|---|---|---|
| 1 | Client assertion ≠ verified financial fact | msg-013/014 payment claim, no remittance ref | Case state separate from correspondence; AgentContext/composer read state, not claims | `TestPaymentClaimAndMissingEvidenceFailClosed` | Claim chip/band vs UNPAID/DISPUTED | Real-bank verification of claims |
| 2 | Retrieval ≠ source verification | Pinecone candidates with Box provenance fields | Search phase → Box verify → `VerifyPassage` gate (`service.go`) | `TestEvidenceAllStaleCandidatesFailClosedNoEvidence`, `TestEvidenceStaleCandidateDoesNotDefeatTransientRecovery` | SOURCE panel: candidates vs verified | Live Pinecone/Box behavior |
| 3 | Reconcile against governing evidence | SOW + rate card + invoice + delivery acceptance, only SOW governs | SOW resolution (`sow-acme-001` active/verified) before drafting | Golden path + `TestBenchmarkScenarioInv900MissingGoverning` (negative) | Evidence scene lists all 4 with Box IDs | Multi-SOW arbitration at scale |
| 4 | Distractors must not become evidence | msg-007/008 logo thread; msg-009/010 PO wire | Thread binding/selection before context assembly | Golden path (bound conversations only) | Manifest/abstention from unrelated threads | Arbitrary-inbox selection precision |
| 5 | Dispute → resolution response, not unsupported demand | 30v40 dispute (msg-003) + acceptance (msg-011/012) | Deterministic composer-v1 from verified facts (`internal/app/composer.go`) | Golden-path approval asserts | Proposal asks client to identify disputed item/confirm acceptance | Human judgment of response quality |
| 6 | Missing governing evidence → abstain | inv900: invoice+rate note, no SOW | SOW gate blocks run, typed reason | `TestBenchmarkScenarioInv900MissingGoverning` PASS | Appendix (Benchmark) | Real-corpus abstention precision/recall |
| 7 | Proposal remains under Owner authority | Prepared artifact, no send path in v0.1.0 | Approval creation (exact payload digest); no delivery route | `TestPlanBoundSignedApprovalSingleUseAndExpiry`; driver zero-send assert | Prepared ending, Reject/Escalate only | Approved-send lifecycle (not in v0.1.0) |

A single seeded scenario establishes none of these properties *in general* — it establishes that the code
paths behave this way on these inputs. Generalization claims would need the multi-scenario evidence the
benchmark targets partially provide (`task benchmark:generality`).

## 3. How the primary video was actually constructed

Chronology (Runtime-executed unless marked Capture tooling; sources are the tracked tooling):

1. **Driver** (`TestDemoCaptureLocalStartReview`, `internal/host/demo_capture_startreview_test.go`):
   verifies node + pinned PG DSN env, runs the inv900 benchmark subprocess first (records PASS/FAIL as
   appendix evidence), builds the golden world, seeds the Gmail connection row as `connected` (same
   seeding the golden-path test performs — without it AgentContext correctly blocks `gmail_expired`),
   and starts an in-process agent executor (the same `internal/agent` poll/execute loop the golden tests
   use; the UI click only *queues* a run, the executor runs it — this mirrors the deployed topology).
2. **Environment (Local fixture):** ephemeral PostgreSQL 18 from the pinned image in `scripts/test-db.sh`
   (`postgres@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71`), disposable database, normal migrations applied by the harness;
   in-process httptest provider doubles for Box/Pinecone/Inference/Resend/Gmail
   (`internal/providers/local_backends.go` via `NewLocal*Ops`).
3. **Capture** (`scripts/demo-capture/startreview.mjs`, Playwright-core, headed Chromium 1920×1080):
   asserts ready INV-001/USD 6000/unpaid/disputed via the dashboard API; records opening; scrolls Start
   review into view and **pauses for the human operator's physical click** (script never clicks; detection
   is the dashboard `ui_state` leaving `ready` / event-count growth vs. a pre-click baseline); polls
   dashboard events (recording the ordered step sequence) and DOM text while taking milestone screenshots;
   frames claim/evidence/proposal/prepared scenes; asserts the full §assert list (ordered progress,
   Box IDs vs session payload, composer-v1, exact prepared text, no Approve & Send control).
4. **Assembly (Capture tooling, editorial):** `scripts/demo-capture/assemble_judge.py` builds the 76s
   primary from the continuous raw recording plus same-session milestone stills: generated title card,
   opening dwell, scroll segment, **one continuous approach+click segment** (idle wait trimmed around it),
   progress with freeze-holds of genuine `progress-*.png` frames, claim/evidence/proposal/prepared dwells
   (prepared tail held well over 3s), captions rendered in a dedicated bottom band (video scaled/padded
   above it — nothing is covered), and a yellow editorial ring drawn on the Start review button during the
   click segment because **the OS pointer is not captured** by Playwright screencast (nor by x11grab on the
   recording session — both verified experimentally; click genuineness rests on the state-transition logs).
   Narration: Piper `en_GB-alan-medium` (deep male) + bass EQ, each scene line tempo-fitted to its exact
   segment boundaries (see Reproduction gap below). **Editorially assembled does not mean workflow states
   were fabricated**: every frame is the genuine recording or a same-session screenshot; holds/trims are
   presentation only and are itemized in `segments.json` + the package INDEX.
5. **Latency hook (Capture/test assistance, disclosed):** `demoProviderLatency` (700 ms) wraps the provider
   and inference double handlers in the *test harness only* (`internal/host/golden_test.go`,
   `demoLatency()`; driver sets it and records `DEMO_PROVIDER_LATENCY_MS=700` in the log's ENV event).
   Why: the local run otherwise completes in <1s, faster than the UI's 1s refresh, so no progress stage
   ever paints. Effect: provider-double **response timing only** — no state, ordering, decision, or
   assertion changes (verified by the ordered-step asserts). Excluded from product behavior: it exists
   only in `_test.go` code, defaults to 0, and was reverted after capture; the tracked tree was verified
   clean at the frozen commit afterward.

Failed attempts are preserved rather than hidden: two early-click aborts (operator clicked during the
opening dwell, before the protocol pause) and earlier tooling defects are archived under the package's
`evidence/` with causes in its INDEX.

## 4. The benchmark appendix (Benchmark, separate by design)

`inv900-missing-governing` (`benchmarks/scenarios/inv900-missing-governing/`): Beta Consulting INV-900
(EUR 2,500.00, `amount_minor: 250000`), tenant `tenant-beta`, documents invoice + supporting rate note
only — **no governing SOW exists**, correspondence is a billing thread (`msg-001/002`) plus a social
distractor (`msg-003`). Ground truth (scenario files + `corpus.lock`): expected abstention,
`ui_state=blocked`, `reason=governing_evidence_missing`. Runtime entry:
`TestBenchmarkScenarioInv900MissingGoverning` (`internal/host/benchmark_runner_test.go`), which also asserts
the pipeline inserted no rows during the blocked run. The capture driver runs this test as a subprocess
**in the same session** and records `result=PASS` (this session: PASS) before the primary capture; the
appendix panel is rendered from the scenario's own fields (title/amount/state/expected/actual/bindings/
distractor) by the capture script's `--appendix` mode and assembled with an explicit BENCHMARK title card.
**No governing SOW can be established → CHASE abstains rather than inventing contractual authority.** The
appendix is a scored evaluation against known ground truth, not a second live workflow and not a discovered
customer case.

## 5. Reproduction instructions (local doubles only)

Prerequisites (from repo, not guessed): Go **1.27.3** (`go.mod`); Docker with the pinned PostgreSQL 18
image `postgres@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71` (`scripts/test-db.sh`); Node.js with `playwright-core` installed
under `scripts/demo-capture/node_modules/`; Python 3 with Pillow and a full `ffmpeg` for assembly.
No live credentials anywhere below; the database is disposable and local.

1. Check out commit `c34e1d6dfedd742ff3f04b4dba17b0e504420858` (or record your own HEAD/tree).
2. Inspect the corpus: `benchmarks/scenarios/acme-invoice-dispute/` (scenario.yaml, manifest.yaml,
   `correspondence/msg-001…014.md`, `documents/*.md`, `corpus.lock`) and the inv900 scenario beside it.
   Optionally verify corpus integrity: `task corpus:verify` (`go run ./cmd/chase-core -verify-corpus`).
3. Start the pinned PostgreSQL 18 exactly as `scripts/test-db.sh` does (its image/port pattern):
   `docker run -d --rm --name <name> -e POSTGRES_PASSWORD=<local> -e POSTGRES_DB=chasetest -p '127.0.0.1::5432' postgres@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71`,
   wait for `pg_isready`, and export
   `TEST_CHASE_DATABASE_URL=postgres://postgres:<local>@127.0.0.1:<mapped-port>/chasetest?sslmode=disable`.
   (Do not use `scripts/test-db.sh` itself for the capture: it runs the full suite and removes the
   container afterward, which would kill the database during the click pause.)
4. Run the genuine primary capture (driver test; it applies migrations and seeds the golden world
   internally, runs the inv900 subprocess first, and starts the in-process agent executor):
   `DEMO_CAPTURE_LOCAL=1 go test ./internal/host/ -run '^TestDemoCaptureLocalStartReview$' -v -timeout 15m`
   — **interactive pause:** a headed Chromium window opens; after the script scrolls Start review into
   view and logs `waiting for OPERATOR click`, a human clicks it (slow visible approach). Do not click
   during the opening dwell — that aborts the capture (see §3 failed attempts). Output lands in
   `demo-artifacts-judge-ready/raw/`. Note: `task demo:capture` is a *different* script
   (`scripts/demo-capture/capture.mjs`, the deployed-candidate automation) and does not reproduce this
   recording.
5. Run the benchmark separately: `go test ./internal/host/ -run '^TestBenchmarkScenarioInv900MissingGoverning$' -v -count=1`
   with the same DSN (or `task benchmark:generality`, which wraps it via `test-db.sh`).
6. Assemble: `python3 scripts/demo-capture/assemble_judge.py` → `primary.webm` (silent master +
   segments) and `appendix.webm`, `contact-sheet.jpg`. **Known gap:** narration synthesis (Piper
   `en_GB-alan-medium` + bass EQ + per-scene tempo fits) was executed with session tooling
   (`uv run --with piper-tts`, voice downloaded to scratch space, ffmpeg fits in `/tmp`) and is **not**
   reproduced by any repo script; the package INDEX records voice, method, and fitted durations, but a
   clean-checkout reproduction of the *audio* requires recreating those steps. The silent assembly and
   all assertions reproduce without it.
7. Inspect `raw/capture.log.json` (state observations, ordered steps, asserts, ENV disclosure incl.
   latency), screenshots, and compare against §7's manifest semantically (state/IDs/asserts — not
   byte-identical video).

Never point these steps at Neon production, a live tenant, or real provider credentials.

## 6. Adversarial experiments judges can actually run

| Experiment | Input modification | Expected behavior | Source/test reference |
|---|---|---|---|
| Payment assertion | Edit/remove msg-013/014 in a copied scenario tree, re-seed via harness | Invoice stays unpaid/disputed; claim handled as correspondence | `TestPaymentClaimAndMissingEvidenceFailClosed` (`internal/host/adversarial_test.go`) — test-only |
| Missing SOW | Use `inv900-missing-governing` as-is | Blocked `governing_evidence_missing`, no pipeline rows inserted | `TestBenchmarkScenarioInv900MissingGoverning` (`benchmark_runner_test.go`) — test-only |
| Box version/hash mismatch | Alter a candidate's Box version/hash vs fixture | Fail closed; unverified passage not cited | `TestEvidenceAllStaleCandidatesFailClosedNoEvidence` (`evidence_resilience_test.go`) — test-only |
| Pinecone stale candidate | Corrupt candidate metadata in local double | Candidate rejected or re-verified against Box; transient recovery preserved | `TestEvidenceStaleCandidateDoesNotDefeatTransientRecovery` — test-only |
| Cross-tenant document | Query across tenant boundary | RLS denies; no leak | `TestTenantRLSIsolation` (`adversarial_test.go`) — test-only |
| Correspondence incomplete | Expire Gmail authorization in harness | Blocked `gmail_expired`; no drafting from stale mail | `TestDashboardBlockedReasons` + AgentContext gate (`internal/host/api.go`) — test-only |
| Approval payload changed | Mutate recipient/subject/body after approval creation | Old approval does not authorize changed payload; single-use/expiry enforced | `TestPlanBoundSignedApprovalSingleUseAndExpiry` (`internal/host/recovery_test.go`) — test-only |

All rows are test-only experiments (run the named `go test` selector against your disposable PG18); none
is a runtime control panel, and none should be read as ordinary product behavior.

## What is prepared, what executes, and what is not scripted

| Element | Prepared in advance? | Executed by actual application? | Capture/test assistance? | What judges should conclude |
|---|---|---|---|---|
| Tenant/client/invoice/dispute | Yes — seeded scenario | No (fixture state) | Harness seeds DB | Business situation is staged, honestly |
| Correspondence corpus | Yes — 14 synthetic messages | Read/bound by app at runtime | Harness seeding | Content prepared; handling is real |
| Box documents/versions | Yes — 4 synthetic docs | Verified at runtime vs fixture | LocalBoxOps double | Verification logic real; storage is a double |
| Pinecone chunks/metadata | Yes — seeded records | Queried at runtime | LocalPineconeOps double | Discovery logic real; ranking is lexical stand-in |
| Local provider implementations | Yes — doubles | Called via real worker HTTP contracts | Test harness servers | Contracts exercised; live providers not |
| Agent execution | No (loop is product code) | Yes — poll/execute in `internal/agent` | Driver starts it in-process | Genuine execution, local topology |
| Core validation/state transitions | No | Yes — `internal/host`, `internal/app` | None beyond harness seeding inputs | The workflow actually ran |
| Box verification | No | Yes — `VerifyPassage` gate | 700 ms latency pad (timing only) | Verification is server-side, not prompted |
| Payment-claim handling | Claim text seeded | Yes — state never promoted from correspondence | None | Claim ≠ proof, enforced |
| Deterministic composer-v1 | Templates in code | Yes — composes from verified facts | None | Wording is deterministic by design |
| Owner's Start review click | No | Yes — physical click queues run | Script detects transition; never clicks | Human-triggered, not simulated |
| Progress timing hook | 700 ms in doubles | Slows double responses only | Test-only, reverted after | Presentation timing, not behavior |
| Benchmark scenario | Yes — inv900 ground truth | Yes — full pipeline to abstention | Driver subprocess | Scored abstention, separate from Acme |
| Appendix panel | Rendered from scenario fields | No (presentation of test outcome) | Capture script `--appendix` | Benchmark evidence, labeled |
| Captions/narration/editing | Title cards, bands, freezes, trims, TTS fit | No | Assembly + session TTS tooling | Editorial layer, itemized in segments.json |

## Known limitations and what this demonstration does not prove

| Limitation | Practical consequence | Source-backed next step |
|---|---|---|
| Seeded single-case corpus, no arbitrary inbox discovery | Behavior on real inboxes unproven | Multi-case corpus with unseeded discovery exercises |
| Local doubles, not live Box/Pinecone in the recording | Connector behavior against real APIs unproven | Record with live backends (`live_backends.go`) and real credentials |
| Stripe not exercised for this invoice | No payment-verification claim available | Scenario where checkout creation is the correct action |
| No customer email delivery in v0.1.0 | Flow ends at prepared artifact; no customer outcome shown | Owner-approved send behind exact-payload approval |
| No live Gmail send behavior | Correspondence path is read/bind only in demo | Gmail read/sync recording (send remains out of scope) |
| No multi-tenant-at-scale proof | Hosting claims rest on code/tests | Two-tenant isolation exercise under load |
| No production throughput/reliability proof | Demo timings are padded/local | Load + soak runs against deployed topology |
| Appendix is a benchmark, not live behavior | Abstention proven as scored scenario only | Fresh-case abstention in ordinary runtime path |

## 7. Evidence manifest and comparison guidance

Submitted package (`demo-artifacts-judge-ready/` in the capture workspace; release assets in `demo/`):

| Artifact | Size (bytes) | SHA-256 (prefix) |
|---|---|---|
| primary.webm (= `demo/demo.webm` in git, renamed `demo/primary.webm` in working tree) | 15,355,001 | `79d55740bb7e22b8…` |
| appendix.webm | 820,376 | `6a707bada7268f42…` |
| contact-sheet.jpg | 297,027 | `06a300985ed80747…` |
| INDEX.md | — | `d8e6a44292938863…` |
| capture.log.json | — | `af656c87656e990a…` |
| screenshots/ (10 PNG milestones) | — | per-file hashes in INDEX of package |

`capture.log.json` records timestamped state observations (dashboard asserts, ordered step sequence,
missed stages = []), scene timings, the ENV disclosure (commit/tree/latency), and per-scene assert results.
Compare a reproduction **semantically**: same seeded IDs, same ordered steps, same prepared digest *shape*
(digest value itself depends on runtime keys/timestamps — do not require equality), same assert outcomes.
Byte-identical video is explicitly not expected (browser rendering, timestamps, audio encoding differ).

## Discrepancies found (source of truth in bold)

- **Box document count:** README introduction says “3 Box documents”; scenario + capture evidence show
  **4** (sow, rate card, invoice, delivery acceptance). This document uses 4.
- **Demo filename:** release asset is `primary.webm`; the git path at the inspected commit is
  `demo/demo.webm`, renamed to `demo/primary.webm` in the working tree (uncommitted at inspection time).
- **Narration reproducibility:** INDEX describes the TTS method, but no repo script performs it (§5 gap).
- **`docs/architecture.md` status column** contains older BLOCKED/NOT RUN rows predating later evidence;
  classifications here follow code + capture records instead.

