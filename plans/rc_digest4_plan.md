# Plan — Digest 6779f5fc corrections (journal completion, preflight identity)

Status: PLAN ONLY. No implementation/signature/deployment until
Owner approval. `6779f5fc…` is verified correct as a digest but
must NOT be signed until these corrections land and a fresh digest
is generated (bindings change with the code).

## Correction 1 — Journal completion failures stop execution

`journalDone` currently warns and continues. Change to propagate:

- `journalDone(...) error` returns the append error.
- New `mustJournalDone(...)`: on error, print BLOCKED —
  "mutation <op>/<target> occurred but its completion was not
  durably recorded; stop, do not blindly retry; resolve journal
  storage and reconcile manually" — and exit 1.
- Call-site ordering (completion entry BEFORE any readiness
  marker or next target's mutation):
  - migrate: `mustJournalDone` before `migrations-ready` marker
    (currently marker is written first — swap).
  - secrets: after Core stage and after each sprite push, before
    the next target.
  - deploy: after each sprite register, and after Core deploy
    before the `deploy-ready` marker (swap similarly).
  - preflight: append the journal entry BEFORE writing
    `preflight-ready.json` (currently marker first — swap), so a
    journal failure leaves no usable marker.
- Intent-failure semantics unchanged (stop, no mutation, consumed
  markers intact).

Tests: `journalDone` returns error when the journal path is
unwritable (e.g. journal path is a directory); marker-ordering
covered by existing marker tests plus code-path review.

## Correction 2 — Preflight validates actual target identity

New `validatePreflightInventory(inv, wantBranchID, wantBranchName)`
in `preflight.go`, called in the preflight command after all
fetches and before journal/marker writes:

- Neon: returned branch ID equals configured `NEON_BRANCH_ID`
  AND returned branch name equals configured `NEON_BRANCH_NAME`
  (both trimmed, exact). Mismatch → BLOCKED, no marker.
- Core machines: at least one entry, and EVERY entry has nonempty
  ID and nonempty image ref. Incomplete → BLOCKED.
- Sprites (already collected per service): each of the four
  required services present with a 64-hex hash (validated at
  parse; assert map completeness in the validator).
- Retention > 0 / Neon identity presence: existing checks fold
  into the same validator.

Tests: table tests over the validator — name mismatch, ID
mismatch, empty machine ID, empty image, missing sprite,
zero retention, all-valid.

## Correction 3 — Migration intent records actual prior state

- Add `store.AppliedMigrations(ctx, dsn) ([]string, error)`:
  read-only query against `chase_schema_migrations` (column
  discovered via row descriptions: name/version-like column,
  else first column, stringified). Missing table (42P01) →
  empty set, no error. Other errors propagate.
- In the migrate command, gather the applied set BEFORE
  `authorizeOperation` (after `preflightGate`, read-only DB query
  via `CHASE_MIGRATION_DATABASE_URL`): a gather failure blocks
  pre-consumption, preserving retryability.
- Intent entry `prior` becomes:
  `{applied_migrations_before: [...actual...], migrations_in_plan: [...],
  neon PITR fields (project/branch/retention/restore_timestamp/
  window_start/preserve_under_name)}` — PITR remains the named
  recovery anchor, now alongside the true applied set.

Tests: `AppliedMigrations` against the PG18 test harness
(empty before migrate; contains applied names after
`store.Migrate`); validator/journal tests above.

## Gates and deliverables

- Focused tests (provisioning/cmd/store) + full PG18 suite +
  race (touched packages) + vet + gitleaks.
- Commit, push. Regenerate digest at final HEAD from clean root
  (24h expiry). Deliver complete unmodified `live-plan.json` for
  signature review. No signature/deployment under `6779f5fc…`.
- Post-deploy sequence unchanged: preflight → migrate → secrets
  → deploy → verify → Step 0 → Owner manual Approve & Send
  acceptance → only then Playwright capture.
