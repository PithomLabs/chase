APPROVED — P0 ONLY

No structural blockers. The revised Prompt12 plan incorporates the required architectural clarifications:

- Core derives and replaces submitted dispute facts using messages from the verified client-role sender.
- Core handles empty inference drafts as terminal failures.
- Terminal run transitions are guarded and atomic with their blocked events.
- Deployment requires a fresh digest and Owner signature before live mutation.

**Implementation conditions:** Ensure every terminal failure path uses guarded persistence, and never report a run as successfully blocked when its failure state could not be persisted. Preserve commit history and keep P1 work out of scope.

Proceed with Commit A, then Commit B, full PG18 tests and race checks. Generate a fresh deployment digest only after both commits are complete.&#x20;

prompt12_plan.md
