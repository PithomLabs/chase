# Architecture Decisions

## D8 — CORRECTION (2026-12-29): supersession claim withdrawn

The text previously in this section claimed D8 was superseded on
2026-12-28. Audit on Issue #1 (comment 8194866031) found no
Owner-authored authorization for that supersession in the GitHub
record: the text was introduced by agent-implemented commit
`a45575a` (committer identity is the repo-configured Owner
identity used by all agent commits, so authorship is not
probative), and no Owner-authored Issue #1 comment authorizes
Resend for customer collection email. The supersession claim is
therefore **withdrawn as unsubstantiated**. Original D8 stands
authoritative until the Owner records a supersession decision
themselves: no customer email through the Notification Worker;
customer-facing collection/reply messages use the customer's
authorized mailbox via the Core-owned Gmail send path; Resend is
restricted to CHASE notifications; exact-payload Owner approval
required before any customer send. Note: no Gmail EmailDelivery
send adapter is currently implemented (adapters: Resend, Local),
so customer sending is unavailable until a future candidate
implements and separately authorizes that path. The customer-send
execution path (endpoint, adapter selection, approval flow, approve
route, resend/option-a modes) was subsequently removed from code
under prompt23 P0. The superseded
text follows for historical reference only — do not rely on it:

Decision D8 ("no customer email through the Notification Worker")
is superseded for application-originated transactional/customer
email. The complete approved delivery intent is bound into the
approval digest (sender incl. display identity, provider, mode,
provider config/version, recipients incl. CC/BCC, subject, text/HTML
body, deterministic RFC Message-ID, threading headers), and the
send executes only inside the Notification Worker behind
`POST /v1/resend/customer-send`, which re-verifies the authenticated
tenant context, the canonical digest, and the configured sender
before invoking the provider adapter. Core remains the sole
authority that decides whether a send is approved; the worker makes
no business decisions. Provider credentials stay in worker custody
(gateway-attached); none exist in Core, Role 2a, or the Provider
Connector Worker.

## EmailDelivery is provider-neutral; Gmail is reconciliation-only

CHASE business logic calls one provider-neutral EmailDelivery
capability; vendors (Resend first, Postmark/SendGrid later) are
replaceable adapters selected by validated configuration, never
named by workflows, approval logic, or the Promise Ledger. New
sends exist only in `resend` and `local` modes; `option-a` is
removed as a send mode. Gmail OAuth/vault code remains in Core
strictly behind the legacy reconciliation interface (search/get for
pre-existing Gmail effects) — it is not an EmailDelivery adapter
and cannot send. RFC Message-ID is a typed identity distinct from
provider-native thread IDs everywhere (`rfc822_message_id` columns,
neutral contract fields).

## Corpus fixture sender is separate fixture generation (2026-12-28)

The 14-message demo corpus is synthetic correspondence generated
from Owner-controlled Gmail accounts, not customer communication.
It remains on a dedicated `CorpusFixtureSender` transport in Core,
guarded by its own authorization scope (`chase.corpus.fixture`),
never exposed through EmailDelivery or the customer-send workflow,
with every attempt audited against its corpus delivery row.

## UNKNOWN discipline

Ambiguous provider outcomes (timeouts, concurrent/duplicate
provider responses, unclassified 4xx) become UNKNOWN and are never
blindly resent. Provider IDs and the RFC Message-ID are persisted
the moment they are durably available and never overwritten with
empty values. Reconciliation establishes APPLIED, or NOT_APPLIED
only on authoritative provider absence semantics; inconclusive
lookup remains UNKNOWN. Resend idempotency retention (24h) is an
adapter-declared guarantee: CHASE never assumes provider-side
deduplication after it expires.
