# CHASE Owner Setup Checklist (browser-only)

The Owner never uses a CLI or terminal to supply credentials and never pastes a
secret, key, DSN, token, or password into chat. Configure everything through
vendor dashboards, OAuth consent screens, or approved platform interfaces. The
coding agent performs all Taskfile and platform operations and reports only
setting names plus `CONFIGURED` / `MISSING` / `INVALID`.

The coding agent currently reports live configuration as **BLOCKED / NOT RUN**
in the sandbox because required live settings are absent. Status names are
available in `plans/evidence/live-preflight-v2.log`; no secret values are logged.

## Owner Decision 1 — Gmail send Option A vs Option B

**Deadline: December 28, 2026, end of day Asia/Manila.**

- **Option A — real approved Gmail send:** a temporary, bounded Core-owned Gmail
  transport exception, preserving Flow + `TxApprovalAs`, exact-payload approval,
  single-use approval, Core-only OAuth custody, and durable receipts. The
  bounded live credential transport must be implemented and verified before
  live send.
- **Option B — reduced no-send demo:** Gmail retrieval, evidence-backed
  drafting, and exact-payload approval work; the UI explicitly states sending
  is unavailable and never shows a fake Completed/send receipt.

Current status: **BLOCKED pending Owner decision**. Live Gmail send is disabled
by default (`CHASE_GMAIL_SEND_MODE=disabled`); local reference mode (`local`)
is used only for deterministic tests. Gmail retrieval and mailbox identity
remediation apply under both options.

## Setting checklist

| Setting name | Service | Origin / owner dashboard | Recipient component | Scope / access | Secret? | Rotation / revocation | Verification |
|---|---|---|---|---|---|---|---|
| `CHASE_DATABASE_URL` | Core | Neon project/dashboard | `chase-core` | Runtime `NOBYPASSRLS` non-owner app role on app-owned Neon PostgreSQL 18 | Yes | Rotate app role password in Neon; redeploy Core | Coding-agent preflight `CONFIGURED`; startup role self-check |
| `CHASE_MIGRATION_DATABASE_URL` | Core | Neon project/dashboard | `chase-core` migration path | Migration-owner role, separate from runtime role | Yes | Rotate owner credentials in Neon; redeploy Core | Startup migration; runtime role check |
| `CHASE_DB_MODE` | Core | Deployment configuration | `chase-core` | `neon` live / `local` disposable tests only | Non-secret | Change config then redeploy | Preflight/config check |
| `CHASE_CORE_SIGNING_KEY` | Core | Fly dashboard protected secrets (installed by agent-run `keys:provision`; never printed) | `chase-core` | Ed25519 private key for Core-issued tokens; **Core only** | Yes | Rotate with coding-agent key provisioning; old key IDs rejected | Token tests |
| `CHASE_CORE_SIGNING_KID` | Core | Deployment configuration | `chase-core` | Key identifier (`core-v1`) | Non-secret | New kid on rotation | Token `kid` |
| `CHASE_CORE_PUBLIC_KEYS` | Agent + workers | Deployment configuration / agent-run provisioning | `chase-agent`, provider/notification/inference workers | Core public verification keys only (`kid:base64,...`) | Non-secret | Update verifiers through agent-run provisioning before rotation | Worker/agent token tests |
| `CHASE_AGENT_PUBLIC_KEY` | Core | Deployment configuration / agent-run provisioning | `chase-core` | Verifies Personal Agent inbound identity only | Non-secret | Replace on key rotation | `TestComponentCannotForgeAnotherComponent` |
| `CHASE_AGENT_PRIVATE_KEY` | Personal Agent | Fly dashboard protected secrets (agent-run provisioning; never printed) | `chase-agent` | Agent's own identity key; cannot mint Core tokens | Yes | Rotate agent key pair and matching Core public key via agent-run provisioning | Poll auth tests |
| `CHASE_PROVIDER_PUBLIC_KEY` | Core | Deployment configuration | `chase-core` | Optional configured identity public key; workers accept Core-issued operation tokens | Non-secret | Rotate with agent-run provisioning | Worker auth tests |
| `CHASE_NOTIFICATION_PUBLIC_KEY` | Core | Deployment configuration | `chase-core` | Optional configured identity public key; worker accepts Core-issued operation tokens | Non-secret | Rotate with agent-run provisioning | Worker auth tests |
| `CHASE_INFERENCE_PUBLIC_KEY` | Core | Deployment configuration | `chase-core` | Optional configured identity public key; worker accepts Core-issued operation tokens | Non-secret | Rotate with agent-run provisioning | Worker auth tests |
| `CHASE_CORE_URL` | Agent + workers | Deployment configuration | `chase-agent`, provider/notification/inference workers | Core HTTPS URL used for component dispatch and durable token replay checks | Non-secret | Update with deployment | Worker/agent smoke; replay tests |
| `CHASE_PROVIDER_WORKER_URL`, `CHASE_NOTIFICATION_WORKER_URL`, `CHASE_INFERENCE_WORKER_URL` | Core | Deployment configuration | `chase-core` | Internal HTTPS endpoints for the three separated worker services | Non-secret | Update with deployment | Worker contract tests; `/healthz` |
| `CHASE_TENANT_ID` | Core | Deployment configuration | `chase-core` | Pre-provisioned demo tenant ID | Non-secret | Change only with matching DB provisioning | Membership/OIDC tests |
| `CHASE_OWNER_EMAIL` | Core / Notification Worker | Deployment configuration | `chase-core`, notification worker | Authorized Owner email / template recipient | Non-secret | Update with membership | OIDC membership tests |
| `CHASE_CLIENT_SENDER_EMAILS` | Core | Deployment configuration | `chase-core` | Trusted extra client sender email(s) for deterministic Gmail thread binding; comma-separated | Non-secret | Update when controlled sender changes | Gmail sync/case tests |
| `GOOGLE_CLIENT_ID` | Core | Google Cloud Console / OAuth consent screen | `chase-core` | OIDC + Gmail OAuth client ID | Non-secret | Rotate OAuth client in Google Cloud Console | Browser OAuth |
| `GOOGLE_CLIENT_SECRET` | Core | Google Cloud Console | `chase-core` | OIDC + Gmail OAuth client secret | Yes | Rotate in Google Cloud Console and Fly dashboard | Browser OAuth |
| `GOOGLE_AUTH_URL`, `GOOGLE_TOKEN_URL`, `GOOGLE_ISSUER`, `GOOGLE_TOKENINFO_URL` | Core | Deployment configuration | `chase-core` | Google OAuth/OIDC endpoints | Non-secret | Only change for an approved provider config | `TestGoogleOIDCVerifierPositiveAndNegative` |
| `CHASE_OIDC_REDIRECT_URL` | Core | Google Cloud Console + deployment config | `chase-core` | Exact approved redirect URI | Non-secret | Update both places together | OIDC callback test |
| `CHASE_GMAIL_REDIRECT_URL` | Core | Google Cloud Console + deployment config | `chase-core` | Exact approved Gmail redirect URI | Non-secret | Update both places together | Gmail OAuth test |
| `CHASE_GMAIL_KEY` / `CHASE_GMAIL_KEY_VERSION` | Core | Fly dashboard protected secrets | `chase-core` | AES-256-GCM key for Core-only Gmail refresh-token custody | Key yes; version non-secret | Re-encrypt vault with new version before retiring old key | `TestGmailVaultRoundTripAndRotation` |
| `CHASE_GMAIL_SEND_MODE` | Core | Deployment configuration | `chase-core` | `disabled` default; `option-a` only after Owner decision and implementation; `local` only for local tests | Non-secret | Change only after explicit Owner decision | `TestGmailSendDisabledBlocksApproval` |
| `CHASE_OWNER_GOOGLE_SUB` | Core | Deployment configuration | `chase-core` | Optional stable Owner Google `sub` pin | Non-secret | Update only with Owner identity change | OIDC tests |
| `BOX_ACCESS_TOKEN` (or approved Box OAuth integration) | Provider Worker | Box developer dashboard | `chase-provider-worker` | Tenant root/descendant-verified file access and evidence-index upload | Yes | Revoke/rotate in Box; redeploy worker | Live Box verify (BLOCKED without credential) |
| `BOX_TENANT_ROOT_FOLDER_ID` / `chase_tenants.box_root_id` | Core -> Provider Worker | Box dashboard + Core trusted config | `chase-provider-worker` | Exact approved demo root folder | Non-secret | Update with Owner-approved folder migration | Root ancestry negative tests |
| `PINECONE_API_KEY` / `PINECONE_INDEX_HOST` / `PINECONE_NAMESPACE_PREFIX` | Provider Worker | Pinecone dashboard | `chase-provider-worker` | Index access; namespace derived server-side from tenant | API key secret; rest non-secret | Rotate key in Pinecone; redeploy | Live Pinecone query (BLOCKED without credential) |
| `STRIPE_SECRET_KEY`, `STRIPE_PRICE_ID`, `STRIPE_WEBHOOK_SECRET` | Provider Worker / Core | Stripe test dashboard | `chase-provider-worker` / `chase-core` | CHASE SaaS subscription billing only; never Acme invoice collection | Yes | Rotate in Stripe dashboard and Fly secrets | Stripe test-mode live (BLOCKED without credential) |
| `RESEND_API_KEY`, `RESEND_WEBHOOK_SECRET`, `RESEND_FROM` | Notification Worker / Core | Resend dashboard | `chase-notification-worker` / `chase-core` | Approval-needed notification only | Yes | Rotate in Resend dashboard and Fly secrets | Resend live (BLOCKED without credential) |
| `INFERENCE_BASE_URL`, `INFERENCE_API_KEY`, `INFERENCE_MODEL` | Inference Worker | Model provider dashboard | `chase-inference-worker` | Model-only inference; no DB/provider credentials | API key yes; rest non-secret | Rotate key at provider and Fly secret | Inference live (BLOCKED without credential) |
| `CHASE_PROVIDER_MODE`, `CHASE_NOTIFICATION_MODE`, `CHASE_INFERENCE_MODE` | Workers | Deployment configuration | respective worker | `live` in deployment; `local` only in tests | Non-secret | Change with deployment | Startup log/health |
| `CHASE_HTTP_ADDR` | Core / workers | Deployment configuration | all services | Listen address | Non-secret | Redeploy | `/healthz` / `/readyz` |

## Owner browser actions

1. In Google Cloud Console, create/configure the OAuth client for the approved redirect URIs, enable the Gmail API, and add the Owner Google account as a test user if the app is still in testing.
2. Sign in to CHASE Core with the authorized Owner Google account; use the dashboard **Connect Gmail** control to complete Gmail consent separately (Gmail read-only, plus send scope only under Option A). Use **Sync Gmail** after corpus delivery, or let the first run retrieve it automatically.
3. In Fly dashboard, confirm the protected settings installed by the coding agent's zero-CLI provisioning path: Core holds the Core signing private key; the Personal Agent holds its own identity key; workers hold only Core public verification keys and call Core for durable replay checks. No private key is copied through a terminal or chat.
4. In Neon dashboard, confirm the CHASE database with **two roles**: migration owner for `CHASE_MIGRATION_DATABASE_URL` and runtime `NOBYPASSRLS` non-owner app role for `CHASE_DATABASE_URL`. Do not paste a database password into chat.
5. In Box dashboard, authorize the app and confirm the approved tenant root folder and the four source documents.
6. In Pinecone dashboard, create/confirm the index and host configuration; do not choose an arbitrary namespace in a request.
7. In Stripe test dashboard, create one CHASE SaaS product/price and the webhook endpoint/secret. Never link Stripe to the freelancer's Acme invoice.
8. In Resend dashboard, verify the sender domain, API key and webhook secret.
9. In the model provider dashboard, configure the single inference model and credential.
10. Confirm controlled Gmail sender/receiver identities and complete the corpus delivery actions below.

## Gmail Demo Corpus — Owner Browser Actions

The coding agent prepares the complete message pack in
[`docs/demo-corpus-delivery.md`](demo-corpus-delivery.md). The Owner must send
those messages from the controlled sender account(s) through the normal Gmail
browser compose/reply interface so Gmail creates genuine message IDs, thread
IDs, timestamps and headers.

1. Review the sender account(s), demo receiver mailbox, recipients, and all message contents in `docs/demo-corpus-delivery.md`.
2. Authorize the controlled delivery in chat.
3. Sign in to the controlled sender account(s) in Gmail's browser UI.
4. Send the prepared messages in the stated order/threads using Gmail's normal compose and reply interface. Do not use this CHASE repository's Gmail send capability for the corpus; that is reserved for the single Owner-approved response to the client under Option A.
5. Confirm completion to the coding agent in chat.

Afterward the coding agent retrieves the messages through the authorized Core
Gmail read path, verifies the actual Gmail IDs/thread IDs/timestamps, checks
message and thread counts, confirms deterministic case scoping (bound client
threads included; distractors excluded), and records the result as `LIVE PASS`
only after real provider retrieval. Until then the live corpus gate is
**BLOCKED / NOT RUN** and the synthetic local fixtures remain explicitly
labelled local only.

## Owner browser acceptance checklist (final UI gate)

The coding agent runs the local HTTP/CSP tests and smallest browser smoke test;
the Owner performs the final live browser acceptance in their own browser:

1. Open CHASE `/` while signed out: verify a clear **Sign in with Google** link appears (not a generic error).
2. Sign in with the authorized Owner Google account: verify the workspace/case loads with the correct client, invoice, and Gmail status.
3. Verify the wrong-account path shows the permission/access-needed message and does not reveal case data.
4. Use **Connect Gmail** in the browser; consent with the Owner mailbox. Verify the header changes to Gmail connected. Use **Sync Gmail** after delivery if the case is not already populated.
5. Start the review. Verify the Working view shows recorded progress from Core, and refresh restores the same persisted state. If an ambiguous email thread is not linked to the case, verify the **Messages not linked to this case** section appears; use **Link to INV-001** once and confirm the thread joins the case and is remembered after the next **Sync Gmail**.
6. Verify the Needs your approval view shows: client correspondence, what CHASE found/recommends, verified Box evidence with page/section and passage, exact recipient, exact subject, exact body, short digest and expiry, and the exact-payload warning.
7. Under Option B, verify sending is disabled/blocked and no Completed/send receipt appears. Under Option A, review exact payload and approve once; verify the real Gmail receipt appears and refresh preserves it.
8. Verify escalation asks for a reason, pauses the case, sends nothing, and creates no new approval.
9. Verify each blocked state uses ordinary business language and the correct reason (Gmail expired/no correspondence, Box unverifiable, no matching evidence, ambiguous governing SOW, approval payload changed, Gmail outcome unknown).

## Current status in this environment

- Coding-agent preflight — **BLOCKED** (missing owner credentials/configuration; the preflight emits only setting names with `CONFIGURED` / `MISSING` / `INVALID`).
- Local deterministic verification — **LOCAL PASS** only, including the local headless-Chrome UI smoke test; live Owner-browser acceptance remains **NOT RUN** until deployment.
- No live Fly/Neon/Google/Box/Pinecone/Stripe/Resend/model operation was performed without Owner authorization.
- Migrations and runtime role separation are enforced at Core startup; live Neon role confirmation remains an Owner browser action.
