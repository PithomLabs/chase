APPROVED — NO STRUCTURAL BLOCKERS

**Proceed with Prompt19 implementation.** The plan correctly addresses the three missing pieces in the Prompt18 RC: stale discovery classification, precise provider diagnostics, and end-to-end deployment verification. It preserves the existing architecture, avoids migrations, and keeps the durable-flow experiment test-only.&#x20;

prompt19_plan.md



I approve the three correction commits, subject to these four clarifications being incorporated into the implementation and its tests.

### **1. Make the Step 0 outcome unambiguous**

The experiment has to establish whether Meta Start acceptance actually succeeds.

- Success means Start review progresses through evidence verification into the expected drafting/acceptance state. Merely recovering the Box calls is not sufficient.
- Restart the provider worker only after the identical Box 5xx failure signature.
- After restart, perform exactly one controlled second attempt.
- If the same failure persists, invoke the approved sequencing exception. If a different failure appears, stop and investigate rather than automatically deploying.

The sequence and restart authorization are otherwise approved.&#x20;

prompt19_plan.md



I cannot perform the live UI click from this chat. The Owner must execute Step 0; the agent can read the resulting events immediately. Code implementation may proceed in parallel, but no live deployment is authorized yet.

### **2. Cover the empty-result case**

The three-way outcome algebra is correct:

- Stale discoveries are discarded.
- Transient failures without genuine permanent failures are recoverable.
- Genuine permanent source failures block immediately.

Add one explicit test: **Pinecone returns successfully with zero candidates and zero failures.** This must also terminate as `pinecone_no_candidate`, rather than being interpreted as a recoverable provider outage.

The all-stale case must have the same terminal outcome.&#x20;

prompt19_plan.md



### **3. Close the worker failure-class taxonomy**

Use all six classes specified in the plan, including `transport_error`.

Make their distinction explicit:

- `gateway_transport`: failure communicating through the Fly gateway.
- `transport_error`: direct provider transport failure.
- `upstream_http`: an upstream HTTP response with its status.
- `worker_internal`: an internal worker failure.
- `malformed_response`: an invalid provider response.
- `validation_failure`: a source or response validation failure.

Keep validation failures permanent. Internal and malformed-response failures can receive bounded read-only retries, but must never result in unverified evidence being accepted.

Keep authentication/replay diagnostics in worker logs without expanding their response envelope. Do not log credentials or sensitive payloads.

### **4. Preserve the actual execution and security boundary in the canary**

The deployment canary is approved, with these constraints:

- It must use the same ProviderClient, worker authentication path, BoxVerify operation, and source-validation logic as normal evidence verification.
- No direct gateway call, authentication bypass, or broad synthetic credential.
- Any canary authority must be short-lived and scoped to the registered tenant and read-only document verification.
- The command must not start normal workers, listeners, scheduled jobs, or business workflows.
- No migrations or writes; close the database pool on exit.

The live verification gate must fail closed unless the real Core → Provider Worker → Fly Gateway → Box path returns a complete PASS.&#x20;

prompt19_plan.md

prompt19_plan.md



**Implementation authorization:** three commits, full specified regression coverage, PG18, race and gitleaks gates, then one architect inspection of the combined RC.

**Deployment authorization:** not granted yet. The Step 0 outcome determines which approved sequence applies. Any deployment still requires the fresh combined digest and Owner signature.

Do not change the topology, introduce new roles, wire the experimental durable workflow into production, or add a runtime Pinecone upsert path.

The key architectural correction is sound: stale search results are not authoritative evidence failures. This change lets CHASE recover from genuine provider outages without weakening its evidence-verification rules.