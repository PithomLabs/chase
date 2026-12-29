APPROVED — IMPLEMENTATION MAY PROCEED

This revision is approved. The four refinements are incorporated, and the most important product acceptance criterion is now explicit: **you personally test Approve & Send in the deployed application before automated video recording.**&#x20;

rc_digest3_plan(1).md



The scope is right. We are protecting the deployment and demo workflow, not building a general-purpose deployment framework.

### **Two implementation details to preserve**

1\. **Neon retention verification:** Read `history_retention_seconds` from the Neon project settings, rather than assuming it is a branch-record field. For same-branch restoration, the API requires a source timestamp or LSN and `preserve_under_name`; preserve the pre-restore branch state. The restore itself remains outside preflight.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://neon.com\&sz=32)

Neon Docs+2



2\. **Journal failure handling:** The planned ordering correctly checks prerequisites before consuming approval. One residual case needs explicit handling: if the actual durable intent append fails after operation authorization has been consumed, stop without making the external mutation. Do not manually clear the consumed marker; regenerate authorization rather than risk replay.

These are implementation details, not reasons to reopen the architecture or expand the plan.

### **Authorized implementation scope**

Proceed with the planned work:

- Verify-only digest attestation.
- Read-only preflight and digest-bound marker.
- Durable per-target write-ahead journal.
- Git-checkout-only source verification and archive builds.
- Focused tests, PG18, race, vet and gitleaks.
- Commit and push the implementation.
- Review and commit the intentional video-demo review-document change.
- Generate the fresh 24-hour digest and deliver the complete `live-plan.json`.

### **Acceptance remains in this order**

1. Deploy and verify health plus Box canary.
2. **You manually test Approve & Send** using the controlled demo recipient. Verify actual delivery, Email receipt, persisted sent action and completed UI state.
3. You explicitly accept the manual test.
4. Only then run automated Playwright video capture.

**Authorization boundary:** this approves implementation of the plan. It does not sign a deployment digest or authorize live mutations. `e88fbeb6…` remains DO NOT SIGN. The new digest must return for signature review.

Let's keep the objective fixed: **prove CHASE can successfully collect through Approve & Send, then record that working experience.**