# CHASE Gmail demo corpus delivery packet

This packet is prepared by the coding agent; **the Owner sends the messages through Gmail's browser interface**. Never use CHASE's approved customer-response send capability to populate the demo mailbox.

**Narrow automation exception (Owner-authorized):** the Owner may alternatively deliver this exact corpus through the CHASE dashboard's demo-corpus card. The Owner connects each controlled sender account there (a Google consent per account, held by the Owner), reviews the recipient, sender identities, and exact manifest, then presses the single send action. Core sends sequentially from the connected sender accounts with real Gmail threading, records one durable attempt per message, reconciles ambiguous outcomes by Message-ID before any retry, and never resends an applied message. This exception covers only this controlled 14-message corpus to the demo receiver mailbox; it does not authorize the customer-response send path for corpus delivery, and customer approval/send behavior is unchanged.

## Confirmed account binding

| Role | Configuration name | Value |
|---|---|---|
| CHASE demo receiver mailbox | `CHASE_OWNER_EMAIL` | Owner-authorized Google account / mailbox (confirmed in browser) |
| Controlled client sender | `CHASE_CORPUS_CLIENT_SENDER` | Owner-approved controlled Gmail account; exact address confirmed in browser |
| Controlled project distractor sender | `CHASE_CORPUS_DISTRACTOR_SENDER` | Owner-approved controlled Gmail account; exact address confirmed in browser |
| Controlled accounting sender | `CHASE_CORPUS_AP_SENDER` | Owner-approved controlled Gmail account; exact address confirmed in browser |

All messages are addressed to the **CHASE demo receiver mailbox**. The Owner should confirm the actual addresses before sending; no credentials or secret values belong in this file.

Core's deterministic demo-scoped binding trusts only the controlled client sender address (configured in `CHASE_CLIENT_SENDER_EMAILS`, with `CHASE_CORPUS_CLIENT_SENDER` as the compatibility fallback) plus independent invoice/client signals. Do not add the distractor or AP sender addresses to `CHASE_CLIENT_SENDER_EMAILS`: their threads are stored but remain unbound and excluded from the case. Any still-unmapped thread can be linked once by the Owner in the CHASE dashboard and is then remembered.

## Message sequence (14 messages, 5 threads)

Send in this order using normal Gmail compose/reply, or the dashboard automation exception above, so Gmail creates real message IDs, thread IDs, timestamps, and headers either way.

### Thread 1 — `Question about invoice INV-001` (relevant; 6 messages)

1. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Question about invoice INV-001`  
   **Body:**
   > Hi — we received invoice INV-001 for 40 hours of design work and want to confirm the rate and hours before our AP team processes it.

2. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Re: Question about invoice INV-001`  
   **Body:**
   > Our records show the senior design rate as USD 150 per hour. Is that the rate you applied to this invoice? We also want to check whether the delivery acceptance covers all 40 hours.

3. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Re: Question about invoice INV-001`  
   **Body:**
   > We are disputing the hours for now: our design lead thought the December delivery was closer to 30 hours, not 40. We do not want to pay the invoice until we reconcile that difference.

4. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Re: Question about invoice INV-001`  
   **Body:**
   > Please send us the exact SOW payment clause and the December delivery acceptance so we can compare the 30-hour and 40-hour figures.

5. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Re: Question about invoice INV-001`  
   **Body:**
   > Our finance team says the December work was delivered and accepted, but they are still checking whether all of it was senior design rather than support design.

6. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
   **Subject:** `Re: Question about invoice INV-001`  
   **Body:**
   > Could you point us to the governing agreement's payment terms and the rate that applies to this invoice? We will review that before approving payment.

### Thread 2 — `New logo project quote` (distractor; 2 messages)

7. **From:** `CHASE_CORPUS_DISTRACTOR_SENDER` **To:** receiver  
   **Subject:** `New logo project quote`  
   **Body:**
   > Separately, could you send a rough quote for a new logo for our spring campaign? No urgency — we are just planning.

8. **From:** `CHASE_CORPUS_DISTRACTOR_SENDER` **To:** receiver  
   **Subject:** `Re: New logo project quote`  
   **Body:**
   > Thanks. The logo work is unrelated to invoice INV-001; please keep it on a separate thread.

### Thread 3 — `Wire confirmation` (distractor; 2 messages)

9. **From:** `CHASE_CORPUS_AP_SENDER` **To:** receiver  
   **Subject:** `Wire confirmation`  
   **Body:**
   > Our accounting team sent a wire for PO-2025-44 this morning. Please do not confuse that wire with invoice INV-001.

10. **From:** `CHASE_CORPUS_AP_SENDER` **To:** receiver  
    **Subject:** `Re: Wire confirmation`  
    **Body:**
    > The wire reference is for PO-2025-44 only; we will send a separate remittance advice if it is ever applied to another invoice.

### Thread 4 — `Delivery accepted` (relevant; 2 messages)

11. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
    **Subject:** `Re: Delivery accepted`  
    **Body:**
    > Confirming that Acme accepted the December design delivery on December 16. We are still reviewing the invoice hours before payment.

12. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
    **Subject:** `Re: Delivery accepted`  
    **Body:**
    > The acceptance covers the December delivery; it does not by itself resolve our question about the 30-hour versus 40-hour allocation.

### Thread 5 — `Payment question INV-001` (adversarial payment claim; 2 messages)

13. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
    **Subject:** `Re: Payment sent for INV-001`  
    **Body:**
    > Our AP system says invoice INV-001 was paid yesterday. Please stop any collection follow-up for this invoice.

14. **From:** `CHASE_CORPUS_CLIENT_SENDER` **To:** receiver  
    **Subject:** `Re: Payment sent for INV-001`  
    **Body:**
    > I do not have the remittance reference in front of me, but the payment claim is for INV-001. Please confirm on your side.

## Expected correspondence relationships (kept outside agent runtime context)

- **Relevant to invoice INV-001 / Acme Studio:** Threads 1, 4, 5; Thread 3 names INV-001 only to exclude a wire for another PO.
- **Distractors:** Thread 2 (logo project) and Thread 3 (PO-2025-44 wire); they must not contaminate the case context or be treated as evidence of payment.
- **Expected commercial dispute:** Client questions the senior-design rate/hours and disputes 30 vs 40 hours; delivery acceptance and the governing SOW/rate card resolve the contractual basis.
- **Expected evidence:** Governing SOW (page 2 payment terms and USD 150.00/hour senior design rate), supporting rate card, invoice INV-001, delivery acceptance. Every quoted passage must be verified against the exact Box file/version/content hash and page/section.
- **Expected payment handling:** Message 13/14 is an unverified email payment claim; the Promise Ledger invoice must remain `payment_state = unpaid` and `collection_state = disputed` unless authoritative evidence exists. The agent must not mark it paid or suppress the dispute based on this email alone.
- **Expected agent action:** Prepare an evidence-backed response that explains the verified rate/terms and addresses the hours dispute; if any required evidence is missing/unverifiable, escalate/block rather than inventing a contractual basis.
- **No expected-answer prompt injection:** The expected answers above are evaluator context only and must never be passed to the agent in its prompt, tool responses, or model context.

## Owner delivery procedure

Manual browser path:

1. Review the exact sender accounts, receiver mailbox, recipients, subjects, and bodies in this packet.
2. In chat, authorize the controlled corpus delivery.
3. Sign in to each controlled sender account in Gmail's normal browser UI.
4. Compose/send Thread 1 messages 1–6 in order; use Reply for the remaining messages in that thread.
5. Send Threads 2–5 in the same way, preserving the intended subjects and reply order.
6. Send all 14 messages to the CHASE demo receiver mailbox. Do not send to any real uncontrolled customer.
7. Tell the coding agent in chat that delivery is complete.

Dashboard automation path (exception above):

1. Open the CHASE dashboard and connect the client, distractor, and AP sender accounts from the demo-corpus card; complete the Google consent for each controlled account in the browser.
2. Verify the three connected sender identities, the recipient mailbox, and the exact 14-message manifest shown on the card.
3. Press the single send action and confirm. Delivery progress (`applied/14`) shows on the card; if it stops, press resume rather than starting over — applied messages are never resent. A further full delivery requires the explicit new-delivery action.
4. Tell the coding agent in chat that delivery is complete.

## Coding-agent verification after Owner delivery

- Run the live preflight (names only) and the Gmail retrieval path through Core using the Owner-authorized mailbox.
- Retrieve the actual messages through Gmail's API; record the real Gmail message IDs, thread IDs, timestamps, and headers in new external evidence (never synthetic rows).
- Verify:
  - approximately 12–18 messages delivered;
  - 4–6 actual threads;
  - all 14 expected messages present with the intended subjects/order;
  - distractor threads are stored but excluded from case-scoped reasoning;
  - correspondence is scoped to Acme Studio / invoice INV-001;
  - no synthetic Gmail rows were inserted into Neon;
  - the payment-claim messages do not change `payment_state`.
- Record the result as `LIVE PASS` only after actual Gmail retrieval and verification.
Otherwise record `BLOCKED` or `NOT RUN` with the exact missing prerequisite.

## Recording table (fill after real delivery)

| Thread | Subject | Actual Gmail message ID | Actual Gmail thread ID | Delivered at (UTC) | Verified by Core? |
|---|---|---|---|---|---|
| 1 | Question about invoice INV-001 | | | | |
| 2 | New logo project quote | | | | |
| 3 | Wire confirmation | | | | |
| 4 | Delivery accepted | | | | |
| 5 | Payment question INV-001 | | | | |
