# **CHASE code review: what will break the impasse**

**The main blocker is a correspondence-identity mismatch, compounded by an agent execution loop that does not report some failures back to Core.** The Pinecone replay failure is a second, still-unresolved reliability issue. I would fix those in that order rather than spend another round redesigning Fly deployment or provider topology.

I reviewed the private repository's current `main` at `0d68408a`. That commit adds the planning documents; the application code is still at the `f11999a` baseline. I inspected the relevant agent, Core, Gmail, provider, store and benchmark code, along with `plans/writeup3.md`, `plans/prompt11.md`, `plans/prompt11_review.md` and `plans/todo.md`.

This was a source review only. I did not execute the tests or query the live Neon database, so the live run details below remain based on the database observations you provided in our previous conversation.

## **1. Primary root cause: the trusted sender identity is not the identity used to build dispute facts**

This is the strongest finding.

The current reference scenario defines:

- Client contact email: `billing@acme.test`
- Client-role fixture sender: `billing@acme.test`

The scenario loader uses the declared sender-role address to construct the inbound fixture messages. Consequently, the local reference scenario produces messages whose `From` matches the client's contact email. [Scenario definition](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/benchmarks/scenarios/acme-invoice-dispute/scenario.yaml?utm_source=chatgpt.com#L1-L23) · [Scenario loader](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/benchmark/loader.go?utm_source=chatgpt.com#L450-L558)

Your reported live messages instead have:

owner gmail address

while the client contact email remains:

`billing@acme.test`

The problem is that `buildProposal` does this:

```go
if strings.EqualFold(m.From, c.Client.ContactEmail) {
    facts = append(facts, ...)
}
```

It then returns `no client dispute correspondence found` if no message matches. [Agent proposal construction](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/agent/client.go?utm_source=chatgpt.com#L181-L219)

There are two distinct issues here:

1. A raw RFC email header with a display name will not equal a bare email address. `EqualFold` does not parse it.
2. Even after parsing the header, `gmail address` still does not equal `billing@acme.test`.

The second issue is the material one. Parsing alone will not fix the live workflow.

### **Why the existing Gmail binding does not save us**

The ingestion path is more sophisticated than the proposal builder:

- `messageParticipants` parses `From` and `To` using `net/mail.ParseAddressList`.
- `matchCaseThread` also accepts configured `CHASE_CLIENT_SENDER_EMAILS` addresses when deciding whether a conversation can be associated with a case.
- The corpus sender flow verifies the Google identity and validates that the client-role sender belongs to the configured client-sender list.

[Message parsing and case matching](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/gmail.go?utm_source=chatgpt.com#L160-L270) · [Sender-role validation](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/corpus.go?utm_source=chatgpt.com#L100-L145) · [Sender configuration](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/config.go?utm_source=chatgpt.com#L86-L101)

So a conversation can be accepted and bound to the correct client/invoice using the configured client sender, yet later be rejected by `buildProposal`, which applies a different identity rule.

**That is the core contract inconsistency.**

### **The correct fix**

Do not simply change `client.contact_email` to gmail address.

Core uses `client.ContactEmail` as the destination for the proposed customer-facing email. Changing it to the corpus sender could make the eventual reply go to the wrong mailbox. [Proposal and Gmail recipient construction](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/app/service.go?utm_source=chatgpt.com#L760-L855)

Instead, separate these two concepts:

| Concept                                         | Authoritative source                             |
| ----------------------------------------------- | ------------------------------------------------ |
| Customer's outbound contact address             | `chase_clients.contact_email`                    |
| Authorized inbound client correspondence sender | Verified, connected Gmail client-sender identity |

For the one-client demo, Core should use the verified `mailbox_role='client'` Gmail connection as the authorized inbound sender identity. It should parse the message's `From` header and match it against that verified mailbox. Do not accept arbitrary participants or merely configured email strings as proof of sender identity.

If Gani's account really is the controlled client-role corpus sender, this gives us a safe way to recognize its messages without changing the billing contact address. If it is actually the Owner mailbox rather than the designated client-role sender, the sender-role assignment must be corrected instead. **Do not invent an alias between these addresses.**

For the demo, a tenant-level client sender role can be sufficient. A future multi-client implementation should scope correspondence identities to individual clients rather than treating one tenant-wide sender as every client's identity.

## **2. Move correspondence preflight into Core, before Pinecone and inference**

The current `AgentContext` checks whether *any* correspondence exists. It does not check whether the case contains messages from an authorized client sender or whether those messages contain the facts needed to support a dispute response. [AgentContext](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/app/service.go?utm_source=chatgpt.com#L249-L310)

This means the agent can proceed to evidence search and inference before discovering that it has no usable client dispute facts.

That is wasteful, and it lets the first meaningful business-context failure occur outside Core's durable state machine.

I recommend adding a Core-owned correspondence preflight immediately after Gmail retrieval:

```plaintext
gmail.retrieving
       |
       v
gmail.completed
       |
       v
correspondence.preflight
       |
       +---- no trusted client correspondence
       |          |
       |          v
       |   terminal Blocked
       |
       v
evidence.searching
       |
       v
evidence.verifying
       |
       v
proposal.drafting
```

Core should determine which messages are eligible, using the verified client sender identity, and derive or validate the dispute facts from those messages.

Role 2a can use those facts to construct a proposal, but Core must revalidate the submitted message IDs and their case/sender provenance before accepting the proposal. The current `SubmitProposal` receives dispute facts but does not receive a message-backed correspondence set to independently validate those facts against. [SubmitProposal validation and persistence](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/app/service.go?utm_source=chatgpt.com#L745-L855)

A suitable new blocked reason would be `client_correspondence_unmatched`. It should have a corresponding domain message, UI fallback and persisted event. It should be distinct from `gmail_no_correspondence`, because messages may exist but none may be from an authorized customer sender.

This also avoids paying for a Pinecone search and model call when the necessary business facts are missing.

## **3. Fix the agent's terminal failure behavior**

This is the second half of the impasse.

`ExecuteRun` calls Core for context, evidence search and inference. It then calls `buildProposal` locally. When `buildProposal` returns an error, the agent simply returns that error to its own caller. It never reports the failure to Core. [ExecuteRun](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/agent/client.go?utm_source=chatgpt.com#L125-L174)

The long-running `Run()` loop then backs off and continues polling after **every** `ExecuteRun` error. It does not distinguish permanent business-context failures from transient transport failures. [Agent Run loop](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/agent/client.go?utm_source=chatgpt.com#L238-L283)

Core's polling endpoint allows an expired `claimed` run to be claimed again, retaining the same run ID. The default lease is one minute. [Claim logic](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/store/repository.go?utm_source=chatgpt.com#L307-L329) · [Agent poll handler](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L420-L458) · [Lease configuration](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/config.go?utm_source=chatgpt.com#L90-L101)

That produces the cycle:

```plaintext
Agent claims run
      |
      v
Gmail context retrieved
      |
      v
Pinecone search succeeds
      |
      v
Box evidence verified
      |
      v
Inference succeeds
      |
      v
buildProposal finds no client facts
      |
      v
Agent returns error locally
      |
      v
Run() backs off and polls again
      |
      v
Lease expires; Core reclaims same run
      |
      v
Gmail and evidence stages repeat
      |
      v
A later provider failure becomes the visible blocker
```

This matches the two-cycle pattern you described in the live run.

There is already useful failure handling in Core: the evidence-search handler persists typed failures after rolling back the evidence transaction. The missing behavior is on paths such as local `buildProposal` failure and some draft/inference errors. [Evidence failure persistence](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L552-L618) · [Draft handler](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L620-L697)

### **The necessary correction**

The correspondence preflight should handle the current deterministic failure before the agent starts evidence search.

In addition, establish a general terminal-failure contract:

- Permanent domain/context failures become durable Core Blocked states.
- Transient provider failures get bounded retries of the failed read-only stage.
- Every retry uses a newly minted token.
- An agent must never silently re-run a completed sequence after a deterministic error.
- Terminal state transitions must be guarded so a stale agent cannot overwrite a newer successful result.
- Error details sent to Core must be fixed safe codes, not raw provider messages or arbitrary error strings.

Add tests that prove a failed run cannot be reclaimed and repeated. The current run-retry tests focus on Start-review request IDs and new runs after a failed run; they do not test this agent execution lifecycle. [Current run retry tests](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/run_retry_test.go?utm_source=chatgpt.com#L68-L176)

## **4. Investigate replay-consume latency without weakening single-use tokens**

The replay failure is real in your reported live run, but the cause is not yet established.

The code confirms the following:

- The Provider Worker calls Core's `/internal/service-token/consume`.
- The default HTTP client timeout is six seconds.
- Core verifies the token and then calls `ConsumeCoreTokenNonce`.
- Nonce consumption deletes expired rows and performs an atomic insert.
- The nonce table has an expiry index and a primary key on `(tenant_id, jti, operation)`.

[Replay checker](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/providers/token_replay.go?utm_source=chatgpt.com#L25-L78) · [Core token consumption](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L460-L526) · [Nonce store](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/store/token_nonce_store.go?utm_source=chatgpt.com#L1-L35) · [Nonce migration](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/store/migrations/000003_demo_readiness.up.sql?utm_source=chatgpt.com#L31-L58)

I found an additional architectural risk that deserves attention: Core holds database transactions open while calling external workers.

For example:

- `handleAgentEvidenceSearch` opens a tenant transaction, calls `SearchEvidence`, and `SearchEvidence` calls Pinecone and Box through the Provider Worker.
- The Provider Worker in turn calls back to Core to consume the service-token nonce.
- `handleAgentDraft` similarly performs the external inference request inside a tenant read transaction.

[Evidence handler transaction scope](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L552-L575) · [SearchEvidence](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/app/service.go?utm_source=chatgpt.com#L452-L524) · [Draft handler transaction scope](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/api.go?utm_source=chatgpt.com#L620-L697)

That creates avoidable database connection pressure: a Core request holds a connection while waiting for a worker, and that worker's authentication callback needs another Core database connection. At higher concurrency, this can contribute to pool wait and replay latency. It is a concrete risk, although I cannot claim it caused the reported six-second timeout without live measurements.

### **What to do**

Instrument these boundaries before changing timeouts or schema:

| Measurement                             | Why                                           |
| --------------------------------------- | --------------------------------------------- |
| Core pool acquisition wait              | Detect pool contention                        |
| `/service-token/consume` total latency  | Establish actual endpoint time                |
| Nonce cleanup duration and rows deleted | Detect hot-path cleanup cost                  |
| Nonce insert duration                   | Detect lock/index contention                  |
| Worker replay HTTP latency and status   | Establish where the delay occurs              |
| Provider operation duration             | Separate replay delay from Box/Pinecone delay |

Then split external provider calls from database transactions: read the required data in a short transaction, close it, call the worker, and open a short write transaction to persist results after rechecking the run and source state.

One code-level classification inconsistency should also be corrected. The worker client marks `token_rejected` and `token_replay_rejected` as non-retryable, but Core's evidence classifier currently labels those same codes transient. `replay_unavailable` is the distinct 503 condition that can justify a bounded retry using a fresh token. [Worker retry classification](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/providers/types.go?utm_source=chatgpt.com#L195-L218) · [Core evidence classification](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/app/service.go?utm_source=chatgpt.com#L370-L450)

**Do not weaken nonce single-use, switch to session tokens, or make a speculative replay-schema change.** The existing read-only retry already mints a fresh token per attempt. Measure first.

## **5. Some of the existing green tests are not exercising the live identity contract**

The local fixture masks the mismatch:

- The scenario declares `billing@acme.test` as both client contact and client-role fixture sender.
- The loader uses the fixture sender role when constructing inbound messages.
- The agent compares that `From` against `billing@acme.test`.
- The check succeeds locally.

[Scenario fixture](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/benchmarks/scenarios/acme-invoice-dispute/scenario.yaml?utm_source=chatgpt.com#L1-L23) · [Fixture loader](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/benchmark/loader.go?utm_source=chatgpt.com#L450-L558)

Also, `runBenchmarkPipeline` discards the direct error result from `ExecuteRun` and judges completion by polling the dashboard. That is not enough to establish that all failure paths are correctly reported and terminal. [Benchmark pipeline](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/internal/host/benchmark_runner_test.go?utm_source=chatgpt.com#L27-L65)

The next tests must explicitly model the deployed sender-role arrangement, not just the fixture's convenient address equality.

## **6. Prioritized work to get the demo moving**

I would have the coding agent implement this in the following order.

P0 — fix first

**A. Correspondence identity and Core preflight**

1. Add a shared, strict mailbox parser for inbound `From` headers.
2. Match against the verified and connected client-role sender identity, not `Client.ContactEmail`.
3. Preserve `Client.ContactEmail` as the outbound recipient.
4. Have Core identify eligible inbound client messages and prepare the dispute facts before evidence search.
5. Add `correspondence.preflight` and a durable `client_correspondence_unmatched` Blocked reason.
6. Revalidate the proposed dispute fact source message IDs in Core before proposal acceptance.

**B. Terminal agent failure semantics**

1. Make deterministic context failures terminal in Core.
2. Add authenticated reporting for other permanent agent execution failures that cannot be preflighted.
3. Prevent a terminal run from being reclaimed and executed again.
4. Retry only explicitly transient operations, at their failed stage, with a fresh token.
5. Add tests proving the original error survives and no second execution cycle occurs.

P1 — resolve next

**C. Replay and transaction reliability**

1. Instrument Core nonce-consume timing and connection-pool waits.
2. Separate external provider and inference calls from database transactions.
3. Correct the auth-versus-replay error classification.
4. Verify same-nonce rejection across Core instances, fresh-nonce success, and fail-closed timeout behavior.
5. Make an index or cleanup change only if live measurements justify it.

**D. Preflight and complete golden path**

Before the next live Start review, check:

- Gmail receiver and client-role sender are connected and correctly mapped.
- The required client correspondence is present and bound to the invoice.
- Box's governing SOW is accessible and verifiable by exact file/version/hash.
- Pinecone can return candidates for the demo case.
- The Provider Worker is awake and its replay-consume path works.
- Inference is reachable and correctly configured without making an unnecessary model call.

Then run the complete flow, not just the evidence-search stage:

```plaintext
Start review
    → Gmail correspondence preflight
    → Pinecone candidate discovery
    → Box evidence verification
    → proposal reaches Owner approval
    → exact-payload approval
    → Gmail dispatch
    → send outcome reconciliation
```

Require the actual proposal and approval screen, not just a successful HTTP response. A customer-facing send must still be exact-payload approved, and an ambiguous Gmail send must remain `UNKNOWN` until reconciled.

Finally, prove the current binaries are running after deployment. The restart-after-register fix in `f11999a` addresses the earlier stale-Sprite incident; it does not remove the need for a live Pinecone/Box warm-up probe and individual version checks. `plans/writeup3.md` explicitly documents why health checks alone were inadequate. [Deployment lessons](https://github.com/PithomLabs/chase/blob/0d68408a5c8d6d3f4fb41cdde500fa8384a6eeaa/plans/writeup3.md?utm_source=chatgpt.com#L115-L180)

## **My recommendation**

**Do not start another live deployment round yet.** The next coding-agent task should be the P0 work: fix the sender identity contract and make correspondence preflight a Core-owned, terminal decision. Those two changes address the most likely reason the original run never reached proposal creation.

Then instrument and correct replay-consume reliability before the next live run. The previous deployment fixes should remain intact; there is no reason to reopen the `request_id`, blocked-state Start review, typed evidence diagnostics, or Sprite restart fixes.

One important distinction: the latest live run's `Gani` sender and `billing@acme.test` contact values are still the values you reported earlier, not values I independently queried from Neon. The repository confirms exactly how those values can cause the failure, but the coding agent should verify the current live sender-role identity and message bindings read-only before making any live data change.

**The shortest path is identity correctness → durable terminal behavior → replay observability → full golden-path acceptance.** That is the work I would prioritize now.