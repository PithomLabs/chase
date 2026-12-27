Agreed. We should use evidence-driven testing, not build first and declare success afterward.

## **1. Google Workspace Connector: corrected position**

I checked Fly's current documentation (December 27, 2026).

- Google Workspace is still listed in the public Fly ecosystem documentation.
- However, Fly explicitly says availability varies by organization during rollout.
- Your dashboard confirms it is currently unavailable to your organization.

Therefore, **remove Google Workspace from our POC dependencies.** Do not waste time trying to activate it.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://fly.io\&sz=32)

Fly+1



## **2. Connector decision**

I propose:

**Stripe Community Connector**

First choice

Use Stripe test mode with a restricted, read-only API key. It supports reading invoices, payments, customers and transactions.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://fly.io\&sz=32)

Fly+1



[Fly's Stripe connector setup](https://fly.io/sprites/ecosystem/?utm_source=chatgpt.com)

**Fallback: Custom API Connector**

Connect a controlled test payment API through Fly's gateway. The credential remains outside the Sprite.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://docs.fly.io\&sz=32)

Fly.io+1



[Custom API Connector documentation](https://docs.fly.io/sprites/api/2026-12-01/connectors/create-a-custom-api-connector?utm_source=chatgpt.com)

For email, initially use a controlled test inbox and a labelled `.eml` corpus. We can add a live mailbox integration separately once its availability is verified.

## **3. Exactly how we test CHASE**

I would establish five independent acceptance gates.

| Gate                    | Experiment                                                                       | Pass condition                                                                                         |
| ----------------------- | -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| G1: Extraction          | 30–50 labelled email threads and invoice PDFs                                    | At least 95% exact field extraction; no invented amounts or dates.                                     |
| G2: Ledger              | Promises, overdue dates, disputes and duplicate messages                         | Correct state transitions; replay creates no duplicate records.                                        |
| G3: Reconciliation      | Stripe test invoices, full payments, partial payments and ambiguous transactions | 100% precision on payments marked reconciled; ambiguous cases remain unresolved.                       |
| G4: Agent execution     | Follow-up drafting, approval and sending to a test mailbox                       | Zero unapproved messages sent; correct recipient and content.                                          |
| G5: Sprite and security | Sleep, wake, persistence, Connector access and adversarial emails                | State survives restart; credentials never appear inside the Sprite; unauthorized actions are rejected. |

### **Critical adversarial tests**

We must explicitly test:

1. Duplicate invoice emails.
2. Two invoices with identical amounts.
3. Partial payments.
4. Payment received without an invoice reference.
5. Client promises a new payment date.
6. Client disputes an invoice.
7. Malicious email instructs the agent to reveal the client ledger.
8. Agent attempts to send without owner approval.

One important correction: egress restrictions alone do not prevent every prompt-injection attack. The approval broker must independently enforce recipient, message and authorization checks.

## **4. How we make results trustworthy**

Create a ground-truth dataset before running the agent.

Each test case contains:

- Original email and attachment.
- Expected invoice and client.
- Expected amount and due date.
- Expected commitment and case status.
- Expected payment match.
- Expected next action.

Run the same dataset three times with a fixed model and configuration. Compare machine output against ground truth automatically. Preserve logs and evidence.

No manually correcting results before scoring.

## **5. My proposed execution order**

1. **Verify infrastructure availability**

   Confirm Stripe or Custom API Connector is actually available in your Fly organization.
2. **Build the test corpus**

   Prepare labelled invoices, emails and payment fixtures.
3. **Test the deterministic engine first**

   Extraction, ledger transitions, reconciliation and idempotency.
4. **Introduce the LLM**

   Measure its actual contribution to interpretation and follow-up quality.
5. **Test real Sprite behavior**

   Connector security, approval, scheduled wakeup, sleep and persistence.

All engineering tests should be exposed through Taskfile tasks, preserving our zero-CLI/Taskfile-first rule.

**My recommendation:** Before implementation, establish G1–G5 as the formal acceptance contract. The seven-day POC is successful only when these gates have reproducible evidence, not merely a convincing demo.