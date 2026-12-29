# Prompt 15 Plan — Meta integrated test first, then OpenRouter config swap

Status: PLAN ONLY. No implementation until Owner approval.
Diagnosis source: `plans/prompt14.md`. Owner decisions: Meta billing is
now configured; test Meta first; then add OpenRouter
(`https://openrouter.ai/api/v1`) as the alternative LLM provider.
OpenRouter model default `deepseek/deepseek-v4.1-flash-1214`, but
whatever `live.env` already specifies takes precedence for all
inference env vars.

## Already verified (2026-12-29, sanitized probes from inference sprite)

- `POST https://api.meta.ai/v1/chat/completions` with the deployed key
  and model `muse-ember-1.1` → **HTTP 200**, response model
  `muse-ember-1.1`, 1 choice, usage present. Meta billing gate cleared.
- `GET /v1/models` → 200; `muse-ember-1.1` listed.
- Remaining Meta blocker is only the endpoint path: deployed
  `INFERENCE_BASE_URL=https://api.meta.ai` makes the worker call
  `/chat/completions` → 404.

## Precedence rule (applies to both phases)

`live.env` effective values (profile file + `keys/` fill-ins via
`LoadEffectiveValues`) are authoritative for inference config:

live.env → secrets task → sprite `service.env` → worker `os.Getenv`
(`INFERENCE_BASE_URL`, `INFERENCE_API_KEY`, `INFERENCE_MODEL`).

No code path overrides these with hardcoded provider values
(`NewLiveInferenceOps` env fallback reads the same vars;
ownerconfig defaults only fill blanks at init). Owner edits to
`live.env` take effect at the next digest + secrets + deploy. Provenance
records source labels per key; changing a value does not need re-adopt
unless the key is newly introduced.

## Phase A — Meta integrated test (round 8, config-only, no code change)

1. One-line local config edit (non-secret): `live.env`
   `INFERENCE_BASE_URL=https://api.meta.ai` →
   `https://api.meta.ai/v1` (worker then calls
   `/v1/chat/completions`). Model and key lines unchanged.
2. Fresh round-8 plan digest → Owner review + browser signature →
   secrets → deploy → verify + sprite restart proof + healthz.
   (Skip provision/seed; skip migrate unless plan requires — schema
   unchanged, but migrate task is harmless/no-op at v7; follow the
   established round sequence.)
3. Owner Start review acceptance on Meta: approval screen, or typed
   drafting diagnosis if anything else fails.

## Phase B — OpenRouter swap (round 9, only after Phase A outcome known)

1. Owner creates an OpenRouter API key in the browser and places the
   value into `live.env` `INFERENCE_API_KEY` themselves (same pattern
   as `NEON_API_KEY`; agent never sees or handles the key in chat).
2. Model selection with live.env precedence: if Owner has set
   `INFERENCE_MODEL` in `live.env` to a chosen OpenRouter ID, that
   value wins untouched. Otherwise the proposed default is
   `deepseek/deepseek-v4.1-flash-1214`. Intended final lines are
   reported to Owner for confirmation before digest:
   `INFERENCE_BASE_URL=https://openrouter.ai/api/v1`, model as above.
3. Pre-digest validation from this machine (key read from `live.env`
   in-process, never printed): `GET https://openrouter.ai/api/v1/models`
   → confirm chosen model ID is listed (IDs only). If the deepseek
   default is not listed, stop and surface listed alternatives.
4. Fresh round-9 digest → Owner signature → secrets → deploy →
   verify + sprite proof + healthz.
5. Owner Start review acceptance on OpenRouter.

Rollback for either phase: revert the three `INFERENCE_*` lines in
`live.env` to the previous provider's values under a new digest
(round 10+). Config swaps are per-provider selectable, one active
provider at a time; no fallback logic in code.

## Contingencies (need separate approval/code round if triggered)

- OpenRouter requires attribution headers beyond the current client
  (e.g. `HTTP-Referer`/`X-Title`): currently not sent; only pursue if
  probes or live runs show rejection for missing headers.
- Any provider response-shape deviation from the OpenAI-compatible
  contract `LiveInferenceOps` already enforces (strict JSON schema
  decode, bounds) — classification/persistence behavior from prompt13
  applies unchanged (permanent vs transient by typed code).

## Out of scope

Dual-provider automatic fallback in code; provider changes beyond
base URL/key/model config; inference backend rewrite; always-on
sprites; replay instrumentation.
