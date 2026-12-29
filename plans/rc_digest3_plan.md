# Plan — Digest review corrections (attestation, preflight gate, immutable source)

Status: PLAN ONLY. No implementation, signature, or deployment
until Owner approval. Supersedes digest `e88fbeb6…` (do not sign).

## Item 1 — Evidence attestation mismatch (P0)

### Findings (verified locally at `c20f6d1`)

- `plans/prompt10_plan.md` blob bytes hash SHA-256
  `e3d25852b82f01a2240408e2d13c333860cc98bfc725c67983b5965aadbea897`
  in both the working tree and `git cat-file blob HEAD:…`.
  The manifest attests exactly this value. They match.
- Origin `main` is `c20f6d1b…` (verified via `git ls-remote`);
  git object identity is content-addressed, so the blob on the
  remote is byte-identical to the local blob.
- The review's `3d0e9dec…` matches no newline variant of the blob
  (raw / +NL / −NL / CRLF / CRLF+NL all tested) — consistent with
  a hash taken over GitHub web-rendered text rather than blob bytes.
- `e88fbeb6…` could only have been generated with both pair files
  present: the builder hard-fails on attestation mismatch, and the
  generated artifact's `seed_actions` carried
  `execution-plan-sha256:e3d25852…` plus the full manifest raw
  text. The env-override path (both vars required) was not used.

### Correction (mechanical, at final HEAD)

1. Recompute `execution_plan_sha256` from
   `git cat-file blob HEAD:plans/prompt10_plan.md` bytes by script
   (no hand transcription) and rewrite the manifest attestation in
   the implementation commit series.
2. Regenerate the digest from the clean repo root at final HEAD.
3. Deliver the complete, unmodified `live-plan.json` bytes plus
   `git ls-tree HEAD` blob IDs and `sha256sum` of both pair files
   for independent recomputation from blob bytes.

Ask of reviewer: recompute from `git cat-file blob` / raw blob
bytes, which are the authoritative bytes the builder hashes.

## Item 2 — Rollback preflight enforcement (P0)

New read-only `preflight` command in `chase-provision`, plus a
write-ahead journal gating every mutating operation.

### Preflight (no external mutation)

- Requires: saved plan present, unexpired, digest matches a valid
  (unconsumed-check-only) Owner approval for that digest. Writes
  nothing externally; consumes no approval.
- Inventory recorded into `state/preflight-ready.json`
  (digest-bound via the existing stage-marker mechanism):
  - Core: machine IDs + image refs
    (`fly machine list` read via the existing Fly runner pattern).
  - Sprites: instance presence + SHA-256 of the current
    `/home/sprite/chase` binary via existing `SpriteExec`.
  - Neon: branch identity (project/branch IDs, parent) plus
    restore-point verification. Implementation first probes the
    Neon API read-only (branch GET fields / restore-points
    endpoints) with fake-transport tests; `backup_verified` is set
    only from an API-returned restore point at/before now naming
    this branch. If the API offers none, preflight fails closed
    and the plan is revisited with the reviewer — never faked.
- Any inventory/backup failure → no marker → all mutations blocked.

### Write-ahead journal (`state/deployment-journal.jsonl`)

Append-only, one JSON entry per phase transition:
`{seq, ts, plan_digest, op, phase: intent|done, prior, result}`.
Written *before* the mutation it describes:

- `migrate`: intent entry (prior = applied-migration set before)
  before `MigrateOnly`.
- `secrets`: intent entry (prior = preflight inventory refs)
  before the first secret import/push.
- `deploy`: intent entry (prior = Core image ref + sprite binary
  hashes from preflight) before build/upload/`DeployApp`.

### Gating

- `migrate`, `secrets`, `deploy` each require
  `preflight-ready` marker for the current plan digest after
  `authorizeOperation`, before any external call.
- `rollback` stays BLOCKED for auto-restore; its message is
  updated to point at the journal's recorded prior identities.
- `provision`/`seed` remain out of signed scope (fail closed).

## Item 3 — Immutable source snapshot (P1)

- `deploymentBindings`: when `.git` is present, require a clean
  tracked tree (`git status --porcelain --untracked-files=no`
  empty) in addition to HEAD/tree binding. This runs at plan
  generation and at every authorization rebuild, so dirtiness
  blocks generation *and* every mutation.
- Deploy builds from `git archive <bound-commit>` extracted to a
  temp dir: sprite binaries built there; Core deployed with
  cwd = archive dir via a cwd-aware Fly deploy variant. Untracked
  files cannot leak in (archive contains committed tree only).
- At deploy start, verify checkout HEAD == bound `source-commit`
  (skipped only in the documented env-snapshot mode, where
  `VerifyPlanUnchanged` digest equality still binds the snapshot).
- Note: tracked `plans/todo.md` is currently modified (architect
  text). It will be committed verbatim as a docs commit before
  digest regeneration so the tracked tree is clean; untracked
  files are permitted (excluded by archive).

## Gates and deliverables

- Tests: dirty-tree rejection, journal append/write-ahead order,
  preflight-marker gating per op, inventory parsing fakes
  (Fly/Neon/Sprite), archive-build extraction, existing suites.
- Full PG18 suite + race (touched areas) + vet + gitleaks.
- Commits per item, pushed. Then digest regenerated at final HEAD
  from the clean root; complete unmodified `live-plan.json`
  delivered for signature review. No signature, no deployment,
  no preflight-then-mutate under `e88fbeb6…`.
