# Hackmas demo run sheet — UNSENT approval artifact (candidate 2cf3e81 live)

**Final state to show: UNSENT — customer delivery unavailable.**
No message has been sent. Do not click Approve & Send at any point in
this demo. Resend must not be presented as an authorized customer
channel: under restored D8 it is notification-only, and this build
has no Gmail customer-send path.

## Validity caveat (check before recording)

Approval `appr_a29dfbc789bf22a4` (digest `27f255d4…`) was verified
`pending`, unconsumed, and unexpired on 2026-12-29 ~18:05Z.
It expires **2026-12-30T17:55:25Z**. Re-verify before the demo
(status must still be `pending`); after expiry, ask the Owner to
click Start review once in the dashboard to regenerate the artifact
(no deploy needed) — do not assume validity.

## Operator steps (exact)

1. Open **https://chase-core.fly.dev** and sign in as
   `ask@pithomlabs.com`.
   *Visible proof: dashboard case list.*
2. Open the **INV-001 / Acme Studio** case.
   *Visible proof: case with 8 progress items completed —
   evidence found and verified, draft prepared.*
3. Scroll to the **"Message awaiting approval"** card.
   *Visible proof: To `billing@acme.test`, Subject
   "Re: Invoice INV-001 — resolving the disputed invoice",
   amount 6000.00 USD, due 2026-12-20, unpaid/disputed, body citing
   the three Box documents by ID/version/page.*
4. **Presenter says (verbatim):** "CHASE found the unpaid disputed
   invoice, verified the governing terms, invoice, and delivery
   acceptance in Box, found the customer's dispute correspondence
   in Gmail, and drafted this evidence-backed response. It now
   waits for the owner's exact-payload approval. **No message has
   been sent** — customer delivery is unavailable in this build,
   so the demo stops here, at the approval request."
5. **STOP.** Do not click Approve & Send / Reject / Escalate.
   End the capture on the approval card.

If an "incomplete" correspondence warning is visible on screen, the
presenter says so plainly: retrieval was partial, flagged everywhere,
and never presented as complete.

## What judges should take away

- Unpaid invoice discovered (`INV-001`, 6,000 USD, disputed).
- Box SOW/payment terms, invoice, and acceptance verified by
  source/version/page — quoted in the draft.
- Gmail dispute correspondence located and answered point-by-point.
- Evidence-backed response drafted deterministically; exact-payload
  Owner approval requested with digest `27f255d4…`.
- **Explicitly unsent**: customer delivery unavailable in this
  candidate (no Gmail send adapter; Resend is notification-only
  under D8). Any future send step needs its own authorization.
