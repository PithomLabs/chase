

Structural blocker

**I cannot approve this plan as written.**



The memory synchronization correction is sound, and the PostgreSQL K6→K5 transaction, API preservation, adversarial tests, and release gates are approved.

There is, however, one unresolved flaw in the central safety guarantee.

### **The provider-boundary check is still a race**

The plan checks the fence immediately before `call.Cap.Call`.&#x20;

Pasted markdown(20261226-194033).md



But consider this sequence:

1. Worker A checks generation 1 successfully.
2. A is paused before `Cap.Call`.
3. Worker B adopts generation 2 and proceeds.
4. A resumes and invokes `Cap.Call`.

The check and external call are not atomic. Lease-renewal cancellation makes this less likely, but does not eliminate the race. A stale worker can still issue a provider request after takeover.

### **Required resolution**

Before implementation, the design must establish one of these guarantees:

- **Provider-enforced fencing:** the provider rejects requests carrying an older ownership generation.
- **Durable send serialization:** a worker obtains an exclusive send permit, and takeover cannot issue another provider call while the previous permit could still result in an external action. Recovery must reconcile or quarantine ambiguous outcomes rather than blindly resend.

Add a deterministic test that pauses Worker A *after its successful final fence check but before the provider invocation*, lets B take over, and proves the selected mechanism prevents the stale send.

The existing no-send-marker and reservation-release tests do not prove this scenario.&#x20;

Pasted markdown(20261226-194033).md



**Everything else is approved.** Do not weaken the stale-owner safety requirement simply to make the current tests pass. Once this one invariant has a credible implementation and test, the plan is approved for v0.2.12 remediation.