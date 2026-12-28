# INV-900 abstention semantics + final review — implementation plan

Derived from `plans/prompt8.2_imp.md`. Base: `a9b2b8e` plus the
uncommitted prompt8/prompt8.2 benchmark work (preserved). Delivery
boundaries unchanged: **no commit, no push, no deploy, no live
migration/sending/provider mutations, pending approval digest
`b91c09db…` untouched, Miniapp Studio/F1 untouched.** This increment
ends by presenting the final diff and evidence for a separate commit
decision.

## Goal

1. Correct the abstention semantics: *no* governing agreement must
   report `governing_evidence_missing`; `governing_sow_ambiguous`
   remains reserved for *multiple indistinguishable* candidates.
2. Independently review the whole working tree (migration safety,
   historical records, RLS, unintended changes, secrets, evidence
   completeness), fix in-scope findings, and rerun all gates.

## Success Criteria

1. INV-900 (no governing SOW by construction) abstains with
   `blocked_reason = governing_evidence_missing` end-to-end; the Acme
   missing-governing adversarial case asserts the same specific
   reason. No assertion accepts either reason indiscriminately.
2. A regression test proves the other direction: two active governing
   candidates still yield `governing_sow_ambiguous`.
3. Review checklist completed with evidence; in-scope findings fixed
   and re-verified; out-of-scope/structural items reported, not
   silently absorbed.
4. `task benchmark:verify|determinism|contracts|generality`,
   `task verify`, full PG18 host suite, and affected race tests pass
   on the final tree. Final diff + evidence inventory presented for
   the commit decision; nothing committed.

## Settled decisions

- **New reason:** domain constant `BlockedGoverningEvidenceMissing =
  "governing_evidence_missing"` with user-facing message "No governing
  agreement found — no response can be authorized." The ambiguous
  constant/message stay unchanged.
- **Review scope:** fix in-scope findings in this increment and
  re-verify; escalate only structural conflicts (Owner Q&A).
- **Commit:** not in this increment — presentation only, per
  prompt8.2_imp sequence step 4.

## Current-state facts (verified in repo)

- Root cause is a single conflation site: `internal/host/api.go:653`
  maps both `domain.ErrNoGoverningSOW` and
  `domain.ErrAmbiguousGoverningSOW` to
  `BlockedGoverningSOWAmbiguous`. The domain resolver already
  distinguishes them (`internal/domain/rules.go:51` zero matches →
  `ErrNoGoverningSOW`; `:54` multiple → `ErrAmbiguousGoverningSOW`).
- No other production site maps these errors.
- Expectations naming the ambiguous reason today:
  `benchmarks-eval/…/inv900…/expected-behavior.yaml` and
  `adversarial-cases.yaml` (`governing_sow_ambiguous`),
  `internal/host/adversarial_test.go:234` and
  `internal/domain/rules_test.go:175` (message-prefix tables),
  UI fallback map in `internal/host/ui/app.js`. The Acme
  missing-governing adversarial case currently asserts any recorded
  reason (empty `reason_contains`).

## Steps

1. **Domain reason** (`internal/domain/models.go`): add
   `BlockedGoverningEvidenceMissing = "governing_evidence_missing"`
   and its `BlockedMessage` case. Update the message-prefix tables in
   `rules_test.go` / `adversarial_test.go` to include the new reason.
2. **Split the mapping** (`internal/host/api.go` proposal-submit
   failure path): `ErrNoGoverningSOW` →
   `BlockedGoverningEvidenceMissing`; `ErrAmbiguousGoverningSOW` →
   `BlockedGoverningSOWAmbiguous` (separate `case` arms, order
   irrelevant as errors are distinct sentinels).
3. **UI fallback** (`internal/host/ui/app.js`): add
   `governing_evidence_missing` text matching the domain message.
4. **Ground truth tightening**: INV-900 `expected-behavior.yaml` and
   `adversarial-cases.yaml` switch `reason_contains` to
   `governing_evidence_missing`; Acme `adversarial-cases.yaml`
   missing-governing-evidence case sets
   `reason_contains: "governing_evidence_missing"` (was empty =
   any-reason — strengthened, not weakened).
5. **Regression tests**:
   - Domain/unit: already-distinct resolver errors stay distinct
     (existing rules tests; add message-table entry only).
   - Host: two active governing SOWs for one client → pipeline still
     blocks with `governing_sow_ambiguous`.
   - Runner: INV-900 and Acme missing-evidence case pass against the
     corrected reason; determinism digests recomputed (INV-900
     `blocked_reason` stable field changes) and recorded in fresh
     evidence logs.
6. **Independent working-tree review** (checklist, evidence recorded):
   - Migration 000006 safety: nullable columns, fresh-DB and
     populated-DB up/down; no fabricated identity backfill.
   - Historical records: `chase_corpus_sends` rows untouched by
     rewrites; stale-revision conflict still fails closed; digest
     change is metadata-only (lock v2), algorithm unchanged.
   - RLS: tenant policies on `chase_corpus_sends` intact post-000006;
     no policy weakening in any changed file.
   - Full diff audit: every changed file explained; no unintended
     edits (go.mod/go.sum untouched by the failed tidy; evidence logs
     are the only generated artifacts).
   - Secrets scan: diff and `plans/evidence/` logs contain no tokens,
     keys, credentials, or .env material.
   - Evidence completeness: determinism/contracts/generality logs
     present and consistent with rerun outputs.
   In-scope defects found here are fixed and re-verified (step 7);
   structural/out-of-scope items are listed in the final report.
7. **Rerun gates** on the final tree: `task benchmark:verify`,
   `task benchmark:determinism`, `task benchmark:contracts`,
   `task benchmark:generality`, `task verify`, full PG18 host suite,
   race tests for affected packages (`internal/domain`,
   `internal/host` benchmark/corpus/matcher subsets,
   `internal/benchmark*`, `internal/providers`).
8. **Present for commit decision**: final `git status`/`diff --stat`
   inventory grouped by workstream (prompt8 benchmark, prompt8.2
   hardening, this correction), evidence log list, status table
   (LOCAL PASS / NOT RUN live items unchanged), and the explicit
   statement that nothing was committed or deployed.

## Validation Plan

- Targeted: `go test ./internal/domain/ ./internal/benchmarkeval/`
  (message tables, normalizer), host matcher + two-SOW ambiguity
  regression, INV-900 + Acme missing-governing runner cases.
- Tasks above, each writing fresh timestamped evidence under
  `plans/evidence/`; determinism task must show the *new* INV-900
  digest consistently across its double run.
- Full PG18 host suite + `task verify` as the final-tree gate.
- Negative check: temporarily reverting the api.go split (or pointing
  INV-900 expectations at the ambiguous reason) must fail the INV-900
  runner — verified by the runner's exact-match assertion semantics,
  not by committing a broken tree.

## Risks / Non-goals / Open questions

- Non-goals: committing, deploying, live Box/Pinecone/Gmail
  verification, OAuth changes, Miniapp/F1 changes, new assertion
  kinds, schema changes beyond the named reason constant.
- Risk: a second production conflation site — searched: only
  `api.go:653` maps these errors; the two-SOW regression test guards
  the ambiguous direction, INV-900 guards the missing direction.
- Risk: review surfaces a structural defect (e.g. migration or RLS)
  beyond a small fix — escalated in the step-8 report with evidence,
  per the settled review-scope decision.
- Open questions: none — reason string/message, tightening direction,
  review-fix scope, and no-commit boundary were settled in
  prompt8.2_imp plus Owner Q&A.
