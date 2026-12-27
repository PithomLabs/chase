## The short version

**Option A is the better demo, but only if you can absorb the implementation work and its risk before January 1.** Option B is zero additional work and lower risk, but it leaves the "last mile" — actually sending the email — as a transparent limitation. Here's the concrete comparison and my recommendation.

---

## What Option A and Option B actually mean

**Option A — real approved Gmail send.** The agent drafts the response, you approve the exact recipient + subject + body + digest, and Core sends the email through your connected Gmail account using a **bounded, temporary Core-owned transport adapter** — a direct HTTP call to Gmail's send API with your vault-stored OAuth access token, wrapped in the normal Flow + `TxApproval` + receipt path. The "bounded" part means: it lives in one isolated adapter, is only reachable from the approved Flow, never touches Role 2a, and carries a written commitment to migrate to the framework's `sdk.ReadCapability`/`fx` credential path post-demo.

**Option B — reduced no-send demo.** Everything up to the send works: Gmail retrieval, evidence discovery, contract clause verification, proposal drafting, exact-payload approval, digest binding. But the final `GmailSendCapability` is **explicitly disabled** — the UI truthfully shows "sending disabled" and never fabricates a receipt.

---

## What the implementation state actually is

From the prior reviews and the latest implementation report, here is the honest picture:

**Option B is already implemented and tested.** The current `CHASE_GMAIL_SEND_MODE=disabled` default enforces exactly what Option B requires. The approval flow, evidence chain, and blocked-UI states are all done. Zero additional coding-agent work.

**Option A is NOT yet implemented.** The prior review was explicit: *"the Gmail capability still constructs an unauthenticated `fx.Connection`"* and *"option-a merely sets `GmailSendEnabled=true`"* — meaning the credential transport has not been built. The implementation agent's latest report confirms this: *"for Option A, implementation/proof of the bounded Core-owned Gmail transport"* remains pending.

**What Option A specifically requires:**
- A transport adapter that reads the OAuth access token from the vault and injects `Authorization: Bearer <token>` on the Gmail send request (the framework's `sdk.ReadCapability` doesn't do credential minting per the prior review, hence the "bounded exception" — this is the exact gap the prior remediation tried to close and couldn't within the framework constraints).
- Tests proving the Authorization header is present, the send succeeds on a 200, a 4xx is treated as failed/not-applied, a malformed response is UNKNOWN, and reconcile can move UNKNOWN → applied.
- Wiring through the already-built `flow_tx.go` receipt path.

That is roughly **3–6 hours of coding-agent work** (implementation + tests), assuming no framework blocker. The "bounded exception" framing is real — it's a small, isolated, time-boxed piece of code — but it has been repeatedly scoped as *not yet done* across three prior reviews.

---

## The judging angle

The search results confirm what you'd expect from hackathon judging criteria:

- **Live system demonstration** is consistently weighted highest. A demo where the email actually arrives in the receiver inbox is materially more persuasive than one where the agent stops at "ready to send."
- **Transparency about limitations** is also valued — judges penalize deception, not scope constraints. But a demo that closes the loop end-to-end with a real send doesn't need to explain a limitation at all.

The CHASE pitch is **"get paid without chasing."** A judge watching the demo will ask: *does the agent actually send the email, or does it just prepare it?* Under Option B, the answer is honestly "it prepares it; sending is disabled." Under Option A, the answer is "yes — after I approve the exact message, it sends through my Gmail."

The gap between those two answers is meaningful for a demo that is specifically about **closing the loop** on collections.

---

## The risk side of Option A

- **Time:** Option A's transport adapter has not been implemented. If the coding agent is still fixing other demo-blocking defects (NEW-02 case binding, NEW-03 evidence boundary, etc.), adding Option A work risks either delaying the entire demo or shipping an untested send path.
- **Technical uncertainty:** The "bounded Core-owned transport exception" is a workaround for a framework limitation (`sdk.ReadCapability` doesn't mint credentials). It's been scoped before, but never implemented. There is some chance the live OAuth path has a surprise (token refresh timing, scope mismatch, Gmail API quirk) that costs a day.
- **Fallback cost:** If Option A fails, you still have Option B ready. The fallback is zero-cost — the demo runs as Option B and the UI truthfully shows "sending disabled." You lose the live-send moment but keep everything else.

---

## My recommendation

**Go with Option A — but with a hard time-box and a fallback condition.**

The reasoning:
1. **The demo's core promise is "the agent gets you paid."** A demo where the agent doesn't send the email undercuts that promise. The difference between "it drafted the response" and "it sent the response after I approved it" is the difference between a smart assistant and a complete workflow.
2. **The work is bounded and the fallback is zero-cost.** The transport adapter is one isolated piece of code with a clear scope. If it works, you get the complete loop. If it doesn't, you fall back to Option B — which is already ready — and the demo is only marginally weaker.
3. **The "bounded exception" is honest.** It's not a hack — it's a documented temporary measure with a migration commitment. Judges understand that a hackathon build may need a pragmatic path for a framework gap, as long as it's disclosed.

**The condition:** tell the coding agent: *"Implement the bounded Core-owned Gmail transport for Option A. If it is not fully tested and working locally within your remaining time budget, or if it surfaces a framework blocker that cannot be resolved without a workaround, stop and revert to Option B — do not ship a half-working send path."*

**Do not go with Option B by default.** The only reason to choose Option B now is if the coding agent explicitly says *"Option A requires more time than remains before the demo, and attempting it risks other demo-blocking defects."* If the coding agent says Option A is feasible in the remaining window, take it.

---

## The one-line decision rule

**Choose Option A if the coding agent confirms the bounded Core-owned Gmail transport can be implemented and tested before the demo; choose Option B only if the coding agent explicitly says Option A will not land in time or will jeopardize other demo-critical fixes.** The default should be Option A — the demo is materially stronger with a real send, and the fallback is already ready if it slips.


## prompt

tell me frankly, I choose option B for now but my bigger concern is to see it live on Fly (sprites and Fly machine) and Neon with the corpus and all the demo entails, option B is a target but deferred for now, how far are we to completing that demo


## answer

## Frank answer: the code is done, the live deployment is zero

Your last `live:preflight` output — **0 configured, 37 missing, 0 invalid** — is the single most honest signal in this entire project. Nothing live has been touched yet. Not the Fly Sprites, not the Machine, not Neon, not the OAuth, not the Box, not the Pinecone, not the corpus delivery.

That is the actual starting position, and it is worth being clear-eyed about it.

---

## What "the demo" actually is, given Option B

A judge (or you, watching in a browser) should be able to see, in sequence:

1. CHASE Core Machine running on Fly — sign-in with Google works.
2. Gmail connected to the authorized Owner mailbox.
3. 14 corpus messages retrieved and case-scoped to Acme / INV-001.
4. Two distractor threads stored but excluded from Role 2a context.
5. Pinecone semantic search returns the governing SOW clause.
6. Box returns the exact file/version/page/section.
7. Core verifies passage against Box content (fabricated passage fails).
8. CHASE drafts an evidence-backed response and shows the approval card.
9. Exact recipient, subject, body, digest, evidence references, and expiry visible.
10. Approve is shown — and **sending is truthfully disabled** because Option B was chosen.
11. Four adversarial cases pass: payment claim ignored, missing evidence fails closed, payload mutation invalidates approval, cross-tenant access leaks nothing.
12. All six Blocked reasons render correctly when triggered.
13. Role 2a Sprite is deployed and running, has no provider credentials.

That is the demo. Not "the code compiles." Not "the local suite passes." The browser doing that thing on real infrastructure.

---

## What's actually done vs. what's actually live

| Layer | State |
|---|---|
| Application code | ✅ Complete — all 10 NEW findings fixed, local PG18 81 tests / 133 events / 0 failures |
| Fixes for prior partials | ✅ Local PASS (P0-02, P1-03, P1-04, P2-01, P2-02, P2-08, P3-03) |
| Schema migration 000003 | ✅ Written, local-tested |
| Zero-CLI docs | ✅ Rewritten for browser-only Owner |
| Corpus packet | ✅ Prepared (`docs/demo-corpus-delivery.md`, 14 msgs / 5 threads) |
| Owner setup checklist | ✅ Prepared (`docs/owner-setup-checklist.md`) |
| Fly deployment (Core Machine + 4 Sprites) | ❌ **Never run** |
| Neon provisioning + migrations + role split | ❌ **Never run against Neon** |
| Google OIDC/OAuth login | ❌ **Never run against real Google** |
| Gmail OAuth + retrieval | ❌ **Never run against real Gmail** |
| Box folder + 4 documents seeded | ❌ **Never run against real Box** |
| Pinecone index + namespace + chunks | ❌ **Never run against real Pinecone** |
| Stripe test mode | ❌ **Never run against real Stripe** |
| Resend | ❌ **Never run against real Resend** |
| Model inference Connector | ❌ **Never run against real model provider** |
| Corpus delivery (Owner sends 14 messages) | ❌ **Not started** |
| 4 adversarial cases against live | ❌ **Not started** |
| Owner-browser acceptance | ❌ **Not started** |
| Rehearsal | ❌ **Not started** |

The column on the right is the demo. The column on the left is the precondition. The precondition is done. The demo is entirely ahead.

---

## What actually remains, and who does it

**Owner (browser-only, no CLI):**
- Google Cloud Console: OAuth client, redirect URIs, enable Gmail API, add Owner as test user.
- Fly dashboard: set the ~20 required secrets per service (Core signing key, Agent identity, Core public keys, DB DSNs, Google OAuth, Box, Pinecone, Stripe, Resend, model provider). The exact list is in `docs/owner-setup-checklist.md`.
- Neon dashboard: confirm migration-owner role + runtime `NOBYPASSRLS` role.
- Box, Pinecone, Stripe test, Resend, model provider dashboards: create/authorize the approved resources.
- Send 14 messages from the controlled Gmail sender account(s) via Gmail browser UI.
- Sign into CHASE Core with Google, connect Gmail.
- Authorize deployment (chat).
- Verify browser acceptance checklist.

Time: **~45–60 min** if nothing goes wrong. Realistically 1.5–3 hours with first-time surprises (redirect URI mismatch, missing scope, wrong role, etc.).

**Coding agent (Taskfile-only):**
- Run `task live:preflight` — should move from "0 configured" to "all configured."
- Provision: Core Machine + 4 Sprite workers (authenticated Fly API).
- Run Neon migrations via `CHASE_MIGRATION_DATABASE_URL`.
- Verify role separation at Core startup.
- Seed Box folder tree + upload the 4 documents.
- Seed Pinecone index + namespace + chunk metadata.
- Retrieve Gmail messages after Owner delivery; verify 14 messages / 5 threads / real Gmail IDs / case scoping.
- Run the four adversarial cases against live.
- Record `LIVE PASS` / `BLOCKED` / `NOT RUN` per gate.

Time: **4–8 hours** if nothing goes wrong. Realistically 8–16 hours with debugging.

**Combined realistic wall-clock:** **1.5–2.5 days of active work**, with a real chance of hitting a surprise at each of the 5 major unproven transitions (Fly deploy, Neon migrations, Google OAuth, Gmail retrieval, Box/Pinecone).

---

## The five places it is most likely to break

Ranked by probability × impact:

**1. Fly provisioning of 4 Sprites + 1 Machine.** Never run. The provisioning scripts, Fly auth path, and Sprite-2 API surface are untested at runtime. This is the single most likely first-attempt failure. Could cost 2–6 hours of debugging.

**2. Google OAuth callback setup.** Redirect URI must match exactly what Google Cloud Console has. Test users must be added. Gmail API must be enabled. `CHASE_GMAIL_REDIRECT_URL` and `CHASE_OIDC_REDIRECT_URL` must match. Classic first-time friction — moderate probability, fast resolution.

**3. Neon role separation at runtime.** `CHASE_MIGRATION_DATABASE_URL` and `CHASE_DATABASE_URL` must be two different roles. The startup check will *refuse to run* if runtime is a superuser or owner. First-time role setup is easy to get wrong. Medium probability, medium cost.

**4. Live Gmail retrieval + case binding.** 14 messages must actually be retrieved by the live Gmail API, mapped to the case binding table, and appear in `AgentContext`. If the binding rule was config-driven and the config wasn't applied, messages won't bind. Medium probability.

**5. Live Pinecone query + Box verification chain.** The evidence chain depends on real Box returning the exact file/version, real Pinecone returning the correct chunk, and Core verifying the passage against Box content. Never run. Could reveal metadata mismatch or namespace issue. Medium probability.

**Aggregate risk that at least one of these fails on first attempt: high (~70–80%).** Each is fixable, but each fix costs hours.

---

## The honest timeline to January 1

**Optimistic (nothing breaks):** ~10–14 hours of total work = ~1.5 calendar days.
**Realistic (one thing breaks, gets fixed):** ~20–30 hours = ~2.5–3 calendar days.
**Pessimistic (two things break, or one is hard):** Could spill past January 1.

Given today is **December 27** and the deadline is **January 1**, that leaves:

- Dec 27 (today): Owner does browser OAuth setup; coding agent does preflight check after Owner.
- Dec 28: Coding agent deploys, runs migrations, seeds; Owner delivers corpus.
- Dec 29: Live retrieval + evidence verification; fix bugs.
- Dec 30: Adversarial cases + browser acceptance + rehearsal.
- Dec 31: Buffer day.
- Jan 1: **Deliver.**

**That schedule is achievable but tight.** It assumes the Owner gets through the ~45 minutes of browser configuration on Dec 27–28 and coding agent deploys the same day. If either slips by a day, you have less buffer than you'd like.

---

## What to do first, in order

**Today (Dec 27):**
1. Owner: open Google Cloud Console, create OAuth client with both redirect URIs, enable Gmail API, add Owner test user. ~10 min.
2. Owner: open Fly dashboard, set the required secrets per service. The list is in `docs/owner-setup-checklist.md`. ~20 min.
3. Owner: confirm Neon has migration-owner role + runtime `NOBYPASSRLS` role. ~5 min.
4. Owner: authorize Box, Pinecone, Stripe test, Resend, model provider. ~20 min.
5. Coding agent: run `task live:preflight` — should transition from "0 configured" to "all configured."

**Dec 28:**
6. Coding agent: `task live:provision` (or equivalent) — Core Machine + 4 Sprite workers. This is where the biggest unknowns are.
7. Coding agent: Neon migrations.
8. Coding agent: seed Box folder + 4 docs + Pinecone index.
9. Owner: deliver 14 messages via Gmail browser UI.
10. Coding agent: Gmail sync + verify retrieval + case binding.

**Dec 29:**
11. Live golden path (with sending disabled, per Option B).
12. Four adversarial cases live.
13. Fix whatever broke.

**Dec 30–31:**
14. Browser acceptance checklist.
15. Rehearsal from clean state.
16. Record `LIVE PASS` per gate.
17. Final evidence capture.

**Jan 1:** demo.

---

## The one-line honest summary

**The code is done and locally proven; the live deployment is 0% done; a realistic path to a working live demo exists but requires 1.5–2.5 days of active work with real risk of first-time surprises at five transitions — every one of them fixable but every one costing hours. January 1 is achievable if the Owner completes browser setup on Dec 27–28 and the coding agent does not hit a deep Fly provisioning blocker.**

If the Owner is available to spend ~45 minutes in a browser today, the timeline is comfortable. If the Owner's browser time slips to Dec 29, the timeline gets tight. If Fly provisioning reveals a problem with the 4-Sprite deployment (the highest-risk step), you should have a decision point on Dec 29 whether to reduce scope (fewer Sprites, or a simpler topology) rather than fail to have a demo.