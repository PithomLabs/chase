# Architect decision — Drafting reliability + replay-check resilience

Status: APPROVED FOR IMPLEMENTATION. No structural blockers in the proposed direction.
Release/recording status: NO-GO until the exact final build passes Owner manual acceptance.

## Executive decisions

1. Make the sendable customer draft deterministic. Do not make free-form model generation the sole path to a sendable email.
2. Keep replay authority in Core, backed by the shared durable database. Make consumption idempotent for one exact logical invocation so a lost response can be retried safely.
3. Replace the cumulative-only three-failure evidence limit with consecutive-failure protection plus a separate hard per-run budget.
4. Prove the behavior locally before another deployment. Do not use repeated live deployments as the test loop.

## 1. Drafting reliability

Use a deterministic, versioned draft composer for the substantive customer-facing message. It should assemble the subject and body from validated Promise Ledger state, selected correspondence facts, and verified evidence. Amounts, dates, contractual terms, dispute status, payment claims, and requested next actions must come from those typed facts—not free-form model invention.

Keep the current Meta model and temperature 0 for this release. Do not raise the 4096-token cap and do not add more free-form retries: neither addresses a generation loop, and both can increase latency/cost. Defer an OpenRouter switch until a separate local benchmark demonstrates a material advantage; a provider migration now adds risk without removing the need for deterministic output constraints.

Prompt/input reduction is useful but secondary: pass only the correspondence and evidence facts selected as relevant, preserving provenance. Do not drop relevant evidence merely to shorten prompts.

The LLM may be retained only for a narrow, non-authoritative optional wording slot (for example, a brief tone sentence). Give that slot a small explicit output/byte budget. Keep at most the existing single retry for finish_reason=length; on a second length result, timeout, malformed output, or budget/schema violation, omit the optional slot and use deterministic wording. Model failure must not block a valid deterministic draft or alter its substantive claims.

## 2. Replay-check resilience

Core remains the sole replay authority; do not move authority into Provider Worker memory or create a second per-worker replay ledger.

A consume request must identify one immutable logical invocation, bound to the signed token identity (JTI), operation, tenant/run context, and a canonical request fingerprint. Persist the first decision/receipt atomically in the shared database. A retry of that exact invocation after a timeout or lost response returns the same decision/receipt. Reuse with a different operation, invocation, tenant/run binding, or request fingerprint remains rejected. “Same token + same operation” alone is too broad; it must be the same invocation.

Provider Worker may retry only transient transport failures/timeouts and retryable 5xx responses, at most twice, using the identical invocation key and within one overall deadline (not a fresh full timeout for each attempt). Do not retry authentication, authorization, or validation 4xx responses. Ensure duplicate delivery of the same invocation cannot execute the underlying provider side effect twice; use the same logical invocation identity for provider-operation idempotency. A repeated consume response is not permission to repeat business work.

## 3. Evidence recovery bound

The current cumulative-only limit of three failures is too brittle: intermittent infrastructure failures can exhaust it despite successful evidence work between failures.

Use both:
- Stop after three consecutive transient infrastructure failures; a successful evidence operation resets this consecutive counter.
- Retain a hard lifetime ceiling of six transient failures per run, plus the existing overall workflow deadline, so intermittent flapping cannot continue indefinitely.

Only transient replay/transport/5xx failures consume these recovery counters. Missing evidence, unverifiable documents, ambiguous governing terms, expired credentials, and authorization/policy failures remain explicit fail-closed outcomes; they are not retried as transient infrastructure faults. Preserve diagnostic reason codes without logging tokens, message bodies, or sensitive evidence.

## 4. Local-first proof and release gate

Implement and prove this without deploying:
- Unit tests for deterministic draft composition, byte budgets, source provenance, and every fallback path.
- Host/workflow integration tests against local PostgreSQL 18 using the seeded Acme corpus. Verify the same input produces the same substantive draft and that no unsupported amount, date, term, or payment assertion appears.
- Replay tests for first consume, lost response after commit, exact retry returning the original receipt, mismatched invocation rejection, concurrent duplicate requests, transient timeout/5xx retries, and no duplicate provider side effect.
- Evidence-cycle tests for consecutive reset, the hard per-run ceiling, and non-retryable business/policy failures.
- A repeatability run of at least 50 local seeded draft attempts: 50/50 must produce a valid persisted reviewable draft within the declared byte budgets. Inject length-twice, timeout, malformed, and over-budget optional-model results; none may prevent deterministic draft completion. Record model fallback frequency and latency separately.

Do not deploy until the local gates pass. Then use one fresh, Owner-signed deployment digest for the final build. Verify the live services and observe the reconciliation/evidence workflows. The Owner must manually complete Start review → draft → Approve & Send through Resend on that exact build and confirm the persisted sent result and Completed UI state. Any UNKNOWN send remains fail-closed; never blindly resend. Video capture is authorized only after that manual acceptance succeeds.

## Decision

GO: implement this focused reliability work under the normal plan → architect review → Owner signature → deployment authorization process.

NO-GO: do not record the demo, and do not claim acceptance, until the exact deployed build passes the Owner's manual end-to-end test.
