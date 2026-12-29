# Prompt 14 — Inference drafting fails upstream_http_4xx (round 7 live diagnosis)

Status: ROOT CAUSE IDENTIFIED. Two layered provider-configuration issues,
neither in the draft pipeline logic. Needs Owner billing action plus a
config fix under a fresh digest. Architect review requested.

## Live evidence (run_478a17b3eec1982a, 2026-12-29 08:12–08:13 PST)

Golden path now reaches drafting and fails visibly, as designed:

- gmail.retrieving completed (9 messages)
- correspondence.preflight completed (9 eligible)
- evidence.searching completed (4 candidates)
- evidence.verifying completed (3 verified)
- proposal.drafting running → **blocked**
  `agent_inference_failed [upstream_http_4xx]`
- Agent sprite log: `WARN agent run execution failed
  run_id=run_478a17b3eec1982a stage=draft code=upstream_http_4xx
  http_status=422`

## Sanitized provider probes (from inside chase-inference-worker)

Configuration in the sprite: `CHASE_INFERENCE_MODE=live`,
`INFERENCE_BASE_URL=https://api.meta.ai` (empty path),
`INFERENCE_MODEL=muse-ember-1.1`, API key present.

Minimal diagnostic calls (status + sanitized error fields only):

1. `POST /chat/completions` (what the code constructs from the current
   base URL) → **HTTP 404**.
2. `POST /v1/chat/completions` → **HTTP 402**
   `error.code=billing_not_configured`,
   `error.type=billing_error`,
   message: billing verification failed; the team must resolve a
   billing issue in the Meta AI billing console.
3. `GET /v1/models` → **HTTP 200**, 12 models listed;
   **`muse-ember-1.1` is listed** (configured model ID is valid).

## Root causes

1. **Endpoint path (config):** `LiveInferenceOps` appends
   `/chat/completions` to `INFERENCE_BASE_URL`. The configured base has
   no version prefix, so calls hit `/chat/completions` → 404 → worker
   maps to `upstream_http_4xx` envelope → Core permanent
   `agent_inference_failed`. Correct base is `https://api.meta.ai/v1`
   under the current code contract.
2. **Billing (provider account, Owner action):** with the correct path,
   completions are rejected HTTP 402 `billing_not_configured`. The Meta
   AI team behind the API key has an unresolved billing issue. This is
   fixable only by the account Owner in the Meta billing console
   (browser); no code or config change on our side bypasses it.

Model ID, API key presence, sprite networking, token consume, and the
draft pipeline itself (tx-split, classification, persistence, logging,
UI) are all confirmed working by the evidence above.

## Questions for the architect

1. Confirm the endpoint fix layer: config-only
   (`INFERENCE_BASE_URL=https://api.meta.ai/v1`, round-8 digest +
   secrets + deploy) vs code-side normalization in `LiveInferenceOps`
   for empty-path bases. Config-only preserves the generic
   OpenAI-compatible contract; code normalization is provider-specific
   convenience. Recommendation requested.
2. Operability: 404 (routing) and 402 (billing) both surface as
   `upstream_http_4xx`. Should the worker envelope distinguish safe
   upstream status classes (e.g. `upstream_http_402` billing vs
   `upstream_http_404` not found) so the UI/logs separate config
   errors from account errors without leaking bodies? Classified
   permanent either way.
3. Sequence: Owner resolves Meta billing first, then round-8 config
   fix + digest + deploy + Start review retest — or config fix first
   so the UI then surfaces the billing class explicitly? Either way
   both are required before drafting can succeed.

## Acceptance (unchanged)

Owner Start review reaches the approval screen with a verified,
evidence-backed response. Until billing is resolved, drafting will
continue to block visibly with the typed cause — by design.
