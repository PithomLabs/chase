APPROVED — IMPLEMENTATION AUTHORIZED

**No structural blockers.** The plan addresses the actual cause of the stuck `UNKNOWN`: Gmail rewrote the RFC Message-ID, making the existing lookup permanently miss the sent copy.

The fallback is appropriately conservative:

- Keep Message-ID reconciliation first, with the corrected bracketed query.
- Use Sent-mail search only as a fallback.
- Require exact recipient, subject, and normalized plain-text body verification.
- Finalize only one unique verified match through the existing `RecordEmailResult` receipt transaction.
- Leave zero matches, ambiguous matches, or search errors as `UNKNOWN`. Never resend or write directly to the database.

rc_reconcile2_plan.md

**One implementation requirement:** paginate the Sent-mail search to completion before declaring a match unique. A partial result set must never be treated as proof of uniqueness.

The proposed tests and release sequence are appropriate.&#x20;

rc_reconcile2_plan.md



Proceed with implementation, focused verification, commit and push. Return the new digest and complete `live-plan.json` for architect signature review.

The live deployment remains on `131c588` until the new digest is separately approved and signed.