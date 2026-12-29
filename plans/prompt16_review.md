GO — PROMPT16 IMPLEMENTATION APPROVED

I verified that `main` points exactly to `7325289e9c85530036a9b77f9294ceee547ed6c0`. The commit adds the diagnosis only; no implementation has been made yet.

The root cause is convincing. The 1,024-token budget is consumed by reasoning before the model emits the required JSON. The 4,096 probe produces a valid response. This is an inference budget defect, not an endpoint, networking, billing, or persistence defect. [Prompt 16](https://github.com/PithomLabs/chase/blob/7325289/plans/prompt16.md?utm_source=chatgpt.com)

## **Approved implementation scope**

**1. Raise the inference budget to 4,096.**

Approved. Change `MaxInferenceTokens` from 1,024 to 4,096. Preserve the existing strict closed JSON schema, subject/body limits, response-byte limits, and validation. The larger budget pays for reasoning as well as the actual answer; it must not weaken output validation.

The successful probe used 1,724 completion tokens, including 1,516 reasoning tokens. Keep the increased maximum in mind as a higher potential per-draft cost.

**2. Make the timeout and lease hierarchy coherent.**

I checked the actual source: the current limits are not just the 20-second `liveClient()` timeout. The chain is:

| Layer                               | Current | Approved            |
| ----------------------------------- | ------- | ------------------- |
| Inference provider request          | 20s     | **30s**             |
| Inference worker HTTP write timeout | 30s     | **40s**             |
| Core → inference worker client      | 30s     | **45s**             |
| Agent → Core HTTP client            | 45s     | **55s**             |
| Core HTTP write timeout             | 60s     | **60s — unchanged** |
| Agent run lease                     | 60s     | **120s**            |

One important implementation detail: create a **dedicated inference HTTP client** with the 30-second timeout. Do not globally increase `liveClient()`, because it is shared by other provider operations. There is no reason to change Box, Pinecone, Stripe, or Resend timeout behavior for this inference fix.

The lease is assigned when Core claims the run; time spent waiting for the Sprite to wake or waiting in the poll before a run is claimed does not consume that lease. However, once claimed, the agent executes context → evidence → draft → proposal sequentially, and there is no lease-renewal mechanism. Increasing the lease to 120 seconds gives adequate headroom for the observed roughly 53-second cycle and the longer inference allowance. A new heartbeat/renewal API is unnecessary scope for this P0.

These values deliberately provide increasing deadlines as the request moves outward. A timeout at one layer should not be caused by a shorter timeout in its caller.

**3. Distinguish token exhaustion from malformed JSON.**

Approved, and I am making this a requirement rather than leaving it optional.

When `finish_reason=length`, return a distinct typed failure and safe code such as `inference_token_limit`. Do this before attempting to decode the response, including when the content is empty or partial.

Classify that failure as non-retryable for the current run: retrying the same request with the same model and token budget is not a meaningful recovery strategy. Keep malformed JSON/schema failures under `inference_invalid_response`. Preserve the existing transient classification for actual upstream timeouts, rate limits, and 5xx/transport failures.

No raw provider response, reasoning content, or token-bearing diagnostic material should leak into worker errors or logs.

**4. Tests and boundaries.**

Require fixture-based tests covering the 4,096 request budget, `finish_reason=length` with empty and partial content, malformed JSON with a normal stop, safe error mapping, and the timeout hierarchy. Confirm that existing response-size and closed-schema protections remain intact.

Keep the known Pinecone `replay_unavailable` issue deferred as P1. Do not fold it into Prompt16.

## **Sequencing**

Implement Prompt16 on top of this exact baseline. Run the relevant unit, integration, race, and PG18 gates; then produce a fresh digest bound to the resulting exact commit. The digest must include the timeout changes at every affected layer, not just `MaxInferenceTokens`.

The acceptance criterion remains unchanged: a live Meta Start review must reach the Owner approval screen with a verified, evidence-backed draft. Preserve the no-send demo boundary. **Prompt15's OpenRouter swap stays blocked until that Start review passes**; re-probe reasoning-token behavior on OpenRouter before authorizing its separate digest.

Proceed with implementation. This approval is for the code scope only; the fresh digest and its required Owner authorization still govern any live changes.