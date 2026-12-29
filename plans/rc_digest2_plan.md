# Digest Correction Plan — scope, evidence pair, sender binding (digest cc90f00e REJECTED)

Status: PLAN ONLY. Per architect signature review
(`plans/todo.md`): **do not sign `cc90f00e…`**, do not execute its
operations. The source binding was correct; three material issues
block reissue. No implementation until Owner approval.

## Verified findings

1. **Overscoped signature.** `buildDeploymentPlan` hardcodes
   operations `[provision migrate secrets deploy seed]`; the
   approval server copies the full list into the signed scope
   (`ownerapproval/server.go`) and the verifier permits any listed
   op (`approval.go` `HasOperation`). `provision`/`seed` have real
   side effects (Neon/Fly/Stripe creation; Box/Pinecone seeding)
   that this runbook never intends to run (migrate → secrets →
   deploy → verify, where verify is read-only and needs no op).
2. **Stale evidence pair.** `plans/prompt10_evidence_manifest.json`
   lists migrations `000001`–`000007`, all five operations, and
   prompt10-era machine/sprite identities;
   `plans/prompt10_plan.md` cites snapshot `f46c15c…`. The builder
   (`deploymentBindings`) hashes+embeds the pair but never checks
   the manifest's embedded `execution_plan_sha256` against the
   current plan file (no Go code parses the manifest fields; it is
   embedded raw into `SeedActions`).
3. **Sender config unbound.** `ConfigFingerprint` hashes the
   manifest file only; `SecretKeys` carries names of secret keys
   only. `CHASE_GMAIL_SEND_MODE`, `CHASE_DELIVERY_FROM`,
   `RESEND_FROM` are non-secret values: absent from the digest and
   from the approval page, mutable post-signature without changing
   the digest. Both sender keys have empty `required_for`, so a
   missing value is `MISSING`, not an error.

## Fix F1 — operations scope = intended execution only

- `buildDeploymentPlan`: `Operations: ["migrate", "secrets",
  "deploy"]` (NormalizePlan sorts). Remove the three functional
  seed actions (`box-provision-verify-demo-documents`,
  `pinecone-ensure-index-and-upsert:…`, `stripe-ensure-saas-price`);
  deployment bindings (source commit/tree + evidence pair) stay.
- `provision`/`seed` CLI cases remain in code but fail closed:
  `authorizeOperation` rebuilds the plan and requires the op in
  both plan and approval scope. Taskfile descriptions for
  `owner:live:provision`/`owner:live:seed` note they are outside
  the current signed scope.
- Prerequisite chain unchanged: secrets requires the
  `migrations-ready` marker bound to the same digest; deploy
  requires `secrets-staged`; verify is read-only (no op needed).
- Test: plan operations exactly `[deploy migrate secrets]`;
  `AuthorizeOperation("provision"/"seed")` rejected for the new
  plan shape (existing provisioning tests updated).

## Fix F2 — current evidence pair + builder cross-check

- Refresh `plans/prompt10_plan.md` (same filename; bindings code
  path unchanged) as the current release execution plan:
  operations `[migrate, secrets, deploy]`, migrations
  `000001`–`000009`, targets by service/name, rollback policy
  `write-ahead-changed-set-v1`, verification (canary gate) and
  Step 0 reconciliation expectation. No self-referential commit
  hash inside (git bindings already carry source identity).
- Regenerate `plans/prompt10_evidence_manifest.json` from current
  facts: migrations `000001`–`000009`, operations
  `[deploy migrate secrets]`, `neon_target` from live values,
  `secret_names_by_destination` derived from
  `config/chase-config.json` (secret=true keys only),
  `rollback_policy` unchanged, `execution_plan_sha256` = SHA-256
  of the final `prompt10_plan.md` bytes. Drop stale prompt10
  machine/sprite identity fields entirely (nothing parses them;
  fabricating fresh IDs is worse than omitting).
- Builder cross-check in `deploymentBindings`: parse the manifest,
  require `execution_plan_sha256` present and equal to
  SHA-256(plan file bytes); mismatch → hard error. (Stale-pair
  class becomes impossible to sign silently.)
- Tests: bindings test extended — mismatched embedded hash →
  error; matching pair → entries produced; one-file-only still
  errors (existing).

## Fix F3 — exact public sender configuration bound + displayed

- `ownerapproval.Plan.PublicConfig map[string]string`
  (`json:"public_config,omitempty"`): canonical digest bytes are
  `json.Marshal(NormalizePlan(p))`, so the field binds
  automatically (Go marshals maps in sorted-key order);
  `NormalizePlan` copies the map defensively.
- `buildDeploymentPlan` populates exactly three keys from
  effective values: `CHASE_GMAIL_SEND_MODE`,
  `CHASE_DELIVERY_FROM`, `RESEND_FROM`. No other values enter the
  plan; no secret values ever (builder whitelists these names).
- `ownerconfig.Validate` (single enforcement point; plan and
  `chase-config validate` both gate on it): when profile is
  `live` and `CHASE_GMAIL_SEND_MODE == "resend"`, both sender
  values must be non-empty **and equal** — otherwise append to
  errs (plan generation BLOCKED). `required_for` untouched
  (requirement is mode-conditional, which `required_for`
  cannot express).
- Approval page (`ownerapproval/server.go`): new
  "Public sender configuration (exact values bound by this digest)"
  section listing the three `name=value` pairs (HTML-escaped,
  sorted); intro sentence updated to name public-config binding.
- Tests: Validate (resend+missing From → error; resend+mismatch
  → error; resend+equal → ok; local/disabled unaffected);
  plan digest changes when mode or From value changes;
  plan bytes never contain a sentinel secret value; approval
  page renders public values and no secret sentinel.

## Fix F4 — artifact-level re-review

- After F1–F3 commit and push (final HEAD), regenerate the plan:
  `chase-provision plan --profile live` (no commits afterwards —
  any new commit changes the git bindings and invalidates).
- Handoff carries the new digest **and the full `live-plan.json`
  contents** (names/hashes/public values only — verified
  secret-free by test) so the architect can recompute the digest
  independently. The old `cc90f00e…` plan is overwritten in state;
  nothing was signed under it.
- Sequence after PASS: Owner signature at localhost:8099 →
  migrate → secrets → deploy → verify (canary) → Step 0
  reconciliation observed → recording per
  `plans/video_demo_plan.md`.

## Commits and gates

1. `fix(provisioning)` F1 (scope + taskfile notes).
2. `docs+fix` F2 (pair refresh + cross-check).
3. `feat(approval)` F3 (PublicConfig + Validate + page).
4. Ownerconfig/provisioning/ownerapproval tests per fix; full
   PG18 suite + race (touched) + vet + gitleaks before regen.
5. Regenerate digest at final HEAD; handoff with plan artifact.

## Risks / notes

- 24h TTL applies to the regenerated digest only; total review
  latency is unaffected (regenerate, don't rush).
- Removing `provision`/`seed` from signed scope is deliberate
  friction: future seeding needs a builder change + new digest.
- `PublicConfig` deliberately contains only the three sender
  keys; widening the whitelist later needs the same review bar.
