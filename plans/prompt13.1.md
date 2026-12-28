**GO for Commit 2, with two required corrections to Commit 1's classification included before completing it.**

I inspected `5580cd1` directly on GitHub. The commit is now the `main` branch head.

### **What I approve**

**1. Transaction split — correct.**

The database read transaction now commits before `Inference.Draft()` is called. The one-connection-pool regression test is particularly valuable: it tests the actual architectural property we wanted, rather than merely testing that the handler returns successfully.

**2. Upstream 4xx retry fix — correct.**

The implementation correctly uses the worker error code rather than assuming the outer HTTP 502 means a transient failure.

**3. Invalid-response envelope — correct.**

The fixed `{error, code}` response and exact-keys test are good. No inference response content is exposed.

### **Two corrections required**

**A. Local response validation must be classified as permanent.**

In `handleAgentDraft`, Core calls `providers.ValidateInferenceResponse(out)` after receiving the worker response.

However, most validation errors from that function are ordinary errors, not typed provider errors. `ClassifyDraftErr()` consequently classifies them as `transport_error`, which is transient.

That contradicts our decision that invalid inference responses are permanent.

Introduce a typed invalid-response sentinel and ensure Core classifies it as `agent_inference_failed`. Add a regression test for a locally rejected inference response.

**B. Complete the HTTP status fallback.**

`ClassifyDraftErr()` currently treats only HTTP 400 and 422 as permanent when it receives a plain `ProviderHTTPError`.

Other un-enveloped 4xx statuses, such as 401, 403 and 404, currently fall through as transient.

Make the fallback consistent with the agreed policy: permanent client-side 4xx failures, with explicitly transient timeout/rate-limit cases such as 408 and 429. Test the boundaries.

### **Commit 2 scope**

Proceed with the already-approved work:

- Observable drafting lifecycle.
- Typed transient failure events, without terminally blocking the run.
- Guarded terminal persistence for permanent failures.
- Visible event details in the UI.
- Structured, safe agent-loop logging.

No additional infrastructure or provider changes.

**One verification note:** I reviewed the pushed source and diff, but did not execute the tests myself; no push-triggered GitHub Actions run was returned for this commit.

APPROVED TO PROCEED

Keep the two corrections in scope, preserve commit history, and do not perform live mutations or credential rotation yet. We inspect Commit 2 and its gates before generating the round-7 digest.

We're making good progress. The draft path now has a meaningful architectural correction; the next commit should make failures understandable instead of allowing another silent cycle.