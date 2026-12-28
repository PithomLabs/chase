**Choose option 1 — Build UI sender automation.** It is the best solution: one browser-based setup and one explicit send action, rather than manually sending 14 messages every time the demo is reset.

There is one governance point to make explicit: `demo-corpus-delivery.md` currently requires browser-only sending and prohibits using CHASE's send capability for corpus delivery. This change must amend that rule, but **only for the controlled demo corpus**. It does not authorize general customer-facing email sending.

The implementation should follow these boundaries:

1. **Three browser OAuth connections:** Controlled Client, Controlled Project Distractor, and Controlled Accounting (AP). Bind each connection to its verified Google identity. Store credentials in Core's protected vault, never in the Personal Agent Sprite or chat.
2. **One dedicated UI action:** `Send 14-message demo corpus`. Show the three connected sender identities, recipient, and exact message manifest before the Owner authorizes the send.
3. **Preserve the five actual threads:**

| Thread                         | Messages | Sender     |
| ------------------------------ | -------- | ---------- |
| Question about invoice INV-001 | 1–6      | Client     |
| New logo project quote         | 7–8      | Distractor |
| Wire confirmation              | 9–10     | AP         |
| Delivery accepted              | 11–12    | Client     |
| Payment question INV-001       | 13–14    | Client     |

4. **Real Gmail delivery:** Use Core's deterministic sender path, preserve exact subjects and bodies, and create genuine Gmail message IDs, thread IDs, timestamps, and headers. Gmail requires a supplied `threadId`, matching subject, and RFC-compliant `In-Reply-To` and `References` headers to add messages to an existing thread.&#x20;

   [image](https://www.google.com/s2/favicons?domain=https://developers.google.com\&sz=32)

   developers.google.com+1

5. **Safe retries:** Send sequentially, record each attempt durably, and reconcile uncertain outcomes before retrying. Never blindly resend a message whose delivery outcome is unknown.

6. **Verify the result:** All 14 messages must arrive at `ask@pithomlabs.com` in the intended order, across exactly five threads. Then run Sync Gmail and verify the real provider records. No synthetic Gmail rows.

The ordinary CHASE customer-response send flow remains separate, with its existing exact-payload approval requirement.

### **Instruction to the coding agent**

```plaintext
Proceed with Option 1: Build UI sender automation.

I authorize the narrowly scoped amendment to
docs/demo-corpus-delivery.md: controlled demo-corpus delivery may
use a dedicated CHASE UI action instead of manual Gmail browser
sending. This authorization does NOT expand CHASE's general
customer-facing email-send authority.

Implement a dedicated, deterministic "Send 14-message demo corpus"
workflow in CHASE Core.

Requirements:
- Follow AGENTS_ZERO_CLI.md. Zero Owner CLI.
- The agent performs all investigation, implementation, tests,
  configuration, and verification.
- Owner-held actions are limited to browser OAuth consent for the
  three controlled sender accounts and explicit browser/UI approval
  of the exact corpus delivery.
- Reuse existing OAuth, callback, vault, and authorization machinery.
  Do not create a one-off token script or store sender tokens in
  plaintext files, logs, chat, Git, or agent Sprites.
- Bind the three sender roles to independently verified Google
  identities.
- Use the exact 14 messages from docs/demo-corpus-delivery.md.
  Do not rewrite, generate, reorder, or omit message content.
- Deliver all messages to the configured CHASE demo receiver.
- Preserve the packet's exact five-thread grouping and send order.
  Use Gmail's real threading requirements: threadId, matching
  Subject, and correct In-Reply-To / References headers.
- Implement durable per-message send attempts and recovery.
  An ambiguous outcome must be reconciled before any retry.
  Never blindly resend.
- Keep this workflow separate from the normal customer-response
  send capability. Do not expose sender credentials or a general
  Gmail-send tool to the Personal Agent.
- Keep the UI minimal: connect the three sender accounts, review
  the exact delivery manifest, then one explicit Owner-approved
  send action.
- Update the corpus packet and relevant documentation to record
  this approved exception to its previous browser-only procedure.

Validate locally first. Test threading, ordering, exact content,
identity binding, partial failure, unknown outcomes, and duplicate
prevention. Then perform browser-based live consent and delivery
only after the gates pass.

After delivery, run Sync Gmail and independently verify all 14
real messages, five actual threads, message IDs, thread IDs,
timestamps, sender identities, and case-scoping behavior.
Never synthesize Gmail rows.

Do not claim LIVE PASS until actual Gmail retrieval confirms the
corpus. Preserve the rule that the payment claim does not change
the invoice's unpaid state.

Do not modify Miniapp Studio or F1.
```

This gives you repeatable corpus delivery without sacrificing the real Gmail evidence the January 1 demo depends on.