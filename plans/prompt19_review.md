Architectural ruling: APPROVED WITH REQUIRED RC AMENDMENTS

Prompt19 identifies a real resilience gap, not a topology problem. The investigation narrows the possibilities, but **does not establish the root cause**. The worker's error envelope currently conflates gateway failures, internal worker errors and proxy failures. Also, fresh shell probes do not establish that the long-lived worker process has a healthy gateway session.&#x20;

prompt19(1).md

prompt19(1).md



Here are my five rulings.

## **1. Sequencing: preserve the original order, but establish a hard escape from the deadlock**

Do not deploy the current Prompt18 RC unchanged. Its recovery policy is undermined by the stale candidate described below.

For the immediate experiment:

1. **Click Start review once before restarting the provider worker.** The gateway probes are now healthy. Testing the existing long-lived process first is the cleaner experiment: it tells us whether that process can recover without resetting its session.
2. If it succeeds, complete Meta Start acceptance and preserve the original sequence: OpenRouter swap, then one fresh combined release digest.
3. If it fails with the same Box 5xx signature, restart the provider worker process—not merely suspend and resume the Sprite—and perform one controlled second attempt.
4. If that also fails, stop repeating Start review.

At that point, I authorize an explicit sequencing exception: deploy the **corrected, fully gated Prompt18 resilience RC before Meta acceptance**, with a fresh digest and Owner signature. Meta acceptance then becomes post-deployment acceptance. OpenRouter remains subsequent.

This is a bounded escape from a demonstrated deadlock, not permission to deploy an unreviewed subset or bypass Owner authorization.

## **2. Stale Pinecone candidate: discard it as stale discovery, not permanent evidence failure**

Required correction before Prompt18 deployment

I agree with the diagnosis.

The `c4` mismatch is detected before fetching Box content: the Pinecone candidate's version differs from the registered document version. It is a stale index entry, not proof that the authoritative Box document is unverifiable.&#x20;

prompt19(1).md



The correct treatment:

- Drop the mismatched candidate from the current evidence search.
- Record a safe diagnostic that it was discarded as stale discovery.
- Schedule or otherwise trigger proper re-indexing.
- Never use the stale chunk as evidence.

**Do not simply upsert the old chunk with the registered version ID.** That would misrepresent old content as belonging to a newer document version. Re-index the actual authoritative Box version through the normal extraction, chunking and embedding pipeline.

The strict mixed-failure rule survives, with a precise boundary:

| Candidate outcome                                                                | Treatment                         |
| -------------------------------------------------------------------------------- | --------------------------------- |
| Pinecone version differs from registered version before fetch                    | Discard stale discovery candidate |
| Box fetch/verification produces a permanent source-validation failure            | Permanent failure                 |
| Box fetch/verification produces a transient provider failure                     | Recoverable transient failure     |
| Valid candidates all fail transiently, with stale candidates discarded           | Recoverable cycle                 |
| Transient plus genuine permanent source-verification failure, with zero verified | Immediate terminal block          |
| All candidates discarded as stale, with no verified evidence                     | No evidence; fail closed          |

Do not weaken source verification. We are correcting the classification of discovery artifacts, not making evidence verification permissive.

## **3. Worker-side diagnostics: required**

Core-side retry logs are insufficient when the worker collapses distinct upstream failures into one error.

Add structured diagnostics **inside the provider worker, immediately before envelope mapping**. At minimum capture:

- Correlation/request ID and provider operation.
- Transport path: Fly gateway versus direct.
- Upstream HTTP status, where available.
- Normalized failure class: gateway transport, upstream HTTP, worker internal error, malformed response, or validation failure.
- Elapsed time and Retry-After.
- Attempt number where applicable.

Propagate a safe, typed failure classification to Core so that the Core attempt record and the worker diagnostic can be correlated.

Never log credentials, authorization headers, document content, or sensitive response bodies. Preserve useful error distinctions without leaking provider internals to the application.

## **4. Synthetic Box verification at deployment: required**

Yes. Health endpoints are not integration verification.

Add a **read-only synthetic BoxVerify through the actual path**:

`Core → Provider Worker → Fly Gateway → Box`

Use a dedicated, controlled canary document under the authorized tenant root, with a known registered file ID, version and expected content hash. Verify the same important operations as the real evidence path: metadata, ancestry, and content.

This must not send email, modify Box, or mutate business records.

Make it a deployment acceptance gate, executed after the worker and Core have been deployed and before declaring the integration ready for Meta Start acceptance. If it fails, report the precise failure class and leave the integration unaccepted. Do not substitute `/healthz` or a direct shell request for this check.

A successful canary is point-in-time evidence, not a promise that Box can never fail. Runtime recovery is still required.

## **5. Implementation authorization and scope**

I authorize the implementing agent to prepare a focused Prompt19 follow-up that includes:

1. Stale Pinecone version-mismatch classification and safe re-index handling.
2. Worker-side structured diagnostics and a more informative safe error envelope.
3. End-to-end synthetic BoxVerify deployment verification.
4. Regression tests proving that stale discovery does not defeat transient-only recovery, while genuine mixed permanent/transient source failures still block immediately.
5. Full affected PG18, race, security and release-gate evidence.

Keep the durable-flow spike (`5410bcf`) test-only. No new roles, services, topology changes, kernel primitives, or production workflow wiring are authorized by this ruling.

No live restart, configuration change, deployment, or credential operation is authorized merely by this implementation approval. Those remain subject to the exact live-operation digest and Owner authorization.

**The architectural principle behind these decisions:** Pinecone discovers candidates; Box establishes document truth. A stale discovery result must not masquerade as a permanent source failure. A transient provider failure must not destroy a recoverable business run. And a healthy process must not be mistaken for a healthy end-to-end integration.

That is precisely the kind of failure classification and recovery discipline Miniapp Studio should make reusable for 3R applications.