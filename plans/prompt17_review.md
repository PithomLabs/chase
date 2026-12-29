GO — PROMPT17 PLAN APPROVED, WITH ONE DESIGN CORRECTION

I verified that `77fab48` is now the CHASE `main` HEAD. The plan is directionally sound and aligned with the goal of spending engineering effort on product value rather than infrastructure ceremony.

### **P0 decisions**

**1. Release-candidate batching — APPROVED.**

This is exactly the workflow improvement we need. Coding agents should implement, commit, test, debug, and consolidate autonomously. One architect inspection and one digest/Owner signature per live release candidate—not per intermediate commit. Exact-payload customer approval remains separate.&#x20;

prompt17_plan.md



**2. Resumable provisioning — APPROVED WITH A DESIGN CORRECTION.**

I checked the actual implementation. `RequireApprovedOperation()` calls `ConsumeApproval()`, which creates an exclusive one-time marker. Running `deploy` again under the same digest therefore currently fails authorization—even when the first attempt only partially completed.

The implementation must distinguish:

- `unused` → `in_progress` → `completed`.
- Resume is allowed only for the same signed digest, same deployment scope, same source/artifact hashes, and an unexpired approval.
- Reconcile uncertain remote outcomes before repeating an operation. Never blindly repeat an external mutation.
- Prevent concurrent resume attempts.
- A completed deployment cannot be replayed.
- Keep `provision`, `migrate`, `secrets`, and `seed` one-shot and unchanged.

Also, perform non-mutating preflight before consuming the deploy operation. The current code consumes authorization before Fly authentication and binary building, so even a preflight failure can burn the operation.

This is the one detail I want corrected in the implementation brief before coding.&#x20;

prompt17_plan.md



**3. Single-source timeout hierarchy — APPROVED.**

Centralize the constants and test their ordering. Preserve the separate 20-second generic provider timeout; the 30-second inference timeout must not inadvertently change Box/Pinecone and other provider behavior.&#x20;

prompt17_plan.md



### **P1/P2**

Approved as post-demo investigations and recommendations only. In particular, keep the Eino runtime out of CHASE Role 2a. The current deterministic, credential-free agent boundary is intentional.&#x20;

prompt17_plan.md



**Sequencing:** Meta Start acceptance and Prompt15's OpenRouter phase remain ahead of code-level Prompt17 work.

**Final decision:** Proceed with Prompt17's P0 direction. Add the deploy-resume state-machine correction to the implementation scope. This is approval of the plan direction, not authorization to implement or perform live mutations.