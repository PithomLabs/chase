NOT APPROVED — DIGEST REVIEW BLOCKED

Restoring the 24-hour expiry was the right correction. I verified commit `c20f6d1b5e62d1216f8a12d1a7da5d98f3421952`: `DefaultPlanTTL` is again `24 * time.Hour`, and plan generation sets expiry to `issued time + 24 hours`. The commit only changes the expiry implementation and its associated test. [Commit](https://github.com/PithomLabs/chase/commit/c20f6d1b5e62d1216f8a12d1a7da5d98f3421952?utm_source=chatgpt.com)

However, **the previous F2 blocker remains unresolved**.

### **1. P0 — Evidence manifest still attests to the wrong execution plan**

The plan and manifest files on `main` have the same Git blob identities as in the previous review. Their contents have not been corrected:

| Check                              | SHA-256                                                            |
| ---------------------------------- | ------------------------------------------------------------------ |
| Actual `prompt10_plan.md`          | `3d0e9dec5a18bbedbf00ab72de3dcc454fcdc373dae732e93e3fe21d844d00de` |
| Manifest's `execution_plan_sha256` | `e3d25852b82f01a2240408e2d13c333860cc98bfc725c67983b5965aadbea897` |
| Actual evidence manifest           | `edde41ca69bba15bf05d434734b6887d82d65f55a5c9c2393c938f39c3432f85` |

The first two values must match. They do not.

The current `deploymentBindings()` implementation explicitly rejects this condition when both files are present. Consequently, generating the plan from the normal repository root should fail. A digest generated despite this mismatch raises an important question: was it generated without both evidence files present, from a different checkout, or by different code? [Builder](https://github.com/PithomLabs/chase/blob/c20f6d1b5e62d1216f8a12d1a7da5d98f3421952/cmd/chase-provision/main.go?utm_source=chatgpt.com) · [Execution plan](https://github.com/PithomLabs/chase/blob/main/plans/prompt10_plan.md?utm_source=chatgpt.com) · [Evidence manifest](https://github.com/PithomLabs/chase/blob/main/plans/prompt10_evidence_manifest.json?utm_source=chatgpt.com)

**Required correction:** update the manifest attestation to the actual execution-plan SHA-256, regenerate the plan from the clean repository root, and produce a new digest. That will supersede `e88fbeb6…`.

### **2. P0 — Rollback preflight is documented but not enforced**

The execution plan makes rollback preflight mandatory before the first mutation. But the current command paths do not enforce that prerequisite:

- `migrate` authorizes the operation and calls `host.MigrateOnly`.
- `secrets` stages service secrets and writes its stage marker.
- `deploy` requires only the migration-ready and secrets-staged markers.
- The `rollback` command explicitly returns `BLOCKED`; there is no automatic rollback snapshot available.

I see no preflight marker or durable write-ahead-journal verification required by these mutation paths.

This is not just a documentation gap. An approved operator can run migration without the CLI proving that the required target inventory, verified Neon restore point, and journal are ready.

**Required correction:** make successful rollback preflight a digest-bound prerequisite for the first mutation. The journal must record the prior state before each mutation, not merely describe the intended rollback procedure. Alternatively, an independently controlled manual process needs durable, auditable evidence and an execution gate that cannot be bypassed.

### **3. P1 — The digest does not yet guarantee the deployed source snapshot**

The builder binds Git `HEAD` and its tree, but does not establish that the working tree is clean. The deployment path builds Sprite binaries and invokes Core deployment from the working directory.

Therefore, a dirty checkout could produce deployed artifacts that differ from the commit/tree represented in the digest.

**Required correction:** reject dirty working trees and deploy from an isolated, immutable checkout or source archive matching the approved commit and tree. [Deployment implementation](https://github.com/PithomLabs/chase/blob/main/cmd/chase-provision/main.go?utm_source=chatgpt.com)

### **4. Verification status**

You report that the touched-package tests pass. I found no associated push workflow run or commit status check through the GitHub repository interface, so I cannot independently verify that test evidence.

The 24-hour TTL restoration itself is confirmed in source. The precise expiry recorded in the generated plan still needs to be checked against its `issued_at` value.

### **What I need for the next review**

Please provide the complete, unmodified `~/.chase/state/live-plan.json` generated for `e88fbeb6078dc46c9460966c5bb607e866a8e293d687d530500ca95733ba6196`. It should contain no secret values; it is needed to verify the exact digest inputs, source/evidence bindings, sender configuration, operations, targets, and expiry.

**Do not sign&#x20;**`e88fbeb6…`**, and do not run rollback preflight followed by mutations under this digest yet.** The 24-hour expiry correction is accepted; the release digest and execution gates are not.

Once the manifest attestation, preflight enforcement, and immutable source-build requirement are resolved, I can complete the architect review. Owner signature and deployment authorization remain separate subsequent steps.