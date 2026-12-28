**Commit 2 is substantially approved. I found one remaining blocker before round 7.**

I inspected the pushed source at `f48a8d5`, including Commit 2 (`b519ffa`), the draft lifecycle tests, error classification, agent logging and frontend changes.

### **What passed my inspection**

APPROVED

- Draft transaction split is preserved.
- Invalid local inference responses are now terminally classified.
- Upstream 4xx and HTTP fallback boundaries are corrected.
- Transient failures produce typed, visible events without failing the run.
- Permanent failures use guarded terminal transitions.
- Provider response bodies are not exposed in failure events.
- Agent logging uses safe structured fields.
- The UI displays event details and distinguishes retrying from terminal failure.

The tests described in your report address the important regression scenarios.

### **One required correction**

In `internal/host/api.go`, `handleAgentDraft` calls:

```go
h.persistRunFailure(...)
```

but ignores its returned error.

That is important because `persistRunFailure` can fail when the guarded database transition or blocked-event write fails.

In that situation, Core currently returns HTTP 422 as though it successfully handled the permanent failure, even though the run might remain active and reclaimable.

**Required fix:**

Check and handle the persistence result. Only return the permanent-failure response when the terminal state and blocked event have successfully committed. Otherwise return a safe persistence-failure response, without claiming the run is terminal.

Add a regression test proving that failed persistence cannot produce a falsely reported terminal result.

### **Minor UI observation**

The event renderer suppresses subsequent `running` events for an already-seen step, while preserving failed events. This is not a deployment blocker, but displaying the latest attempt's running state would make repeated retries clearer.

### **Decision**

ROUND 7 — NOT YET APPROVED

I approve the Prompt13 implementation overall, subject to that one persistence correction.

Afterward, rerun the relevant tests and gates, then we can inspect the final head and generate the fresh round-7 digest.

Your Neon migration-password rotation remains the first live mutation under that signed digest. No live mutations or credential operations have been performed by me.

We're close to the deployment acceptance test now. Let's close this last correctness gap rather than introduce another round of unnecessary engineering.