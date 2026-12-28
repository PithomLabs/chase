I reviewed the exact newly attached `prompt10_plan.md` (330 lines). The four corrections you identified are present, and the two-replica topology is consistently explained.

However, I found **two remaining blockers**. I would not give final approval or sign digest `284df20b…` yet.

### **1. Source SHA is still stale in the plan**

The current source-bound commit is:

- Commit: `f46c15c853254bb86158d0bb6446ba4b591043ba`
- Tree: `5f5626232950ac67fe5f948719557843ac61278f`

Revision 3 of the preflight report confirms these values.&#x20;

prompt10_preflight_report(3).md



But the attached plan still says:

- HEAD stays `2913f32` in the settled decisions (lines 24–30).
- Verified HEAD is `2913f32` (lines 44–46).
- P-1 expects `2913f32` (lines 123–126).
- Deployment uses the `2913f32` snapshot (lines 234–240).
- The final authorization boundary says HEAD `2913f32` is preserved (lines 309–314).

These are not harmless historical references: they describe the source to be deployed. Update them to the full `f46c15c…` commit and its tree SHA, while retaining `2913f32` only where it is explicitly historical context.&#x20;

prompt10_plan(4).md

prompt10_plan(4).md



### **2. Rollback must cover partial deployment after a Core failure too**

The deployment description says Sprite binaries are uploaded first, then Core is deployed, followed by the four Sprites. Yet the rollback section says a Core health failure rolls back Core alone.&#x20;

prompt10_plan(4).md



Clarify whether the initial Sprite uploads are merely staged and cannot change the active worker version. If they can change any active Sprite, then a subsequent Core failure must also restore all affected Sprites. The safe rule is:

**Once any target has transitioned to the new version, a later deployment failure triggers coordinated restoration of every changed target, with six-instance verification before reporting completion.**

### **Decision**

Hold — two final corrections

The fencing test commit, multi-replica evidence, isolated archive manifest, checkpoint requirements, and six-instance verification are all satisfactory in the submitted evidence.

Have the coding agent correct those two issues, regenerate the source-bound report and digest if the approval plan changes, and stop again before mutations.

**Do not sign&#x20;**`284df20b…`**&#x20;yet.** Once those corrections are verified, I expect to recommend approval without reopening the architecture or topology decisions.