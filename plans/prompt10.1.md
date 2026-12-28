Yes. We should stop reviewing one correction at a time. Give the coding agent one consolidated closeout mandate: independently inspect the current workspace, fix all remaining issues, verify the complete approval package, and return exactly one final approval request.

**One additional safeguard is important:** the approval digest must bind the exact final execution plan, not just the machine-generated list of migrations and deployment operations. Otherwise, you could sign a digest without cryptographically approving the rollback procedure you reviewed.

I've included that requirement below, along with the zero-Owner-CLI constraint, autonomous remediation, and a strict stop before live mutations.

## **Copy this entire prompt to the coding agent**

# Prompt 10 — Autonomous Final Closeout and Phase 2 Readiness

## Owner directive

Complete the Prompt 10 deployment review autonomously. Eliminate the remaining review gaps, verify the final deployment authorization package, and produce one final approval request.

**Do not create another incremental review cycle.** Investigate, implement, test, reconcile documentation, regenerate evidence and approval bindings, and validate everything before returning to the Owner.

The Owner should not need to run commands, edit files, inspect logs, or answer implementation questions.

The only Owner-controlled actions are:

- Signing the final, verified deployment digest in the browser.
- Any genuinely unavoidable Google OAuth consent, provider reconnection, or dashboard authorization.

No Owner CLI. No requests for terminal output, secrets, manual configuration edits, or pasted logs.

## 1. Authoritative source and deployment context

Use the current repository workspace and its actual contents as the source of truth.

Expected source binding:

- HEAD: `f46c15c853254bb86158d0bb6446ba4b591043ba`
- Git tree: `5f5626232950ac67fe5f948719557843ac61278f`
- Test-only commit: `f46c15c` — `test: prove two-instance fencing lease-loss safety across Core replicas`
- Expected test: `TestFencingTwoInstanceLeaseLoss`
- Expected result: `provider_calls=1 generation=2`

Current candidate approval digest:

`284df20b20b598f1be7e24ddd7669ec71ffe43718de0023324184eef06209cae`

Previous digests `b91c09db…`, `6a14e04f…`, `918fa97d…`, and `5d8ab1d8…` are superseded. Never reuse or approve them.

Deployment topology is unchanged:

- One logical CHASE Core authority running two Fly Machines.
- Four separate Sprites: Personal Agent, Provider Worker, Notification Worker, and Inference Worker.
- Neon PostgreSQL 18.
- No Git push.
- No Miniapp Studio or F1 changes.
- No real customer-facing collection messages.

The current deployment plan and preflight report are:

- `plans/prompt10_plan.md`
- `plans/prompt10_preflight_report.md`

Inspect the actual latest workspace versions, not historical copies or earlier chat attachments.

## 2. Final outstanding issue: changed-set rollback must be write-ahead

The latest review requires closing the interrupted-write case.

The deployment uploads Sprite binaries before deploying Core. Sprite uploads overwrite the active binary path. A failed or interrupted write may therefore have partially changed a target even when the command reports failure.

Implement the following exact rule.

**A target enters the potentially changed set BEFORE its first mutating operation begins.**

For every Sprite:

1. Verify the previous binary exists.
2. Record its SHA-256.
3. Back it up to `/home/sprite/chase.prev`.
4. Create a Fly Sprite checkpoint.
5. Record its checkpoint ID and verify the backup.
6. Before starting the active binary overwrite, persistently mark that Sprite as potentially changed.

For Core:

1. Record the previous image identity for each of the two Machines individually.
2. Before starting the Core deployment operation, mark both Core Machines as potentially changed, unless the deployment mechanism can prove and enforce independently journaled per-Machine transitions.
3. A partial or interrupted Core deployment must never leave one Machine on the new version without triggering recovery.

Maintain a durable deployment journal outside transient process memory. It must identify:

- Every target's previous identity.
- Backup and checkpoint identities.
- Each target's pre-write transition marker.
- Current deployment state.
- Each restoration attempt and result.

If any operation fails after a target is marked potentially changed, restore every target in the potentially changed set, including the target whose operation failed.

Restore:

- Sprites from their verified backups/checkpoints, with service re-registration.
- Core Machines to their recorded previous image identities.

Do not limit restoration to targets whose upload or deploy command returned success.

After restoration, verify all six instances individually:

- Both Core Machines: previous image identity, machine state, and health.
- All four Sprites: restored binary SHA-256, original operational state (including running/suspended state where applicable), and service health.

If any restoration or verification fails, stop all subsequent work, do not perform OAuth consent or corpus delivery, and report the exact unresolved target and recovery state.

A failure before any target is marked potentially changed, such as a failure during the Neon migration or pre-deployment validation, requires no workload restoration. Keep the approved additive migrations in place according to the existing plan.

## 3. Audit the approval digest binding — mandatory

Do not assume the current digest is valid merely because the approval server displays it.

Inspect the actual `ownerapproval` implementation, `ComputeDigest`, saved `live-plan.json`, approval server verification, and the current plan-generation flow.

Determine exactly which fields are cryptographically covered by the approval signature.

The final signed digest must bind all of the following:

1. Full source commit SHA.
2. Full Git tree SHA.
3. Exact SHA-256 of the finalized `plans/prompt10_plan.md`.
4. A canonical, digest-covered deployment evidence manifest identifying:
   - Fly app and both Core Machine IDs.
   - Four Sprite IDs.
   - Neon database target.
   - Migration list.
   - Deployment operations and targets.
   - Previous Core image identity for each Machine.
   - Previous Sprite binary SHA-256 values.
   - Rollback policy/version, including write-ahead changed-set semantics.
   - Relevant secret names and destinations only, never secret values.
5. The approval expiry and other existing single-use/signature constraints.

Use the existing digest-covered plan extension mechanism where possible. Do not modify CHASE production runtime code or database schema to achieve this.

The execution plan hash must be computed from the exact finalized document. Avoid circular hashing: do not put the digest value inside the content being hashed.

**If the current digest does not cryptographically bind the exact execution plan and evidence manifest, it is not sufficient authorization.** Regenerate the digest and restart the approval server with the new one. Do not preserve `284df20b…` merely to avoid another approval.

Verify that:

- The approval server presents exactly the regenerated digest.
- The saved plan recomputes to exactly that digest.
- The source, tree, execution-plan hash, and evidence-manifest hash match.
- The signature verifier checks the same digest and saved plan.
- Expired, replayed, mismatched, or source-drifted approvals fail closed.

Do not print or expose secret values.

## 4. Reconcile the complete deployment plan

Review the entire `plans/prompt10_plan.md`, not just the recently amended paragraphs.

Ensure one consistent execution policy throughout:

- HEAD and tree are `f46c15c…` and `5f562623…`.
- Older `2913f32` references are clearly historical only.
- Two Core Machines are intentional replicas of one logical Core authority.
- River client identities are distinct.
- `TestFencingTwoInstanceLeaseLoss` is committed and passing.
- Corpus delivery is protected by the same-session advisory lock.
- Sweeps use transactional status-guarded claims.
- All Sprite checkpoints and backups are verified before deployment.
- Every target is marked potentially changed before its first active write.
- Every later failure restores the entire potentially changed set.
- Both Core Machines and all four Sprites are verified individually.
- No Git push occurs.
- No customer-facing collection email is sent.

Remove contradictory, obsolete operational instructions. Historical revision sections may remain, but clearly identify them as superseded and ensure they cannot be interpreted as current execution instructions.

Preserve the approved architecture and existing topology. Do not introduce new features or redesign the system.

## 5. Execute autonomous final verification

Run all relevant checks autonomously.

At minimum:

**Source**

- Confirm exact HEAD and tree.
- Confirm clean tracked tree.
- Verify the test commit and test from the committed tree.
- Create a fresh isolated Git archive or detached worktree.
- Verify archive tree SHA.
- Compare its complete file manifest against `git ls-files` for the exact commit.
- Record an empty manifest diff.
- Verify deployment will use that snapshot directory exclusively.

**Approval**

- Recompute the canonical digest.
- Verify every required approval binding.
- Verify current server digest and expiration.
- Do not accept an approval signature from an old digest.

**Deployment resources**

- Confirm both Core Machines and all four Sprite identities.
- Confirm prior per-target rollback identities.
- Verify all required Sprite backups and checkpoints are obtainable.
- Check the existing Neon preflight result and migration list.
- Verify provider secret names and destinations without exposing values.
- Preserve existing credential boundaries.

**Rollback**

- Verify the changed-set journal is persisted before the first active write.
- Verify interrupted writes are treated as potentially changed.
- Verify that every failure after the first transition invokes coordinated restoration.
- Verify all six targets individually after restoration.

Do not claim a rollback rehearsal passed unless an actual non-production test exercised it. Clearly distinguish code/test proof, procedural verification, and live-provider verification.

## 6. Phase 2 authorization boundary — absolute

**Stop before all Phase 2 live mutations.**

Do not:

- Run Neon migrations.
- Deploy Core or Sprites.
- Change live secrets.
- Modify live Fly resources.
- Initiate Gmail OAuth consent.
- Send the controlled corpus.
- Send customer-facing messages.
- Push Git commits.
- Sign the Owner approval digest.

The coding agent may perform all read-only preflight, workspace changes, local tests, report generation, snapshot verification, and approval-plan regeneration needed to produce the final review package.

Only the Owner's signature on the final verified digest authorizes Phase 2.

After the Owner signs, verify the signature, single-use state, expiry, exact digest, and unchanged HEAD/tree/plan/evidence bindings before doing anything live. A failed check means STOP.

After verified approval, follow the authorized Prompt 10 Phase 2 sequence in one autonomous execution run. Present unavoidable Owner browser OAuth/dashboard actions without asking the Owner to use CLI.

The controlled demo corpus is the only permitted Gmail delivery. No real customer-facing collection messages at any point.

## 7. Final deliverables — one consolidated response

Update:

- `plans/prompt10_plan.md`
- `plans/prompt10_preflight_report.md`
- Any canonical approval evidence manifest required by the digest mechanism.

The final preflight report must state:

1. Final full HEAD and tree SHA.
2. Final execution-plan SHA-256.
3. Final evidence-manifest SHA-256.
4. Final approval digest and expiry.
5. Confirmation that the approval server presents exactly that digest.
6. Snapshot tree and file-manifest verification results.
7. Test results, especially the two-instance fencing test.
8. Both Core Machine identities and four Sprite identities.
9. Per-target previous image/binary identities.
10. Backup and checkpoint readiness.
11. Exact changed-set rollback semantics.
12. Neon migration status and expected changes.
13. Remaining unavoidable Owner browser actions.
14. Explicit confirmation that no Phase 2 mutation occurred.

Classify evidence honestly as LOCAL PASS, LIVE READ-ONLY PASS, NOT RUN, or BLOCKED. Never imply that live provider connectivity or deployment has passed when it has not.

Return one final response with:

**A. Decision:** APPROVAL READY or BLOCKED.

**B. Approval:** exactly one current full digest, not a list of alternatives.

**C. Source binding:** exact commit, tree, plan hash, and evidence-manifest hash.

**D. Evidence:** concise test and verification results.

**E. Owner action:** a single browser action at `http://localhost:8099/` only if all gates pass.

**F. Stop confirmation:** explicitly state that no Phase 2 mutation has occurred.

If any gate cannot be satisfied autonomously, do not ask a sequence of questions. Make every safe correction possible, then return one consolidated blocker report explaining the exact remaining issue and why it cannot be resolved by the agent.

The objective is one reliable, fully bound Owner approval package—not another cycle of partial fixes and repeated review.

## **What this changes**

This gives the coding agent authority to finish the entire pre-approval workstream without waiting for you after each edit. It also closes a subtle approval problem: the signature should authorize the exact deployment procedure, not just the resource list.

Your involvement should reduce to **one final browser signature**, followed only by unavoidable browser-based OAuth or dashboard actions. The agent must still stop before live mutation until that signature is verified.

No need to sign the current `284df20b…` candidate in advance. Let the agent prove whether it binds the final plan; if not, it should produce one properly bound replacement digest.