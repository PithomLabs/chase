Approved — no architectural structural blockers

The plan is coherent and preserves the approved architecture: Miniapp Studio API v3, `Flow` + `TxApproval`, Role 2a proposal-only / Role 2b authority, Neon PG18 with tenant isolation, constrained workers, the provider-backed golden scenario and the minimal four-state UI.&#x20;

plan4_prompt3.md

plan4_prompt3.md

plan4_prompt3.md



**Two mandatory kickoff corrections—not architectural blockers:**

1\. **Move the live Role 2a dispatch proof into Phase 0.** The current Phase 0 proves Core-to-provider/worker connectivity, but the Personal Agent long-poll implementation is deferred to Phase 4. Require provisioning of all four Sprites and the Core Machine, then prove actual Core-to-Agent dispatch, authentication, readiness and recovery before starting domain implementation.&#x20;

plan4_prompt3.md

plan4_prompt3.md



2\. **Make December 28, 2026, end of day Manila time, the explicit Gmail decision deadline.** Require the Owner's decision between the previously approved temporary Core-owned Gmail transport exception and the reduced no-send demonstration if the API v3 proof fails. Apply the proof to both Gmail retrieval and approved sending.&#x20;

plan4_prompt3.md



These should be carried into the commissioning instructions. They do not justify another architecture review or changes to Miniapp Studio.

**Verdict: Approved for implementation.** Preserve the January 1 deadline and proceed autonomously, escalating only genuine blockers or decisions reserved for the Owner.


## deepseek

## Approval — no structural blockers

The plan is structurally sound and incorporates all five pins and four clarifications from the prior review, plus the critical-path amendment (long-poll dispatch, Dec 28 Gmail proof decision, mandatory infrastructure-before-business order, taskfile diagnostic carve-out, blind corpus post-Jan 1).

**Verified against prior locks:**

- **Role separation** — Role 2a = Personal Agent Sprite (proposes only, no DB, no provider credentials, no authority); Role 2b = Core Machine (authority/state/execution); Provider/Notification/Inference Workers = trusted infrastructure, not application roles. Matches D9/D10.
- **Approval mechanism** — `sdk.Flow` + `sdk.TxApprovalAs` (not Class A `NewGoverned`, not a hand-built flag). Matches the v0.2.12 contract.
- **Dispatch** — Role 2a-initiated long-poll, ~30s bound, immediate reconnect, exponential backoff ~5s cap, always-on Sprite for the demo. Corrected for Fly's one-way private-network directionality.
- **Gmail OAuth** — Core-owned, AES-256-GCM with deployment-held key, key-version for rotation, never in Role 2a or logs. Phase 0 proof or Owner-decision escalation (options A/B from the amendment). Honest.
- **Corpus** — golden + 4 adversarial cases (unverified payment claim, missing evidence, changed payload after approval, cross-tenant), blind post-Jan 1.
- **Dashboard** — one Core-served screen, four states (Ready/Running/Needs approval/Completed-Blocked), six specific Blocked reasons, exact-payload warning, short canonical digest, Approve & Send / Escalate. No separate frontend, no direct provider calls from browser.
- **Known v0.2.12 gaps** — `sdk.Run` lacks `Identity()`, `sdk.ReadCapability` has no fx credential minting / no `Spec.Uses` enforcement, no complete host template, Gmail read needs proof, browser approval via `sdk.Deliver` not GET. All acknowledged with honest escalation paths.
- **Host composition gotcha caught** — `NewGovernedHost` arms broker budgets, so seeding `studio.broker_budgets` via `broker.SetBudget` is named. This is the kind of detail that would otherwise cost a day.
- **Taskfile-first** — governing repeatable/evidence-generating operations, read-only inspection and Git operations exempt per the carve-out.
- **Synthetic data framing** — external/demo materials only; not injected into agent context.
- **Evidence honesty** — LOCAL PASS / LIVE PASS / BLOCKED / NOT RUN, no fakes as live success.
- **Phase order** — Phase 0 (bootstrap + integration proofs) → Phase 1 (domain) → Phase 2 (Core) → Phase 3 (workers) → Phase 4 (Role 2a) → Phase 5 (corpus) → Phase 6 (dashboard) → Phase 7 (tests). Infrastructure proofs before business logic.

**One minor non-blocking note:** the plan's governing-scope reference names `plans/prompt3_min2.md as amended by plans/prompt3_min2_review.md` — the critical-path amendment (long-poll, Dec 28, etc.) should be persisted in the CHASE repo as one of those files before commissioning, so the coding agent reads it. The plan implicitly assumes this; one line saying "persist the amendment at `plans/prompt3_min2_review.md` before commissioning" would remove the only remaining inference. Not a structural blocker.

**Verdict: approved.** Commission the implementation agent.