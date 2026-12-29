# Plan — Digest review corrections (attestation, preflight gate, immutable source)

Status: PLAN ONLY (architect-approved with four refinements,
incorporated below). No implementation, signature, or deployment
until Owner approval. Supersedes digest `e88fbeb6…` (do not sign).

## Item 1 — Evidence attestation (verify only, no manufactured fix)

### Findings (verified locally at `c20f6d1`)

- `plans/prompt10_plan.md` blob bytes hash SHA-256
  `e3d25852b82f01a2240408e2d13c333860cc98bfc725c67983b5965aadbea897`
  in both the working tree and `git cat-file blob HEAD:…`.
  The manifest attests exactly this value. They match (reviewer
  confirmed; earlier objection closed).
- `e88fbeb6…` was generated with both pair files present: the
  builder hard-fails on attestation mismatch, and the artifact's
  `seed_actions` carried the attestation entry plus manifest raw.

### Correction

1. Recompute from `git cat-file blob HEAD:plans/prompt10_plan.md`
   bytes by script at final HEAD; rewrite the manifest attestation
   **only if** that comparison detects a mismatch (none expected).
2. Regenerate the digest from the clean repo root at final HEAD.
3. Deliver the complete, unmodified `live-plan.json` bytes plus
   `git ls-tree HEAD` blob IDs and `sha256sum` of both pair files
   for independent recomputation from blob bytes.

## Item 2 — Rollback preflight enforcement (P0)

New read-only `preflight` command in `chase-provision`, plus a
write-ahead journal gating every mutating operation.

### Preflight (no external mutation, consumes no approval)

- Requires: saved plan present and unexpired; `VerifyApproval`
  (signature check, no consumption) passes for the plan digest;
  all three operations (`migrate`, `secrets`, `deploy`) confirmed
  unconsumed (no `state/consumed/<digest>/<op>.json` markers).
- Inventory recorded into `state/preflight-ready.json`
  (digest-bound via the existing stage-marker mechanism):
  - Core: machine IDs + image refs
    (`fly machine list` read via the existing Fly runner pattern).
  - Sprites: instance presence + SHA-256 of the current
    `/home/sprite/chase` binary via existing `SpriteExec`.
  - Neon (point-in-time recovery via retained branch history —
    no separate restore-point objects, no restore call):
    exact project/branch identity; actual configured
    `history_retention_seconds` window from the branch record;
    a pre-migration restore timestamp (recorded at migrate-intent
    time) verified inside the recoverable window; and the
    restore parameters needed later (branch ID + timestamp/LSN,
    preserving pre-restore state). The restore endpoint itself is
    never called during preflight (it mutates state); automatic
    rollback remains out of scope.
- Any inventory or retention verification failure → no marker →
  all mutations blocked.

### Write-ahead journal (`state/deployment-journal.jsonl`)

Append-only, durably flushed per entry:
`{seq, ts, plan_digest, op, target, phase: intent|done, prior, result}`.
Journaled **per independently mutating target** (each service in
`secrets`; each sprite upload/register and the Core deploy in
`deploy`; migration as its own entry), so partial execution is
identifiable. Written *before* the mutation it describes:

- `migrate`: intent (prior = applied-migration set; Neon restore
  timestamp inside the verified retention window) before
  `MigrateOnly`; done after.
- `secrets`: per-target intent (prior = preflight inventory refs)
  before each import/push; done after each.
- `deploy`: per-target intent (prior = Core image ref / sprite
  binary hashes from preflight) before build/upload/deploy;
  done after each.

### Authorization ordering (critical)

`RequireApprovedOperation` *consumes* the per-operation approval
marker, so checks that can fail must run before it:

1. `requireStageMarker("preflight")` for the current plan digest.
2. Journal readiness validation (state dir + journal appendable).
3. `authorizeOperation` (consumes this op's approval).
4. Durable intent append(s) — immediately before external mutation.
5. Mutation, then completion append(s).

If step 1 or 2 fails, authorization is never consumed and the
operation can be retried after fixing the prerequisite.
`rollback` stays BLOCKED for auto-restore; its message points at
the journal's recorded prior identities. `provision`/`seed`
remain out of signed scope (fail closed).

## Item 3 — Immutable source snapshot, Git-checkout-only (P1)

- Live operations require the Git checkout: `deploymentBindings`
  requires a clean tracked tree
  (`git status --porcelain --untracked-files=no` empty) in
  addition to HEAD/tree binding. This runs at plan generation and
  at every authorization rebuild, so dirtiness blocks generation
  *and* every mutation.
- The env-snapshot exception is rejected for live: env vars
  claiming commit/tree do not prove source files match them.
  Live plan generation and live deploy fail closed if
  `CHASE_SOURCE_COMMIT`/`CHASE_SOURCE_TREE` override is in effect;
  the override remains only for non-live/testing paths.
- Deploy builds from `git archive <bound-commit>` extracted to a
  temp dir: sprite binaries built there; Core deployed with
  cwd = archive dir via a cwd-aware Fly deploy variant. Untracked
  files cannot leak in (archive = committed tree only).
- At deploy start, verify checkout HEAD == bound `source-commit`.
- Cleanliness note (corrected): `plans/todo.md` is committed
  (`cb410ab`). The remaining tracked modification is
  `plans/video_demo_plan_review.md`; it will be committed verbatim
  (after diff review, not blind restore) before digest
  regeneration so the tracked tree is clean. Untracked files are
  permitted (excluded by archive).

## Gates and deliverables

- Tests: dirty-tree rejection, env-override rejection for live,
  journal append/write-ahead order and per-target entries,
  preflight-marker + journal-readiness-before-consume ordering
  (failed prerequisite leaves approval unconsumed), inventory
  fakes (Fly/Neon/Sprites incl. retention window), archive-build
  extraction, existing suites.
- Full PG18 suite + race (touched packages) + vet + gitleaks.
- Commits per item, pushed. Digest regenerated at final HEAD from
  the clean root; complete unmodified `live-plan.json` delivered
  for architect signature review. No signature/deployment under
  `e88fbeb6…`.

## Post-deploy acceptance (unchanged non-negotiable gate)

Deploy → verify (health + canary) → **Owner-operated manual
acceptance**: start a review, check Box evidence, draft, inspect
exact message, click Approve & Send personally, confirm delivery
+ Email receipt + persisted sent action/UI completion →
Owner acceptance decision → only then automated Playwright video
capture. No recording before Owner acceptance of Approve & Send.
