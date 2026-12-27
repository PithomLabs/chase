## Crucial gaps in the design (before implementation)

The plan is strong on integrations, tenancy and gates. Five things are unresolved that will be expensive to retrofit.

### 1. CHASE's own user authentication — not specified anywhere

Gmail OAuth proves mailbox access; it does **not** log a freelancer into the CHASE dashboard. Nothing in the plan defines:

- signup / login (email+password? Google login? magic link? SSO?)
- session management for the dashboard
- how the **first** tenant owner is bootstrapped
- how an agency member (non-owner) gets an account

This is the front door of the SaaS and is currently implicit. Settle it before schema work.

### 2. The approval UX — the broker is named, the experience is not

The plan says “approval broker on a Fly Machine” and “user approves a specific message,” but never defines:

- **how the user sees the request** (dashboard? email? Slack? all three?)
- **what the user sees** (recipient, draft text, invoice reference, expiry)
- **how the user responds** (one-click link? in-app button? reply?)
- **how the broker verifies** the click (single-use, bound to recipient+message digest, expiry, revalidated at send time)

Without this, the 60-second demo has no on-screen moment where the human says “send it.” That is the trust beat.

### 3. The Promise Ledger schema and state machine — the core IP is unnamed

The plan talks about the Promise Ledger as a concept but never defines:

- entities (invoice / commitment / payment / dispute / contact?)
- the state machine (not-due → due → promised → overdue → disputed → paid → closed)
- how a “promise” is stored (separate object, linked to invoice?)
- what “next action” is computed from

This is the part judges will read as the product's intelligence. It needs a schema before coding, not during.

### 4. Payment reconciliation source — the biggest product gap

The plan uses the **platform Stripe connector** for CHASE subscriptions, and explicitly defers **customer-specific Stripe Connect**. But the core value proposition is “get paid” — the agent must know when the *freelancer's* payment arrives. If that integration is deferred, reconciliation in the POC runs only against **synthetic test payments in CHASE's own test account**. That is fine for G3 as a gate, but the design should say plainly:

- **POC**: reconciliation tested against test-mode Stripe data (synthetic).
- **Production**: requires customer-owned payment source (Stripe Connect, bank feed, or email-based payment notification) — this is the first post-POC deliverable.

Right now the plan reads as if reconciliation is solved; it is solved only for the demo's synthetic data.

### 5. Scheduled automation configuration and failure behaviour

“Scheduled automations” are named, but not settled:

- what **cron schedule** (daily 9am? twice daily?)
- how the **user configures** follow-up cadence (no UI specified)
- what happens when the Sprite is **asleep** at the scheduled time (Fly Sprites 2 cron wakes it — but is that the design?)
- what happens if a scheduled run **fails** (retry? alert? skip?)
- how the user sees “the agent ran and found nothing”

Without this, the “it wakes up, does the work, and stops” promise has no concrete mechanism.

---

## Secondary gaps worth noting

| Gap | Why it matters |
|---|---|
| **Gmail OAuth token lifecycle** | Refresh tokens in Google testing mode expire in ~7 days; production requires OAuth verification (slow). Need an explicit **re-auth flow** and a clear statement that the POC uses testing-mode credentials. |
| **Tenant provisioning flow** | On signup: Sprite created? Box folder hierarchy created? Pinecone namespace created? Stripe customer created? Order, failure handling, and idempotency are undefined. |
| **Billing webhook handling** | How does CHASE learn a subscription was paid / cancelled / past-due from Stripe? The plan mentions Stripe for subscriptions but not the inbound event path. |
| **Agency member roles** | “Agency: multiple members” — but no role model (owner / admin / member / viewer), no permission boundaries for who can approve, connect mailboxes, or see invoices. |
| **Failure modes** | If Gmail token expires, Box is down, Pinecone is slow, or Stripe webhook is missed — what does the user see, what retries, what alerts? |
| **Judge/demo experience** | How exactly does a judge test? Pre-provisioned demo tenant with a seeded mailbox + synthetic invoices? A sandbox mode? This should be a designed flow, not an afterthought. |

---

## The three to settle first

1. **CHASE auth** — signup/login method and session model.
2. **Approval UX** — how the user sees, approves, and the broker verifies, end to end.
3. **Promise Ledger schema** — entities and state machine.

The rest (reconciliation source, cron config, token lifecycle, provisioning order, billing webhook) follow from those three and can be resolved inside the same design pass.