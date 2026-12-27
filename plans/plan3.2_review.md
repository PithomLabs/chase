**NOT APPROVED YET — one structural blocker remains.** The durable send-permit design is directionally correct and resolves the check-then-call race, but its PostgreSQL implementation conflicts with the existing lease-renewal mechanism.

### **The problem**

`WithSendPermit` holds the K6 row lock throughout `Cap.Call`. Meanwhile, `startRenewal` renews that same K6 row every `lease / 3`, with a timeout of `lease / 3`.

With the current five-second lease, a provider call lasting roughly 1.67 seconds or longer can cause the renewal to block behind its own worker's send permit. The renewal then times out, marks ownership lost, and cancels the attempt—even though the worker still legitimately owns the send permit.

That breaks normal long-running provider calls. See the existing [renewal implementation](https://github.com/PithomLabs/miniapp-studio/blob/3a92249cc6c1cdba2941d073502ece7bf3b9a1f1/kernel/minirun/lease.go?utm_source=chatgpt.com).

### **Required correction**

Coordinate renewal with the send permit:

1. Suspend or otherwise coordinate lease renewal while the worker holds the permit. Do not interpret the expected row-lock contention as ownership loss.
2. When acquiring the permit, verify that the lease is still valid and the generation still matches.
3. Before releasing the K6 row lock, refresh `lease_until` transactionally, so the owner has a fresh renewal window when normal renewal resumes.
4. Preserve cancellation and bounded transaction cleanup on every exit path.

Add a PostgreSQL 18 test holding a send permit beyond `lease / 3`. It must prove that A's renewal does not falsely fail, B cannot adopt during the send, A completes, and B subsequently replays without another provider call.

**Everything else is approved:** atomic K5/K6 transitions, memory synchronization, the API compatibility boundaries, recovery semantics, adversarial coverage, and release discipline.

Once this renewal/permit interaction is resolved and tested, **the plan is approved for v0.2.12 implementation**.