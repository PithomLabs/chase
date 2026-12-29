# Prompt for the Architect — Drafting reliability + replay-check resilience

## Where we are

CHASE RC is deployed live (`chase-core.fly.dev`) through digest
`63c6c37b…` plus inference-retry digest `6e643305…`. Step 0 is
fully resolved: the sweep fenced the stuck workflow and finalized
the legacy UNKNOWN send (Gmail had rewritten its Message-ID;
sent-mail search with exact body verification reconciled it).

The remaining blocker is the Owner manual acceptance test
(Start review → draft → Approve & Send via Resend). Two
intermittent failure modes are blocking drafting:

## Failure 1 — inference_token_limit (drafting generation loops)

- `inference_token_limit` = provider `finish_reason="length"` at
  our `MaxInferenceTokens=4096` output cap (Meta endpoint, model
  `muse-ember-1.1`, temperature 0).
- Normal successful drafts are tiny: body ~858 chars,
  explanation ~515, limitations ~236 (≈400 tokens total).
- Evidence (live run events):
  - `run_677d9e6f…` 08:54 drafting **succeeded**; same inputs on
    the next cycle 08:58 exhausted the cap → blocked.
  - Retry-once in `LiveInferenceOps.Infer` deployed (digest
    `6e643305…`, commit `73da67b`).
  - `run_065507f1…` 09:49 drafting: both attempts exhausted the
    cap back-to-back (37s) → blocked. Evidence had passed.
- So the model nondeterministically loops to the cap on this
  prompt (9 correspondence messages + 3 verified evidence
  passages). Raising the cap only lengthens loops.

## Failure 2 — replay_unavailable during evidence search

- The provider worker validates each Core token by POSTing to
  Core `/internal/service-token/consume` (`HTTPReplayChecker`,
  6s timeout, **no retry**). Transport/5xx → `ErrReplayUnavailable`
  → worker 503 `replay_unavailable` → evidence step transient
  failure. (Not Pinecone itself; the label `c0:pinecone_query/…`
  is the calling step.)
- Workflow bound: `MaxRecoverableEvidenceCycles = 3` failed
  evidence events **cumulatively per run** (successes don't
  reset). `run_7eaab083…` exhausted it at 09:39 despite two
  successful searches/drafts interleaved.
- Contributing factors: Core latency under workflow bursts and
  today's repeated deploy rollouts dropping in-flight callbacks.

## Constraints / non-negotiables

- Owner-operated acceptance must pass on the exact build that
  will be recorded; video capture only after acceptance.
- No blind resend of customer sends; UNKNOWN stays fail-closed.
- Every deploy needs a fresh Owner-signed digest; zero-CLI for
  the Owner (browser actions only).
- Demo recording is imminent — reliability must be demo-grade
  (single-take), not coin-flip.

## Questions for you

1. **Drafting reliability:** bounded-output prompt contract
   (explicit byte budgets + tightened retry), prompt/input
   reduction (correspondence/evidence truncation), temperature
   change, cap raise, more retries — or swap the inference
   model to OpenRouter (Owner deferred this earlier; Meta is
   demonstrably loop-prone here)? What do you recommend, and
   what would you measure to prove it before recording?
2. **Replay resilience:** is a bounded retry of the consume
   callback safe given single-use semantics, or should Core
   consume become idempotent for same-token/same-op retries
   (lost-response problem)? Any better placement of the replay
   authority?
3. **Evidence cycle counter:** cumulative-failure bound (3/run)
   vs consecutive-failure bound — is cumulative the intended
   semantics?
4. **Any structural alternative** we are missing for drafting
   (e.g. deterministic draft composition from verified evidence
   with LLM only for narrow slots), rather than free-form
   generation retries?

Please give a GO/NO-GO recommendation and a concrete plan; we
will implement under the usual plan → approval → digest loop.
