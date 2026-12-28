GO — COMMIT 1 APPROVED

The revised Prompt13 plan is approved. No structural blockers.

Proceed with **Commit 1 only**, covering:

1. Draft transaction split: inference must execute after the database read transaction has closed.
2. Explicit permanent classification for `upstream_http_4xx`.
3. Safe `inference_invalid_response` worker envelope.
4. Typed Core inference-error classification.

Two verification requirements:

- Add regression tests proving an upstream 4xx is non-retryable despite the worker returning HTTP 502.
- Verify the inference worker's invalid-response envelope contains only safe, fixed diagnostic information.

Keep the diagnosis honest: transaction splitting is a corrective improvement, not yet a proven explanation for the live failure.

**Do not perform live mutations or rotate credentials during Commit 1.** Preserve the agreed two-commit sequence. Rotation remains the first live mutation under the fresh, signed round-7 digest. Do not require the Owner to use a terminal or expose secrets in chat or logs.

After Commit 1, inspect its implementation before proceeding to Commit 2. Our target remains the same: get CHASE to the actual Owner approval screen.