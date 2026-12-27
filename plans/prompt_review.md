## prompt

do adversarial review of prompt.md, say approval unless there are structural blockers, note that we need to fix Miniapp Studio framework **G1 — Framework compatibility**  first as v0.2.12 before starting Chase implementation

## answer

## Verdict: **Not approved as written — three structural blockers**

The prompt is strong on discipline (Phase 0 before design, D1–D9 locked, G1–G9 gates, synthetic-fixture honesty, seven-day vs post-POC split). But three issues are structural: one is the framework gate you already named, and two are contradictions inside the locked design that will fail at implementation time.

---

### SB-1 — G1 is an absolute precondition, not a gate with an escape hatch

Verified: **G-01 ("stale-`PENDING` ownership") is still open** and the README/release text says **"consequential Miniapp business writes stay disabled until G-01 is fixed and accepted"** . It has been open across v0.1.3, v0.2.1 and v0.2.11 — it is not version-specific.

CHASE's entire core loop is consequential writes: approval consumption, ledger state transitions, follow-up send, payment allocation. **On v0.2.11, the CHASE loop cannot be built at all.**

The prompt's §2 says: *"Either wait for accepted v0.2.11 or evaluate v0.2.10 with its explicitly documented limitations."* That is wrong — v0.2.10 carries the same G-01 limitation; it is not a fallback.

**Corrections required in the prompt:**
- Delete the v0.2.10 escape hatch.
- Rewrite §9 G1 to: *"G1 is a hard blocking gate. No CHASE implementation card may start until a released framework version (target v0.2.12) closes G-01 and enables consequential business writes. The G-01 fix is a separate owner-commissioned framework deliverable; CHASE's plan may depend on it but must not implement it (per 'Do not modify Miniapp Studio')."*
- Add a one-line determination: **F1 (operator session issuance) is not a CHASE blocker** — CHASE owns its own sessions on T1 `webauth` mechanics — **G-01 is the blocker**.

You are right that the sequencing is: framework closes G-01 → tagged release (v0.2.12) → then commission/execute CHASE.

---

### SB-2 — Resend: "sending-only key" and "bounce/complaint handling" are mutually exclusive through the connector

Verified: the Resend connector forwards only `POST /emails`, `POST /emails/batch`, and `GET /emails/<id>`; **"domains, API keys, contacts, broadcasts, webhooks and the sent-mail list are rejected with 403 whatever the key's permission"**; and **"reading delivery status needs a full-access key, because Resend refuses status reads for sending keys"** .

The prompt's §4 Resend requires both *"Sending-only credential scoped to CHASE's verified domain"* and *"Delivery, bounce and complaint event processing"*. The notification worker cannot do both through the connector.

**Fix — pick one and put it in the prompt:**
- **(a) Recommended:** Resend webhooks land on a narrow public HTTPS route on Core, verified by the Resend signing secret (outside the connector); connector key stays sending-only. Only option that satisfies both "real" and "sending-only".
- **(b) Defer** bounce/complaint from the POC; use `GET /emails/<id>` with a full-access key, or omit delivery-status reads entirely.

---

### SB-3 — No component in the locked D9 topology can make a model call; this is a hole, not an investigation item

Verified: Connectors are **Sprite-scoped** — "Gateway requests must originate from inside a running Sprite — Fly.io identity headers identify the calling Sprite, and the connector's access policy is checked against it" . Core is a **Fly Machine** and cannot call Sprite connectors. The personal Agent Sprite has **only** the Core connector. The Provider Worker is declared **"no LLM."** Therefore **nothing in D9 can call a model.**

The prompt flags this as a Phase 0 investigation ("Recommend the simplest architecture… Flag any unresolved owner decision explicitly"). Right instinct — but it leaves the implementation agent to invent the answer under a seven-day clock.

**Pre-decide D10:**
- Add a **Trusted Inference Worker Sprite** (model connector only — no business logic, no decisions; authenticated schema-constrained requests from Core; serves chat and, if needed, embeddings), **or**
- Extend the Provider Worker to proxy inference (reword "no LLM" to "no decision-making; inference proxy only").

**Pin embeddings before implementation:** the Pinecone connector can "generate embeddings or rerank results with Pinecone's hosted models"  — so embeddings can come from the Pinecone connector via the Provider Worker, but **the model and vector dimensions must be fixed and recorded**, or the index will be mis-dimensioned.

---

### Design gaps to close in the plan (non-blocking, but must be named)

- **DG-1 — No public ingress component is defined for provider callbacks.** Gmail push (Pub/Sub), Stripe billing webhooks, and Resend delivery webhooks all need a public HTTPS route. Core (Fly Machine) can host a narrow signed route — the prompt should name it, specify per-provider signature verification, dedup keys, and rejections. **For Gmail specifically, recommend skipping push entirely:** the scheduled-wake model already chosen (automation wakes Sprite → Core fetches Gmail History since last `historyId`) avoids Pub/Sub setup and fits the seven-day POC.
- **DG-2 — Automation provisioning credential and timezone immutability.** Creating/running automations needs a Fly token with start/stop/exec on the Sprite ; name the trusted provisioning identity that holds it (never a personal Sprite). Timezone cannot be changed in place — the automation must be delete+recreate on a tenant timezone change ; state the idempotent reconciliation.
- **DG-3 — Stripe connector path scope must be verified, not assumed.** The community Stripe connector "reads payments, invoices, and subscriptions and manages products, prices, and discounts" . Checkout Session and Subscription creation may or may not be in its allowlist — Phase 0 must test the exact paths CHASE needs (customer create, checkout session, subscription create). Webhooks do not come through the connector.
- **DG-4 — Audit honesty.** "Audit records for every approval and consequential external action" — v0.2.11 has no tamper-evident hash chain. State plainly: records are append-only, not tamper-evident, until the framework adds it.
- **DG-5 — Box connector type.** Verify whether Box is first-party or a custom API connector, and that its `allowed_endpoints` covers folder create / upload / download / list for the paths CHASE uses.

---

### What the prompt gets right (keep as-is)

- Phase 0 verification before design; refusal to invent framework APIs or assume capabilities.
- D1–D9 locks carried through, including the Resend/Gmail identity split and "Stripe connector is CHASE billing, not customer reconciliation."
- Synthetic-fixture discipline for customer payment reconciliation in the POC.
- G1–G9 acceptance gates with "never report a mock as a live success."
- Seven-day POC vs post-POC productionization split; honest Gmail OAuth-verification gate.
- "Do not claim absolute leak prevention."

---

### Approval condition

Approval is granted once the prompt is amended to:

1. **Make G1 a hard precondition** with **v0.2.12 (close G-01)** as the named framework deliverable, and remove the v0.2.10 fallback.
2. **Resolve the Resend webhook/status contradiction** (pick option (a) or (b)).
3. **Pre-decide the inference path (D10)** and pin the embedding model/dimensions.
4. **Add the public-ingress design gap** and the automation-provisioning credential/timezone notes.

With those four amendments the plan can be commissioned — and not before the v0.2.12 framework release closes G-01.