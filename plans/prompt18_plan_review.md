APPROVED — NO STRUCTURAL BLOCKERS

Prompt18 is architecturally sound. **Approve Phase 1 for implementation, and approve Phase 2 strictly as a test-only spike.**

The reclaim-based recovery is the right first move. It reuses the existing run ID, lease expiry, and fresh run-scoped token rather than changing the agent token model. The retry work is correctly limited to read-only provider operations. The durable workflow is appropriately deferred until the spike demonstrates that it fits.&#x20;

prompt18_plan(1).md

prompt18_plan(1).md



I require three clarifications to be reflected in the implementation and its tests:

1\. **Honor&#x20;**`Retry-After`**&#x20;across lease reclaim.** The plan accepts headers up to five minutes, but the Kernel retry cap is five seconds and the fallback is the existing 120-second lease. A provider asking us to wait longer than the remaining lease could therefore be called again too early. Preserve the provider's minimum wait across reclaim, preferably by extending the existing `lease_until` to at least `now() + retryAfter`. This does not require a new table or token-model change. Test the case where `Retry-After` exceeds both five seconds and the remaining lease.&#x20;

prompt18_plan(1).md

prompt18_plan(1).md



2\. **Make the K=3 definition consistent.** The decision says three recoverable transient failures, followed by terminal blocking on the fourth. The validation section instead says persistent failure across K cycles becomes terminal. I recommend retaining the explicit decision and implementation formula: three recoverable failures, fourth failure terminal. Make the tests demonstrate that exact boundary.&#x20;

prompt18_plan(1).md

prompt18_plan(1).md



3\. **Enforce transient-only recovery strictly.** With zero verified candidates, recovery is permitted only when *every* candidate failure is transient. A mixture of transient Box errors and permanent version/hash/passage failures must block immediately. Do not reuse the current “any transient failure” classification as the recovery decision. Add an explicit mixed-failure test.&#x20;

prompt18_plan(1).md

prompt18_plan(1).md



One further observation, not a blocker: evidence search still holds a database transaction across provider calls. Keep the 35-second overall bound intact in Phase 1 and avoid expanding the transaction's lifetime. Revisit separating provider I/O from database transactions in a later hardening pass.&#x20;

prompt18_plan(1).md



**Everything else is approved as written.** Preserve the sequencing: Meta Start acceptance and Prompt15 Phase B before deployment; Prompt17 RC batching for implementation; one architect inspection and one fresh digest at the release boundary. No Studio repository changes, no security weakening, and no production wiring of the Phase 2 workflow without a separate decision.

The objective is that a transient Box outage becomes an automatically recoverable execution event—not another Owner intervention.