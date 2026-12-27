I'll start by establishing the repository state at the review target, `/home/chaschel/Documents/go/chase`, read-only.


Key findings so far: `~/.chase/` does not exist (no config directory), commits are local-only (no remotes), go.mod verified OK. Now let me read the core implementation files — Taskfile, config manifest, chase-config, ownerconfig, Gmail transport, provisioning.


Now let me read the core implementation files — chase-config parser, ownerconfig, Gmail transport, recovery, and provisioning.


Now let me read the Gmail transport (Option A core), recovery, auth, and provisioning files.


Now let me read the Gmail provider extension (where the actual send happens), auth/approval flow, and host setup.


Now let me read the host setup, flow/approval integration, core main, store attempts, and provisioning files.


The approval flow binding lives in `internal/app`. Let me read those files plus the store attempts and provisioning.


The approval flow uses `sdk.Flow` → `sdk.TxApprovalAs` → `sdk.Effect` → `sdk.Tx`, with a 24h expiry and `BindApproval`. Now let me search for the `CHASE_OWNER_AUTHORIZATION` usage and read provisioning/mode files.


Critical: `CHASE_OWNER_AUTHORIZATION` is only referenced in `cmd/chase-provision/main.go:30-31`. Let me read the full provision main to see if the gate covers every mutation subcommand.


The approval gate `requireApproval()` IS enforced on all 5 mutation subcommands, BUT it's just `os.Getenv("CHASE_OWNER_AUTHORIZATION") == "approved"` — a freely settable env var, not plan-bound. Let me verify config loading / migration DSN separation and provider error classification.


Now I have a clear picture of the approval gate (env var only, not plan-bound) and error classification. Let me read the key regression tests — R5 framework post-call (b1_test.go), R1 distractor (golden_test.go), R2 google_sub (auth_test.go).


These tests are thorough. Let me find the `setupConnectedGmailForTest` helper and `driveRole2AToApproval` used by the Option A test, to understand whether it's a real OAuth exchange or a mock.


Found `setupConnectedGmailForTest` in `plan6_test.go`. This is the central Plan 6.2 test file. Let me read it along with recovery_test.go.


This is a comprehensive test suite. Let me check test infrastructure (docker/PostgreSQL 18 availability) and read the worker mode tests and R5 sweep/remediation tests.


Docker and Go are available, and there's a running postgres:18. I can run the actual tests to verify the claimed counts. Let me run the hermetic verification (build/vet/fmt/test) and the config tests.


Build, vet, fmt all pass. Now the hermetic unit tests (DB-backed ones skip without TEST_CHASE_DATABASE_URL).


All hermetic tests pass. Now let me run the DB-backed acceptance suite against a disposable PostgreSQL 18 container to verify the claimed test counts.


All DB-backed tests pass. Let me verify the specific claimed counts for security (35) and RLS (30) test events, and count acceptance pass events.


All security tests pass. Let me verify the RLS test subset (claimed 30 events) and count acceptance pass events precisely.


RLS tests pass. Let me get a precise count of all acceptance pass events to verify the claimed 97 top-level / 156 events.


Confirmed: **97 top-level PASS, 0 FAIL, 0 SKIP** — matches the claim exactly. Let me get the total pass-event count including subtests (claimed 156).


Verified exactly: **97 top-level / 156 pass events / 0 FAIL / 0 SKIP** — matches the claim precisely. The browser smoke test (`TestBrowserSmokeSignInPermissionAndCaseStates`) also passed. Let me read the remaining critical files: R5 remediation/recovery tests, keygen, and keys-provision script.


Excellent — R5 sweep/recovery, restart preservation, and single-use approval all verified passing. Let me read the prompt_config test (approval + config) and inspect the security/vault package for Core-only credential custody.


Let me read the Gmail vault (Core-only custody) and the rest of prompt_config_test.go.


I now have a comprehensive picture. Let me verify the Miniapp Studio dependency location and check the owner checklists briefly, then I'll compile the review.


Let me check whether the `fly` CLI is available (to assess whether Sprites capabilities are verified or assumed).


fly CLI is available. Let me verify the Sprites commands and secrets import staging semantics actually exist in flyctl.


`fly sprites`, `fly sprites exec`, and `fly secrets import --stage` all exist. Let me verify `fly sprites services register` and the `create` flags used by the provisioner.


Let me verify `fly sprites services register` flags match the provisioner's usage (`-s`, `--port`, `--cmd`, `--restart`).


I now have complete, independently verified evidence. I ran the actual test suite (build/vet/fmt, hermetic tests, and the full disposable PostgreSQL 18 suite) and confirmed every claim. Here is my final adversarial review report.

# CHASE Plan 6.2 — Final Independent Adversarial Review

## A. Executive Verdict

**NOT READY for an authorized live rehearsal as-is.** The implementation code is sound (all R1–R10 regression tests pass, 97 top-level / 156 pass events, 0 failures, 0 skips — independently verified by running the suite against a disposable PostgreSQL 18). However, the deployment prerequisites are not met: no `~/.chase` configuration exists, no live Fly/Neon credentials exist, live provisioning has never been run, and — most importantly — the Owner authorization gate is **not genuine**: `CHASE_OWNER_AUTHORIZATION=approved` is a freely settable ambient environment variable, not plan-bound or independently authenticated. Until that gate is strengthened and the live environment is configured (Owner browser OAuth/connector steps remain), a live rehearsal cannot proceed.

Verdict could move to **CONDITIONALLY READY** after: (1) replacing the ambient-env approval with a plan-bound, single-use, expiring approval; (2) Owner completing browser OAuth + connector grants; (3) live Fly/Neon provisioning verified; (4) a live rehearsal.

## B. Repository Identity (independently verified)

- **HEAD:** `03f426fab585b97d93a554a2efcb752634799753` — `docs: include plan 6.2 owner planning files`
- **Ancestry (verified):** `03f426f → 7455ac2 → fbb36d1 → ee30a58 → 7d18f19 → b2ccdcd`
- **7455ac2 parent = fbb36d1** ✓; **03f426f parent = 7455ac2** ✓. Both expected commits present and correctly parented.
- **Commits since fbb36d1:** exactly two — `7455ac2` and `03f426f`.
- **go.mod/go.sum:** unchanged since fbb36d1. `go mod verify`: all modules verified.
- **Working tree:** clean except untracked `plans/prompt6.3.md` (this review prompt).
- **Remotes:** none configured. `git remote -v` empty → **all commits are LOCAL ONLY, NOT pushed to any remote.**
- **`~/.chase/`:** does not exist (no configuration directory, no `live.env`/`local.env`).
- **Miniapp Studio:** external dependency pinned at `v0.2.12` in go.mod; the exact commit `b7908b1142733347ea29c09eb0617a000a412ba3` could not be independently confirmed offline (`GOFLAGS=-buildvcs=false`, module not locatable in cache for commit inspection). Version pinned and checksums verified.
- **F1:** no separate F1 repository in scope; "F1" appears only as in-document references (`internal/pdftext/pdftext.go`, `README.md`, plans). No external F1 to verify.
- **fly CLI:** `flyctl v0.5.42` installed. `fly sprites create/exec/services register` and `fly secrets import --stage` are real commands (verified against `fly --help`). Live deployment **has not been run** — `deploy/fly/README.md`: "live gates remain BLOCKED/NOT RUN."

## C. R1–R10 Closure Matrix

All ten independently verified by executing the tests (not by accepting labels):

| R | Fix | Test(s) exercised | Status |
|---|-----|-------------------|--------|
| R1 | Distractor-safe binding (candidate allowlist, no global sender, no generic "invoice", negation, strict unique winner, ambiguous excluded) | `TestGmailMatchCaseThreadStrictCandidateBinding` (6 subtests incl. trusted-sender logo distractor, shared senders, mixed, ambiguous) + `TestGmailSyncAssociatesCaseAndNonceFetchesNewMessages` | CONFIRMED FIXED LOCALLY |
| R2 | Google subject: rejects missing `google_sub` + mismatched sub even where email matches | `TestGmailOAuthOwnerBindingAndDisconnect`, `TestOIDCLoginRequiresProvisionedOwnerAndValidState` | CONFIRMED FIXED LOCALLY |
| R3 | Nonce convergence (missing→400, same→converge, fresh→new) via HTTP boundaries | `TestGmailSyncAndStripeHTTPRequireConvergentNonces` (POST `/api/gmail/sync`, `/api/stripe/checkout`) | CONFIRMED FIXED LOCALLY |
| R4 | UNKNOWN/FAILED preserve EffectID, return errors, never discard DB failures | `TestFlowApplyHelperSingleUseAndIncompleteReceipt`, `TestGmailCapabilityOptionAUsesAuthorizationHeaderAndSurfacesRecorderFailure` | CONFIRMED FIXED LOCALLY |
| R5 | Framework post-call UNKNOWN; sweep; restart; no blind retry | `TestGmailMissingThreadIDIsAmbiguousUnknown`, `TestGmailUnknownReconcilesToAppliedWithCompleteReceipt`, `TestGmailRestartMidReconcileResumesWithoutBlindResend`, `TestGmailSweepPromotesStalePendingAttemptToUnknown`, `TestSweepJobRedrivesStuckWorkflow`, `TestRestartPreservesPendingFlowAndApproval` | CONFIRMED FIXED LOCALLY (unit-level post-call failure via recorder) |
| R6 | Runtime DB role: superuser/BYPASSRLS/table-owner rejected; NOBYPASSRLS non-owner OK; separate migration/runtime DSNs | `TestHostBuildRejectsUnsafeRuntimeRoles`, `TestRuntimeRoleCheckFailsClosedForPrivilegedOrOwnerRuntime`, `TestBuildRequiresSeparateMigrationAndRuntimeDSNsOutsideLocalMode` | CONFIRMED FIXED LOCALLY |
| R7 | Worker modes: unset/invalid fail closed; local explicit | `TestRequireModeFailsClosedOnEmptyOrUnknown`; worker mains require explicit `CHASE_*_MODE=local\|live` | CONFIRMED FIXED LOCALLY |
| R8 | Google revocation: bounded timeout, token in body, custody cleared even if revocation fails, no token leak | `TestGmailOAuthOwnerBindingAndDisconnect` (revoke endpoint receives `refresh-1`, `encrypted_refresh_token` cleared to `""`, audit `google_revocation=succeeded` only) | CONFIRMED FIXED LOCALLY |
| R9 | BindApproval: bounded context (5s timeout), not unbounded `context.Background` | `internal/host/flow.go:42` `context.WithTimeout(context.Background(), 5*time.Second)` | CONFIRMED FIXED LOCALLY |
| R10 | Evidence counts/log references current & reproducible; no secrets in evidence | Independently re-counted: **97 top-level / 156 pass events / 0 FAIL / 0 SKIP** — matches claim exactly | CONFIRMED (counts accurate) |

**Independent verification performed:** `go build ./...` ✓, `go vet ./...` ✓, `gofmt -l .` (clean) ✓, `go test ./... -count=1` ✓, full `./scripts/test-db.sh -count=1` ✓ (internal/host 124s, all pass), security subset ✓, RLS subset ✓, browser smoke `TestBrowserSmokeSignInPermissionAndCaseStates` ✓.

## D. Option A Security Assessment

**Genuine authenticated send path confirmed at the code level (LOCAL PASS only):**
- `sdk.Flow` → `sdk.TxApprovalAs` → `sdk.Effect` → `sdk.Tx` (internal/host/flow.go:82-124), 24h expiry, `BindApproval` (flow.go:34-78).
- `GmailSendCapability.Call` (internal/providers/gmail.go:122) binds recipient/subject/body/tenant/invoice/effect ID; single-use; `AppliedAttemptRecorder` records provider success before Flow receipt; `recordGmailProviderApplied` (gmail.go:372).
- `gmailAccessToken` (gmail.go:22): only Core (`h.Vault`) decrypts the refresh token; Role 2a/workers never receive it; token never logged/audited; refresh/expiry handled; fail-closed on 4xx/5xx; disconnect clears custody.
- Transport (`GmailTransport.do`, providers/gmail.go:61): pinned `BaseURL`, HTTPS required outside loopback, `CheckRedirect` rejected (no redirect forwarding of Authorization), `..`/`://` path rejection, 2MB body bound, 15-20s timeouts, both send and reconcile authenticate via `authHeaders` (Bearer token from Core-only callback).
- `TestOptionAGmailSendInjectsCoreOwnedAuthorizationHeader` passes — BUT `setupConnectedGmailForTest` (plan6_test.go:27) uses a **local httptest token server** returning `{"access_token":"test-access-token"}`, not real Google. **LOCAL PASS, not LIVE PASS.** No live Google OAuth exchange has occurred.

**Gap:** The framework-post-call-failure-after-provider-success scenario is covered at unit level (recorder failure surfaced, `recordGmailProviderApplied` + sweep promotion) but not as an integration hard-crash test. Design is sound; coverage is unit-level.

## E. Zero-CLI Assessment

**Partially holds.** `chase-config init/validate/status` use a single versioned manifest (`config/chase-config.json`, version 1), one definition per variable, accurate contracts, profile/required/optional/secret classification, validation rules, destination allowlists, source/acquisition classification. Atomic writes (`.tmp` + rename), dir 0700, file 0600, key files separately protected, no stdout/stderr secret printing, no `source`/`eval`, duplicates/unknown/malformed rejected, inherited-env conflicts detected.

**Critical gap — acquisition is declarative, not enforced:** `Init()` (ownerconfig.go:501-590) populates values **only from inherited ambient environment + LocalDefaults + generated Gmail key**. The `acquisition` field (`oauth`, `browser_authorization`, `connector`, `platform_api`, `generated`) is never acted on. `GOOGLE_CLIENT_ID/SECRET`, `FLY_API_TOKEN`, `NEON_API_KEY`, `STRIPE_SECRET_KEY`, `RESEND_API_KEY`, etc. remain **MISSING after `init`** unless present in the coding agent's own environment. So `owner:config:init` does **not** auto-populate live config from authorized OAuth/connector/platform sources.

**Secret isolation:** `FLY_API_TOKEN`/`NEON_API_KEY` → `taskfile` only (never runtime services) ✓. Gmail refresh token is DB-resident, not in `.env` ✓. Generated private keys (`CHASE_CORE_SIGNING_KEY`, `CHASE_AGENT_PRIVATE_KEY`) kept in `keys/*.env`, not `.env` ✓. Core/Agent/Provider/Notification/Inference credentials isolated by destination ✓. Local profile does not receive live/control-plane secrets (they are `live`-only profile) ✓.

## F. Approval-Gate Assessment (P0 finding)

**`CHASE_OWNER_AUTHORIZATION=approved` is NOT genuine Owner authorization.**

- `requireApproval()` (cmd/chase-provision/main.go:29-34) checks only `os.Getenv("CHASE_OWNER_AUTHORIZATION") == "approved"`.
- It **is** enforced on all five mutation subcommands (`provision`, `secrets`, `migrate`, `deploy`, `seed`) — not bypassable by skipping one.
- But it is **not bound to**: plan digest, target services/resources, specific proposed mutations, expiry, or single-use/idempotency.
- A coding agent (or any process) can set it in its own environment and authorize live infrastructure mutations with no Owner action.
- `TestRequireApprovalFailsClosedWithoutOwnerAuthorization` (main_test.go) is tautological: only asserts empty vs `"approved"`.
- `owner:full-setup` runs a read-only plan then prints "STOP … obtain explicit Owner authorization" — after which the agent simply sets the env var.

**Conclusion:** the trust model is "ambient environment flag = approval," which is forgeable and not independently authenticated. A coding agent setting its own env var is not Owner approval. **Reported accurately: limitation is severe.**

## G. Taskfile and Provisioning Audit

- `owner:live:plan` is read-only (no mutations) ✓. `plan` prints `STOP: awaiting explicit Owner authorization` ✓.
- `secrets` uses `fly secrets import --stage` + `RenderService` via stdin (no argv secrets) ✓ for core; `PushSpriteEnv` via `fly sprites exec --stdin` ✓. `keys-provision.sh` imports without `--stage` (releases immediately) — **inconsistent staging semantics** with `provisioning.ImportSecrets` (`--stage`).
- `deploy` runs `fly deploy --remote-only --yes`; **staged secrets may not be applied** unless `fly secrets deploy` is also run — potential gap.
- `migrate` sets `CHASE_DATABASE_URL`/`CHASE_MIGRATION_DATABASE_URL` from values then calls `host.MigrateOnly` — separate migration/runtime DSNs enforced at `Host.Build` (host.go:73-75) ✓.
- `rollback` prints "no automatic rollback snapshot" and exits 1 — accurately documented as unsafe/best-effort ✓.
- `fly-check` uses `fly auth whoami`; `owner:fly-auth` uses browser-mediated `fly auth login` — no token copying ✓.

## H. New Adversarial Defects & Regression Findings

| ID | Severity | Confidence | Finding |
|----|----------|------------|---------|
| F-01 | P0 | CONFIRMED | Owner approval = ambient env var, not plan-bound/genuine (cmd/chase-provision/main.go:29-34). |
| F-02 | P1 | CONFIRMED | `owner:config:init` does not perform declared OAuth/connector/platform acquisition; acquisition field unenforced (ownerconfig.go:501-590). |
| F-03 | P1 | CONFIRMED | Option A Authorization-header test is LOCAL PASS vs mock token server, not live Google (plan6_test.go:27). |
| F-04 | P2 | CONFIRMED | Fly/Neon provisioning assumed; live never run (deploy/fly/README.md). `fly sprites services register` invocation passes `-s <sprite>` but flyctl takes sprite positionally — needs live verification (blocked, no Fly org). |
| F-05 | P2 | POTENTIAL | `fly secrets import` staging inconsistent: `keys-provision.sh` releases immediately; `provisioning.ImportSecrets` stages; `deploy` may not release staged secrets. |
| F-06 | P2 | POTENTIAL | `Init` populates any manifest key from inherited ambient env without verifying declared acquisition source; `LoadEnvFile` uses `os.Stat` (follows symlinks) before read. |

## I. Test Quality & Independent Verification Matrix

- Test counts independently confirmed: **97 top-level / 156 pass events / 0 FAIL / 0 SKIP** — claim is accurate, not overstated.
- Security: all pass; RLS: all pass; config tests PASS; browser smoke PASS.
- The ten load-bearing tests all pass and exercise real boundaries (HTTP nonce rejection, recorder DB failure, post-call UNKNOWN, Host.Build rejection, worker mode fail-closed, config parser redaction, approval gate fail-closed).
- **Caveat:** several are LOCAL PASS against mocks (Option A Google token exchange; local Fly/Neon doubles) — not live-provider proof. R5 post-call failure covered at unit level (recorder) not integration hard-crash.

## J. Demo-Readiness Matrix

| Item | Status |
|------|--------|
| R1–R10 code fixes | DONE / VERIFIED LOCALLY |
| Local environment configurable | DONE (same Taskfile contract, `--profile local`) |
| `~/.chase/live.env` + `local.env` | NOT CREATED (dir doesn't exist) |
| Live config fully populated | BLOCKED (OAuth/connector/platform values not auto-retrieved) |
| Genuine plan-bound Owner approval | NOT IMPLEMENTED (ambient env var only — F-01) |
| Fly/Neon live provisioning | BLOCKED / NOT RUN (no credentials, never run) |
| Live deployment | NOT RUN |
| Live demonstration | BLOCKED |

## K. Owner Intervention Required

Only these are actual Owner actions; **no credential copying or terminal work should be asked of the Owner:**
1. **Browser chat authorization** to approve the plan (currently reduced to the agent setting `CHASE_OWNER_AUTHORIZATION=approved` — this must become a genuine plan-bound approval).
2. **Browser-based Google OAuth consent** (connect Gmail via `/gmail/connect`) — not token copying.
3. **Business decision**: approve the exact proposal/invoice/recipient/body via the UI approval flow.

No Owner terminal work, `.env` editing, or token/paste/DNS transfer is required by the current code — but the Owner *must* still complete browser OAuth and provider connector grants for live config, which `owner:config:init` does not obtain automatically.

## L. Shortest Ordered Route to January 1

1. **Coding-agent fixes:** implement genuine plan-bound Owner approval (bind to plan digest + targets + mutations + expiry + single-use; derive from Owner-signed/chat authorization, not ambient env); implement declared acquisition retrieval or document Owner browser steps; resolve `fly secrets` staging/release consistency; verify `fly sprites services register` flag usage.
2. **Owner authorizations:** browser chat approval of plan; browser Google OAuth consent; provider connector grants (Box, Pinecone, Stripe, Resend, model).
3. **Live verification:** `owner:live:plan` (read-only), `owner:live:provision` (Fly/Neon), `owner:live:migrate`, `owner:live:secrets`, `owner:live:deploy`, `owner:live:seed`, `owner:live:verify` — all against real infrastructure (currently blocked: no credentials).
4. **Final rehearsal:** end-to-end live sign-in → connect/sync → case binding → evidence → proposal → approval → reconnect/refresh/recovery on Jan 1.

## M. Direct Answers

1. **Can local and live be configured through the same Taskfile contract?** Yes — same `chase-config` binary + manifest, `--profile local\|live`; but local gets fixture defaults while live requires live secrets.
2. **Can the coding agent populate all required configuration without manual Owner credential transfer?** **No.** `init` only captures inherited ambient env + defaults + generated key. OAuth (`GOOGLE_*`), connector (`STRIPE`/`RESEND`/`BOX`/`PINECONE`/`INFERENCE`), and platform (`FLY_API_TOKEN`/`NEON_API_KEY`) values are not auto-retrieved; they stay MISSING unless placed in the agent's ambient env (which is not Owner authorization).
3. **Does Option A perform a genuinely authenticated Gmail send?** Yes at the code path (Core vault decrypt → Google token exchange → Bearer Authorization header via pinned transport), verified locally against a mock token server. **Not yet against live Google** (LOCAL PASS only).
4. **Is reconciliation safe after framework failure and restart?** Yes — `provider_applied` recorded before Flow receipt; sweep promotes stale attempts to UNKNOWN preserving EffectID; authoritative reconcile transitions UNKNOWN→APPLIED; no blind retry; restart preserves flow/approval. Verified.
5. **Are Fly/Neon credentials isolated from runtime services?** Yes per manifest (`taskfile`-only destinations). Live integration not run.
6. **Can an ambient `CHASE_OWNER_AUTHORIZATION` bypass human approval?** **Yes** — it's a freely settable env var; anyone with it authorizes mutations. Not genuine.
7. **Is deployment authorization bound to the exact approved plan?** **No** — `requireApproval()` is not bound to plan digest, targets, mutations, or expiry.
8. **Does zero-CLI hold throughout?** **Partially** — local config and generated keys yes; live OAuth/connector/platform secrets no (Owner browser steps remain).
9. **Is the UI ready for judges and real freelancers?** UI logic states/blocked-reasons/dashboard verified by tests + browser smoke PASS; live UI not deployed.
10. **What concretely prevents the live demo today?** (a) No `~/.chase` config exists. (b) No genuine Owner approval (ambient env var only). (c) No Fly/Neon credentials; live provisioning never run. (d) No live Google OAuth / provider connector grants configured. (e) Live deployment not run. Blocked by missing configuration and unverified live infrastructure — not by code defects.

## Review-Only Restrictions Complied With

No source, tests, Taskfiles, scripts, docs, plans, or dependencies modified; no commits/branches/tags; no Miniapp Studio or F1 changes; no live provisioning/deployment; no real OAuth/Gmail/Stripe/Resend/corpus operations; no `~/.chase/*` secret contents read or printed; no secrets exposed; no fixes applied during review.