## deepseek

# Approval — no structural blockers

The plan is a correct, complete, and well-ordered remediation of all 10 new findings plus the previously-partial ones, and it incorporates the answers to all eight questions correctly. Phase ordering respects dependencies (schema first, then auth paths, then case/evidence, then safety, then docs, then live gates). The zero-CLI rule is preserved throughout; no Owner secret typing anywhere.

---

## Verified against prior answers

| Q | Answer | In plan |
|---|---|---|
| Q1 Option A/B | Plan both, live send disabled | Phase 5 + Phase 8 explicitly; `CHASE_GMAIL_SEND_MODE=disabled` default + approval refusal |
| Q2 A5 Option 2 | Remove worker private keys, keep Core + Agent keys, Fly auth path | Phase 4 explicitly — dead entries removed, Core signing + Agent component key retained, three-path Fly auth detection |
| Q3 Case binding | Trusted config-driven thread-to-case, ambiguity → one-time Owner confirmation | Phase 2 — `chase_gmail_thread_bindings` with confirmation actor/time, config-driven sender allowlist, unbound distractors excluded |
| Q4 Sync nonce | Client-supplied nonce, server fallback | Phase 2 — `gmail-sync:<nonce>`, fallback nonce when absent, same for Stripe checkout |
| Q5 B1 full fix | Implement now, live send gated | Phase 5 — full classification + reconcile + receipt fixes; live send stays gated |
| Q6 DB roles | `CHASE_MIGRATION_DATABASE_URL` + runtime `NOBYPASSRLS` + startup check | Phase 0 + Phase 6 — role separation, fail-closed startup, Owner Neon dashboard for both DSNs |
| Q7 Browser acceptance | No new deps, use existing if available, else Owner-browser | Phase 7 — checks for existing Chrome/Playwright cache, fallback to documented Owner-browser acceptance |
| Q8 Plan file | `/home/chaschel/.opencode/plan` | Final sentence of plan confirms location, no `plans/` modification |

---

## All 10 NEW findings addressed

- NEW-01 → Phase 1 (401/403 split, UI sign-in link, tests)
- NEW-02 → Phase 2 (thread-to-case bindings, case-scoped draft/dashboard, `FetchGmail` wiring)
- NEW-03 → Phase 3 (server-issued evidence IDs only, HTTP tampering + SOW tests)
- NEW-04 → Phase 2 (nonce-based sync; same for Stripe)
- NEW-05 → Phase 5 (UNKNOWN only for `OutcomeUnknown`, 4xx not-applied, missing-thread-ID ambiguous, `Reconcile` returns EffectID, unknown→applied transition)
- NEW-06 → Phase 5 (`ownerMembership` on disconnect, negative tests)
- NEW-07 → Phase 4 (JTI replay DB-backed in Core, per-process in workers with documented limitation, replay tests on all protected endpoints)
- NEW-08 → Phase 4 (three-path Fly auth detection, `task owner:fly-auth` browser-mediated fallback, preflight vocabulary + format validation, no key printed)
- NEW-09 → Phase 6 (rewrite runbook/checklist separating agent ops from Owner browser actions, remove all Owner-CLI instructions, fix preflight output, reconcile stale corpus wording, docs lint test)
- NEW-10 → Phase 0 + Phase 6 (separate migration vs runtime DSNs, startup fail-closed role check, tests, Owner Neon dashboard confirm)

Also addresses the previously PARTIAL findings: P0-02 via A6, P1-03 via A3, P1-04 via Phase 2/3 case binding + Phase 0 schema, P2-01 via A4 receipt hardening, P2-02 via A2, P2-08 via Phase 0 composite FKs + Phase 6 role separation, P3-03 via Phase 7 browser smoke + Phase 8 test verification.

---

## Two non-blocking clarifications to add

**1. P1-05 recovery test coverage is still partial — add or document explicitly.**

The prior review noted: *"test calls Sweep.Work directly, does not verify periodic scheduling/startup, restart recovery, stuck-workflow redrive, or failed-enqueue behavior."* Phase 8's verification section doesn't explicitly add these tests. The wiring exists (`host.EnqueueResumeFor`, `SweepWorker`, `SweepPeriodicJob`) but the tests are partial.

**Recommendation:** Add one line to Phase 8's `task acceptance` section: *"Also add recovery tests: periodic sweep registration visible after Core start, stuck-workflow redrive via the sweep worker (not direct call), failed enqueue surfaces an error, restart preserves pending Flow."* If these aren't added before Jan 1, explicitly record the recovery gate as `LOCAL PASS` for the wiring + `NOT VERIFIED` for the periodic/restart sub-behaviors — do not claim full recovery closure.

**2. Fly auth mechanism has a subtle assumption worth naming.**

The plan's three-path Fly auth detection (`fly` CLI context → `FLY_API_TOKEN` env → browser-mediated `task owner:fly-auth`) is correct in shape. But the third path needs a concrete mechanism: `fly auth login` opens a browser tab **on the machine where the coding agent runs**, not on the Owner's device. If the coding agent runs in a cloud/container without a display, the browser flow won't work. The correct fallback when no display exists:
- Owner generates a `FLY_API_TOKEN` in the Fly dashboard (browser, no CLI)
- Owner sets it via the coding agent's chat mechanism or platform-provided secret channel (e.g., OpenCode's secret input, or `env` in the agent's runner config)
- Coding agent reads the env var — never prints it, never logs it

**Recommendation:** Add to Phase 4: *"If `fly auth login` requires a browser the coding agent cannot open, the Owner sets `FLY_API_TOKEN` in the coding agent's environment via platform-appropriate means (agent-runner env config, chat-provided secret channel, or platform secrets dashboard). The coding agent reads only the env var name, never the value. `scripts/live-preflight.sh` reports `CONFIGURED` / `MISSING` without printing."*

---

## One observation (not a blocker, a demo risk)

**Option A implementation complexity.** Phase 5 keeps live send gated. If the Owner chooses Option A, **the plan does not yet include the temporary bounded Core-owned Gmail transport implementation** — Phase 5 fixes B1's safety (classification, receipt, reconcile) but doesn't include the "temporary Core-owned transport" that Option A requires. The current `GmailSendCapability` still constructs an unauthenticated connection.

This is correct per the plan ("Option A requires explicit bounded Core-owned Gmail transport implementation and live credential proof before send" — Phase 8 notes this). So the plan is honest — Option A remains a separate piece of implementation work that starts *after* the Owner's decision. That's the right structure. But if the Owner decides Option A **and** time is very short, the coding agent should have a clearly scoped target:

**Recommendation (optional):** Add one sentence to Phase 8: *"If Owner selects Option A, the bounded Core-owned Gmail transport implementation (vault token → `Authorization` header injection on the Gmail send Effect) becomes a Phase 5.5 work item that must complete before live send; without it, live send stays `BLOCKED` and the demo runs as Option B in substance even if A was chosen."*

This makes the coupling between Option A and implementation effort explicit so there is no surprise if Option A lands late.

---

## Verdict

**Approved. No structural blockers.** Commission the coding agent with the plan as written. The two clarifications above are one-line additions to Phase 4 and Phase 8 respectively — they improve execution clarity without changing scope or sequencing. The optional Option A sentence is a helpful safety net; it does not block execution because the plan already correctly holds live send gated regardless.

The Owner's remaining decision (Option A vs B) is correctly held as the single unresolved product decision and does not block the coding agent from starting work on Phase 0 through Phase 8.


## chatgpt



APPROVED

**No structural blockers.** The plan is approved for implementation in its proposed order. It preserves the approved architecture, the zero-Owner-CLI rule, and the *maximal engine, minimal interface* principle.&#x20;

plan6.1(1).md

plan6.1(1).md



**One required implementation refinement:** Phase 4's per-process worker JTI cache must not be treated as complete replay protection. A process restart could erase its replay history. Require durable replay protection across restarts, or an equivalent Core-controlled, operation-scoped capability and idempotency design. Also ensure legitimate multi-step agent operations are not accidentally rejected by reusing a single-use token across different operations.&#x20;

plan6.1(1).md



Proceed autonomously with these conditions:

- All Taskfile operations are executed by the coding agent, never assigned to me as terminal work.
- No credential or private-key copying by the Owner.
- Ambiguous Gmail threads remain excluded until trusted mapping or one-time Owner confirmation.
- Gmail Option A/B remains my decision; keep sending disabled until I explicitly decide.
- Do not modify governing plans or perform live external actions without authorization.
- Optimize the interface for judges and actual freelancers, not developers or infrastructure operators.

**Approved. Implement the solution, not another planning cycle.**