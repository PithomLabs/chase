# CHASE Owner Action Checklist (browser and chat only)

The Owner never runs CLI commands, never enters a terminal, and never pastes
credentials, tokens, DSNs, private keys, or passwords into chat. The Owner
never creates, edits, or populates external `.env` files. The coding agent
initializes and manages the protected external configuration files, discovers
and reuses existing authorized platform/connector grants, generates identities
locally, validates names/formats without printing values, and reports genuinely
unavailable credentials as `BLOCKED` — never by assigning manual credential
copying to the Owner.

## Genuine Owner actions

1. **Google browser OAuth/consent (browser):** sign in with the authorized
   Owner Google account at the deployed CHASE URL and approve Google/Gmail
   consent. Gmail send scope is requested only when Option A live send is
   enabled and explicitly approved. The Owner never copies Google tokens or
   client secrets. If a Google OAuth client cannot be acquired through an
   existing authorized platform integration, the coding agent reports that
   exact prerequisite as `BLOCKED` rather than asking for manual transfer.
2. **Model/provider connector authorization (browser, only when missing):**
   Box, Pinecone, Stripe, and Resend are reused from existing Fly Sprite
   organization connector grants discovered by the coding agent. If the model
   provider connection is absent, authorize it through the Fly dashboard
   connector browser flow; never paste an API key into chat or a file.
3. **Deployment authorization (browser approval page):** review the read-only
   live plan (digest, targets, operations, migrations, secret key names, seed
   actions, expiry) and approve it through the local OIDC-authenticated
   Owner-held-key approval page. Chat text, ambient environment variables, and
   agent-written approval files are not authorization.
4. **Controlled Gmail corpus delivery (browser):** review
   `docs/demo-corpus-delivery.md` (14 messages / 5 threads), authorize delivery
   in chat, send from the controlled Gmail accounts through the normal Gmail
   browser compose/reply UI, and confirm completion in chat. Never use CHASE's
   approved response-send path to populate the corpus. The controlled sender
   email address(es) are a business decision confirmed for
   `CHASE_CLIENT_SENDER_EMAILS`; the coding agent never asks the Owner to copy
   credentials.
5. **Final exact-payload approval (browser, Option A):** review the actual
   recipient, subject, body, verified evidence, and digest in CHASE UI and
   approve once. Option A is already the selected implementation target;
   `CHASE_GMAIL_SEND_MODE` stays `disabled` until local Option A tests, live
   OAuth/Gmail verification, deployment authorization, and exact-payload UI
   approval are all satisfied. Option B is only a truthful fallback if Option A
   fails its readiness gates, never an automatic switch.

## Variable-to-source-to-destination map

This table is informational for authorization planning only. The coding agent
automates acquisition, validation, provenance recording, and distribution; it
is not a credential collection worksheet. Authoritative definitions live in
`config/chase-config.json`. A key is `CONFIGURED` only when present with valid
format and verified acquisition provenance.

| Variable | Authoritative source | Destination | Profiles | Required |
|---|---|---|---|---|
| `CHASE_DATABASE_URL` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `CHASE_MIGRATION_DATABASE_URL` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | optional |
| `CHASE_DB_MODE` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_TENANT_ID` | Agent-generated / safe defaults | core | local, live | live |
| `CHASE_OWNER_EMAIL` | Authenticated Fly/Neon platform discovery/provision | core, notification-worker | local, live | live |
| `CHASE_OWNER_NAME` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_HTTP_ADDR` | Agent-generated / safe defaults | core, provider-worker, notification-worker, inference-worker | local, live | optional |
| `CHASE_CORE_SIGNING_KEY` | Agent-generated / safe defaults | core | local, live | live |
| `CHASE_CORE_SIGNING_KID` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_CORE_PUBLIC_KEYS` | Agent-generated / safe defaults | agent, provider-worker, notification-worker, inference-worker | local, live | live |
| `CHASE_AGENT_PUBLIC_KEY` | Agent-generated / safe defaults | core | local, live | live |
| `CHASE_PROVIDER_PUBLIC_KEY` | Authenticated Fly/Neon platform discovery/provision | core | local, live | optional |
| `CHASE_NOTIFICATION_PUBLIC_KEY` | Authenticated Fly/Neon platform discovery/provision | core | local, live | optional |
| `CHASE_INFERENCE_PUBLIC_KEY` | Authenticated Fly/Neon platform discovery/provision | core | local, live | optional |
| `CHASE_OWNER_GOOGLE_SUB` | Owner browser OAuth/consent | core | local, live | optional |
| `CHASE_CLIENT_SENDER_EMAILS` | Owner browser/platform authorization | core | local, live | live |
| `CHASE_GMAIL_SEND_MODE` | Agent-generated / safe defaults | core | local, live | optional |
| `GOOGLE_CLIENT_ID` | Owner browser/platform authorization | core | local, live | live |
| `GOOGLE_CLIENT_SECRET` | Owner browser/platform authorization | core | local, live | live |
| `GOOGLE_ISSUER` | Agent-generated / safe defaults | core | local, live | optional |
| `GOOGLE_AUTH_URL` | Agent-generated / safe defaults | core | local, live | optional |
| `GOOGLE_TOKEN_URL` | Agent-generated / safe defaults | core | local, live | optional |
| `GOOGLE_TOKENINFO_URL` | Agent-generated / safe defaults | core | local, live | optional |
| `GOOGLE_REVOKE_URL` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_OIDC_REDIRECT_URL` | Owner browser/platform authorization | core | local, live | live |
| `CHASE_GMAIL_REDIRECT_URL` | Owner browser/platform authorization | core | local, live | live |
| `CHASE_GMAIL_KEY` | Agent-generated / safe defaults | core | local, live | live |
| `CHASE_GMAIL_KEY_VERSION` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_GMAIL_BASE_URL` | Agent-generated / safe defaults | core | local, live | optional |
| `CHASE_PROVIDER_WORKER_URL` | Authenticated Fly/Neon platform discovery/provision | core | live | optional |
| `CHASE_NOTIFICATION_WORKER_URL` | Authenticated Fly/Neon platform discovery/provision | core | live | optional |
| `CHASE_INFERENCE_WORKER_URL` | Authenticated Fly/Neon platform discovery/provision | core | live | optional |
| `STRIPE_WEBHOOK_SECRET` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | core | live | optional |
| `RESEND_WEBHOOK_SECRET` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | core | live | optional |
| `CHASE_AGENT_PRIVATE_KEY` | Agent-generated / safe defaults | agent | local, live | live |
| `CHASE_CORE_URL` | Authenticated Fly/Neon platform discovery/provision | agent, provider-worker, notification-worker, inference-worker | local, live | live |
| `CHASE_PROVIDER_MODE` | Agent-generated / safe defaults | provider-worker | local, live | live |
| `CHASE_NOTIFICATION_MODE` | Agent-generated / safe defaults | notification-worker | local, live | live |
| `CHASE_INFERENCE_MODE` | Agent-generated / safe defaults | inference-worker | local, live | live |
| `BOX_ACCESS_TOKEN` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `BOX_API_BASE_URL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `BOX_UPLOAD_URL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `PINECONE_API_KEY` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `PINECONE_INDEX_HOST` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | live |
| `PINECONE_NAMESPACE_PREFIX` | Agent-generated / safe defaults | provider-worker | live | optional |
| `STRIPE_SECRET_KEY` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `STRIPE_PRICE_ID` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `STRIPE_SUCCESS_URL` | Agent-generated / safe defaults | provider-worker | live | optional |
| `STRIPE_CANCEL_URL` | Agent-generated / safe defaults | provider-worker | live | optional |
| `RESEND_API_KEY` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | notification-worker | live | optional |
| `RESEND_FROM` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | notification-worker | live | optional |
| `INFERENCE_BASE_URL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | inference-worker | live | live |
| `INFERENCE_API_KEY` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | inference-worker | live | optional |
| `INFERENCE_MODEL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | inference-worker | live | optional |
| `FLY_API_TOKEN` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | optional |
| `FLY_ORG` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | live |
| `CHASE_CORE_APP` | Agent-generated / safe defaults | taskfile | live | live |
| `CHASE_AGENT_APP` | Agent-generated / safe defaults | taskfile | live | live |
| `CHASE_PROVIDER_WORKER_APP` | Agent-generated / safe defaults | taskfile | live | live |
| `CHASE_NOTIFICATION_WORKER_APP` | Agent-generated / safe defaults | taskfile | live | live |
| `CHASE_INFERENCE_WORKER_APP` | Agent-generated / safe defaults | taskfile | live | live |
| `NEON_API_KEY` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | optional |
| `NEON_PROJECT_ID` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_BRANCH_ID` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_API_BASE_URL` | Agent-generated / safe defaults | taskfile | live | optional |
| `BOX_TENANT_ROOT_FOLDER_ID` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | taskfile | live | optional |
| `CHASE_CORE_IMAGE` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | optional |
| `CHASE_SPRITE_IMAGE` | Authenticated Fly/Neon platform discovery/provision | taskfile | live | optional |
| `NEON_ENDPOINT_HOSTS` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_PROJECT_NAME` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_BRANCH_NAME` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_PARENT_BRANCH` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_BRANCH_PROTECTED` | Authenticated Fly/Neon platform discovery/provision | core, taskfile | live | optional |
| `NEON_DATABASE_NAME` | Agent-generated / safe defaults | taskfile | live | optional |
| `NEON_MIGRATION_ROLE` | Agent-generated / safe defaults | taskfile | live | optional |
| `NEON_RUNTIME_ROLE` | Agent-generated / safe defaults | taskfile | live | optional |
| `CHASE_APPROVAL_REDIRECT_URL` | Owner browser/platform authorization | taskfile | live | optional |
| `CHASE_SKIP_STARTUP_MIGRATIONS` | Agent-generated / safe defaults | core | live | optional |
| `PINECONE_INDEX_NAME` | Agent-generated / safe defaults | provider-worker, taskfile | live | live |
| `STRIPE_API_BASE_URL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | provider-worker | live | optional |
| `RESEND_API_BASE_URL` | Existing Fly connector grants via in-Sprite gateway (no credential copying) | notification-worker | live | optional |

## Expected result

CHASE is configured, provisioned, deployed, and verified by the coding agent
through Taskfile operations. The Owner only authorizes access through supported
browser flows, approves the exact plan digest through the Owner-held-key
approval page, delivers the controlled Gmail corpus through the browser, and
makes the final exact-payload business approval.

## Current environment status

- Local dry run, configuration parser/provenance tests, PostgreSQL 18
  acceptance/race/security/RLS tests, Option A local transport tests, and the
  real-Core local headless-Chrome flow are recorded in
  `docs/plan6.3-verification.md` and `plans/evidence/README.md`.
- Fly/Neon/Box/Pinecone/Stripe/Resend access was discovered read-only through
  the authenticated Fly/Neon CLI contexts and existing Fly Sprite connector
  grants. No secret values were printed or copied.
- Live provisioning/deployment/OAuth/Gmail/provider calls remain **BLOCKED**
  until every required live setting is `CONFIGURED` via an authorized source
  and genuine Owner approval is present. Missing items are reported by
  `owner:config:status` using names only.
