## prompt

can we make our codebase more resilient per below? What is the use of Miniapp Studio if not resilient to failures?

Checked — this run never reached drafting. It died at evidence verification:

• Correspondence ✓ (9 messages, 9 eligible from your verified sender)
• Evidence searching found 4 candidates, but verifying against Box failed: 3 candidates box_fetch/upstream_http_5xx (transient provider errors) plus 1 version_mismatch, which the fail-closed summarizer correctly turned into a terminal evidence_check_unavailable at 09:45:23.

The provider sprite was awake and active for ~55s retrying those fetches — this looks like a transient Box/connector cold-start failure wave rather than a logic error (the same evidence step verified 3/3 in every earlier cycle). Per the pre-agreed outcome handling, this is a fresh-run retry case:

Please click Start review again — a new run gets a clean evidence pass, after which drafting will exercise the fixed 4096-token budget for the first time integrated. Tell me when you've clicked and I'll read the events immediately; if the Box 5xx pattern repeats across runs, I'll dig into the provider worker's Box path specifically.


## answer

**Yes. And I agree with the underlying criticism: a transient Box outage should not routinely force the Owner to start an entirely new review.**

Miniapp Studio is supposed to give us reusable reliability mechanisms, not just a framework for running application code. CHASE should retain its fail-closed evidence rules, but distinguish *temporary inability to verify evidence* from *evidence that has been disproven*. We can retry the former without weakening the latter.

The important distinction: **resilience means recovering from transient failures while preserving correctness, tenant isolation, provenance, and approval boundaries—not retrying blindly until something passes.**

## **What I found in the codebase**

I inspected the current CHASE `main` source and the Miniapp Studio v0.2.12 implementation. There are three concrete gaps.

| Area             | Current behavior                                                                       | Problem                                                      |
| ---------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| Provider retries | `ProviderClient.doReadOnly` allows 2 attempts, with a fixed 250 ms delay               | Too little recovery for a temporary provider outage          |
| Evidence search  | 35-second overall deadline                                                             | Several candidate verifications compete for one short budget |
| Run lifecycle    | `handleAgentEvidenceSearch` calls `persistRunFailure` on `ErrEvidenceCheckUnavailable` | A temporary outage becomes a terminal failed run             |

The third is the most consequential. CHASE already handles transient inference failures differently: it records the failure but leaves the run recoverable. Evidence verification should have the same distinction.

The `version_mismatch` is different. It is a stale or inconsistent Pinecone candidate relative to CHASE's registered document. Rejecting that candidate is correct. We must not retry it as though Box were temporarily unavailable.

## **What Miniapp Studio already gives us**

This is where I agree with your challenge.

Miniapp Studio v0.2.12 already includes:

- `kernel/retry`: a typed retry runner with bounded attempts, exponential backoff, jitter, deadlines, and server `Retry-After` support. It distinguishes retryable, terminal, and ambiguous outcomes.
- `t1/durable`: durable, versioned workflow steps, checkpoints, attempt claims, and recovery after interrupted execution.
- **River integration**: worker scheduling and redelivery infrastructure for durable work.

But CHASE is not using those mechanisms consistently. We initialize Studio's durable runtime in `internal/host/host.go`, but our current durable Flow is the Gmail approval/send path. Evidence discovery and verification remain a synchronous, custom HTTP sequence. The Box retry loop is also custom.

**We are leaving useful framework capabilities underused.** That is an architectural integration gap, not a reason to abandon Studio.

## **The resilience improvements I recommend**

I would treat this as a focused resilience release, with these priorities.

**P0 — Stop turning transient failures into terminal failures.**

When Box returns 429, 5xx, timeout, or transport failure:

1. Record a typed transient failure event.
2. Keep the run recoverable instead of calling `FailRunIfActive`.
3. Schedule a bounded retry.
4. Resume the same run when the provider recovers.

The Owner should not need to click Start review again just because Box had a brief outage.

**P0 — Use Studio's retry policy for read-only provider calls.**

Replace the fixed two-attempt/250 ms policy with `kernel/retry.Runner`.

Keep the policy explicit and bounded. Obtain a fresh run-scoped Core token for every attempt, honor Box's `Retry-After`, and preserve the overall execution deadline.

Retry only safe read operations such as Box verification and Pinecone queries. Never generalize this into blind retries of uploads, Gmail sends, or other mutations. In particular, Gmail's unknown-outcome handling remains untouched.

**P0 — Stop fetching the same Box document repeatedly.**

`SearchEvidence` currently verifies candidates individually. Where several candidates refer to the same registered document and exact version, we should fetch and verify that document once per run, then validate each candidate's page, section, and passage against the verified content.

The deduplication key should include tenant, Box file ID, version ID, and expected content hash. This is a per-run optimization, not permission to trust unverified cached evidence across runs.

**P1 — Move evidence processing into a durable Studio workflow.**

The long-term architecture should look like:

**1. Discover candidates**

Pinecone — candidate discovery only

**2. Verify registered sources**

Box file, version, tenant root, and content hash

**3. Validate passages**

Page, section, and passage verification

**4. Persist verified evidence**

Core-issued, run-scoped evidence references

**Transient provider failure**

Park or reschedule the affected step. Resume from its durable checkpoint; do not restart the entire review.

Studio should own durable scheduling, retries, checkpoints, leases, and recovery. CHASE should own the evidence rules and the decision about whether a particular failure is retryable or terminal.

**P1 — Improve failure diagnostics.**

Capture safe structured information for every attempt: provider, operation, stage, status code, attempt number, elapsed time, retry delay, and outcome. Preserve correlation IDs where available. Never log credentials, document contents, or sensitive provider responses.

We should not assume this incident was definitely a Box cold-start problem until the telemetry establishes that.

## **What must not change**

These improvements must preserve the existing CHASE invariants:

- Pinecone remains candidate discovery, never evidence truth.
- Box remains authoritative for document content and versions.
- Tenant-root, file-version, content-hash, and passage checks remain mandatory.
- Unverifiable evidence never reaches inference or drafting.
- Role 2a stays proposal-only, without database or provider credentials.
- Provider Connector Worker retains Box/Pinecone/Stripe access.
- Approval remains bound to the exact payload. No changes to Gmail send authorization or unknown-outcome reconciliation.

## **My recommendation**

GO — RESILIENCE HARDENING

I would not accept the current "click Start review again" behavior as the intended recovery mechanism. That is a workaround, not sufficient resilience.

The immediate implementation should fix transient evidence failure handling, adopt Studio's retry policy, and deduplicate Box verification. The durable evidence workflow should follow as the next architectural improvement, using Studio rather than creating another CHASE-specific queue or retry framework.

This is exactly the separation we want: **Miniapp Studio handles generic execution resilience; CHASE concentrates on receivables and evidence-backed business decisions.** The agent should prepare one implementation plan covering these changes, with tests proving recovery from repeated Box 503s and proving that stale or invalid evidence still fails closed.