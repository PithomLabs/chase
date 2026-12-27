# CHASE Owner Setup Checklist (browser/chat only)

The Owner never uses a CLI or terminal and never pastes or copies secrets,
keys, DSNs, tokens, or passwords into chat, files, or dashboards. The coding
agent performs all configuration, provenance validation, provisioning,
migration, deployment, and verification through Taskfile targets.

External configuration files under `~/.chase/` are agent-managed protected
artifacts (directory `0700`, files `0600`, symlink rejected, atomic updates).
The coding agent initializes them, reuses existing authorized Fly/Neon platform
context and Fly Sprite connector grants, generates Core/Agent/Gmail identities
through the key-generation path, validates formats/conflicts without printing
values, and reports genuinely unavailable credentials as `BLOCKED` — never by
asking the Owner to copy them. The complete variable-to-source-to-destination
map is in `docs/owner-action-checklist.md`; the architecture guide is
`docs/owner-config-guide.md`.

## Owner decisions and browser actions

1. **Option A is selected (no further Option A/B decision requested):** live
   sending stays disabled until local Option A tests, live Google/Gmail OAuth
   verification, deployment authorization, and exact-payload UI approval all
   pass. Option B is only a truthful fallback if Option A fails a readiness
   gate, never an automatic switch.
2. **Google browser authorization (browser):** when Core is deployed and the
   Owner has a verified Google OAuth client configured through an authorized
   mechanism, sign in with the authorized Owner Google account and use
   **Connect Gmail** to complete Gmail consent separately (read-only by default;
   send scope only when Option A live send is enabled and authorized). If the
   OAuth client prerequisite cannot be acquired securely, live deployment stops
   `BLOCKED`; the Owner is not asked to copy client secrets.
3. **Fly/Neon platform authorization:** the coding agent first discovers and
   reuses existing authenticated Fly and Neon contexts. If a needed capability
   is unauthorized, use the supported browser login/authorization flow; never
   paste a token into chat or a terminal.
4. **Model provider connector (browser, only if missing):** Box, Pinecone,
   Stripe, and Resend existing Fly connector grants are reused inside the
   provider/notification Sprites through the connector gateway. No model
   connector is currently connected; authorize an OpenAI-compatible model
   connection through the Fly dashboard browser flow if the coding agent
   requests it; never paste an API key.
5. **Deployment authorization (browser approval page):** review the read-only
   live plan digest, targets, operations, migrations, secret key names, seed
   actions, and expiry; approve it through the OIDC-authenticated Owner-held-key
   approval page (`owner:live:approve`). Chat text, ambient environment
   variables, or agent-written approval files are not authorization.
6. **Controlled corpus delivery (browser):** review
   `docs/demo-corpus-delivery.md` (14 messages / 5 threads); authorize delivery
   in chat; send from the controlled Gmail accounts through Gmail browser
   compose/reply; confirm completion to the coding agent. Confirm the
   controlled sender address(es) as a business decision for
   `CHASE_CLIENT_SENDER_EMAILS`.
7. **Final exact-payload approval (browser, Option A):** review exact recipient,
   subject, body, verified Box evidence, and digest in the CHASE dashboard and
   approve once. Under disabled/Option B state, confirm the UI truthfully blocks
   sending and shows no fake Completed receipt.

## Owner browser acceptance checklist (final UI gate)

The coding agent runs local HTTP/CSP tests, the real-Core local PostgreSQL 18
headless-Chrome flow, and the stub-API Chrome smoke; the Owner performs the
final live browser acceptance in their browser:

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
7. Under disabled/Option B state, verify sending is blocked and no
   Completed/send receipt appears. Under Option A, approve once and verify the
   real Gmail receipt persists.
8. Verify escalation asks for a reason, pauses the case, sends nothing, and
   creates no new approval.
9. Verify each blocked state uses ordinary business language and the correct
   reason (Gmail expired/no correspondence, Box unverifiable, no matching
   evidence, ambiguous governing SOW, approval payload changed, Gmail outcome
   unknown/not applied).

## Current status in this environment

- Local deterministic verification — **LOCAL PASS** (see
  `docs/plan6.3-verification.md` for exact counts and commands).
- Read-only discovery — Fly CLI auth, Neon CLI auth (PG18 project), and
  existing Fly Sprite connector grants for Box/Pinecone/Stripe/Resend were
  discovered without reading/printing secret values.
- Live gates — **BLOCKED**: required live settings including Google OAuth
  client credentials, model-provider connector settings, and controlled sender
  emails are not yet configured through an authorized mechanism; no live
  provisioning, deployment, OAuth mutation, provider call, corpus delivery,
  Gmail send, or Owner-browser acceptance has run.
- External configuration and key files are never committed; protected files
  live outside the repository under `~/.chase/`.
