# Video Demo Plan — Playwright capture of the live golden path for Hackmas judges

Status: PLAN ONLY. No implementation until Owner approval.
Context: Step 0 succeeded — the Owner's Start review click on round 9b
produced run `run_fafad4d662c5f5bd` (completed): correspondence →
evidence 3 verified → Meta draft → proposal ready in ~64s, then the
Owner approved and the approval was consumed (real Gmail send,
mode `option-a`). Meta acceptance is therefore recorded. The Owner
has deferred the OpenRouter swap; this plan focuses on Approve & Send
and capturing the actual judge-facing video by automation.

## Goal

Produce a faithful, single-take screen recording of the live system
at `chase-core.fly.dev`: Start review → correspondence + Box evidence
verification → evidence-backed draft → exact-payload Owner approval →
Approve & Send → Gmail receipt. The video must show the real
deployment (per writeup_3R §7: verify at the real boundary), driven
by Playwright automation, with the Owner attending live.

## Success Criteria

- One continuous take: `ready → running → needs_approval → completed`
  on the live build, ending on the Completed screen (Gmail receipt +
  thread), ~1.5–3 minutes, 1280×800, legible captions burned in.
- The take's email actually arrives in the demo client inbox (Owner
  verifies in browser); no take is submitted unseen.
- Automation is deterministic on UI state (role/text locators,
  heading-change waits) — no fixed sleeps, no coordinate clicks, no
  credential handling (Owner session via one-time headed login,
  storage state kept local-only and gitignored).
- Re-takes are bounded and honest: each completed take sends one real
  email (budget ≤3 approved takes); a `--no-approve` rehearsal mode
  proves timing/selectors without sending.

## Verified Current State

- UI (`internal/host/ui/app.js`): five states. `ready` and `blocked`
  render **Start review** (`POST /api/run-agent`, fresh request_id);
  `running` renders "Working on your case" + events and auto-refreshes
  every 1s; `needs_approval` renders explanation, correspondence,
  Box-verified evidence refs, and the exact payload card (recipient,
  subject, body, digest prefix, expiry) with **Approve & Send** /
  Reject / Escalate; `completed` renders Gmail receipt + thread and
  **no Start review button**.
- Dashboard derivation (`internal/app/service.go`): an Applied send
  action returns `completed` **before** the active-run and
  pending-approval checks, so after one successful send the invoice
  is locked to Completed forever in the UI. `RequestRun` itself has
  no completed guard (only paused/active-run), so a new run can be
  created — the UI just can't reach it.
- Live send mode is `option-a`: Approve & Send executes the durable
  Gmail flow and really sends. Step 0's send completed (approval
  `consumed`, flow ref present). Each future completed take therefore
  sends one more real email to the controlled demo client inbox.
- Timing reference (Step 0): click→approval-ready ~64s (evidence ~5s
  warm, drafting ~25–30s), send completes in seconds. Box warm-path
  latency is ~0.15s/call; provider sprites hibernate between runs
  (~1s resume).
- Tooling on this machine: Node v26 + npm/npx, Playwright browsers
  already cached (`chromium-1259`), Playwright-bundled ffmpeg
  present. No Playwright project exists in the repo yet. No
  `data-testid` attributes — locators will use roles/text from
  `app.js` as rendered.

## Key Decisions

1. **Prerequisite code fix (Commit V1): recurring-cycle derivation.**
   A run created after the Applied action supersedes `completed`:
   in `DashboardForTenant`, the Applied→completed return applies
   only when no newer run exists (`run.CreatedAt >=
   action.UpdatedAt` falls through to the normal checks). Unknown/
   failed/pending action states keep their existing precedence
   (unknown-outcome still blocks forever — never offer retry there).
   The `completed` UI branch gains the same **Start review** button
   as `ready`/`blocked`. This is a principled lifecycle fix (cases
   recur), not demo scaffolding: rejected alternative was a
   DB-reset runbook, which destroys the preserved audit trail
   (writeup_3R §8) to fake a fresh case.
2. **Deploy once, combined.** Commit V1 joins the corrected
   prompt18+19 RC for the single already-planned digest (architect
   inspection → Owner signature → deploy → verify incl. canary).
   OpenRouter stays deferred per Owner instruction (its swap gets a
   later digest). Recording on undeployed round 9b is rejected:
   prompt18 recovery (transient cycles) and the canary gate would be
   absent, and a mid-take Box flake would terminally kill the take.
3. **Capture = Playwright `recordVideo`, headed auth, headless
   takes.** Owner logs in once (Google OIDC) in a headed Chromium
   window the agent opens; `storageState` is saved under
   `demo/.auth/` (mode 0600, gitignored, never printed/committed).
   Recording runs headless with that state; a pre-flight dashboard
   fetch re-authenticates (headed) if the session expired. The
   storage-state file is credential material — treated like a
   password, deleted on request.
4. **Captions burned in during capture.** A lower-third overlay div
   (step title) is set via `page.evaluate` before each beat —
   silent-judge legible, no post-production text rendering. Target
   buttons get a temporary outline highlight before clicking.
5. **Owner attends every take.** The Approve click is the Owner's
   exact-payload approval executed under their direction; they watch
   live and can abort (Ctrl‑C). Takes budget: ≤3 completed sends,
   agreed before recording. The sent email's arrival is verified by
   the Owner in the demo inbox browser before the video is used.

## Work Plan

### Commit V1 — recurring-cycle derivation + completed-state Start review

- `internal/app/service.go`: Applied-action completed return gated
  on "no newer run" (Decision 1); all other derivation order intact.
- `internal/host/ui/app.js`: `completed` branch renders the
  Start review button (same POST + refresh as `ready`).
- Tests (host dashboard derivation suite): applied-action + newer
  active run → `running`; applied-action + newer completed run with
  pending proposal → `needs_approval` (new proposal); applied-action
  + no newer run → `completed` (existing recovery tests stay green);
  unknown-outcome action + newer run → still blocked
  `gmail_outcome_unknown` (no retry path appears).

### Deploy gate (existing sequence, no new machinery)

Architect inspects the combined RC (prompt18 + prompt19 + V1) →
fresh digest → Owner signature → secrets (none new) → deploy →
verify (health + canary PASS required) → sprite restart proof.
Recording starts only after canary PASS on the new build.

### Commit V2 — Playwright capture harness (`demo/`, no deploy needed)

- `demo/package.json`: `playwright` pinned to the version matching
  the cached Chromium revision (resolved at implementation);
  scripts: `auth`, `record`, `record --no-approve` (rehearsal).
- `demo/playwright.config.ts`: baseURL `https://chase-core.fly.dev`,
  viewport 1280×800, `recordVideo` to `demo/output/`, generous
  action/expect timeouts, `slowMo` ~250ms for judge-readable pacing.
- `demo/auth.setup.ts`: headed launch; Owner completes Google OIDC
  (browser only, zero-CLI); saves `demo/.auth/owner.json` (0600).
- `demo/record.spec.ts` (the take):
  1. Pre-flight: dashboard state is `ready` or `completed` with
     Start review present (either arms a fresh cycle post-V1).
  2. Caption "1 · Start review" → highlight → click **Start review**.
  3. Caption "2 · Correspondence & Box evidence" → wait for heading
     **Needs your approval** (≤5 min; progress list is the story;
     caption swaps on visible event text if simple).
  4. Caption "3 · Draft ready — verified evidence" → scroll
     explanation/evidence into view.
  5. Caption "4 · Exact payload — Owner approval" → scroll payload
     card; digest line visible.
  6. Unless `--no-approve`: caption "5 · Approve & Send" →
     highlight → click **Approve & Send** → wait for **Completed**
     + "Gmail receipt" (≤2 min). Hold ending 3s.
- `demo/.gitignore`-equivalent rules in root `.gitignore`:
  `demo/output/`, `demo/.auth/` (storage state + videos stay local;
  the final mp4 is handed to the Owner by path for upload).

### Post-production (agent-run, Owner-reviewed)

- Convert the take's `.webm` to submission `.mp4` (H.264/yuv420p,
  faststart) with the Playwright-bundled ffmpeg; trim only dead
  head/tail (pre-click idle); no speed ramps (Step-0 timing ≈2 min
  total is judge-appropriate as-is).
- Owner watches the mp4 end-to-end and confirms the sent email
  arrived in the demo inbox; only then is it uploaded to Hackmas.

## Validation Plan

- Commit V1: dashboard derivation tests + full PG18 suite + race on
  host/app + gitleaks before the digest.
- Harness: `--no-approve` rehearsal against live (headed-storage
  reuse, selectors, waits, video produced) without sending; then one
  attended recording take; abort/re-take rules per Decision 5.
- Highest-risk checks: (1) derivation change must not resurrect a
  completed case over an unknown-outcome action (test above);
  (2) storage state must never be committed (gitignore + pre-commit
  status check); (3) the recorded Approve click must be the exact
  payload the Owner saw (digest line in frame at click time).

## Risks / Open Questions

- Session TTL may expire between auth and take — pre-flight check +
  headed re-auth covers it; expiry mid-take surfaces as the
  signed-out screen (take aborted, no state mutated).
- Box/Meta latency variance: waits are state-based with 5-minute
  ceilings; a prompt18 recoverable cycle mid-take renders as
  progress + retry — acceptable, even illustrative, content.
- Each completed take emails the demo client inbox for real
  (`option-a`): duplicates are visible to judges only if they see
  the inbox (they don't — video ends at the receipt). Budget ≤3.
- If Playwright browser download is blocked at implementation,
  fall back to the cached Chromium via `executablePath` pinning
  before considering any other capture tool.

## Non-Goals

- No OpenRouter work (deferred by Owner), no prompt17 code, no
  durable-workflow wiring, no UI redesign.
- No manual OBS recording path (fallback only if automation proves
  impossible), no localhost/local-mode recording (would
  misrepresent the live deployment), no editing that alters events.
- No committed videos or auth state in git.
