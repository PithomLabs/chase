# CHASE Owner Action Checklist (browser and chat only)

The Owner never runs CLI commands, never enters a terminal, and never pastes
credentials, tokens, DSNs, private keys, or passwords into chat. The Owner
never creates, edits, or populates external `.env` files. The coding agent
initializes and manages the protected external configuration files, retrieves
credentials through authorized connectors/OAuth/platform APIs/secure credential
sources, validates names/formats, and distributes only permitted settings to
each service. Unavailable credentials are reported as `BLOCKED`, never assigned
to the Owner for manual copying.

## Genuine Owner actions

1. **Google OAuth/OIDC and Gmail consent (browser):** sign in with the
   authorized Owner Google account and approve Google/Gmail consent. Gmail
   Option A send scope is requested only when live send is enabled and
   explicitly approved.
2. **Initial platform authorization (browser/chat, only if no approved existing
   connection exists):** authorize Fly and the configured provider connectors
   (Box, Pinecone, Stripe, Resend, model provider) through their supported
   browser flows. The coding agent first discovers and reuses existing
   authorized grants.
3. **Deployment authorization (chat):** review the coding agent's read-only
   live plan and explicitly authorize the infrastructure batch (Neon
   roles/migrations, Fly secrets, deployment, authorized seeding). No external
   mutation occurs before this authorization.
4. **Controlled Gmail corpus delivery (browser):** review
   `docs/demo-corpus-delivery.md` (14 messages / 5 threads), authorize delivery
   in chat, send from the controlled Gmail accounts through the normal Gmail
   browser compose/reply UI, and confirm completion in chat. Never use CHASE's
   approved response-send path to populate the corpus.
5. **Final exact-payload approval (browser, Option A):** review the actual
   recipient, subject, body, verified evidence, and digest in CHASE UI and
   approve once. Under Option B, confirm the UI truthfully shows sending
   disabled and never shows a fake receipt.

## Variable-to-source-to-destination map

This table is informational for authorization planning only. The coding agent
automates acquisition, validation, and distribution; it is not a credential
collection worksheet.

| Variable | Authoritative source | Destination | Acquisition | Required profile |
|---|---|---|---|---|
| `CHASE_DATABASE_URL` | Fly/Neon platform API using authorized agent context | core, taskfile | Automated platform/agent retrieval | live |
| `CHASE_MIGRATION_DATABASE_URL` | Fly/Neon platform API using authorized agent context | core, taskfile | Automated platform/agent retrieval | live |
| `CHASE_DB_MODE` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `CHASE_TENANT_ID` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | live |
| `CHASE_OWNER_EMAIL` | Fly/Neon platform API using authorized agent context | core, notification-worker | Automated platform/agent retrieval | live |
| `CHASE_OWNER_NAME` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | optional |
| `CHASE_HTTP_ADDR` | Agent-generated / local defaults | core, provider-worker, notification-worker, inference-worker | Automated by coding agent | optional |
| `CHASE_CORE_SIGNING_KEY` | Agent-generated / local defaults | core | Automated by coding agent | live |
| `CHASE_CORE_SIGNING_KID` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `CHASE_CORE_PUBLIC_KEYS` | Agent-generated / local defaults | agent, provider-worker, notification-worker, inference-worker | Automated by coding agent | live |
| `CHASE_AGENT_PUBLIC_KEY` | Agent-generated / local defaults | core | Automated by coding agent | live |
| `CHASE_PROVIDER_PUBLIC_KEY` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | optional |
| `CHASE_NOTIFICATION_PUBLIC_KEY` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | optional |
| `CHASE_INFERENCE_PUBLIC_KEY` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | optional |
| `CHASE_OWNER_GOOGLE_SUB` | Google OAuth/OIDC verified browser consent | core | OAuth/browser authorization | live |
| `CHASE_CLIENT_SENDER_EMAILS` | Owner browser authorization (Google/vendor dashboard) | core | Browser authorization/consent | live |
| `CHASE_GMAIL_SEND_MODE` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `GOOGLE_CLIENT_ID` | Owner browser authorization (Google/vendor dashboard) | core | Browser authorization/consent | live |
| `GOOGLE_CLIENT_SECRET` | Owner browser authorization (Google/vendor dashboard) | core | Browser authorization/consent | live |
| `GOOGLE_ISSUER` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `GOOGLE_AUTH_URL` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `GOOGLE_TOKEN_URL` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `GOOGLE_TOKENINFO_URL` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `GOOGLE_REVOKE_URL` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `CHASE_OIDC_REDIRECT_URL` | Owner browser authorization (Google/vendor dashboard) | core | Browser authorization/consent | live |
| `CHASE_GMAIL_REDIRECT_URL` | Owner browser authorization (Google/vendor dashboard) | core | Browser authorization/consent | live |
| `CHASE_GMAIL_KEY` | Agent-generated / local defaults | core | Automated by coding agent | live |
| `CHASE_GMAIL_KEY_VERSION` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `CHASE_GMAIL_BASE_URL` | Agent-generated / local defaults | core | Automated by coding agent | optional |
| `CHASE_PROVIDER_WORKER_URL` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | live |
| `CHASE_NOTIFICATION_WORKER_URL` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | live |
| `CHASE_INFERENCE_WORKER_URL` | Fly/Neon platform API using authorized agent context | core | Automated platform/agent retrieval | live |
| `STRIPE_WEBHOOK_SECRET` | Existing authorized provider connector/API | core | Automated connector/API reuse | live |
| `RESEND_WEBHOOK_SECRET` | Existing authorized provider connector/API | core | Automated connector/API reuse | live |
| `CHASE_AGENT_PRIVATE_KEY` | Agent-generated / local defaults | agent | Automated by coding agent | live |
| `CHASE_CORE_URL` | Fly/Neon platform API using authorized agent context | agent, provider-worker, notification-worker, inference-worker | Automated platform/agent retrieval | live |
| `CHASE_PROVIDER_MODE` | Agent-generated / local defaults | provider-worker | Automated by coding agent | live |
| `CHASE_NOTIFICATION_MODE` | Agent-generated / local defaults | notification-worker | Automated by coding agent | live |
| `CHASE_INFERENCE_MODE` | Agent-generated / local defaults | inference-worker | Automated by coding agent | live |
| `BOX_ACCESS_TOKEN` | Existing authorized provider connector/API | provider-worker | Automated connector/API reuse | live |
| `BOX_API_BASE_URL` | Agent-generated / local defaults | provider-worker | Automated by coding agent | optional |
| `BOX_UPLOAD_URL` | Agent-generated / local defaults | provider-worker | Automated by coding agent | optional |
| `PINECONE_API_KEY` | Existing authorized provider connector/API | provider-worker | Automated connector/API reuse | live |
| `PINECONE_INDEX_HOST` | Existing authorized provider connector/API | provider-worker | Automated connector/API reuse | live |
| `PINECONE_NAMESPACE_PREFIX` | Agent-generated / local defaults | provider-worker | Automated by coding agent | optional |
| `STRIPE_SECRET_KEY` | Existing authorized provider connector/API | provider-worker | Automated connector/API reuse | live |
| `STRIPE_PRICE_ID` | Existing authorized provider connector/API | provider-worker | Automated connector/API reuse | live |
| `STRIPE_SUCCESS_URL` | Agent-generated / local defaults | provider-worker | Automated by coding agent | optional |
| `STRIPE_CANCEL_URL` | Agent-generated / local defaults | provider-worker | Automated by coding agent | optional |
| `RESEND_API_KEY` | Existing authorized provider connector/API | notification-worker | Automated connector/API reuse | live |
| `RESEND_FROM` | Existing authorized provider connector/API | notification-worker | Automated connector/API reuse | optional |
| `INFERENCE_BASE_URL` | Existing authorized provider connector/API | inference-worker | Automated connector/API reuse | live |
| `INFERENCE_API_KEY` | Existing authorized provider connector/API | inference-worker | Automated connector/API reuse | live |
| `INFERENCE_MODEL` | Existing authorized provider connector/API | inference-worker | Automated connector/API reuse | live |
| `FLY_API_TOKEN` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `FLY_ORG` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | live |
| `CHASE_CORE_APP` | Agent-generated / local defaults | taskfile | Automated by coding agent | live |
| `CHASE_AGENT_APP` | Agent-generated / local defaults | taskfile | Automated by coding agent | live |
| `CHASE_PROVIDER_WORKER_APP` | Agent-generated / local defaults | taskfile | Automated by coding agent | live |
| `CHASE_NOTIFICATION_WORKER_APP` | Agent-generated / local defaults | taskfile | Automated by coding agent | live |
| `CHASE_INFERENCE_WORKER_APP` | Agent-generated / local defaults | taskfile | Automated by coding agent | live |
| `NEON_API_KEY` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_PROJECT_ID` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_BRANCH_ID` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_API_BASE_URL` | Agent-generated / local defaults | taskfile | Automated by coding agent | optional |
| `BOX_TENANT_ROOT_FOLDER_ID` | Existing authorized provider connector/API | taskfile | Automated connector/API reuse | optional |
| `CHASE_CORE_IMAGE` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `CHASE_SPRITE_IMAGE` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_ENDPOINT_HOSTS` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_PROJECT_NAME` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_BRANCH_NAME` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_PARENT_BRANCH` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_BRANCH_PROTECTED` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_DATABASE_NAME` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_MIGRATION_ROLE` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |
| `NEON_RUNTIME_ROLE` | Fly/Neon platform API using authorized agent context | taskfile | Automated platform/agent retrieval | optional |

## Expected result

CHASE is configured, provisioned, deployed, and verified by the coding agent
through Taskfile operations. The Owner only authorizes access through supported
browser flows, authorizes the deployment batch after reviewing the read-only
plan, delivers the controlled Gmail corpus through the browser, and makes the
final consequential business approval.
