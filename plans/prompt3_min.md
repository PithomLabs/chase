## Trimmed to the absolute minimum: the demo is one story, five integrations, one trust moment

Given ~5 days to Jan 1, and G1 (framework v0.2.12 / G-01) must close first, the real build window is 2–3 days. That means the demo must be **one bulletproof chain**, not a feature tour.

---

### The single demo story (what judges see)

**"The client disputes the rate. CHASE pulls the signed SOW and rate card from Box, shows the exact clause, and sends a proof-backed response through the freelancer's own Gmail — after the owner approves the exact message."**

That is the entire demo. Everything else is decoration.

---

### Absolute minimum scope — MUST build

| # | Component | Minimum for demo | Sponsor integration |
|---|---|---|---|
| 1 | **Framework** | Miniapp Studio v0.2.12 with G-01 closed | (blocker) |
| 2 | **Auth** | Google OIDC signup/login, one Owner role | (CHASE) |
| 3 | **Tenant** | One pre-provisioned demo tenant (signup flow can be minimal) | (CHASE) |
| 4 | **Personal Agent Sprite** | One persistent Sprite; narrow Connector to Core only | Fly Sprites 2 |
| 5 | **Gmail OAuth** | Real test account, `gmail.readonly` + `gmail.send`, tokens in Core | Gmail |
| 6 | **Promise Ledger** | Clients + invoices + payment/collection state. **No commitments, no disputes table yet** — encode dispute as `collection_state='disputed'` | (CHASE) |
| 7 | **Box** | Pre-seeded: Acme SOW + rate card + invoice PDF + delivery acceptance. Provider Worker retrieves via Box Connector. **Tenant A/B isolation test.** | **Box** |
| 8 | **Pinecone** | One shared index, one namespace per tenant, seeded with 4 documents. Agent queries → finds SOW → verifies against Box. **No full chunking pipeline — pre-chunked seed docs.** | **Pinecone** |
| 9 | **Inference Worker** | D10: one Sprite holding OpenAI/Anthropic Connector; Core mediates all calls | (Fly Sprites 2) |
| 10 | **Agent** | Bounded loop: detect dispute in Gmail → search Pinecone → verify in Box → extract clause → draft reply → propose approval. **No scheduling — one "Run agent" button.** | (CHASE) |
| 11 | **Approval card** | Dashboard: recipient, exact message, invoice, evidence quote, Box link, expiry, Approve/Reject. Single-use, digest-bound. | (CHASE) |
| 12 | **Approval → send** | Core rechecks → sends via Gmail OAuth → records receipt | Gmail |
| 13 | **Stripe** | Real test-mode Checkout: one subscription product, one plan. Webhook → entitlement. **Side demo for judges.** | **Stripe** |
| 14 | **Resend** | One notification: "Approval needed" to owner. Signed webhook for bounce (minimal). | **Resend** |
| 15 | **Dashboard** | Three pages: Dashboard, Invoice detail (with evidence), Approval inbox | (CHASE) |

That's the floor. All 4 sponsor integrations are **real, live, judge-testable**, and load-bearing in the demo narrative.

---

### Cut — explicitly NOT in the demo

| Cut | Why it's safe to cut |
|---|---|
| Multi-tenant signup automation | Pre-provision one demo tenant; signup flow is a stub |
| Member roles (agency) | Owner only; roles post-POC |
| Automated tenant provisioning (Sprite/Box/Pinecone creation on signup) | Pre-provisioned for demo |
| Tenant deletion / offboarding | Post-POC |
| Scheduled automations / cron wakeups | **"Run agent" button in UI** — same effect, no wake complexity |
| Timezone handling | Single demo tenant, single timezone |
| Full Gmail History API sync | Fetch last N messages on connect; poll on demand |
| Full dispute evidence pack generation | Approval card shows the **clauses**, not a compiled PDF pack. Evidence pack generation is one Box upload — optional |
| Payment reconciliation against real Stripe | Synthetic fixtures for the payment state transition (already locked) |
| Stripe Connect for customer payments | Already deferred |
| Resend: invitations, summaries, billing notifications | Only "approval needed" |
| Bounce/complaint webhook handling | Verify signature + inbox + log; no processing pipeline |
| Full audit chain / hash-chained | Append-only records; honest about limitation |
| Self-hosted deployment | Managed demo only |
| CLI adapter | Dashboard + API only |
| MCP adapter | Post-POC |
| Full embedding pipeline (chunking, extraction, OCR) | Pre-chunked seed documents in Pinecone, indexed at setup |
| Contract applicability resolution algorithm (the deterministic resolver) | **Single contract per client in demo** — no amendment conflicts to resolve |
| Follow-up escalation ladder (day 7/14/30) | Demo shows one follow-up, triggered manually |
| Complex payment allocation | One payment = one invoice, synthetic fixture |
| Notification Worker as separate Sprite | Resend Connector on Core itself OR one minimal worker (see below) |

---

### Simplifications that save days without hurting the demo

**1. Combine Provider Worker and Notification Worker into one "Integrations Worker" Sprite.**
Both are trusted infrastructure with no LLM. One Sprite holding Box + Pinecone + Stripe + Resend Connectors is fine for the demo. **Only the Personal Agent Sprite is isolated.** This saves a Sprite lifecycle, provisioning code, and an authenticated channel. Post-POC, split them when Resend blast-radius matters.

**2. Skip Resend webhook processing for demo.**
Send the notification, verify one delivery via API if the connector allows, done. No bounce/complaint pipeline.

**3. Pre-seed Pinecone.**
No ingestion pipeline. At setup: 4 documents (SOW, PO, invoice, delivery) → chunked by hand → embedded → upserted to the demo tenant namespace. The "pipeline" for the demo IS the seed script.

**4. Pre-seed Box.**
At setup: create tenant folder tree, upload the 4 documents, store folder/file IDs in Neon. The demo doesn't need to show upload; it needs to show **retrieval + clause extraction + isolation**.

**5. Stripe side-demo is decoupled.**
Judges click "Subscribe" → Stripe Checkout test → webhook → "Active" badge. **Independent of the collection workflow.** This is 2–3 hours of work, not a workflow component.

**6. "Run agent" button instead of scheduled wake.**
The agent logic is identical; the trigger is manual. Judges see the same work happen. Sprites 2 persistence is still demonstrated (the Sprite holds the state between runs and survives restarts).

**7. One client, one invoice, one dispute.**
No Northwind, no second invoice. The isolation test uses a **second tenant's** seeded SOW — that's the only "extra" data.

**8. Skip the deterministic contract-resolver for demo.**
One SOW per client → resolution is a lookup. The demo does not exercise amendments or supersession. That's a post-POC requirement.

---

### What judges can test themselves

Every integration must have a **judge-actionable path**:

| Integration | Judge action | Expected result |
|---|---|---|
| Google OIDC | Sign in with test Google account | Logged into demo tenant |
| Gmail OAuth | Click "Connect Gmail" (pre-authorized for demo) | Gmail connected badge |
| Box | Open the evidence link on the approval card | Real Box folder/file visible |
| Box isolation | API call with Tenant B's folder ID | 403 / not found |
| Pinecone | Trigger "Run agent" on the dispute | Agent log shows semantic search → verified SOW clause |
| Stripe | Click "Subscribe" on billing page | Test-mode Checkout → entitlement active |
| Resend | Sign in as owner → check inbox | "Approval needed" email delivered |
| Approval flow | Approve the prepared reply | Real Gmail send from freelancer's account |
| Sprites 2 | Check the Personal Agent Sprite in Fly dashboard | Persistent, running, no provider credentials |

---

### Day-by-day (assuming G1 closes by Day 0)

**If G1 closes on Dec 28 (realistic):**

| Day | Deliverable | Owner time |
|---|---|---|
| **D1 (Dec 28)** | Provision: demo tenant, Personal Agent Sprite, Integrations Worker Sprite, Inference Worker Sprite. Seed Box (4 docs), seed Pinecone (4 chunks), seed Neon ledger. Stripe product created. | 30 min |
| **D2 (Dec 29)** | Core: OIDC login, Gmail OAuth + fetch, Promise Ledger schema + invoice extraction, agent skeleton, approval card UI (read-only) | — |
| **D3 (Dec 30)** | Agent loop: detect dispute → Pinecone search → Box verify → clause extract → draft reply. Approval card with evidence. Approve → Gmail send. Isolation test. | 30 min |
| **D4 (Dec 31)** | Stripe checkout, Resend notification, dashboard polish, end-to-end rehearsal x3. Video recording. | 1 hr |
| **D5 (Jan 1)** | Ship, README, demo video upload. | 30 min |

**Total owner time: ~2.5 hours** across 5 days.

---

### The hard cut rule

**If a feature cannot be shown in a 3-minute demo or tested by a judge in under 60 seconds, it is not in the demo.**

The demo has exactly one arc:

> Dispute email arrives → agent finds evidence in Box → owner approves the exact reply → reply sends via Gmail → receipt recorded.

Everything else — Stripe checkout, Resend email, tenant isolation test, Pinecone query log — is **supporting evidence** the judge can inspect after, not part of the narrative.

---

### What "quality of demo" means here

Quality = **the evidence chain works, every sponsor integration is real, the approval is exact-payload-bound, and the isolation test passes.** Not = more features.

A judge who sees five perfect things (Gmail, Box, Pinecone, Stripe, Resend) working once is more impressed than one who sees ten half-working things.

**The minimum scope above ships the five-perfect-things demo.**

---

### One dependency note

If G1 does not close by **December 30**, the demo is not possible on January 1 — because the consequential write path (approval consumption, Gmail send, ledger transition) is what G-01 enables. The only honest option in that case is a **scripted video with a "pending framework" slide**, which loses the "working demo" credibility.

**G1 is not a scheduling risk — it is the go/no-go.**