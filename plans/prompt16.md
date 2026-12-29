# Prompt 16 — Draft fails internal_error: reasoning model exhausts 1024-token budget

Status: ROOT CAUSE IDENTIFIED (provider-side probes). Fix scope proposed;
architect review requested before implementation. No code changed yet.

## Live evidence (run_ed336a71d8dd01fe, round 8, 2026-12-29 08:53 PST)

- Cycle 1: preflight ✓ (9 eligible), evidence ✓ (3 verified),
  `proposal.drafting running` → `failed`:
  `inference temporarily unavailable (internal_error); will retry`.
  Agent log: `stage=draft code=internal_error http_status=502`.
- Cycle 2 (lease reclaim): evidence blocked
  `[c0:pinecone_query/replay_unavailable]` → terminal
  `evidence_check_unavailable` (known intermittent token-consume class,
  deferred P1; not addressed here).

## Sanitized probes (from chase-inference-worker, shape/timing only)

Realistic draft-sized payload (system prompt as in code, ~6.2KB user,
temperature 0):

| max_tokens | Result |
|---|---|
| 1024 (deployed) | HTTP 200 in ~4.3s, `finish_reason=length`, **content empty**, usage: completion 1024 = **reasoning 1024** |
| 4096 (probe only) | HTTP 200 in 5.7s, `finish_reason=stop`, valid JSON `{subject,body,explanation,limitations}` (987 bytes), usage: completion 1724 = reasoning 1516 + answer |

`muse-ember-1.1` is a reasoning model: hidden reasoning tokens count
against `max_tokens`. At the deployed cap of 1024
(`MaxInferenceTokens`, `internal/providers/inference_contract.go`, sent
as `max_tokens` in `LiveInferenceOps.Infer`), reasoning alone exhausts
the budget, content is empty, strict JSON decode fails, and the generic
error maps to worker code `internal_error` → Core transient
`proposal.drafting failed` event (prompt13 observability working as
designed). Retrying with the same budget deterministically reproduces
empty content; temperature is 0.

Endpoint path (/v1), billing, model ID, sprite networking, token
consume for inference, and draft persistence are all confirmed working.

## Proposed fix scope (architect to confirm sizing)

1. Raise `MaxInferenceTokens` 1024 → 4096. Output still bounded by
   response validation (body ≤32KB, subject ≤256B, strict closed JSON),
   so the larger completion budget does not weaken output bounds; it
   only funds reasoning + answer. Cost per draft rises accordingly
   (observed ~1.7k completion tokens for a realistic draft).
2. Budget coherence review: `liveClient` timeout is 20s
   (`live_backends.go`); observed 4096-budget generation ~5.7s for a
   ~1.2k-token prompt, but worst-case reasoning at cap could approach
   or exceed 20s. Agent lease is 60s (`AgentLease`) and a full cycle
   (context + evidence + sprite wakes + draft) already took ~53s to
   the failure point in cycle 1. Architect to set: inference client
   timeout and/or agent lease so draft completion fits inside the
   lease with headroom, or accept reclaim-before-draft-complete risk.
3. Optional classification refinement: `LiveInferenceOps` currently
   discards `finish_reason`; empty content from `finish_reason=length`
   is budget exhaustion (transient at same budget, permanent-class
   only in effect), while malformed JSON is a schema failure. Decide
   whether to surface these distinctly (safe codes only) or keep the
   current generic mapping after the budget fix makes exhaustion rare.
4. Tests: `LiveInferenceOps` unit coverage for length/empty-content
   handling at the new cap (fixture responses, no live calls);
   golden path unchanged (local ops unaffected by cap).

## Sequencing with prompt15

Phase A (Meta integrated test) cannot pass drafting until this fix
lands (round 9 code + digest). Phase B (OpenRouter swap, prompt15)
remains after a passing Meta Start review; OpenRouter/deepseek
reasoning characteristics are unknown and the same budget question
should be re-probed there before its digest.

## Acceptance (unchanged)

Owner Start review reaches the approval screen with a verified,
evidence-backed response drafted by the live model.
