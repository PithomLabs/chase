# Owner Directive — CHASE v0.1.0 Public Release and Repository Freeze

Repository: `PithomLabs/chase`

The Owner has approved releasing CHASE **v0.1.0** and making the GitHub repository public. Treat this as the initial stable, versioned public release. Complete the work autonomously, following the safeguards below.

## 1. Release readiness and final review

- Inspect the complete repository state, open PRs, branch history, working tree, and latest CI/test evidence.
- Review PR #2 and determine whether its changes are required for the intended v0.1.0 release.
- Resolve any remaining release-blocking defects and documentation inconsistencies.
- Run the relevant release gates and record actual results. Distinguish tests executed from skipped tests.
- Review security-sensitive configuration, secret handling, tenant isolation, authorization boundaries, migrations, and production safety.
- Verify that release documentation accurately describes what is implemented and what remains unavailable.
- Do not conceal unresolved limitations or claim functionality that has not been implemented and verified.

If PR #2 is needed for the release and passes the required checks, merge it into `main`. If it is not needed, do not merge it merely for administrative convenience. Do not merge a PR with unresolved structural or security blockers.

## 2. Public repository

Make `PithomLabs/chase` public.

Before changing visibility:
- Verify that no credentials, tokens, private keys, customer secrets, sensitive production data, or private operational artifacts are present in tracked files or release history.
- Run an appropriate secret scan and inspect any findings.
- Ensure demo artifacts, local logs, browser state, and private evidence are not accidentally published.
- Do not rewrite history or delete evidence to conceal a security issue. If a genuine exposure is found, stop and report it for Owner direction.

After the change, verify the repository is publicly accessible without authentication.

## 3. v0.1.0 release

Prepare and publish a GitHub Release with the exact version tag:

`v0.1.0`

Requirements:
- Tag the final, verified release commit on `main`.
- Use an annotated, immutable release tag.
- Publish concise, professional release notes describing the actual v0.1.0 capabilities.
- Include notable architecture and product characteristics, significant reliability/security work, setup and configuration guidance, and known limitations.
- Include migration and compatibility notes where applicable.
- Identify the supported database compatibility target accurately.
- Do not describe planned or incomplete features as delivered.
- Do not include internal planning discussions or private operational details.

### Notable remarks appropriate for v0.1.0

The release notes should communicate the following, where supported by the final code:

- CHASE is an AI-assisted accounts-receivable workflow for freelancers and small businesses.
- Its Promise Ledger approach tracks invoices, supporting evidence, client commitments, payment status, and next actions.
- Evidence discovery and verification are separated: search results are candidates, while authoritative documents and persisted financial state determine what can be trusted.
- Contract, invoice, and correspondence evidence support dispute investigation and response preparation.
- Owner-controlled approval is a boundary before customer-facing actions.
- The application uses tenant-scoped access and controlled provider integration boundaries.
- Reliability work includes durable workflow handling, retry safety, and recovery behavior where verified.
- Document the actual integration and delivery capabilities of this release, including any unavailable customer email delivery path. Do not imply that Resend is an authorized customer collection channel.

Keep the tone factual and confident. This is a software release, not a marketing announcement.

## 4. Branch consolidation — one main branch only

The final repository must have exactly one long-lived branch: `main`.

- Ensure all intended release work is preserved on `main`.
- Merge PR #2 if required and approved by the release gates.
- Delete obsolete remote branches after verifying that their unique commits and work are preserved.
- Delete corresponding obsolete local branches where safe.
- Remove stale tracking references.
- Do not retain a second branch named or functioning as an alternative main/development branch.
- Do not delete `main`.
- Do not force-push or rewrite history.
- Do not delete a branch containing unique work that has not been preserved.

Verify through GitHub that `main` is the default branch and the only remaining branch. If GitHub or an open PR prevents safe deletion, resolve the dependency or report the precise blocker rather than silently leaving the repository in an inconsistent state.

## 5. Freeze after release

Once v0.1.0 is published:

- Freeze the repository at the released commit.
- No additional feature development, refactoring, dependency upgrades, or unrelated cleanup.
- No further commits to the v0.1.0 release.
- Any future changes must begin as a separately authorized post-release development effort.
- Preserve the release tag and release artifacts.

## 6. Final verification and handoff

Report:
1. Public repository URL and verified visibility.
2. Final `main` commit SHA.
3. PR #2 disposition and merge commit, if applicable.
4. Published tag and release URL.
5. Release notes summary.
6. Actual release gate results, including skipped tests and outstanding limitations.
7. Branches deleted and confirmation that only `main` remains.
8. Confirmation that the repository is frozen at v0.1.0.

**Authorization:** This directive authorizes the coding agent to make the repository public, merge PR #2 when required and release-ready, consolidate branches, create and publish the v0.1.0 tag/release, and freeze the repository.

Do not deploy, change production configuration or secrets, run live migrations, mutate production data, or send customer email. If a security, data-integrity, or structural release blocker cannot be resolved safely, stop before publication and report it to the Owner.