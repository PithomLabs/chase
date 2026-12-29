## Owner instruction — GitHub push and branch cleanup

Proceed now with GitHub synchronization and safe branch cleanup for `PithomLabs/chase`.

### 1. Push the completed work
- Inspect the current repository, working tree, local branches, and remote tracking state.
- Ensure all intended, completed changes are committed.
- Push the latest intended commits to the existing remote feature branch `prompt21-step4`.
- Verify that the remote branch HEAD exactly matches the intended local HEAD.
- Update PR #2 with the latest commits and an accurate summary of the delivered work, verification evidence, and remaining limitations.
- Keep PR #2 **draft**. Do not merge it.

### 2. Identify obsolete branches
- Inspect local and remote branches and their relationship to `main` and `prompt21-step4`.
- Identify any branch that is genuinely obsolete, fully superseded, and contains no unique commits or unpreserved work.
- In particular, determine whether any earlier capture/work branch is now redundant.
- Do not delete `main`, `prompt21-step4`, or any branch referenced by an open PR.
- Do not delete a branch merely because it is behind another branch. Verify its commits and worktree state first.

### 3. Clean up safely
- Delete only branches proven to be obsolete and fully preserved elsewhere.
- Remove corresponding local and remote branches where safe.
- If a branch contains unique work, has an unclear purpose, or is referenced by an open PR, leave it untouched and report why.
- Do not force-push, rewrite history, or discard uncommitted work.

### 4. Verification and report
Afterward, verify:
- Remote `prompt21-step4` contains the intended latest commit.
- PR #2 points to the correct branch and latest commit.
- No intended changes are left uncommitted or unpushed.
- Branch cleanup did not remove unique work or affect open PRs.

Report the exact pushed commit SHA, PR status/link, branches deleted (local and remote), branches retained, and any outstanding issues.

**Authorization boundary:** This instruction authorizes pushing completed work and deleting branches that are demonstrably obsolete. It does not authorize merging, deploying, signing a release digest, running production operations, or sending customer email. Do not perform any of those actions.