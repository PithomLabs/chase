# Architect inspection request — combined RC (prompt18 + prompt19 + V1 + E1–E4)

Please inspect the combined release candidate on `main` and reply
APPROVED / APPROVED WITH CORRECTIONS / REJECTED with line-level
findings. This RC is destined for ONE Owner-signed deployment digest
(after your inspection) covering: code, migration 000008, and the
secrets op flipping `CHASE_GMAIL_SEND_MODE` from `option-a` to
`resend` (+ `CHASE_DELIVERY_FROM` on Core, matching the Notification
Worker's `RESEND_FROM`).

## Commits

Prompt18 evidence resilience: `76b8486`, `cb77313`, `5410bcf`, `91bdca2`
Prompt19 stale/worker-diagnostics/canary: `4a685d4`, `fd6e4a9`, `e784f74`, docs `8b4df72`, `1c85de4`
V1 dashboard recurring-cycle: `cc44a59`
E1 sender-bound approval v2 + migration 000008: `a45575a`
E2+E3 EmailDelivery capability + Resend adapter + threading ingest: `3a423e1`
E4 sweep finalize/reconcile/fencing: `0f630b6`

Plan of record: `plans/video_demo_plan.md` (REVISED v3) as amended by
your three corrections in `plans/todo.md`, all implemented:
(1) stuck v1 workflow canceled/fenced unconditionally by the sweep
(action stays UNKNOWN when unresolved; reconciler continues);
(2) RFC Message-ID in its own typed columns/fields, ThreadID stays
provider-native only; (3) Resend 24h idempotency retention declared
in adapter guarantees AND enforced in the capability (no dispatch
after expiry; 409/unclassified → UNKNOWN, known rejections →
NOT_APPLIED).

## Verify in particular

1. EmailDelivery boundary: business logic calls only the neutral
   capability; Resend executes only in the Notification Worker
   (`customer.send` re-verifies tenant claim, canonical digest,
   configured From, provider/mode, idempotency key before invoking
   the adapter; no business decisions, no LLM).
2. Approval binding completeness: From (+display), provider, mode,
   adapter version, recipients incl. CC/BCC, subject, text/HTML,
   deterministic Message-ID (`chase-<proposalID>@<from-domain>`),
   In-Reply-To/References — one derivation at creation/dashboard/
   bind/apply; flow requests built from the approved payload.
3. Gmail split: legacy reconciler is read-only search (Core);
   corpus fixture sender is scope-guarded (`chase.corpus.fixture`),
   audited, unreachable from approval/customer paths; no `option-a`
   send mode remains (allowlist validation fails closed).
4. UNKNOWN discipline: adapter outcomes explicit; malformed success
   → UNKNOWN; provider IDs + RFC Message-ID persisted at first
   availability and never overwritten with empties (upsert CASE);
   sweep finalizes provider_applied without provider recall and
   reconciles id-less legacy UNKNOWNs via `rfc822msgid:` search;
   workflow always fenced.
5. Step 0 disposition: post-deploy expectation is sweep
   reconcile-search for `act_...@chase.local` (derived legacy
   Message-ID), finalize on found, cancel the stuck v1 workflow
   either way; UNKNOWN stands if not found. No blind resend anywhere.
6. Migration 000008 safety (additive columns only) and digest v2
   (no pending approvals exist to invalidate).

## Known residuals (assess acceptability)

- Receipt-loss root cause (Step 0: provider applied, Flow receipt
  never landed) is not isolated in Studio internals; E4 recovery
  makes the failure mode self-healing without kernel changes.
  Capability outcome logging now records applied/unknown/
  not-applied + retention events for future diagnosis.
- Resend Message-ID retrieve is best-effort: when Resend exposes no
  RFC Message-ID, the caller-supplied ID stands (declared
  `SupportsMessageIDInput: false`).
- Worker-side Resend credential posture (gateway-attached,
  domain-scoped sending key) is platform configuration to confirm
  at deploy; no key material exists in any env file or repo.
- Corpus fixture sender retains live Gmail sends for Owner-controlled
  demo accounts by explicit Owner decision (fixture generation,
  not customer mail); see `docs/decisions.md`.

Gates at inspection time: full PostgreSQL 18 suite, race on touched
packages, vet, gitleaks — results in the handoff message.
