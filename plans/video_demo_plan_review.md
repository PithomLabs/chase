NOT APPROVED AS WRITTEN — V3 HAS STRUCTURAL BLOCKERS
The overall direction is good. V1 (recurring-cycle lifecycle) and V2 (Playwright capture) are approvable. V3 (Resend transport) needs architectural corrections before implementation.
1. Resend conflicts with an existing CHASE decision
The plan proposes sending customer-facing collection messages from RESEND_FROM, either directly from Core or through the Provider Connector Worker. 
video_demo_plan.md

That conflicts with locked CHASE D8: customer-facing collection messages go through the customer's authorized mailbox; Resend is reserved for transactional notifications in the dedicated Notification Worker.

Neither proposed route is correct:
- Core-direct puts the Resend credential in the wrong trust boundary.
- The Provider Connector Worker is not the Notification Worker and should not acquire this responsibility.
I recognize that the plan records an Owner-directed change to use Resend. That needs to be recorded as an explicit supersession of D8, not silently introduced as another send mode. If that policy is deliberately changed, the intended architecture should use a narrowly authenticated Core-to-Notification-Worker operation, with no business decisions or Resend credentials in Role 2a or the Provider Connector Worker.
2. The approval must bind sender identity
This is a separate blocker even if D8 is explicitly changed.

The plan changes the visible sender from the user's Gmail mailbox to RESEND_FROM, but leaves the approval card and digest unchanged. 
video_demo_plan.md

The Owner must see and approve:
- From address and sender identity.
- Delivery provider and mode.
- Recipient, subject and body.
All of these must be bound into the approval digest. The send must reject the operation if the delivery mode or sender configuration changes after approval.

An Owner approving an email from their connected mailbox has not necessarily approved sending that same email from a CHASE-branded address.
3. Correct Resend's idempotency and threading semantics
Current Resend documentation confirms that idempotency keys are supported, but only for the same key and identical request payload within a 24-hour window. Resend can return 409 for a concurrent request using the same key or for reuse with a different payload. 

resend.com+1

Consequently, the plan's blanket rule that all 4xx responses mean not-applied is unsafe. The two idempotency-related 409 cases need explicit handling; they must not be interpreted as proof that no email was sent.

Keep CHASE's UNKNOWN and reconciliation discipline authoritative. Resend's idempotency facility is an additional provider safeguard, not a replacement for it.

There is also a useful correction to the threading design: Resend now exposes the generated Message-ID through its webhook and retrieve/list APIs, and supports email threading through In-Reply-To and References. 

Resend+1

Preserve the inbound Gmail conversation's RFC threading headers on the outgoing message, and persist Resend's returned email ID and generated Message-ID for subsequent replies. A Gmail threadId is unavailable, but that does not mean email threading must be discarded.

Use a domain-restricted sending_access key, not a Full Access key, if Resend is ultimately authorized. 

Resend

4. Two smaller corrections
Recording assertions: V2 currently waits for the heading Gmail receipt, while V3 describes a Resend receipt. Make the UI and Playwright assertion provider-neutral, such as Email receipt, while displaying the actual provider reference. 
video_demo_plan.md

Previous send reconciliation: The noted chase_external_actions row remains pending despite the approval being consumed. Resolve its actual outcome before using the new recurring-cycle path. Do not infer that the durable send record is settled merely because the approval was consumed. Preserve UNKNOWN if the provider outcome cannot be established.
Approval disposition
Plan component	Ruling
V1 — recurring-cycle lifecycle	Approved
V2 — Playwright capture	Approved
V3 — Resend transport	Revise before approval
Combined deployment	Not yet authorized
One additional V1 test: distinct approved send cycles must have distinct effect/idempotency identities; retries of the same approved send must retain the original identity and payload.

Bottom line: I support the recurring-cycle fix and automated live demo capture. I do not approve silently changing CHASE's customer-mail identity and credential boundaries, or weakening exact-payload authorization while introducing a new provider.

Resolve those points in the plan, then bring the combined RC back for inspection. <MemoryCite />


## approved

APPROVED — NO FUNDAMENTAL ARCHITECTURAL BLOCKERS

The revised plan is sound. I approve E1–E4, V1 and V2, including the EmailDelivery capability, Resend adapter in the Notification Worker, Gmail reconciliation-only boundary, and sender-bound approvals.&#x20;

video_demo_plan(1).md



I require **three narrow corrections before implementation is considered complete**:

1\. **Always stop the stuck v1 workflow.** Lines 267–270 currently allow it to keep looping when Step 0 cannot be found. That is not harmless. Cancel or fence the old workflow regardless of reconciliation outcome. Keep the business action UNKNOWN when unresolved, and let the independent reconciler continue. Never leave a workflow repeatedly attempting an ambiguous effect.

2\. **Do not overload&#x20;**`ThreadID`**&#x20;with RFC Message-ID.** Keep provider conversation/thread ID optional and distinct from RFC Message-ID. Persist RFC Message-ID in its own typed field or column. Gmail thread IDs and RFC Message-IDs are different identifiers; the provider-neutral contract must preserve that distinction.

3\. **Make Resend's idempotency retention an enforced boundary.** Resend currently documents a 24-hour idempotency window and two distinct 409 cases. The adapter must declare that retention, and CHASE must never assume provider-side deduplication after it expires.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://resend.com\&sz=32)

Resend+1



For 4xx responses, use explicit provider-specific classification: known rejection responses may become NOT_APPLIED; unclassified or ambiguous outcomes remain UNKNOWN.

**Everything else is approved.** No new roles, no Core-direct Resend, no Provider Worker email sending, no blind resend of Step 0, and no Postmark/SendGrid implementation in this increment.

The key architectural result is right: CHASE owns EmailDelivery; vendors are replaceable adapters.