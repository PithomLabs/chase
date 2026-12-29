# Plan — Drafting reliability + replay resilience + evidence bounds

Status: PLAN ONLY. Implements the architect decision in
`plans/todo.md` (deterministic composer, idempotent replay
consume, consecutive+ceiling evidence bounds, local-first proof).
No implementation/deployment until Owner approval of this plan;
no deploy until local gates pass; recording NO-GO until Owner
manual acceptance on the exact final build.

## 1. Deterministic draft composer (Core, `handleAgentDraft`)

Replace free-form LLM drafting as the source of the sendable
draft. The handler already loads every input the composer needs
in its read transaction: invoice (number, amount_minor,
currency, due_date, payment_state, collection_state), client
(name, contact email), verified evidence refs (Box file/version/
page/passage), and case correspondence (≤8 snippets).

Composer output (subject/body/explanation/limitations, versioned
template `composer-v1`), all substantive claims from typed facts:

- **Subject:** `Re: <latest correspondence subject>` when a
  client subject exists, else `Re: Invoice <number> — payment
  follow-up`. Deterministic from loaded facts only.
- **Body sections:**
  1. Optional tone slot (see below) or deterministic greeting.
  2. Reference block: invoice number, formatted amount
     (minor→major + currency), due date, payment/collection
     state — verbatim typed values.
  3. Position paragraph: canned sentence per `collection_state`
     (known states mapped; unknown state renders a neutral
     factual sentence naming the recorded state, never invented
     terms).
  4. Evidence: per verified ref (in resolved order, excerpt
     capped at 500 chars): attributed quote
     `— Box <file>@<version> p.<page>: "<excerpt>"`. Quotes,
     not paraphrases; provenance preserved.
  5. Correspondence acknowledgment listing referenced client
     messages by ID/date/subject.
  6. Requested next action: canned per payment/collection
     state mapping.
  7. Deterministic closing with client name.
- **Explanation:** counts (correspondence N, verified evidence
  M, stale discarded if known), composer version, tone-slot
  used/fallback flag.
- **Limitations:** fixed text stating the draft is composed
  from recorded invoice state, correspondence, and the listed
  Box-verified passages; notes any excerpt truncation.
- Byte budgets enforced in composer: body ≤ 4096 bytes,
  subject ≤ 256 (existing `ValidateInferenceResponse` caps
  reused). Output validated by the same schema validator and
  persisted through the existing proposal transaction
  (PayloadDigest binding unchanged).

### Optional LLM tone slot (non-authoritative)

- Purpose `draft_tone_opening`; prompt contains only invoice
  number, client first name, and collection state.
- Per-request output cap: add optional `MaxTokens` to
  `InferenceRequest` (0 = global 4096; slot uses 128), plumbed
  to the chat body's `max_tokens`; slot text byte-capped at
  256 and single-sentence validated (no newline, no figures
  asserted — reject if it contains digits/currency symbols).
- Existing single `length` retry in `Infer` applies. ANY slot
  failure (length twice, timeout, malformed, over-budget,
  digit-bearing) → omit slot, deterministic greeting used.
  Slot failure NEVER blocks the draft (removes the
  `agent_inference_failed` drafting block for composer path;
  `ClassifyDraftErr` permanent drafting failure now only from
  composer/schema/persistence errors).

## 2. Idempotent replay consume (Core authority, durable)

Migration `000010_service_token_consumptions`:
`(tenant_id, token_id, invocation_key, audience, operation,
request_fingerprint, receipt_id, created_at, expires_at)`,
PK `(tenant_id, token_id, invocation_key)`, UNIQUE
`(tenant_id, token_id)` (one token = one logical invocation).

- `store.ConsumeServiceTokenInvocation(ctx, pool, tenant, jti,
  audience, op, invocationKey, fingerprint, expiresAt)`
  `(receiptID string, fresh bool, err)`: single INSERT …
  ON CONFLICT DO NOTHING; on conflict read the stored row:
  invocation_key + fingerprint match → return stored receipt
  (idempotent replay); any mismatch → rejected error.
- Handler `/internal/service-token/consume`: after claims
  verification, require `invocation_key` + `request_fingerprint`
  (400 if absent); fresh → 200 `{consumed, receipt_id}`;
  replay-match → 200 `{consumed, receipt_id, replayed: true}`;
  mismatch → 401 replay error; store error → 500.
  Tenant/JTI/audience/op come from verified claims, never body.
- Worker `HTTPReplayChecker.Check` gains invocation identity:
  `invocationKey`/`fingerprint` derived in `serviceClaims` from
  audience+operation+raw request body hash (identical bytes on
  retry). Bounded retry: ≤3 attempts total, one overall 15s
  deadline, 250ms→500ms backoff, retry ONLY transport errors
  and 5xx/429; 4xx never retried. Lost-response-after-commit
  retries safely via Core idempotency.
- Side-effect safety: all replay-guarded worker ops are reads
  (Pinecone query, Box verify, Stripe read, inference
  generation) — duplicate delivery cannot repeat a customer
  send (send path is the separate approval/receipt transaction,
  untouched). Old nonce table/functions left in place unused
  by this handler.

## 3. Evidence recovery bounds

In `recordEvidenceTransientFailure` (events are the counter):
- consecutive = failed evidence events (`searching|verifying`)
  after the last completed evidence event in the run;
- total = all failed evidence events in the run;
- exhausted when consecutive ≥ 3 **or** total ≥ 6
  (`MaxConsecutiveEvidenceTransientFailures=3`,
  `MaxEvidenceTransientFailuresPerRun=6`, replacing the single
  cumulative-3 constant).
- Only transient classes consume counters (unchanged call
  sites); business/policy failures keep existing fail-closed
  blocked paths. Diagnostics stay code-only (no bodies/tokens).

## 4. Local-first proof (no deploy until green)

- **Composer unit:** determinism (same inputs → byte-equal
  substantive draft), provenance (amounts/dates/states appear
  only from typed fixtures; no unsupported assertion strings),
  budgets (max refs/messages stay within caps), fallback paths
  (slot length×2/timeout/malformed/over-budget/digit-bearing →
  deterministic draft intact, flag in explanation).
- **Replay:** store PG tests (first consume, exact retry →
  same receipt, fingerprint/invocation mismatch rejected,
  concurrent duplicates → one fresh + same receipt);
  worker tests (lost-response-after-commit retry succeeds,
  op side-effect counter == 1, 4xx not retried, retry budget
  respected).
- **Evidence bounds:** host tests crafting event sequences —
  success resets consecutive; 6th total failure blocks despite
  resets; non-transient failures unaffected.
- **Repeatability (architect gate):** golden-world integration,
  50 seeded draft attempts with injected slot failures
  (length×2, timeout, malformed, over-budget rotating) →
  50/50 persisted reviewable drafts within budgets; log
  slot-fallback frequency + latency percentiles in test output.
- Focused suites + race + vet + gitleaks. Full PG18 suite only
  if the gate set leaves host/store behavior unproven locally
  (per Owner direction on suite necessity).

## 5. Release sequence (unchanged gates)

Commits per item → push → fresh digest (migration 000010) →
architect signature review → Owner signature → preflight →
migrate → secrets → deploy → verify → Owner manual acceptance
(Start review → deterministic draft → Approve & Send via
Resend → Completed) → only then Playwright capture. No
recording before acceptance; UNKNOWN remains fail-closed.
