# CHASE on Fly.io: Infrastructure Challenges, Lessons, and Forward Plan

Date: 2026-12-28 (UTC). Scope: the live prompt10 deployment and the
prompt11 remediation rounds (3–5) on Fly.io, observed from the
`chase-core` Fly app, four Sprites, and the Neon database behind them.
This document records what the infrastructure actually did, where our
mental model diverged from it, and the operating rules that follow.
Companion documents: `plans/prompt10_plan.md`, `plans/prompt11.md`,
`plans/prompt10_preflight_report.md`.

## 1. System topology as deployed

- **Fly app `chase-core`** (org `isagani-mendoza-sprites-2`): two Machines
  in `sin` (`d8d0155f3d1d08`, `185e7ddcd4d498`), both serving
  `https://chase-core.fly.dev`. The dashboard SPA, all `/api/*` and
  `/internal/agent/*` endpoints, and the execa command layer live here.
  Two replicas are retained deliberately: they are the live proof for
  River lease fencing and idempotency under concurrency.
- **Four Sprites** (same org): `chase-agent` (long-poll worker),
  `chase-provider-worker` (Box/Pinecone/Stripe/Resend via gateway URLs),
  `chase-notification-worker`, `chase-inference-worker`. Each runs one
  binary at `/home/sprite/chase` as a named service (`agent` or `http`
  on port 8080).
- **Connector gateways** inside each sprite (sidecar-injected):
  `http://sprite.internal/v1/gateway/box/<id>/2.0` and the Pinecone
  equivalent. These are capability URLs: requests carry no bearer token;
  the sidecar injects Box/Pinecone credentials. They resolve only from
  inside the sprite network namespace.
- **Sprites public URLs**: `https://chase-provider-worker-<id>.sprites.app`
  (sprite URL) and `https://http--<sprite>--default--<org>.sprites.app`
  (service endpoint URL). Core calls the sprite URL through the
  miniapp-studio `fx` HTTP connection with pinned-origin checks.
- **Neon Postgres** (`tiny-unit-50022931/chase`, schema v7): reachable
  via connection strings in Fly secrets. Sessions, command results,
  runs, and Juniper/Agent state all live here — nothing session-shaped
  lives in Fly machine memory.
- **Approval server**: a locally built `chase-approve` binary on
  `localhost:8099`, started per round by the operator agent. It caches
  the current plan digest in memory at startup.

## 2. How the Fly pieces actually behave (observed)

### Machines and images

`flyctl deploy` builds an image (`chase-core:deployment-<ULID>`) and
rolls both Machines onto it. During the rollout window the two machines
legitimately run *different* images, and the Fly HTTP proxy round-robins
between them. Any in-memory or machine-local state would flap; ours
does not (DB-backed sessions), but static assets and code-version skew
are real during the window. Post-deploy verification must assert
*both* machines report the new image (`flyctl status --json`), not just
that the site responds.

### Sprites and services

A sprite runs a writable overlay filesystem with named services.
Deploying a sprite binary is three separate steps our tooling performed:
multipart-upload the file to `/home/sprite/chase`, then
`fly sprites services register` to (re)define the service command.
**Registration does not restart an already-running process.** This
single fact caused the worst incident in this deployment (Section 3.2).
Sprite checkpoints (`fly sprites checkpoint create`) snapshot the
overlay and are the rollback primitive; restoring one replaces the
filesystem and restarts the environment.

### Secrets: two independent planes

Fly app secrets and sprite env files are different systems:

- Core: `flyctl secrets import --stage` stages values, a later deploy
  activates them on the Machines.
- Sprites: env is delivered as a file (`/home/sprite/.chase/service.env`)
  by `fly sprites exec` stdin push, sourced by the service command at
  process start.

Updating one plane does not update the other, and a sprite only reads
its env file when the process (re)starts. Secret *presence* can be
verified by name (`flyctl secrets list`, env key names from inside the
sprite, hash comparisons) without ever printing values — this worked
well and is now standard practice. The zero-credentials rule (values
move machine-to-machine, never through chat, argv, or logs) held
throughout.

### The Fly HTTP proxy terminates TLS

`r.TLS` is nil inside the app even for HTTPS requests, because Fly's
proxy terminates TLS and forwards plain HTTP with
`Fly-Forwarded-Proto` set. Any origin/CSRF logic keyed on `r.TLS`
breaks in production while passing locally. This was round 2's CSRF
failure; the fix derives the allowed origin from the configured public
origin (falling back to the forwarded proto).

### Gateways only work from inside

`sprite.internal` gateway URLs cannot be resolved or reached from a
laptop or from Fly Machines. All provider diagnosis had to happen via
`fly sprites exec` from inside the relevant sprite, or indirectly
through the provider worker's HTTP API with a minted Core token.
Relatedly, there are two CLIs: `flyctl sprites` (Fly-login auth, org
`isagani-mendoza-sprites-2`) and the standalone `sprite` CLI (separate
org tokens; this workstation's profile only knew a different org).
Using the wrong CLI produces confident "sprite not found" errors.

### Logs are opt-in at the app layer

`flyctl logs` streams machine/app output, but if the application does
not log requests, there is nothing to see: Core and the sprite services
emitted only startup lines. Every provider error in the evidence chain
was therefore invisible until we built the diagnostics into run events
(Section 3.4). Fly gives you the pipe; observability is still your job.

## 3. Challenges encountered

### 3.1 The site that "cannot be reached" and the TLS-proxy CSRF trap

Early live checks alternated between unreachable and
`CSRF/origin validation failed`. Root cause was the TLS-termination
behavior above: local development (direct TLS to the app) exercised a
code path that never occurs behind the Fly proxy. Lesson: any
request-context assumption (scheme, host, client IP) must be tested
against the proxy's forwarded headers, or better, derived from
explicit configuration (public origin) rather than request inspection.

### 3.2 Register is not restart: three rounds of silent sprite staleness

The most serious finding. Rounds 3, 4, and 5 "deployed" successfully —
binaries uploaded, services registered, health checks green — while
all four sprite processes kept running the round-2 builds started at
11:52–11:53Z. Health endpoints answered happily from the old code.
Symptoms were downstream and confusing: the round-5 worker's typed
error envelope didn't exist in practice (clients received legacy 502s),
and a second agent cycle failed `provider_auth` because the old
worker's replay handling collapsed *any* replay-authority failure into
401. Detection was accidental: a junk-candidate Box error came back in
the old format, prompting a process-start-time check
(`ps -o lstart=` vs the on-disk SHA-256).

Fixes applied: all four services restarted manually (13:56Z, fresh
processes verified, envelope probe confirmed live), and the
provisioning tool now restarts after every register (`f11999a`, with a
command-sequence test). The general rule: **a deploy is only done when
the running process is proven to be the new binary** — start time,
hash of the executing file, and a behavior probe of the changed
surface. File hashes and health checks prove neither.

### 3.3 Cold starts and the nested-timeout obstacle course

Evidence verification crosses five independently-timed hops: agent
HTTP client (45s) → Core→worker connection (15s) → worker replay
consume (10s) + gateway calls (20s client) with a 15s server write
timeout. The budgets were mutually inconsistent: inner calls could
legally outlive every outer deadline. Intermittent Pinecone/Box calls
exceeding 15s — plausibly cold connector/gateway paths on first use
after a sprite restart (the provider worker is auto-idle, not
always-on) — failed whole runs, while identical probes minutes later
completed in 2–4s. Two mitigations shipped in Phase B:

- One 35s overall evidence deadline in `SearchEvidence`, shared by the
  query, all candidates, and retries; per-attempt 18s; per-Box-call 7s
  and Pinecone 10s ctx timeouts; worker write timeout 20s; replay
  client 6s. Every hop's budget now sums inside its parent.
- Bounded retries (one retry, transient classes only) on the two
  read-only calls, each attempt minting a fresh single-use Core token.
  Deterministic mismatches are never retried; send/checkout/upload
  operations never retry.

Still open: the provider worker remains auto-idle. A post-deploy
warm-up probe (one real Pinecone query + Box verify before handing the
system back) would burn the cold start deliberately. Always-on is a
standing-cost decision deferred to the owner.

### 3.4 Invisible failures: error collapsing and rollback-discarded evidence

Two design choices conspired to make the first evidence failures
un-diagnosable. `verifyCandidateForRun` discarded the provider error
(`return false, nil` for every failure mode), and the evidence handler
ran inside a database transaction whose rollback discarded the run
events that would have explained the failure — by design, since a
failed search must leave no partial evidence references behind. The
operator-facing result was one generic banner for every cause.

Phase B separates the two concerns: verification still inserts nothing
on failure and remains fail-closed, but failures now classify into
safe stage/code enums (timeout, upstream_http_5xx, outside_root,
hash_mismatch, …) that are persisted *after* rollback on a detached,
bounded context, and logged structurally. Workers return a
`{error, code}` envelope with fixed messages instead of
`err.Error()` — raw upstream bodies (which can echo provider internals)
never leave the worker, and `ProviderHTTPError.Error()` no longer
formats bodies anywhere. The replay path was split the same way:
token rejection (401, non-retryable) versus replay-authority
unavailable (503, retryable) — previously both collapsed to 401.

### 3.5 Command-result tombstones meet rolling deploys

The `chase.agent.run.request` command used a constant logical key
(`run:<invoice_id>`). The execa framework answers repeat invocations
from `miniapp_command_results` without re-running the handler — an
idempotency feature that became a permanent trap: after the first run
failed, every Start review click returned the dead run's cached result
with HTTP 200, no new run row, and a UI that appeared to do nothing.
Diagnosis took hours because every layer above the database insisted
things had worked. The fix (Phase A) is a per-click `request_id` in the
key, an invoice aggregate lock (`KeyedBy`) so concurrent clicks still
converge on one active run, and no-store static assets so browsers
cannot pin an old bundle across deploys. The Fly-specific flavor: with
two replicas and rollouts, "the UI didn't change" can mean three
different versions of frontend/backend skew; the database (command
results, run rows) was the only trustworthy witness.

### 3.6 Two CLIs, two orgs, one wrong answer

Sprite operations have two entry points with different auth stories:
`flyctl sprites` (Fly login, works) and the `sprite` CLI (per-org
tokens; this workstation profile knew only a personal org). Early
diagnosis burned several cycles on "sprite not found" from the wrong
CLI, including a config file that had been silently re-defaulted to
the personal org. Runbooks must name the exact binary and org
(`fly sprites exec --org isagani-mendoza-sprites-2 ...`), and any
"not found" from sprite tooling should be treated as an auth-profile
symptom first, not an existence proof.

### 3.7 Approval machinery outlived its plan

The local approval server caches its plan digest in memory at startup.
A server from a previous round kept serving a consumed digest until
restarted — and a stale server similarly caused an early incident
where the owner signed a superseded plan. Digest-bound deploys are
only as fresh as the process serving them. Operating rule: prove the
serving digest equals the generated plan digest before asking for a
signature, and stop the server when the round ends (its operations
being consumed does not stop the process).

### 3.8 What worked: journals, checkpoints, digests, inside-out probes

The mechanisms that repeatedly saved the deployment:

- **Digest-bound plans.** Every live mutation required a fresh,
  unexpired, owner-signed digest binding HEAD/tree, the execution
  plan, and the evidence manifest. Post-hoc source edits demonstrably
  failed verification before any mutation (proven live once, cheaply).
- **Write-ahead journal.** Targets were marked `potentially_changed`
  with previous image/checkpoint references *before* deploy ran, so
  rollback state never depended on memory.
- **Sprite checkpoints + previous-image records** per round made every
  round reversible in principle, even when not needed in practice.
- **Inside-out reproduction.** When local replication was impossible
  (gateway URLs), we reproduced failures from inside the sprite
  (`fly sprites exec`), through the worker HTTP API with a locally
  minted one-shot token, and finally through the exact
  `ProviderClient` path Core uses — each step narrowing the fault
  domain. The stale-binary bug was found by the same habit: compare
  what runs, not what is stored.
- **Health checks as smoke, not proof.** `owner:live:verify` passing
  repeatedly coexisted with wrong code running. Treat it as a floor.

## 4. Incident timeline (2026-12-28, UTC)

| Time | Event |
|------|-------|
| 11:53 | Round-2 sprite services manually restarted; processes that would survive until 13:56 start here. |
| 12:15 | First owner run `run_ceb46372` fails `box_unverifiable`. Exact provider error unrecoverable (error discarded + rollback). |
| ~12:50 | Full replication healthy via direct gateway, worker HTTP, and exact `ProviderClient` path (~2.5s/call). Transient suspected. |
| 12:44* | Round 3 (retry button) deployed. (*Round 3 completed before the 12:50 probes; sprite binaries unchanged in substance.) |
| 13:27 | Round-4 click creates new run (dedup fix proven) but fails `pinecone_no_candidate`. |
| 13:31 | Second click, same failure. Probes between runs succeed in 2–4s. |
| 13:47 | Round 5 (Phase B) deployed; health green. |
| 13:51 | Run `run_b313bb80`: first search verifies 3 candidates; agent re-cycles; second search fails `pinecone_query/provider_auth` (now recorded thanks to Phase B persistence). |
| 13:56 | Discovery: all sprite processes still started 11:52–11:53Z. All four services restarted; envelope probe confirms new worker code live. |
| 13:57 | Provisioning fix committed (`f11999a`): restart after register. |

Open questions honestly carried forward: the precise 12:15 provider
error is unknowable; the 13:51 `provider_auth` trigger is inferred
(slow replay-consume against the old worker's collapsed 401 handling)
rather than proven. Both became diagnosable only after Phase B plus
the restart — which is itself the lesson.

## 5. Lessons and forward operating rules

1. **Prove the running version, every deploy.** Assert process start
   time is after deploy start, on-disk and executing hashes match, and
   one behavior probe of the changed surface succeeds (e.g., the new
   error envelope code). File presence + health 200 proved nothing
   across three rounds.
2. **Register + restart is one operation.** Any tooling that defines a
   service must restart it in the same step, with a test asserting the
   restart command is issued. Manual restarts were the undocumented
   difference between round 2 (worked) and rounds 3–5 (silent no-op).
3. **Engineer timeouts as one nested budget.** Write the chain down
   (outer client → connection → server write → per-call), make each
   inner budget sum inside its parent, propagate one deadline via
   context, and retry only idempotent reads with fresh credentials per
   attempt. Inconsistent per-hop defaults (45/15/15/20) guaranteed
   unexplained failures at exactly the wrong moments.
4. **Burn cold starts deliberately.** After any sprite restart, run one
   real Pinecone query + Box verify as a warm-up probe before handing
   the system to the owner. Decide explicitly whether latency-critical
   workers are always-on; "auto-idle with fingers crossed" is also a
   decision, just an implicit one.
5. **Persist diagnostics outside the transaction that rolls back.**
   Failures worth operating on must be recorded by a separate,
   bounded, detached write using safe enums — never raw provider
   bodies, URLs, or tokens. Error collapsing (`return false, nil` for
   every cause) converts debuggable incidents into multi-hour
   archaeology.
6. **Assume proxy semantics, not origin semantics.** Behind Fly's HTTP
   proxy, derive scheme/origin from configuration and forwarded
   headers. Test CSRF/redirect logic through the deployed topology,
   not just localhost.
7. **Two replicas mean two truths during rollout.** Verify both
   machines converge to the intended image; keep sessions and
   idempotency state in the database; serve static assets `no-store`
   so browsers cannot pin yesterday's bundle against today's backend.
8. **Name the CLI and org in every runbook command.** `flyctl sprites`
   vs `sprite` CLI confusion cost real time. "Not found" from either
   tool is an auth-profile symptom until proven otherwise.
9. **Secrets have planes; verify names on each plane.** App secrets
   (stage → activate on deploy) and sprite env files (push → read at
   process start) must both be checked by key name after changes.
   Values never travel through chat, argv, or logs.
10. **Long-lived helper processes cache authority.** Approval servers,
    pollers, and tunnels hold startup-time state (digests, keys,
    config). Restart them per round and prove the served values match
    the current plan before use; stop them when the round ends.
11. **Gateways are inside-only; diagnose inside.** Provider debugging
    must happen via sprite exec or the worker API. Budget for this in
    incident plans instead of discovering it mid-incident.
12. **Journals and checkpoints before mutation, always.** Write-ahead
    `potentially_changed` marks, previous-image records, and sprite
    checkpoints made every round reversible and every post-mortem
    answerable from state rather than memory. Keep this discipline
    even — especially — when deploys look routine.

## 6. Addressing the challenges ahead

Near term (already decided, partially shipped): sprite restart-after-
register in provisioning (done, `f11999a`); post-deploy warm-up probe
for the evidence chain; always-on decision for the provider worker
(owner cost call); consider a standing "running-version proof" step in
`owner:live:verify` (process start times + one envelope probe).

Medium term: structured request logging at Core and workers (safe
enums only) so `flyctl logs` becomes a primary diagnostic instead of
startup trivia; per-machine image-convergence assertion in verify;
approval-server digest echo check before signature requests; a
runbook page pinning CLI/org/exec patterns per sprite.

The meta-lesson: on Fly, *desired state* (registered services, staged
secrets, uploaded binaries, healthy endpoints) and *actual state*
(running processes, rolling machines, cached bundles, cold gateways)
diverge quietly and independently. Every serious incident this
deployment produced lived in that gap. The tooling and habits that
closed it — digest-bound plans, write-ahead journals, checkpoints,
inside-out probes, and running-version proof — are the durable assets
to carry into every future round.
