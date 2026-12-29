# Prompt 19 Plan — Stale-discovery classification, worker diagnostics, synthetic BoxVerify gate

Status: PLAN ONLY. No implementation until Owner approval.
Sources: `plans/prompt19.md` (investigation), `plans/prompt19_review.md`
(architect rulings 1–5), `plans/writeup_3R.md` (3R framing; §6 is this
exact evidence-outage pattern, §7 step 9 is the deployment-boundary
verification this plan adds). This plan corrects the undeployed
prompt18 RC (`76b8486` + `cb77313` + `5410bcf`): the current RC must
not deploy unchanged (ruling 1).

## Goal

Make the prompt18 resilience RC deployable and diagnosable end to end:
stale Pinecone discoveries stop masquerading as permanent evidence
failures, the provider worker emits precise safe failure classes, and
deployment acceptance proves the real `Core → Provider Worker → Fly
Gateway → Box` path with a synthetic BoxVerify instead of `/healthz`.

## Success Criteria

- Pre-fetch candidate-vs-registry mismatches (file, version, hash,
  unregistered doc) are discarded as stale discovery with a safe
  diagnostic — never used as evidence, never counted permanent.
- Zero verified + transient failures + stale discards → recoverable
  cycle (prompt18 K machinery). Zero verified + genuine permanent
  source-verification failure → immediate terminal block. All
  candidates stale-discarded → terminal no-evidence fail-closed.
- Provider worker logs structured failure diagnostics before envelope
  mapping and propagates a safe typed classification (failure class,
  upstream status, transport, request ID) to Core; no credentials,
  headers, bodies, or document content in any log/envelope.
- `verify` runs a read-only synthetic BoxVerify through the real path
  against the registered SOW document (metadata + ancestry + content
  + hash) as a deployment acceptance gate; failure reports the precise
  class and leaves the integration unaccepted.
- Regression tests prove: stale does not defeat transient recovery;
  genuine mixed permanent/transient still blocks immediately; all-stale
  fails closed; worker classes map correctly per error kind.
- Full PG18 + race (touched packages) + gitleaks gates pass; one
  architect RC inspection; deployment only under the ruling-1 sequence
  with a fresh digest and Owner signature.

## Verified Current State

- `verifyCandidateForRun` (`internal/app/service.go`) pre-fetch checks,
  in order: tenant root present → document registered+verified+tenant
  (`document_unregistered`) → candidate file/version vs registered
  (`version_mismatch`) → candidate hash vs registered
  (`hash_mismatch`) → candidate metadata present
  (`missing_metadata`) → Box fetch → post-fetch version/hash/verified/
  pages (`box_validation_failed`) → passage (`passage_mismatch`).
  Live c4 is a pre-fetch rejection: live `Verify` echoes the requested
  version, so post-fetch version mismatch cannot fire.
- Prompt18 (undeployed) zero-verified logic: all-transient →
  recoverable; anything else → unverifiable terminal. The live
  candidate set (3 transient + 1 stale) therefore blocks immediately
  under prompt18 as written — the defect ruling 2 corrects.
- Worker envelope (`workerErrorEnvelope{error, code}`) is extended by
  prompt18 with `retry_after_ms` only. `writeProviderError` collapses
  gateway 5xx, transport, malformed-body, and internal errors into
  coarse codes; `classifyEvidenceErr` further collapses
  `internal_error` into the `upstream_http_5xx` detail string. No
  worker-side logging exists on the Box/Pinecone path.
- Live ops run gateway mode (`http://sprite.internal/v1/gateway/...`,
  no bearer; platform attaches credentials). Malformed-JSON failures
  in `getJSON`/`LivePineconeOps.doJSON` are untyped `fmt.Errorf`s →
  worker `internal_error`.
- Re-index pipeline already exists: `owner:live:seed` (digest-gated
  `chase-provision seed`) re-extracts the authoritative Box PDFs
  through the gateway, re-chunks, re-upserts Pinecone records with the
  current file/version/hash, and re-registers documents. It never
  relabels stale chunks — records are rebuilt from Box content.
- `chase-provision verify` is read-only: four `/healthz` checks +
  config validation. It holds no Core signing key (live.env carries
  only the signing kid), so a canary token cannot be minted
  provision-side; the Core machine holds the issuer (`host.Tokens`).
- `cmd/chase-core` already has a flag-gated in-process diagnostic
  pattern (`-verify-corpus`).

## Key Decisions (Owner answers + ruling defaults)

1. **Stale scope = all pre-fetch registry mismatches** (Owner answer):
   `document_unregistered`, pre-fetch `version_mismatch` (file or
   version), and pre-fetch `hash_mismatch` candidates are discarded
   as stale discovery. `tenant_root_missing` (tenant config, not
   candidate metadata) and `missing_metadata` (malformed candidate)
   stay permanent. Every post-fetch source-validation failure stays
   permanent. Discarding never weakens verification: a discarded
   candidate can never become an `EvidenceRef`.
2. **Outcome algebra per search** (ruling 2 table, implemented):
   verified ≥1 → success (+ stale diagnostic). Zero verified:
   permanent ≥1 → terminal unverifiable; transient ≥1 and permanent
   0 → recoverable cycle (stale discards ride along in the event
   detail); failures exist but every one is stale → terminal
   no-evidence (`ErrNoEvidenceCandidate` →
   `BlockedPineconeNoCandidate`). Pinecone-query failures keep their
   prompt18 handling (transient recoverable / permanent unavailable).
3. **Re-index trigger = diagnostic event + authorized seed re-run**
   (Owner answer): discards are recorded on run events (success
   detail and failure summaries); proper re-indexing is re-running
   the existing digest-gated seed op, which re-extracts from Box.
   No runtime upsert path, no schema change.
4. **Worker diagnostics at the mapping boundary**: structured `slog`
   inside the provider worker immediately before envelope mapping,
   plus safe envelope fields (`failure_class`, `upstream_status`,
   `transport`, `request_id`) propagated to Core. Classes:
   `gateway_transport`, `transport_error`, `upstream_http`,
   `worker_internal`, `malformed_response`, `validation_failure`.
   Existing envelope `code` values are preserved for compatibility;
   the class carries the precision. Auth/replay failures log too
   (operation-tagged) without envelope changes.
5. **Canary = registered SOW doc through a Core subcommand** (Owner
   answer + ruling 4): `chase-core -canary` loads the machine config
   (signer + provider client in-process), reads doc-sow's registered
   file/version/hash + tenant root from the DB, runs the real
   `BoxVerify`, and checks file/version/hash/verified/pages exactly
   as evidence verification does. `chase-provision verify` (live
   profile) executes it in the Core machine via Fly SSH and fails the
   gate on a non-PASS result, printing the precise class. Local
   profile skips the canary (no live Box path).

## Work Plan

### Step 0 — ruling-1 experiment (runs before implementation completes)

1. Owner clicks Start review once on the current round-9b system.
   Agent reads the run's events immediately (read-only DB/log check).
2. Success → Meta acceptance recorded; sequence continues at the RC
   gate below (OpenRouter swap, then one combined digest).
3. Same `box_fetch` 5xx signature → agent restarts the provider
   worker **process** (`fly sprites stop` + `start
   chase-provider-worker` — a true process restart, not
   suspend/resume; ruling-authorized experiment, no digest) → Owner
   clicks once more (controlled second attempt).
4. Success → as (2). Same signature again → stop clicking; the
   corrected RC deploys under the explicit sequencing exception
   (fresh digest + Owner signature), Meta acceptance becomes
   post-deployment, OpenRouter stays subsequent.

### Commit 1 — app: stale-discovery classification

- `internal/app/service.go`:
  - `EvidenceFailure` gains `Stale bool` (discarded stale discovery;
    always non-transient). `summarizeEvidenceFailures` renders stale
    entries as `cN:stale/<stage>/<code>` within the existing bounds.
  - `verifyCandidateForRun`: the three registry-mismatch rejections
    (`document_unregistered`, pre-fetch `version_mismatch`,
    pre-fetch `hash_mismatch`) return `Stale: true` failures. All
    other rejections unchanged, including `tenant_root_missing` and
    `missing_metadata`.
  - `SearchEvidence` outcome logic per Decision 2. Success path with
    discards appends them to the verifying-completed event detail
    (`N verified (M stale discarded: <bounded summary>)`).
  - `evidenceFailureError` gains a no-evidence outcome
    (`newNoEvidenceFailureError`, `Is(ErrNoEvidenceCandidate)`);
    `EvidenceFailuresFromError` unchanged. Draft-time
    `ResolveEvidenceForRun` path untouched (own inline checks).
- `internal/host/api.go` (`handleAgentEvidenceSearch`): no-evidence
  outcome persists terminal `BlockedPineconeNoCandidate` with the
  stale summary detail. Recoverable/terminal branches unchanged;
  handler transient-event detail already carries the summary (stale
  entries included).
- Tests:
  - `TestEvidenceMixedFailuresBlockImmediately` premise changes: its
    stale-version candidate is now discarded, so rewrite the genuine
    mixed case with a **post-fetch** permanent failure (stub Box
    returns content whose passage does not match / wrong SHA) +
    transient sibling → immediate terminal `box_unverifiable`, zero
    recoverable cycles.
  - New: transient + stale → recovered on reclaim (prompt18 harness,
    canned candidates: 1 valid-doc transient, 1 stale-version) —
    run completes cycle 2.
  - New: all-stale candidates → terminal `pinecone_no_candidate`,
    zero `failed` cycles.
  - New: success with discards → refs exclude stale candidate(s);
    completed event detail carries the stale diagnostic.
  - Existing prompt18 suite (K-boundary, lease extension, dedup,
    Pinecone permanent) stays green; app stale-semantics unit test
    (kind mapping, summary rendering, Retry-After max ignoring stale).

### Commit 2 — providers: worker diagnostics + typed envelope

- `internal/providers/types.go`: `ErrMalformedResponse` sentinel;
  `ProviderCallError` gains `FailureClass`, `UpstreamStatus`,
  `Transport`, `RequestID` (additive).
- `internal/providers/live_backends.go`: wrap malformed-JSON sites
  (`getJSON`, Pinecone `doJSON`) with `ErrMalformedResponse`;
  `TransportPath()` on `LiveBoxOps`/`LivePineconeOps`/`LiveStripeOps`
  (`"gateway"` when gateway mode, else `"direct"`).
- `internal/providers/worker_http.go`:
  - Envelope gains `failure_class`, `upstream_status`, `transport`,
    `request_id` (all omitempty, safe enums/ints).
  - `writeProviderError` classifies per Decision 4 and `slog`s one
    structured line per failure: operation (handler-supplied, else
    typed error op), `failure_class`, `upstream_status`, `transport`,
    `request_id`, `elapsed_ms` (handlers pass start time via a new
    `writeProviderErrorDiag` used by all five ProviderServer handlers;
    old `writeProviderError` retained as wrapper for other servers).
  - `workerAuthError` gains the operation (already known in
    `serviceClaims`); `writeWorkerAuthError` logs operation + code +
    request ID. No envelope change for auth outcomes.
  - Retry-After behavior from prompt18 unchanged (same mapping site).
- `internal/providers/worker_client.go`: decode the new envelope
  fields into `ProviderCallError`; attempt `slog` gains
  `failure_class`, `upstream_status`, `transport`, `request_id`.
- `internal/app/service.go` `classifyEvidenceErr`: known validation/
  token codes keep today's mapping; otherwise a set `FailureClass`
  refines the detail code (`gateway_transport`/`transport_error`,
  `malformed_response`, `worker_internal` — all transient/bounded;
  `upstream_http` keeps status-derived codes). Existing detail codes
  for 429/5xx/timeout paths unchanged.
- Tests: envelope class table over error kinds (sentinel validation,
  upstream 429/503 with status, malformed JSON, net error gateway vs
  direct, internal) asserting class/status/transport/request_id;
  client round-trip; prompt18 retry/Retry-After tests stay green;
  `classifyEvidenceErr` class-refinement cases.

### Commit 3 — canary gate (host + cmds)

- `internal/host/canary.go`: `CanaryBoxVerify(ctx, providers,
  tenantID, tenantRoot, fileID, versionID, wantHash)` performing the
  real `BoxVerify` plus file/version/hash/verified/pages checks,
  returning a typed result (pass, or failure class/code/status/
  request ID/elapsed from the provider error).
- `cmd/chase-core`: `-canary` flag (mirroring `-verify-corpus`):
  builds the host read-only path, reads doc-sow registration + tenant
  root from the DB under the configured tenant, runs the canary,
  prints `CANARY box_verify: PASS|FAIL ...`, exits non-zero on fail.
- `cmd/chase-provision`: verify (live profile only) executes
  `chase-core -canary` in the Core machine via Fly SSH after health
  checks; failure (or exec failure) marks the gate BLOCKED with the
  printed class and exits 1. Local profile prints canary SKIPPED.
  No signing key moves; verification stays read-only and digest-free
  (same posture as today's verify op).
- `Taskfile.yml`: `owner:live:verify` description updated to name
  the canary gate (command unchanged).
- Tests: host canary pass against golden local Box (registered
  doc-sow equivalent), fail-class on stub 503, fail on hash mismatch;
  provision unit coverage for canary result parsing/gate decision
  where factored that way.

### RC gate + deployment sequence (ruling 1, either Step-0 branch)

- Full PG18 suite, race on touched packages, gitleaks (known FP only).
- One architect inspection of the combined RC (prompt18 + prompt19
  commits); **no migration** (no schema change in either).
- Digest order depends on the Step-0 branch. Exception branch
  (Step 0 failed twice): fresh digest → Owner signature → secrets →
  deploy → verify (canary PASS required) → Meta Start review
  acceptance → prompt15 Phase B OpenRouter swap under its own
  subsequent digest. Step-0 success branch: Meta acceptance already
  recorded → Owner prepares OpenRouter values in live.env → one
  fresh combined digest deploys prompt18+19 corrections and the
  OpenRouter configuration together → verify (canary PASS required).
- Runbook note (in this plan's RC record): if run events show stale
  discards after deployment, re-index by re-running the authorized
  `owner:live:seed` op under digest — the existing pipeline rebuilds
  records from authoritative Box content.

## Validation Plan

- Commit-focused units per commit, then `./scripts/test-db.sh ./...`,
  `go test -race` on providers/app + targeted host (new evidence/
  canary tests), gitleaks.
- Highest-risk checks: (1) genuine-mixed regression must use a
  post-fetch permanent failure — a pre-fetch mismatch no longer
  qualifies; (2) canary must exercise the worker handler + gateway
  (stub-provider host test proves the Core-side logic; the live gate
  proves the deployed path — a shell/direct proof does not count);
  (3) envelope additions must decode safely against a pre-change peer
  (omitempty/additive — covered by round-trip tests).
- Live acceptance: Step-0 experiment outcome recorded; post-deploy
  canary PASS line printed by verify; first Start review reaches
  drafting (Meta acceptance) or recovers visibly per prompt18 cycles.

## Risks / Open Questions

- Detail-code refinement (Commit 2) changes some `classifyEvidenceErr`
  strings for previously-collapsed internal errors; UI/tests asserting
  `upstream_http_5xx` for genuine upstream 5xx are unaffected.
- Fly SSH exec from provision verify depends on the same flyctl auth
  as sprite exec ops (already required by seed/deploy ops).
- The canary subcommand builds the host in the Core machine; it must
  stay read-only (production env already sets
  `CHASE_SKIP_STARTUP_MIGRATIONS`; mirror `-verify-corpus`'s build
  posture and close the pool on exit).
- Canary reads doc-sow registration; if demo documents are ever
  re-seeded with new versions, the canary follows the DB registration
  by design (it verifies the currently registered truth).
- Stale-discard volume is unbounded in principle (TopK=4 caps it);
  summary rendering stays within existing 500-char/8-entry bounds.
- Open for architect RC: whether `transport_error` should exist as a
  sixth class beside the ruling's five, and whether auth-path logging
  should also flow into the envelope.

## Non-Goals

- No topology, role, kernel, or Studio changes; durable spike stays
  test-only (`5410bcf`); no production workflow wiring.
- No runtime re-index write path and no schema migration.
- No Gmail send / unknown-outcome, draft, or approval changes.
- No live restart, config, deploy, or credential operation outside
  the ruling-1 Step-0 experiment and the digest-gated RC sequence.
