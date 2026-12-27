# CHASE Owner Action Checklist (browser and chat only)

The Owner never runs CLI commands, never enters a terminal, and never pastes
credentials, tokens, DSNs, private keys, or passwords into chat. The coding
agent performs all Taskfile, deployment, and provisioning operations. This list
contains only decisions, browser/dashboard actions, OAuth consent, and explicit
approvals.

1. **Gmail Option A/B decision (chat):** choose Option A (real approved send
   via a temporary bounded Core-owned transport, after the live transport is
   implemented and proven) or Option B (truthful no-send demo). Date due:
   December 28, 2026 EOD Asia/Manila. Until then live send remains disabled.
2. **Google Cloud Console (browser):** confirm OAuth/OIDC client, redirect URIs
   (`CHASE_OIDC_REDIRECT_URL`, `CHASE_GMAIL_REDIRECT_URL`), Gmail API, and the
   Owner Google account test/consent setup.
3. **Fly dashboard (browser):** confirm protected settings and the five-service
   separation (Core, always-on Personal Agent, Provider Worker, Notification
   Worker, Inference Worker). The coding agent uses the approved zero-CLI
   provisioning path; if browser-mediated Fly auth is unavailable to the coding
   agent, provide `FLY_API_TOKEN` through the platform secret channel only.
   Never paste a key value in chat.
4. **Neon dashboard (browser):** confirm the CHASE PostgreSQL 18 database,
   separate migration-owner and runtime `NOBYPASSRLS` non-owner roles, and set
   both DSNs through the platform/deployment configuration interface.
5. **Box dashboard (browser):** authorize the app/token and confirm the tenant
   root folder and four source documents (governing SOW, rate card, invoice,
   delivery acceptance).
6. **Pinecone dashboard (browser):** confirm index host and API key; leave
   namespace derivation to Core/Provider Worker.
7. **Stripe test dashboard (browser):** create one CHASE SaaS product/price,
   test-mode webhook endpoint/secret; never link to Acme invoice.
8. **Resend dashboard (browser):** confirm sender domain, API key, webhook
   secret for approval-needed notifications only.
9. **Model provider dashboard (browser):** confirm inference base URL, key,
   and model for the constrained Inference Worker only.
10. **Corpus delivery (browser, after Gmail retrieval fixes and coding-agent
    confirmation):** review `docs/demo-corpus-delivery.md` (14 messages,
    5 threads), authorize in chat, send from controlled Gmail accounts via the
    normal Gmail browser compose/reply UI, and confirm completion in chat.
11. **Deployment authorization (chat):** authorize the coding agent to deploy
    Core and the four workers after local gates and preflight pass.
12. **Final exact-payload approval (browser, Option A only):** review actual
    recipient, subject, body, evidence and digest in the CHASE dashboard and
    approve once in the browser. Under Option B verify the UI truthfully blocks
    sending and shows no fake Completed receipt.

Expected result: the Owner sees a smooth browser workflow and a trustworthy
receivables assistant, with no terminal or infrastructure work delegated to
the Owner.
