I've now reviewed the actual `rc_digest3_plan.md`. My verdict is **APPROVED FOR IMPLEMENTATION, WITH FOUR FOCUSED REFINEMENTS**.

The plan is appropriately limited to the deployment safeguards. It does not introduce unrelated product or architecture work.&#x20;

rc_digest3_plan.md



I also confirm my earlier attestation objection was wrong. The evidence-manifest hash and execution-plan hash match when calculated from the actual decoded Git blob bytes. That dispute is closed.

## **Four refinements before implementation**

**1. Do not manufacture an attestation correction.**

Item 1 proposes rewriting the manifest attestation. But the existing values already match. Keep the mechanical recomputation and final verification; rewrite the manifest only if the actual blob comparison detects a mismatch.

The important deliverable is the fresh digest and complete, unmodified `live-plan.json`, with independently reproducible source and evidence bindings. No unnecessary commit just to rewrite an already-correct hash.&#x20;

rc_digest3_plan.md



**2. Correct the Neon restore-point verification approach.**

One technical adjustment: current Neon documentation describes point-in-time recovery through retained branch history, controlled by `history_retention_seconds`. Restoration uses a branch ID and timestamp or LSN; it is not simply a matter of finding a separately enumerated restore-point object.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://neon.com\&sz=32)

Neon Docs+1



Keep preflight read-only. Have it verify and record:

- Exact Neon project and branch identity.
- Actual configured history-retention window.
- A pre-migration timestamp within that recoverable window.
- The restore parameters needed to restore the same branch, including preservation of the pre-restore state.

Do not call the restore endpoint during preflight. That endpoint changes database state. Automatic rollback remains out of scope.

**3. Correct the approval and journal ordering.**

This is the most important implementation detail.

The existing `RequireApprovedOperation` does not merely verify approval; it consumes the operation-specific approval marker. Each of `migrate`, `secrets`, and `deploy` has its own one-time consumption. [Approval implementation](https://github.com/PithomLabs/chase/blob/c20f6d1b5e62d1216f8a12d1a7da5d98f3421952/internal/ownerapproval/approval.go?utm_source=chatgpt.com).

Therefore:

- Preflight must verify the signature and confirm all three operations remain unconsumed, without consuming any.
- Check the current preflight marker before invoking `RequireApprovedOperation`. Otherwise, a missing marker could consume authorization before the operation is blocked.
- Validate journal readiness before consuming authorization.
- Durably write the operation intent before making its external mutation.
- Write completion evidence after the mutation.

Also, journal separately for the independently mutating targets in `secrets` and `deploy`—not just once before the first target. That lets us identify partial execution accurately. Keep the journal append-only and flush intent records durably.

rc_digest3_plan.md

**4. Make live deployment Git-checkout-only.**

I approve the archive approach. One qualification: the environment-snapshot exception is not sufficiently proven. Environment variables containing a commit and tree hash bind those claims, but do not independently establish that the available source files match them.

For this demo, simplify: require the Git checkout, clean tracked tree, exact bound commit, and `git archive` build context. Reject live deployment from an unverified environment snapshot.

No need to build a generic source-artifact framework.&#x20;

rc_digest3_plan.md



## **One documentation correction**

There is a discrepancy in the cleanliness note:

- Your message identified `plans/video_demo_plan_review.md` as modified.
- The uploaded plan says `plans/todo.md` is modified.

Please make the plan reflect the actual remaining tracked modification. My preference remains to preserve an intentional change to the video-demo review document by committing it verbatim after reviewing its diff, not restoring it blindly. `todo.md` should not be listed as modified if it has already been committed.

rc_digest3_plan.md

## **Authorization boundary**

Architect approval — implementation plan

The implementation may proceed after your Owner approval of this plan.

The next release sequence remains:

1. Implement these focused corrections.
2. Run the relevant provisioning tests, PG18 verification, race checks for touched packages, vet and gitleaks.
3. Commit and push the implementation.
4. Verify final HEAD, clean tracked tree and blob hashes.
5. Generate a fresh 24-hour digest and deliver the complete `live-plan.json`.
6. Bring that digest back for architect signature review, followed by your separate Owner signature.
7. Execute preflight → migrate → secrets → deploy → verify.
8. Confirm Step 0 reconciliation before recording the video.

`e88fbeb6…`**&#x20;remains DO NOT SIGN.**

The objective is now clear: get CHASE deployed, prove the real golden path, and capture a credible demo. We should not add further release gates unless implementation exposes a concrete blocker to that objective.

Agreed. That is the **primary acceptance gate**, and it must happen before automated video capture.

A successful deployment, healthy services, and passing canary are not sufficient. We need to prove that the actual product workflow works when a human uses it.

### **Revised acceptance sequence**

1. **Deploy and verify:** Core, all four Sprites, database migrations, configuration, and Box verification canary.
2. **Manual product acceptance test — Owner-operated:**
   - Open CHASE and start a review.
   - Verify correspondence and supporting Box documents.
   - Generate the collection draft.
   - Inspect the exact sender, recipient, subject, and body.
   - Click **Approve & Send** yourself.
   - Confirm successful delivery and the resulting Email receipt.
   - Confirm the sent action is persisted correctly and the UI reaches its expected completed state.
3. **Acceptance decision:** You confirm that Approve & Send works as intended.
4. **Automated video demo:** Only after your acceptance, run the Playwright recording workflow against the proven golden path.

The manual test should use a controlled demo recipient, not an unsuspecting real customer. It should exercise the actual delivery path, not merely a local adapter or simulated success.

### **Revised non-negotiable rule**

**No automated video recording before the Owner has personally tested and accepted Approve & Send in the deployed application.**

This is the real product acceptance criterion. The video is evidence of a working product, not a substitute for proving that it works.&#x20;