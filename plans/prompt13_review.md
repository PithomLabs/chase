PROMPT13 — APPROVED WITH REQUIRED CLARIFICATIONS

This is meaningful progress. More importantly, **Prompt12 has now passed two important parts of the actual live golden path.**

According to your live run evidence, all eight cycles successfully completed:

- Gmail retrieval: 9 messages.
- Correspondence preflight: 9 eligible messages.
- Pinecone search: 4 candidates.
- Box verification: 3 verified documents.

That confirms the correspondence identity fix and evidence-verification path are working in the deployed arrangement. The remaining blocker is downstream.

I reviewed `plans/prompt13.md` and the relevant source code at `7414ede`.

## **1. Diagnosis: substantially correct, with one distinction**

I independently confirmed three things in the code:

1. `handleAgentDraft` holds a Neon read transaction open while calling the external inference worker.
2. The agent's `Run()` loop discards `ExecuteRun` errors without logging them.
3. The inference worker has no useful per-request diagnostic logging.

These are real engineering deficiencies.

However, I would distinguish the confirmed failure location from the suspected underlying cause:

**Confirmed**

The execution path is failing to complete the drafting stage successfully, and the system lacks sufficient diagnostics to explain why.

**Plausible but unproven**

Holding a database connection during inference causes connection-pool pressure or contributes to replay failures.

**Still unknown**

Whether the actual failure is an inference-provider timeout, worker transport error, token consumption failure, invalid response, or another downstream problem.

Therefore, I approve transaction splitting as a corrective improvement, but I would not describe it as a proven root-cause fix.

## **2. Four mandatory additions to Prompt13**

**A. Correct inference retry classification.**

I found an additional bug that Prompt13 should address.

The inference worker maps upstream HTTP 4xx errors into a worker HTTP 502 response with the code `upstream_http_4xx`.

However, `retryableProviderCode()` currently falls through to checking the outer HTTP status. Because that status is 502, it incorrectly classifies the upstream 4xx as retryable.

That means a permanent inference rejection can cause the same reclaim loop we're trying to eliminate.

Require explicit classification:

| Error class                | Treatment |
| -------------------------- | --------- |
| `upstream_http_4xx`        | Terminal  |
| Invalid inference response | Terminal  |
| `inference_empty_response` | Terminal  |
| `upstream_http_429`        | Transient |
| `upstream_http_5xx`        | Transient |
| Timeout / transport error  | Transient |
| `replay_unavailable`       | Transient |

Use the typed worker error code, not the outer HTTP status alone. Introduce a safe `inference_invalid_response` envelope where necessary instead of returning unstructured 502 errors.

**B. Make drafting an observable lifecycle.**

Record `proposal.drafting` as running before calling inference, then completed on success.

On failure:

- Record a safe, typed failure classification.
- Persist diagnostics outside the transaction that failed.
- Use a bounded detached context for diagnostic persistence.
- Keep transient errors retryable.
- Use guarded terminal persistence for permanent errors.

Never record raw provider response bodies, prompts, credentials or tokens.

**C. Make the UI actually display the diagnosis.**

There is a frontend gap: the current `eventsCard()` renders the step and status but does not render `ev.detail`.

Also, `BlockedMessage()` does not yet have an `agent_inference_failed` message.

Therefore, merely recording a typed event will not satisfy Prompt13's acceptance criterion.

Require an appropriate safe user-facing message for permanent inference failures and visible diagnostic status for transient ones. Avoid presenting a transient retry as a terminal failure.

**D. Log safely in the agent loop.**

I agree with logging `ExecuteRun` failures, but I would not simply print arbitrary `err.Error()` values.

Require structured logging containing the run ID, operation/stage, safe error code and HTTP status where available. Never log prompt contents, provider response bodies or tokens.

## **3. Approved implementation scope**

I would retain the five principal tasks from Prompt13:

1. Split draft preparation into a short database read transaction followed by inference outside the transaction.
2. Classify and persist draft failures at Core.
3. Terminal-block permanent inference failures only.
4. Log agent execution failures safely.
5. Add tests covering the transaction boundary, error classification, event persistence, UI diagnosis and golden path.

Add the four clarifications above to that scope.

Explicitly deferred: always-on inference worker, broad replay instrumentation, inference-provider changes, and unrelated infrastructure improvements.

This remains a focused P0 exercise, consistent with our north star.

## **4. One separate security matter**

The disclosed Neon migration password appearing in a local log should be treated as a credential exposure. I recommend rotating it promptly rather than leaving it indefinitely.

Have the coding agent handle rotation and secret-consumer updates through the secure machine-to-machine workflow. Verify the new credential works and the old one no longer authenticates. Do not put the password in chat or logs. Treat this as a separate authorized secret-management action.

## **Final architectural judgment**

I would not interpret this as another major architectural failure.

The work so far has established that:

- Prompt12 solved the actual correspondence-identity mismatch.
- Evidence discovery and Box verification are functioning live.
- We have isolated the next failure to drafting.
- We now have a concrete, bounded implementation target.

**Prompt13 is approved with the four mandatory additions.** Preserve the architecture, keep the scope narrow, and do not start another live review until the drafting fix has been deployed and verified.

A fresh deployment digest and Owner signature are still required before live mutations. My review was read-only; I have not changed source or deployed anything.

Our next milestone is unchanged: **reach the actual CHASE Owner approval screen with a verified, evidence-backed response.**