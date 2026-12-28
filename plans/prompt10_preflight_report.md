# Prompt 10 Phase 1 preflight report — live CHASE deployment

> **REVISED per refreshed `plans/prompt10_plan_review.md`** (Phase 1
> accepted; Phase 2 approval withheld pending C-1…C-3). The digests
> `6a14e04f…` and `918fa97d…` below/in prior revisions are
> **superseded — do not use them for deployment authorization**.
> Current source-bound digest: see "Revision 3" (latest) at the end
> of this report. Corrections follow the original report.

## Revision — C-1 Isolated snapshot build

Supersedes the earlier "deploy from repository directory" note.
Phase 2 now materializes an isolated snapshot of commit
`2913f3291ec031fe2c702d021d4cbce26bfb5fe4` (detached worktree or
`git archive` into a fresh temporary directory), verifies its tree
SHA equals `119d3e1174a5509f35ab2b8eb934929e026f5527` and its file
set equals `git ls-files` for the commit, and runs the deploy task
from that snapshot directory — so the `flyctl deploy --remote-only`
build context contains only committed files. No untracked planning
files enter the build context.

## Revision — C-2 Core topology reconciliation

Live `chase-core` runs two Machines (sin, started, same image
`chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP`). Established
from code: these are intentional replicas of one logical Core
authority and the design is multi-replica safe —

- River Postgres queue coordinates job claiming across processes;
  the fenced Flow/resume client adds a 5s lease middleware plus
  idempotency claims (`internal/host/host.go`).
- Corpus delivery is single-flight via `pg_try_advisory_lock`
  (`internal/host/corpus.go`).
- Periodic sweeps are transactional, status-guarded scans; duplicate
  periodic inserts from a second replica only duplicate harmless
  sweep passes.
- Approval-notification goroutine is best-effort with a
  PK-guarded insert.

**Topology is unchanged** (two replicas); no silent scale change.
Owner approval of the new digest ratifies this explicitly.

## Revision — C-3 Per-target prior identities + partial-failure rollback

Prior binary identities recorded read-only via `flyctl sprites exec`
(`/home/sprite/chase` SHA-256):

| Target | Sprite ID | Status | Binary SHA-256 (prior) |
|---|---|---|---|
| chase-agent | 6bdfc188-e24e-4e16-85f9-26070cb34b4a | running | `2afe5c084f31865038798bd59a8aa68d73020cfe75c6b20840feaa99978aea17` |
| chase-provider-worker | 65121fe5-0292-4098-ba19-572beab8ebca | suspended (last run 05:24:24Z) | `43d844c93b6e47e9f5148e8e7dc5d8409643d2fb6dc2486a0fae9c459043b2ed` |
| chase-notification-worker | 99362ec8-3099-463f-be7b-b7d9d42c3b46 | suspended (last run 05:24:22Z) | `60c1816ac492f35a5dcc19d503ae426cdb75beaf5cb5f4b9599ce0edf3cc4eaf` |
| chase-inference-worker | 36f06f36-6aff-487e-9af9-83d29d914c70 | suspended (last run 05:24:20Z) | `90238db9d53506785e0ff7abcdf377946b840560e579fc444d9750405241adc3` |

Core prior image: `chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP`
(Machines `d8d0155f3d1d08`, `185e7ddcd4d498`).

Sprite `service.env` names verified via the Fly plane (closes the
earlier verification gap): agent carries its private key + Core trust
roots; provider-worker carries only non-secret provider endpoints
(Box/Pinecone/Stripe base URLs, price ID) — provider credentials are
not env secrets on Core or the worker (connector-gateway design;
validity is a Phase 2 connectivity check); notification and inference
workers carry their respective non-secret config (+ inference API key
on inference-worker only).

Rollback (amended plan step 4): before touching Sprites, copy each
`/home/sprite/chase` to `/home/sprite/chase.prev` and create a Fly
Sprite checkpoint. If any Sprite upload/registration fails — even
after Core deployed — restore `chase.prev` on all four Sprites,
re-register services, roll Core back to the recorded image, verify
all five healthy on prior versions, then report. No mixed-version
deployment is left unexplained.

---

Read-only preflight per `plans/prompt10_plan.md` (as revised by
`plans/prompt10_plan_review.md`). No live mutations were performed.
Approval digest `b91c09db…` was **not** used.

## New source-bound deployment plan digest

- **Digest: `6a14e04f75ae95718020d68f42106ff9a552e3bee82c5414e2c28fa5d3ee41af`**
- Expires: `2026-12-29T09:24:05Z` (24h TTL from generation)
- Pre-binding generated digest was `7ef78a5d…`; source entries were
  then bound and the digest recomputed (verified:
  recomputed == stored).

## Exact source snapshot (S-1)

- HEAD commit: `2913f3291ec031fe2c702d021d4cbce26bfb5fe4`
  (chain `2913f32 → af97ce2 → ea2773e → 597a9bb → a9b2b8e` intact)
- Git tree: `119d3e1174a5509f35ab2b8eb934929e026f5527`
- Tracked tree clean. Only untracked entries: `plans/prompt10.md`,
  `plans/prompt10_plan.md`, `plans/prompt10_plan_review.md`
  (plus this report). No code change was made; HEAD preserved.
- Deploy path builds via `flyctl deploy --remote-only` from the repo
  directory (`COPY . .` in the builder stage; only the compiled
  binary enters the runtime image, so untracked planning files cannot
  reach the deployed artifact). Phase 2 step 0 re-verifies HEAD/tree
  equality and clean tracked tree before migrate and before deploy.

## Pending-digest audit (P-2)

- Stored `b91c09db…` recomputes exactly (integrity intact) but is
  **stale**: migrations list ends at `000005` (missing `000006`,
  `000007`); would have expired `2026-12-29T06:02:19Z`. Superseded by
  the regenerated plan above. Never reuse.

## Migration list (bound in new digest)

`000001_chase_core`, `000002_security_integrity`,
`000003_demo_readiness`, `000004_gmail_send_attempts`,
`000005_corpus_senders`, `000006_scenario_identity`,
`000007_scenario_registry` — all up/down pairs present in
`internal/store/migrations/`.

## Neon (P-5, S-2 strengthened probe)

- Live DB schema version: **4** (`dirty = f`). Migrations `000005`,
  `000006`, `000007` are pending; all are additive.
- `chase_corpus_sends` and `chase_scenario_revisions` do **not** exist
  yet (verified via `pg_tables` in `public` and `to_regclass`).
- Identity outcome: **zero complete-identity rows and zero
  partial-identity rows** (table absent). No multi-digest revisions.
  Direct migration path; no STOP condition triggered, no backfill or
  amendment needed.
- Tenants present: `tenant-acme-demo` only.
- Phase 2 Neon effect: apply `000005` (corpus sender tables/columns),
  `000006` (identity columns), `000007` (registry + both-or-none CHECK
  + composite FK). Historical-row compatibility is by construction
  (new table starts empty).

## Fly resources (P-4/P-6)

- App `chase-core` (org `isagani-mendoza-sprites-2`,
  `chase-core.fly.dev`): **2 machines started** in `sin`
  (`d8d0155f3d1d08`, `185e7ddcd4d498`, version 4), image
  `chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP`.
  Note: prompt10 topology says "one Core Machine"; the existing
  deployment runs two replicas (`min_machines_running = 1`,
  `auto_stop_machines = false`). Phase 2 deploy preserves the
  configured count.
- Sprites (Fly org plane): `chase-agent`, `chase-provider-worker`,
  `chase-notification-worker`, `chase-inference-worker` — all four
  plan targets exist. An additional sprite named `chase` also exists
  and is **not** a plan target (informational; untouched by this plan).
- Nothing needs to be created; Phase 2 would change: Core Machine
  image (from HEAD snapshot) and the four Sprite deployments.

## Configuration and secrets (P-3/P-7, names/status only)

- Local live profile (`chase-config status --profile live`):
  core/database/Google-OAuth/inference keys CONFIGURED. MISSING in the
  **local** profile: `BOX_ACCESS_TOKEN`, `PINECONE_API_KEY`,
  `PINECONE_NAMESPACE_PREFIX`, `STRIPE_SECRET_KEY`,
  `STRIPE_WEBHOOK_SECRET`, `RESEND_API_KEY`, `RESEND_WEBHOOK_SECRET`,
  `CHASE_PROVIDER_PUBLIC_KEY`, `CHASE_NOTIFICATION_PUBLIC_KEY`,
  `CHASE_INFERENCE_PUBLIC_KEY`, `CHASE_OWNER_GOOGLE_SUB`,
  `FLY_API_TOKEN`, `CHASE_CORE_IMAGE`, `CHASE_SPRITE_IMAGE`,
  `CHASE_APPROVAL_REDIRECT_URL`, `STRIPE_SUCCESS_URL`,
  `STRIPE_CANCEL_URL`.
- Fly-deployed Core secrets (names, all `Deployed`): 34 keys including
  `CHASE_DATABASE_URL`, signing keys, Google OAuth client/secret,
  worker URLs, Neon metadata. Provider credentials
  (Box/Pinecone/Stripe/Resend) are **not** on Core — by design they
  belong to the provider-worker boundary.
- Sprite secret **names were not independently verified**: the
  `sprite` CLI exec plane sees a different account's sprites and
  returns "sprite not found" for the Fly-org CHASE sprites. A staged
  marker (`secrets-staged-ready.json`) exists from the prior deploy.
  Phase 2 staging re-verifies per-target secret names under the
  approved plan's `secret_keys` map before activation.
- No secret values were read or printed during preflight.

## Rollback strategy

- Core: redeploy previous image
  `chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP` (recorded above)
  if post-deploy health checks fail (decision 3, auto-rollback).
- DB: `000007` down-migration exists; expected unnecessary — the
  change is additive and prior code writes both-NULL identity, which
  the CHECK/FK permit. `000005`/`000006` downs also exist.

## Remaining blockers / notes for approval

1. **Approval window:** approve digest `6a14e04f…` before
   `2026-12-29T09:24:05Z`, or the plan must be regenerated (24h TTL)
   and source-bound again.
2. **Sprite secret-name verification gap** (above) — closed during
   Phase 2 staging, before activation; a staging failure stops deploy.
3. **Google sender redirect URIs** (`/gmail/sender/{client,distractor,ap}/callback`
   on the Google OAuth client) remain an Owner-dashboard verification
   item at consent time (Phase 2 step 5); `redirect_uri_mismatch`
   would surface there, not earlier.
4. **Extra `chase` sprite** exists outside the plan targets — no
   action proposed.
5. Provider *validity* (Box token, Pinecone key) is a Phase 2
   connectivity check; presence in the local profile is not claimed.

## STOP

Phase 1 complete. No migration, deployment, OAuth consent, or corpus
send was performed. Awaiting Owner browser approval of digest
`918fa97df9c8884790f57be0bda803623cd75b9947fda1ec73124f144809fc1c`
(the earlier `6a14e04f…` is superseded per the refreshed review)
(source-bound to commit `2913f3291ec031fe2c702d021d4cbce26bfb5fe4`,
tree `119d3e1174a5509f35ab2b8eb934929e026f5527`) before Phase 2.

## Revision 2 — second refreshed review (C-1/C-2/C-3 gates)

Phase 2 remains stopped; no digest below authorizes deployment until
the Owner signs the current one at `http://localhost:8099/`.

### C-1 — Snapshot manifest gate (strengthened)

Build runs from the isolated snapshot directory (never the live repo).
Pre-deploy proof recorded in the execution report: snapshot tree SHA
equals the bound tree **and** a manifest diff of snapshot files vs
`git ls-files` for the commit shows no extras and no missing files.
Tree SHA alone is not treated as proof of what was sent to the builder.

### C-2 — Two-replica proof (concrete evidence)

- **Distinct River client IDs:** Chase sets no client ID; River
  v0.51.2 default is `<hostname>_<microsecond timestamp>`
  (`defaultClientID`). Live `river_leader` (queue `default`) reads
  `185e7ddcd4d498_2026_12_28T05_22_03_468008` — a Fly Machine hostname
  prefix, distinct per Machine. Duplicate-ID interference is not a
  practical risk across the two replicas.
- **Two-instance fencing test** `TestFencingTwoInstanceLeaseLoss`
  (new; channel-synchronized, no sleeps): instance A (own pool +
  middleware) claims the 5s lease and pauses inside its work; lease
  forced expired via `lease_until` (DB-side evaluation, as Adopt
  uses); instance B adopts (generation 1→2), fires the K6-guarded
  effect exactly once, completes. A resumes: effect claim loses (no
  second provider call) and stale Complete is rejected. Observed:
  `provider_calls=1 generation=2`, PASS. The test file is currently
  **untracked** (pending Owner commit decision); it is excluded from
  the deployment snapshot either way, and HEAD/tree binding below is
  unaffected.
- **Gmail layer:** existing tests prove the durable
  attempt/UNKNOWN/reconcile rule prevents blind resend (ambiguous
  thread stays UNKNOWN with exactly one send; malformed success
  reconciles to applied with exactly one send; duplicate approval
  produces exactly one provider hit).
- **Corpus lock:** one acquired connection holds the session-level
  advisory lock for the entire locked delivery run on that same
  session (`runCorpusDelivery` → `runCorpusDeliveryLocked`), unlock
  on the same connection before release.
- **Sweep atomicity:** Gmail-attempt sweep claims via guarded
  `UPDATE … WHERE status='pending'` requiring exactly 1 row inside
  the tenant tx; the losing replica writes nothing.

Topology remains **unchanged** (two replicas); ratification is via
approval of the current digest on this evidence.

### C-3 — Checkpoint IDs + six-instance verification

Procedure (amended plan step 0/step 4): create a Fly Sprite
checkpoint for each of the four Sprites before rollout and **record
each checkpoint ID**; any checkpoint failure stops rollout. Rollback
verification checks all six instances individually: both Core
Machines (per-Machine state/checks/image, not only the app health
endpoint) and all four Sprites (restored binary SHA-256 equals the
prior hashes recorded in Revision 1, plus service health).

### Current digest

Regenerated after these amendments and bound to the same HEAD
`2913f3291ec031fe2c702d021d4cbce26bfb5fe4` / tree
`119d3e1174a5509f35ab2b8eb934929e026f5527`. See the chat
presentation for the digest value and expiry; the approval server
was restarted onto it (startup log verified). Superseded digests
`b91c09db…`, `6a14e04f…`, `918fa97d…` must not be used.

## Revision 3 — durable test commit + language reconciliation

Per the latest `plans/prompt10_plan_review.md`; Phase 2 still stopped.

1. **Fencing test committed separately:** `f46c15c` —
   "test: prove two-instance fencing lease-loss safety across Core
   replicas" (test-only, 1 file, no production/schema change).
   Verified from the committed tree:
   `TestFencingTwoInstanceLeaseLoss` PASS
   (`provider_calls=1 generation=2`).
2. **Stale plan language reconciled** in `plans/prompt10_plan.md`:
   settled rollback decision now states the all-target policy
   (Core rollback on Core health failure; restore-all-Sprites + Core
   rollback on any Sprite failure); P-6 confirms two Core replicas;
   risks section no longer claims Sprite independence; rollback
   verification is six-instance individual (both Core Machines
   per-Machine via `flyctl machine status`, all four Sprites by
   restored hash + health).
3. **New HEAD/tree bound:** commit
   `f46c15c853254bb86158d0bb6446ba4b591043ba`, tree
   `5f5626232950ac67fe5f948719557843ac61278f`.
4. **Isolated snapshot manifest verified for the new HEAD:**
   `git archive HEAD` extracted to a fresh temporary directory;
   file manifest identical to `git ls-files` (315 files, diff empty,
   no untracked extras — prompt10 planning files absent). Snapshot
   directory removed after verification.

### Current digest (supersedes `5d8ab1d8…` — do not sign it)

`284df20b20b598f1be7e24ddd7669ec71ffe43718de0023324184eef06209cae`,
expires `2026-12-29T09:39:37Z`, bound to the HEAD/tree above. The
approval server was restarted onto it (startup log verified).
Awaiting Owner browser approval of this digest before any Phase 2
mutation.

## Revision 4 — final plan corrections (source SHA + changed-set rollback)

Per the latest `plans/prompt10_plan_review.md`; Phase 2 still stopped.

1. **Source SHA references corrected in `prompt10_plan.md`:** settled
   decisions, verified facts, P-1, deploy step, and authorization
   boundary now state HEAD
   `f46c15c853254bb86158d0bb6446ba4b591043ba` / tree
   `5f5626232950ac67fe5f948719557843ac61278f`. `2913f32` remains only
   as explicit historical parent context (commit chain).
2. **Changed-set rollback rule added:** Sprite uploads overwrite the
   active binary path before Core deploys, so each upload counts as
   transitioned. Once any target has transitioned, any later failure
   (Core health, Sprite failure, or other deploy error) triggers
   coordinated restoration of every target changed so far, with
   six-instance verification before reporting. A Core failure after
   Sprite uploads therefore restores Sprites too — no Core-only
   rollback in that window; failure before any transition needs no
   restoration.
3. **Digest unchanged:** the approval-plan JSON content (targets,
   operations, migrations, secret-key names, seed actions including
   source entries, config fingerprint) is identical, so the candidate
   digest remains
   `284df20b20b598f1be7e24ddd7669ec71ffe43718de0023324184eef06209cae`
   (expires `2026-12-29T09:39:37Z`). No regeneration was required;
   the approval server continues to present it. Awaiting reviewer
   verification of the corrected plan, then Owner signature.

## Revision 5 — autonomous final closeout (prompt10.1)

Decision: **APPROVAL READY**. No Phase 2 mutation has occurred.
Evidence classified honestly per item (LOCAL PASS / LIVE READ-ONLY
PASS / NOT RUN / BLOCKED):

1. **Final HEAD/tree** — commit
   `f46c15c853254bb86158d0bb6446ba4b591043ba`, tree
   `5f5626232950ac67fe5f948719557843ac61278f`; tracked tree clean.
   [LIVE READ-ONLY PASS]
2. **Execution-plan SHA-256** —
   `2fc8fbdfbe640e16b6c6c1ac3d90c5efc81403177b6fd61ac322973c6242fb78`
   over the finalized `plans/prompt10_plan.md` (computed after the
   last plan edit; the file contains no digest/hash values of itself,
   so no circular hashing). [LOCAL PASS]
3. **Evidence-manifest SHA-256** —
   `f81456552f6315e269a92680049c5d7e1fe5d896359978a1460f2210b8bd6d5b`
   over canonical `plans/prompt10_evidence_manifest.json` (Fly app,
   both Core Machine IDs + per-Machine previous image, four Sprite
   IDs + previous binary SHA-256s, Neon target, migration list,
   operations/targets, rollback policy `write-ahead-changed-set-v1`,
   secret names by destination — names only). [LOCAL PASS]
4. **Final approval digest** —
   `9ace886adaf7e3ecf247c90be2a1e258a532fb5dad9199bb2671e4a99a4b967b`,
   expires `2026-12-29T09:52:06Z`. It binds items 1–3 via
   digest-covered plan entries (`source-commit`, `source-tree`,
   `execution-plan-sha256`, `evidence-manifest-sha256`,
   `evidence-manifest:<canonical JSON>`) plus existing
   targets/operations/migrations/secret-names/config fingerprint,
   expiry, and single-use signature constraints. Supersedes
   `284df20b…` and all earlier digests — do not sign those. [LOCAL PASS]
5. **Approval server presents exactly that digest** (restarted;
   startup log: `Approval plan digest: 9ace886a…`, HTTP 200).
   [LIVE READ-ONLY PASS]
6. **Snapshot verification** — fresh `git archive HEAD`: manifest
   identical to `git ls-files` (315 files, diff empty, no extras).
   Phase 2 deploys from such a snapshot directory exclusively.
   [LOCAL PASS]
7. **Tests** — `TestFencingTwoInstanceLeaseLoss` PASS from the
   committed tree (`provider_calls=1 generation=2`); full local
   gates (`task verify`, `task verify:db`, benchmark tasks) green at
   the prompt9.1 commit on identical production code (only change
   since is the test-only commit). [LOCAL PASS]
8. **Instance identities** — Core Machines `185e7ddcd4d498`,
   `d8d0155f3d1d08` (sin, started); Sprites `chase-agent`
   `6bdfc188-…`, `chase-provider-worker` `65121fe5-…`,
   `chase-notification-worker` `99362ec8-…`,
   `chase-inference-worker` `36f06f36-…`. [LIVE READ-ONLY PASS]
9. **Per-target previous identities** — Core image
   `chase-core:deployment-01MAXHE4ZDXS2XQVECBVRJ2RTP` (both Machines);
   Sprite binary SHA-256s as recorded in Revision 1 and embedded in
   the evidence manifest. [LIVE READ-ONLY PASS]
10. **Backup/checkpoint readiness** — procedure defined (plan step 0:
    verify prev binary, hash, `chase.prev`, checkpoint + record ID,
    verify backup); checkpoint create command verified available.
    Actual checkpoints/backups are created in Phase 2 step 0 — by
    design not yet created. [NOT RUN — Phase 2 step 0]
11. **Changed-set rollback semantics (exact)** — a target enters the
    potentially-changed set **before its first mutating operation**;
    durable journal `~/.chase/state/deployment-journal-p10.json`
    (agent state, rewritten atomically): previous identities,
    backup/checkpoint IDs, pre-write markers, state, restoration
    attempts/results. Sprites marked just before upload (all four
    marked before deploy starts, since the deploy task uploads first
    and cannot interleave journal writes); both Core Machines marked
    together before Core deploy. Any post-marker failure restores
    the whole potentially-changed set **including the failed target**
    (interrupted writes count); restoration verified per instance
    (Machines: image/state/health; Sprites: hash + original
    running/suspended state + health). Restoration failure stops all
    subsequent work (no OAuth/corpus) and reports the exact
    unresolved target. No rollback rehearsal is claimed — procedure
    verified by inspection only. [LOCAL PASS procedural / NOT RUN live]
12. **Neon** — schema v4, `dirty=false`; expected Phase 2 effect:
    apply `000005`→`000007` (additive; zero identity rows exist).
    Migration itself NOT RUN. [LIVE READ-ONLY PASS status / NOT RUN apply]
13. **Remaining Owner browser actions** — (a) sign digest
    `9ace886a…` at http://localhost:8099/; (b) Gmail receiver/sender
    OAuth consents if connections are not already active;
    (c) register sender redirect URIs in Google console only if a
    mismatch surfaces; (d) press the corpus send button in the UI
    when Phase 2 reaches that gate. [NOT RUN — Owner-held]
14. **No Phase 2 mutation occurred** — only read-only preflight,
    local test execution, plan/report/manifest authoring,
    approval-plan regeneration in agent state, and approval-server
    restarts. No migration, deploy, secret change, OAuth initiation,
    corpus send, or git push. [CONFIRMED]

## Revision 6 — approval expiry refresh (plans/todo.md)

Prior digest `9ace886a…` superseded by expiry. Source, execution-plan
hash (`2fc8fbdf…`), and evidence-manifest hash (`f8145655…`)
revalidated unchanged; HEAD/tree unchanged; tracked tree clean.

Current digest:
`347c78e22a4a7f51584831b89d06157fb02afb1369942df0918396428521545a`,
expires `2026-12-29T09:58:26Z`. Saved plan recomputes to exactly this
digest; approval server restarted and verified presenting it; no
prior approval exists for it (single-use preserved). Decision remains
APPROVAL READY. No Phase 2 mutation occurred.

## Revision 7 — authorization-path defect found and fixed in tooling

Proven live before any mutation: post-hoc bound entries (Revisions
5–6 mechanism) fail `VerifyPlanUnchanged` because regeneration does
not reproduce them ("deployment plan changed after approval";
Neon stayed v4, dirty=false). Fixed in deployment tooling only
(chase-core runtime untouched):

- `73d2ed4` feat(provision): deterministic digest-covered bindings
  in `buildDeploymentPlan` (git HEAD/tree, env override for archive
  snapshots, plan+manifest hash/embedding when present together,
  partial presence fails closed) + tests incl. rebuild-reproduction;
  `plans/prompt10_plan.md` and evidence manifest now tracked so
  isolated-snapshot rebuilds reproduce identical entries.
- `fbcde86` docs(provision): manifest source fields removed (bound
  via dedicated entries instead).

Current HEAD `fbcde8636d04478c429529626311d1b721cdc239`, tree
`88ed670fe7fd0fa1395abd29bbf86908ba4b88d1`. Snapshot manifest
verified identical (318 files). Execution-plan hash unchanged
`2fc8fbdf…`; manifest hash `9f8eafc4…`.

Current digest:
`14667f66a160a40487e6203619c538360076377ec23a9dc669e97b9b0c5e69d0`,
expires `2026-12-29T10:03:44Z`, generated natively with all bound
entries (saved-plan recompute verified; approval server restarted
onto it). Supersedes `347c78e2…` (unusable, proven) and all earlier
digests. No Phase 2 mutation has occurred. Awaiting Owner browser
signature on the current digest.

## Revision 8 — CSRF/origin live bug found and fixed (redeploy round)

Owner pressed corpus Send after External-client rotation and all
four Gmail connections verified connected in DB; the POST failed:
`CSRF/origin validation failed`. Root cause: `checkCSRF` derived
the allowed origin from `r.TLS`, which is nil behind Fly's
TLS-terminating proxy, so it expected `http://chase-core.fly.dev`
while the browser sends `https://` — every authenticated POST would
have failed live (local httptest never reproduced the proxy shape).
Corpus sends remain 0 (handler rejects before delivery).

Fix (commit `8496173`): allowed origin now derives from configured
OAuth redirect URLs (authoritative public origin), falling back to
Fly/X-Forwarded-Proto https detection, then prior TLS logic.
Regression tests (`TestCSRFOriginBehindTLSProxy`) reproduce the
proxy shape; `task verify` and CSRF test subsets pass. Evidence
manifest refreshed to currently deployed per-target identities
(rollback targets for this redeploy); manifest SHA-256
`24e3b80e…`. Snapshot manifest identical (318 files).

Current HEAD `84961737c896f25fa68181c71c861da020fad8b6`, tree
`39f004f507731c3790260ff8e29bab1fe57e716d`. Current digest:
`3fcb6db2e953e6a167bad6479a26f57120d317d708bf430a0b69735b4f436ae6`,
expires `2026-12-29T11:29:00Z`; approval server restarted onto it
(log verified). Supersedes `14667f66…` (its operations are consumed;
the CSRF fix was not in that snapshot). No further mutation until
Owner signs this digest; then redeploy round executes (fresh
backups/checkpoints → migrate no-op marker → secrets marker →
write-ahead marks → deploy → verify → Owner presses corpus send).
