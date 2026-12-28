# Prompt 10 implementation plan — live CHASE deployment on Fly.io

Source instruction: `plans/prompt10.1.md` (autonomous final closeout;
supersedes the incremental review loop). Earlier constraints from
`plans/prompt10.md` and its reviews remain in force as incorporated
below: isolated-snapshot build (C-1), two-replica reconciliation with
concrete proof (C-2), per-target rollback (C-3), write-ahead
changed-set semantics, and digest binding of this exact plan plus a
canonical evidence manifest.
Governing constraints: zero Owner
CLI (Owner holds only browser-held steps: account/credential actions and
the explicit approval signature); never expose secret values; no real
customer-facing collection messages; no Miniapp Studio/F1 changes; no
commit/push/deploy/live mutation without the fresh approval described
below.

## Settled decisions (Owner, this planning round)

1. **Two-phase single plan:** read-only preflight → hard STOP → fresh
   Owner browser approval of a regenerated digest → execution. One plan
   document covers both phases; the approval is the gate between them.
2. **Execution granularity:** after approval, the agent executes the full
   sequence (migrate → deploy → verify → seed-checks) in one run and
   reports at the end. No per-step Owner confirmations; Owner-held
   browser consents (Gmail OAuth) are presented, not CLI-driven.
3. **Source binding (review S-1, Owner-confirmed):** no code change and
   no schema change for the binding itself. HEAD stays
   `f46c15c853254bb86158d0bb6446ba4b591043ba` (tree
   `5f5626232950ac67fe5f948719557843ac61278f`; `2913f32` is retained
   only as historical parent context — the test-only fencing commit
   `f46c15c` sits on top of it). The full HEAD commit SHA and
   Git tree SHA are recorded in the saved deployment plan (digest-covered
   entries) at generation time and re-verified immediately before
   migration and again immediately before deployment; any mismatch or
   dirty tracked tree fails closed. Deployment builds from that exact
   committed snapshot; untracked planning files are excluded. The
   signed digest additionally binds the SHA-256 of this exact
   finalized execution plan and a canonical evidence manifest
   (target/machine/Sprite identities, prior per-target images and
   binary hashes, migration list, operations, rollback policy version,
   secret names/destinations only) via digest-covered entries; the
   manifest hash and content are verified again after approval,
   minutes before any mutation.
4. **Rollback authority (all targets, C-3):** prior identities are
   recorded for every target (both Core Machines' image; per-Sprite
   binary SHA-256 + checkpoint). If Core health checks fail, roll Core
   back to the previous healthy image. If any Sprite deployment fails,
   restore the previous binary on all four Sprites, re-register their
   services, and roll Core back as well — never leave a mixed-version
   deployment unexplained. **Write-ahead changed-set rule:** a target
   enters the *potentially changed* set **before its first mutating
   operation begins** — an interrupted Sprite upload may have
   partially overwritten the active binary even when the command
   reports failure, so success replies never define the restore set.
   A durable deployment journal (outside transient process memory)
   records every target's previous identity, backup/checkpoint
   identities, each pre-write potentially-changed marker, deployment
   state, and each restoration attempt/result. Any failure after a
   target is marked restores **every target in the potentially
   changed set, including the target whose operation failed**, with
   six-instance verification before reporting completion. Rollback verification checks all six
   instances individually (both Core Machines per-Machine, all four
   Sprites by restored hash + health). A backward-compatible DB
   migration stays in place.

## Verified facts (this planning round, read-only)

- HEAD is `f46c15c853254bb86158d0bb6446ba4b591043ba` (tree
  `5f5626232950ac67fe5f948719557843ac61278f`); chain
  `f46c15c → 2913f32 → af97ce2 → ea2773e → 597a9bb → a9b2b8e` intact;
  working tree clean except untracked
  `plans/prompt10.md` (this increment's own input).
- **Pending approval `b91c09db32494df6f62a265d2fa6a16805e765c0dc502d2bc2cc2f8ed0f36682`
  is stale for current source:** its `migrations` list ends at
  `000005_corpus_senders.up.sql` — migrations `000006` and `000007` are
  absent. It also expires `2026-12-29T06:02:19Z`. It must not be
  approved or reused.
- The stale plan's targets are otherwise correct: Fly app `chase-core`,
  Sprites `chase-agent`, `chase-provider-worker`,
  `chase-notification-worker`, `chase-inference-worker`, Neon
  `tiny-unit-50022931/chase`; operations
  `provision/migrate/secrets/deploy/seed`.
- Plan regeneration (`task owner:live:plan` →
  `go run ./cmd/chase-provision plan --profile live`) enumerates
  migrations by globbing `internal/store/migrations/*.up.sql`, so a
  fresh plan today lists `000001`–`000007` with no code change.
- The digest binds targets, operations, migration **names**, secret-key
  names per destination, seed actions, and the config fingerprint — not
  file contents or a commit hash (review S-1). Per decision 3, the HEAD
  commit SHA and Git tree SHA are added as digest-covered plan entries
  at generation and re-verified before migrate and before deploy; any
  source/migration change after approval voids the binding and requires
  regeneration + fresh approval.
- Prior live deployment runs image
  `chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP`; live DB is at
  schema version 4 (`dirty=false`), `chase_corpus_sends` absent, zero
  complete and zero partial identity rows (P-5 verified, Revision 1
  of the preflight report).

## Core topology reconciliation (review corrections C-2)

Live `chase-core` runs **two** Machines (sin, both started, same
image) while prompt10 describes "one Core Machine". The two Machines
are intentional replicas of one logical Core authority. Per the
refreshed review, ratification rests on concrete proof, recorded in
the revised preflight report:

- **Distinct River client identities.** Chase sets no River client ID,
  so River's default applies: `<hostname>_<microsecond timestamp>`
  (river v0.51.2 `defaultClientID`). Fly Machine hostnames are
  distinct per Machine, and live evidence confirms the format: the
  `river_leader` row for queue `default` reads
  `185e7ddcd4d498_2026_12_28T05_22_03_468008` (machine-ID hostname).
  Duplicate client IDs across replicas are therefore not a practical
  concern; each process (and each of the two in-process River clients)
  registers distinctly.
- **Two-instance fencing proof** (`TestFencingTwoInstanceLeaseLoss`):
  two independent instances (separate pools, separate fencing
  middleware, same DB) run the same fenced job. A claims the 5s lease
  and pauses; the lease expires (forced via `lease_until`, the same
  DB-side evaluation Adopt uses); B adopts (generation 1→2), fires
  the K6-guarded effect exactly once, and completes. A resumes: its
  effect claim loses, no second provider call occurs, and its stale
  Complete is rejected. Result: `provider_calls=1 generation=2`.
  Effect-level guarding is chase's K6-key inside worker logic (the
  middleware fences delivery, not effects — by its own documented
  contract); Gmail's durable attempt/UNKNOWN/reconcile rules on top
  of that are proven by the existing ambiguous-thread and
  reconcile-to-applied tests (no blind resend, exactly one send).
- **Corpus advisory lock:** `runCorpusDelivery` acquires one pooled
  connection, takes the session-level `pg_try_advisory_lock` on it,
  runs the whole delivery locked on that same session, then unlocks
  and releases — the lock is held on one DB session throughout.
- **Sweep atomicity:** the Gmail-attempt sweep claims each candidate
  with a single guarded `UPDATE ... WHERE status='pending'`
  requiring exactly one row inside the tenant transaction; the loser
  replica's update affects zero rows and writes no audit/attempt.
  Duplicate periodic inserts across replicas therefore duplicate at
  most harmless sweep passes, never transitions.

Decision: **topology unchanged** (two replicas, no scale change).
"One Core Machine" in prompt10 is read as one logical Core service;
Owner approval of the regenerated digest ratifies the two-replica
topology on this evidence.

## Phase 1 — Read-only preflight (agent-run, no mutations)

All commands are read-only agent-side actions. Secret values are never
printed; only names/status/counts.

- **P-1 Source snapshot:** `git log --oneline -5`, `git status`;
  record full `git rev-parse HEAD` and `git rev-parse HEAD^{tree}`
  (expect commit `f46c15c853254bb86158d0bb6446ba4b591043ba`, tree
  `5f5626232950ac67fe5f948719557843ac61278f`); confirm
  `000001`–`000007` up/down
  pairs exist. Clean tracked tree ⇒ deployable snapshot ≡ HEAD.
  Also confirm how the deploy path builds (committed snapshot vs working
  directory) so untracked planning files cannot leak into the deployed
  artifact (S-1); untracked `plans/*.md` and ignored
  `plans/evidence/raw/` must be the only non-tracked entries.
- **P-2 Pending-digest audit:** read `~/.chase/state/live-plan.json`;
  recompute its digest (`ownerapproval.LoadPlan`/`ComputeDigest`
  semantics) to confirm integrity; record expiry and field-by-field
  diff vs current source (already known: migrations stale). Conclusion
  to present: stale — regenerate, never reuse.
- **P-3 Config + secrets status (names only):**
  `./scripts/live-preflight.sh` (`chase-config status --profile live`)
  for CONFIGURED/MISSING/INVALID per required key, including Box,
  Pinecone, Stripe, Resend, and model/inference settings;
  `flyctl secrets list` per app/Sprite for staged names. Presence ≠
  validity — live provider verification is Phase 2.
- **P-4 Fly/Neon targets (read-only):** `flyctl status` /
  machine list for `chase-core`; Sprite list for the four workers;
  confirm org/app naming matches plan targets. Record the current
  Core Machine image digest (rollback target for decision 3).
- **P-5 Neon read-only probe** (agent-side SQL, counts/version only),
  strengthened per review S-2 — migration 000007 requires both-or-none:
  current `chase_schema_migrations` version; PG18 connectivity;
  **partial-identity rows** (`scenario_id IS NULL` XOR
  `scenario_revision IS NULL`) counted and listed by effect_id;
  **complete-identity rows** counted with their distinct
  `(scenario_id, scenario_revision, manifest_hash)` triples; any
  revision carrying more than one distinct digest flagged. This
  decides the 000007 populated-DB path:
  - *Zero identity rows, complete or partial (expected — live sender
    automation never ran):* direct migration is safe.
  - *Any partial-identity rows, or complete identity rows without a
    registry preimage:* **STOP and present options.** No automatic
    remediation. Options: amend migration 000007 to backfill the
    registry from existing rows (requires new commit + digest
    regeneration + re-approval), or a one-off authorized backfill
    step. No silent choice.
- **P-6 Topology/credential boundaries:** confirm two Core replicas
  (one logical Core authority, per C-2 reconciliation) + four separate
  Sprites from P-4 output; confirm secret destinations
  per target in the config manifest (names only) match the plan's
  `secret_keys` map. No cross-boundary sharing introduced.
- **P-7 Provider configuration presence:** from P-3 output confirm
  Box/Pinecone/Stripe/Resend/model keys are configured for the live
  profile. No provider calls that mutate (no upserts, no sends, no
  index changes) in Phase 1.
- **P-8 Regenerate + source-bind the deployment plan:** `task
  owner:live:plan` (saves new `live-plan.json`, superseding the stale
  one). Verify migrations `000001`–`000007`, correct targets/operations,
  unexpired (24h TTL — generate immediately before presenting). Then
  bind the source snapshot AND this exact execution plan (S-1,
  decision 3): append digest-covered entries `source-commit:<full
  HEAD SHA>`, `source-tree:<full tree SHA>`,
  `execution-plan-sha256:<SHA-256 of this finalized file>`,
  `evidence-manifest-sha256:<hash>`, and
  `evidence-manifest:<canonical manifest JSON>` (machine/Sprite IDs,
  prior per-target images/binary hashes, Neon target, migrations,
  operations/targets, rollback policy version, secret names only),
  then recompute/save
  its digest via the `ownerapproval` library (temporary in-module
  runner, deleted afterwards; tracked tree re-verified clean and
  HEAD/tree re-checked after removal). Record the resulting digest —
  this source-bound digest is the one presented for approval.
**Phase 1 deliverable** (chat report + `plans/prompt10_preflight_report.md`):
actual new source-bound deployment plan digest, exact HEAD commit SHA
and Git tree SHA bound into it, execution-plan SHA-256 and
evidence-manifest SHA-256 bound into it, migration list,
Fly resources to be created/changed, Neon resources affected (incl.
P-5 outcome), rollback strategy (recorded previous Core image digest;
000007 down-migration noted but expected unnecessary), and remaining
blockers. **STOP. No live mutations.**

## Approval gate (Owner-held, browser)

- Agent ensures the approval server is running detached
  (`task owner:live:approve` semantics: OIDC + Owner-held signing key,
  `http://localhost:8099/`); Owner opens it in the browser and signs
  the new digest. Zero CLI for the Owner.
- Agent verifies the approval signature/expiry/single-use binding
  against the saved plan, **and** that HEAD/tree still equal the bound
  values, this file's SHA-256 still equals the bound execution-plan
  hash, the evidence manifest still hashes to the bound value, and
  the tracked tree is clean, before any mutation. Expired,
  mismatched, replayed, or source-drifted approval ⇒ STOP, regenerate,
  re-present.

## Phase 2 — Execution (only after verified approval, one run)

Authorized operations in dependency order via existing tasks
(`owner:live:migrate`, `owner:live:deploy`; `provision`/`secrets`/
`seed` only as idempotent re-verification if preflight shows drift —
Core/Sprites/Neon already exist from the earlier deployment):

0. **Pre-mutation verification + isolated snapshot (S-1, C-1, C-3):**
   immediately before migration and again immediately before
   deployment, verify `git rev-parse HEAD` and `git rev-parse
   HEAD^{tree}` equal the digest-bound values and the tracked tree is
   clean; mismatch ⇒ STOP (no partial execution). Then materialize an
   isolated snapshot of the bound commit (detached worktree or
   `git archive` into a fresh temporary directory), verify its tree
   SHA equals the bound tree SHA **and** its file manifest is diffed
   against `git ls-files` of the commit (no untracked extras, no
   missing files; the diff result is recorded in the execution
   report — tree SHA alone does not prove which directory was sent),
   and run the
   deploy task with that snapshot as working directory so the
   `flyctl deploy --remote-only` build context contains only the
   committed snapshot. Initialize the durable deployment journal
   (`~/.chase/state/deployment-journal-p10.json`, rewritten
   atomically at every transition) recording: approval digest, HEAD/
   tree, every target's previous identity, and deployment state.
   Before touching any Sprite, per Sprite in order: (1) verify the
   previous binary exists at `/home/sprite/chase`; (2) record its
   SHA-256 in the journal; (3) back it up to
   `/home/sprite/chase.prev`; (4) create a Fly Sprite checkpoint and
   record its checkpoint ID in the journal; (5) verify the backup
   (hash of `chase.prev` equals recorded SHA-256) and journal it; any
   failure here STOPs before rollout. For Core: record each Machine's
   previous image identity in the journal. No target is marked
   potentially changed yet — marking is just-in-time in step 2, so a
   migration failure (step 1) needs no restoration.
1. **Neon migration:** `task owner:live:migrate`
   (`CHASE_MIGRATION_DATABASE_URL` only) → apply through `000007`.
   Verify read-only: schema version = 7, registry table + FK + CHECK
   present (`pg_constraint`), historical rows untouched.
2. **Deploy (write-ahead):** `task owner:live:deploy` executed from
   the isolated snapshot directory — the deploy path uploads Sprite
   binaries first, then deploys Core. Because the deploy task runs as
   one process, the agent performs the marking around it explicitly:
   **before invoking deploy**, persistently mark **all four Sprites**
   potentially changed in the journal (their uploads come first and
   cannot be interleaved with journal writes from inside the task);
   **before any Core deployment could start**, mark **both Core
   Machines** potentially changed in the same journal (the task
   offers no per-Machine transition proof, so both are marked
   together). Markers precede the first mutating operation of each
   target; an interrupted write is therefore always covered. Core Fly Machine from HEAD
   `f46c15c853254bb86158d0bb6446ba4b591043ba` snapshot,
   then the four Sprites (Personal Agent,
   Provider Worker, Notification Worker, Inference Worker), staged
   secrets activated by the deploy path. Deploy from local source;
   **no git push** (not authorized by prompt10).
3. **Health/connectivity verification (read-only):** Fly machine
   health, Core health endpoint, dashboard HTTP response, provider
   connectivity probes already in the codebase (Box verify, Pinecone
   namespace query, Stripe price presence, Resend config, inference
   worker reachability) — fake-transport contracts remain the local
   proof; this step checks wiring, not new provider mutations.
4. **Rollback — write-ahead potentially-changed set (C-3):** on any
   failure after a target was marked (Core health/dashboard failure,
   Sprite upload/registration failure, interrupted write, or any
   other deploy error), restore **every target in the potentially
   changed set, including the target whose operation failed** —
   Sprites from their verified `/home/sprite/chase.prev`/checkpoint
   with service re-registration; both Core Machines to their recorded
   previous image identities. Restoration is limited neither to
   targets whose command reported success nor to uploads that
   completed. Journal every restoration attempt and result. Then
   verify all **six instances individually**: both Core Machines
   (previous image identity, machine state, health via
   `flyctl machine status` — not only the app-level endpoint) and all
   four Sprites (restored binary SHA-256 equals the recorded prior
   hash, original operational state including running/suspended,
   service health). If any restoration or verification fails, stop
   all subsequent work — no OAuth consent, no corpus delivery — and
   report the exact unresolved target and recovery state. A failure
   before any target was marked (e.g. during migration) needs no
   restoration; additive migrations stay. A mixed-version deployment
   is never left unexplained: the report states exactly which targets
   were restored.
5. **Owner-held browser consents (presented, zero CLI):** Gmail
   receiver connection status; three sender consents
   (client/distractor/ap) if not already connected. Known risk: live
   sender callbacks need redirect URIs
   `/gmail/sender/{client,distractor,ap}/callback` registered on the
   Google OAuth client — watch for `redirect_uri_mismatch`; registering
   URIs in the Google console is an Owner dashboard action.
6. **Controlled corpus delivery — gated on all five services (S-3):**
   Core **and** all four Sprites must be healthy with provider
   connectivity verified (step 3) before this step starts. Any failed
   Sprite stops corpus delivery even if Core is healthy; stop and
   report. Owner presses the corpus send
   button in the UI (existing sender automation; client identity must
   be in `CHASE_CLIENT_SENDER_EMAILS`). Agent verifies read-only:
   14 delivery rows applied with provider IDs, Gmail sync retrieval,
   thread binding to Acme INV-001, evidence-backed response reaching
   the Owner approval screen.
7. **Final report:** `plans/prompt10_deployment_report.md` — live URL,
   per-target status, migration version, corpus outcome, rollback
   actions if any, remaining blockers. No customer-facing messages at
   any step.

## Validation plan

- Phase 1: preflight report fields above, each backed by a named
  read-only command output (git, config status, flyctl lists, SQL
  counts, regenerated plan JSON digest/migrations).
- Approval: server-side verification outcome (signature valid,
  unexpired, digest equals new plan digest) before Phase 2 starts.
- Phase 2: migration version probe = 7; both Core Machines healthy
  individually (per-Machine status) + 4 Sprites healthy; dashboard
  reachable at the Fly URL; corpus rows
  `applied` ×14 in DB probe; sync/bind counts for INV-001.
- C-1: snapshot tree SHA equality + file-set equality vs `git ls-files`
  recorded before deploy; deploy cwd is the snapshot, never the repo.
- C-2: topology unchanged (2 replicas); proof =
  `TestFencingTwoInstanceLeaseLoss` (two independent instances,
  lease loss, adopt, stale-complete rejection, exactly one effect)
  plus live `river_leader` client-ID evidence and the existing
  Gmail no-blind-resend tests.
- C-3: per-target prior identities recorded; write-ahead journal
  persisted before the first active write; interrupted writes treated
  as potentially changed; every post-marker failure restores the
  whole potentially-changed set with six-instance verification.
- Negative paths exercised by design: stale digest refused in P-2;
  partial/populated identity STOP at P-5 (S-2); source drift STOP at
  steps 0/approval gate (S-1); any unhealthy service STOP before corpus
  delivery (S-3); any failure after the first write-ahead marker →
  coordinated restoration of the whole potentially-changed set
  (step 4).
- Authorization boundary (review): Phase 1 (preflight + fresh
  source-bound plan generation) is authorized by the review; Phase 2
  requires separate Owner browser approval of the new digest. HEAD
  `f46c15c853254bb86158d0bb6446ba4b591043ba` (tree
  `5f5626232950ac67fe5f948719557843ac61278f`), existing commits
  (including historical `2913f32`), and pending deployment resources are
  preserved; no push; no live mutations during Phase 1; no
  customer-facing messages.

## Risks / non-goals

- Non-goals: benchmark expansion, new features, git push, Miniapp
  Studio/F1 changes, secret-value handling, customer-facing sends.
- Approval TTL is 24h — regenerate late in Phase 1; if preflight
  overruns, regenerate again rather than presenting a near-expiry digest.
- Box connector token may need Owner browser reconnect (known expiry
  behaviour); treated as an Owner-held consent step, not an agent CLI fix.
- Any post-marker failure triggers write-ahead restoration of the
  entire potentially-changed set (decision 4, C-3), including the
  failed target itself; verify all six instances individually before
  reporting. Restoration failure stops everything (no OAuth/corpus).
- Open questions: none remaining for planning. P-5's populated-DB branch
  is decided by preflight evidence, with a hard stop if it triggers.
