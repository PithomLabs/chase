# EmailDelivery adapters

CHASE business logic calls one provider-neutral contract
(`providers.EmailDeliveryRequest/Response` via the Studio
`CapabilityMutatingEffect` `chase.email.delivery`). Vendors are
adapters behind that contract, selected by validated configuration
at bind time (`app.EmailDeliveryDeclaration(mode)`). Changing the
configured provider requires an adapter plus configuration — never
a rewrite of approval, Promise Ledger, workflow, or UI logic.

## Guarantees are declared, never assumed

Every adapter implements `Guarantees()`:

- `IdempotencyRetention` — how long the provider honors the
  idempotency key. Resend: 24h (enforced: the capability refuses to
  dispatch after expiry and records UNKNOWN). Local fake: none.
- `ReconcileByProviderID` / `ReconcileByMessageID` — supported
  lookups. Resend: provider ID only (404 for a known-format ID is
  authoritative absence). Local fake: Message-ID search.
- `SupportsCustomHeaders`, `SupportsMessageIDInput` — Resend
  accepts custom headers but generates its own Message-ID, so
  caller-supplied Message-ID is best-effort (declared unsupported
  as a guarantee; the provider-returned value wins when retrieved).
- `ClassificationDoc` — the adapter's status→outcome table.
  Resend: 400/401/403/404/422/429 → NOT_APPLIED (known rejections,
  request not processed); 409 (concurrent or key-reuse) and 5xx →
  UNKNOWN; anything unclassified → UNKNOWN.

Unsupported features return explicit inconclusive/unknown outcomes —
never simulated success.

## Adding Postmark or SendGrid

1. Implement `providers.EmailAdapter` (Send/Reconcile/Guarantees)
   in the Notification Worker custody boundary if the provider is a
   live customer-send provider: Core must never hold the provider
   credential. (Resend precedent: narrow worker operation
   `POST /v1/resend/customer-send` + `customer-reconcile`, worker
   re-verifies authenticated tenant, canonical approval digest,
   configured From, provider/mode, and the idempotency key.)
2. Declare the capability idempotency mode/retention honestly in
   `app.EmailDeliveryDeclaration` for the new mode.
3. Add the mode to `CHASE_GMAIL_SEND_MODE` validation
   (`resend|local|disabled|<new>`) and `Host.deliveryBinding`
   (provider id + adapter version constant bound into approvals).
4. Pass the shared conformance suite
   (`providers/emaildelivery_conformance_test.go` patterns):
   applied shape/IDs, conflict→UNKNOWN, timeout→UNKNOWN, known
   rejection→NOT_APPLIED, unsupported reconcile→inconclusive,
   retention boundary, no credential leakage in diagnostics.
5. Do not claim support in docs/UI until the adapter and its
   provider-specific tests exist.

## What is not an adapter

- Legacy Gmail reconciliation (`LegacyGmailReconciler`, Core):
  read-only `rfc822msgid:` search for pre-EmailDelivery Gmail
  effects. Separate interface; cannot send.
- Corpus fixture sender (`CorpusFixtureSender`, Core, scope
  `chase.corpus.fixture`): synthetic demo correspondence from
  Owner-controlled Gmail accounts. Never customer mail, never
  reachable from the approval workflow.
