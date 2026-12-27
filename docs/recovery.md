# Flow and reconciliation recovery evidence

This note records the local PostgreSQL 18 recovery tests for the durable
approval/send Flow. All tests are coding-agent operations run through
`task test:db` / `task acceptance`; no live recovery is claimed.

| Behavior | Test | Evidence scope |
|---|---|---|
| Periodic sweep registered after Core start | `TestSweepPeriodicJobRegisteredAfterCoreStart` | River rejects a duplicate `flow-sweep` periodic ID on the started ops client, proving the periodic job is registered during `StartRiver` |
| Due wait expiry enqueues a fenced resume | `TestSweepWorkerWiredAndEnqueuesDueFlowWakeup` | Existing parked Flow + due wait expiry causes a `durable-resume` job |
| Stuck-workflow redrive through the real River sweep job | `TestSweepJobRedrivesStuckWorkflowThroughRiverWorker` | A crashed/running workflow older than the stuck threshold is swept by an ops-queue `SweepArgs` job and resumed by the fenced River worker |
| Failed resume enqueue surfaces an error | `TestEnqueueResumeFailureSurfacesError` | `EnqueueResumeFor` with a closed River pool returns an error rather than silently succeeding |
| Restart preserves pending Flow | `TestRestartPreservesPendingFlowAndApproval` | After closing and rebuilding Core against the same database, the parked workflow and approval binding remain, and exact-payload approval completes the Flow |
| UNKNOWN send persists and blocks automatic retry | `TestGmailUnknownOutcomePersistsAndBlocksUI`, `TestGmailMissingThreadIDIsAmbiguousUnknown` | Malformed/missing-thread Gmail response records `unknown`, blocks UI, and does not issue a second send |
| Reconcile transitions `unknown → applied` with complete receipt | `TestGmailUnknownReconcilesToAppliedWithCompleteReceipt` | Authoritative reconcile response carries `effect_id` and thread ID; receipt stores the reconciled result and audit |
| Restart mid-reconcile resumes without blind resend | `TestGmailRestartMidReconcileResumesWithoutBlindResend` | Process restart while action is `unknown`; the resumed Flow reconciles to `applied` with exactly one provider send |
| Definite 4xx is not applied | `TestGmail4xxIsNotAppliedFailsWithoutUnknownOrAutomaticRetry` | 4xx records `failed` (not `unknown`), preserves EffectID, blocks UI with a truthful message, and never resends automatically |
| Framework post-call pending attempt guard | `TestGmailSweepPromotesStalePendingAttemptToUnknown` | Existing ops River client runs the Core Gmail-attempt sweep on its dedicated `gmail-attempt-sweep` queue (so the main River client cannot consume it as an unhandled job kind); a provider-applied attempt whose Flow receipt never completed is promoted to UNKNOWN with EffectID/audit and blocks blind resend |

Limitations: these are local deterministic tests with local provider doubles;
live Fly/Neon restart and worker topology remain `BLOCKED/NOT RUN` until
Owner-authorized deployment and secure live configuration. Option A is the
selected implementation target; live Gmail send remains disabled
(`CHASE_GMAIL_SEND_MODE=disabled`) until local Option A gates, live
Google/Gmail OAuth verification, deployment authorization, and exact-payload
UI approval pass. The real-Core local Playwright flow additionally verifies
refresh/recovery and persisted completion with mocked provider doubles.
