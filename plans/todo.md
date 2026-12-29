NOT APPROVED FOR SIGNATURE YET — TWO NARROW BLOCKERS

The important progress: **the digest itself is correct.** I independently reconstructed the canonical Go plan serialization from your supplied `live-plan.json` and obtained exactly:

`6779f5fc6c702fcd104fd7a489e2b275a8bb162772ad0d2a863d26afabe646ee`

### **What passed**

| Verification                | Result                                        |
| --------------------------- | --------------------------------------------- |
| Plan SHA-256                | `e3d25852…` — PASS                            |
| Evidence manifest SHA-256   | `edde41ca…` — PASS                            |
| Config fingerprint          | `1b0542ae…` — PASS                            |
| Canonical deployment digest | Exact match — PASS                            |
| Source commit               | `9b558f2d…` — verified                        |
| Expiry                      | Exactly 24 hours — PASS                       |
| Signed operations           | migrate, secrets, deploy only — PASS          |
| Sender identity             | Both values match and are digest-bound — PASS |

The GitHub source confirms the new preflight and archive-build implementation. The Neon approach also matches its documented API: project-level `history_retention_seconds`, and same-branch PITR using a timestamp or LSN with `preserve_under_name`.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://neon.com\&sz=32)

Neon Docs+1



### **Two corrections required**

**1. Journal completion failures must stop execution.**

In `preflight.go`, `journalDone()` currently logs a warning but does not return an error. Callers continue regardless.

For example, if the migration succeeds but its completion record cannot be persisted, the code can still write `migrations-ready`, allowing secrets staging to proceed.

Required behavior: propagate the journal completion error and stop before any subsequent mutation or readiness marker. Report that the previous mutation occurred but its completion was not durably recorded. Do not blindly retry it.

[Implementation](https://github.com/PithomLabs/chase/blob/9b558f2d70035e89c420fc8c1c0bd47cab30b04f/cmd/chase-provision/preflight.go?utm_source=chatgpt.com)

**2. Preflight must validate the actual Neon target identity.**

The code fetches the configured Neon branch ID and records the returned branch name, but does not check that the returned name equals the digest-bound `NEON_BRANCH_NAME`.

It also accepts Core machine inventory entries without verifying that every machine has both a nonempty ID and image reference.

Require exact branch ID/name correspondence and complete machine identities before writing `preflight-ready.json`. Otherwise an incorrectly configured branch or incomplete rollback inventory could pass preflight.

[Preflight implementation](https://github.com/PithomLabs/chase/blob/9b558f2d70035e89c420fc8c1c0bd47cab30b04f/cmd/chase-provision/main.go?utm_source=chatgpt.com) · [Fly inventory](https://github.com/PithomLabs/chase/blob/9b558f2d70035e89c420fc8c1c0bd47cab30b04f/internal/provisioning/provisioning.go?utm_source=chatgpt.com)

One smaller journal accuracy issue: migration intent currently records `migrations_in_plan`, not the actual previously applied migration set promised by the plan. Please record the actual prior state or clearly identify Neon PITR as the authoritative recovery anchor instead.

### **Recommendation**

These are focused corrections, not a reason to redesign CHASE or expand the MVP.

Please fix them in the current implementation, run the focused tests and relevant verification, push, and regenerate the digest. Then bring back the complete `live-plan.json`.

**Do not sign&#x20;**`6779f5fc…`**&#x20;yet.** The previous `e88fbeb6…` remains superseded and unsigned.

The destination remains unchanged: deploy, verify, personally test Approve & Send, accept the result, and only then record the automated video demo.