# CHASE Owner Setup Checklist (browser-only)

The Owner never uses a CLI or terminal and never pastes or copies secrets,
keys, DSNs, tokens, or passwords into chat, files, or dashboards. The coding
agent performs all configuration, provisioning, migration, deployment, and
verification through Taskfile targets.

External configuration files under `~/.chase/` are agent-managed protected
artifacts (directory `0700`, files `0600`). The coding agent initializes them,
reuses authorized platform/connector credentials where available, generates
non-secret configuration and private identities through the key-generation path,
validates formats/conflicts without printing values, and reports genuinely
unavailable credentials as `BLOCKED` — never by asking the Owner to copy them.
The complete variable-to-source-to-destination map is in
`docs/owner-action-checklist.md`.

## Owner decisions and browser actions

1. **Confirm Option A target (chat):** Option A is the implementation target;
   live send stays disabled until local Option A tests, live credential
   verification, deployment authorization, and exact-payload UI approval all
   pass. Option B remains an explicit fallback decision.
2. **Google Cloud Console (browser):** confirm the OAuth/OIDC client, redirect
   URIs, Gmail API, and Owner test account/consent setup.
3. **Google consent (browser):** sign in to CHASE with the authorized Owner
   Google account, then use **Connect Gmail** in the CHASE dashboard to complete
   Gmail consent separately (read-only; send scope only when Option A live send
   is enabled and authorized).
4. **Fly dashboard (browser, only if not already authorized):** authorize Fly
   access for the coding agent through the supported browser flow or existing
   approved secret context; never paste a Fly token into chat or a terminal.
5. **Neon dashboard (browser, only if automation lacks authorization):** confirm
   the Neon project/branch and that the coding agent can provision the separate
   migration-owner and runtime `NOBYPASSRLS` non-owner roles through the
   authorized platform API.
6. **Provider dashboards (browser, only if existing connector grant is absent):**
   authorize Box, Pinecone, Stripe test mode, Resend, and the model provider
   through their supported browser/connector flows. The coding agent discovers
   and reuses existing authorized connectors first.
7. **Deployment authorization (chat):** review the coding agent's read-only live
   plan and explicitly authorize the proposed infrastructure batch. The coding
   agent may initialize/discover configuration in parallel with implementation,
   but no external mutation occurs before this authorization.
8. **Controlled corpus delivery (browser):** review
   `docs/demo-corpus-delivery.md` (14 messages / 5 threads); authorize delivery
   in chat; send from the controlled Gmail accounts through the normal Gmail
   browser compose/reply interface; confirm completion to the coding agent.
9. **Final exact-payload approval (browser, Option A):** review exact recipient,
   subject, body, verified Box evidence, and digest in the CHASE dashboard and
   approve once. Under Option B, confirm the UI truthfully blocks sending and
   shows no fake Completed receipt.

## Owner browser acceptance checklist (final UI gate)

The coding agent runs local HTTP/CSP tests and the local headless-Chrome smoke
test; the Owner performs the final live browser acceptance in their browser:

1. Open CHASE `/` while signed out: verify a clear **Sign in with Google** link.
2. Sign in with the authorized Owner Google account: verify the workspace/case
   loads with the correct client, invoice, and Gmail status.
3. Verify the wrong-account path shows the permission/access-needed message and
   leaks no case data.
4. Use **Connect Gmail** in the dashboard; verify the header shows Gmail
   connected; use **Sync Gmail** after delivery if needed.
5. Start the review. Verify progress reflects Core activity and refresh restores
   the same persisted state. If an unlinked thread is shown under **Messages not
   linked to this case**, use **Link to INV-001** once and verify the mapping is
   remembered.
6. Verify the approval view shows client correspondence, what CHASE found and
   recommends, verified Box evidence with page/section and passage, exact
   recipient/subject/body, short digest and expiry, and the exact-payload
   warning.
7. Under Option B, verify sending is disabled/blocked and no Completed/send
   receipt appears. Under Option A, approve once and verify the real Gmail
   receipt persists.
8. Verify escalation asks for a reason, pauses the case, sends nothing, and
   creates no new approval.
9. Verify each blocked state uses ordinary business language and the correct
   reason (Gmail expired/no correspondence, Box unverifiable, no matching
   evidence, ambiguous governing SOW, approval payload changed, Gmail outcome
   unknown/not applied).

## Current status in this environment

- Coding-agent live preflight — **BLOCKED** (missing live credentials/platform
  configuration; names only, with `CONFIGURED` / `MISSING` / `INVALID`).
- Local deterministic verification — **LOCAL PASS** only; live deployment,
  Google/Gmail consent, provider calls, corpus delivery, and Owner-browser
  acceptance remain **NOT RUN** until authorized.
- External configuration and key files are never committed; protected files
  live outside the repository.
