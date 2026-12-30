## Context

1. Restart the approval server with:
- --redirect-url http://localhost:8099/auth/callback
2. Make sure http://localhost:8099/auth/callback is listed and saved in Google Cloud Console under the OAuth client ending in ...1frbervi.apps.googleusercontent.com (Authorized redirect URIs).
3. Open http://localhost:8099/ — not 127.0.0.1 — so the OAuth cookie host matches the callback.
4. Sign in with ask@pithomlabs.com, register the key, and approve the plan.
If Google still reports redirect_uri_mismatch for the localhost callback, check that the Google Cloud client type is Web application and that all four URIs are listed under that exact client ID; some changes can take a few minutes to propagate.

# Live demo configuration TODO

For the live demo, the only file under `/home/chaschel/.chase/` that you need
to populate is:

- `/home/chaschel/.chase/live.env`

Do not edit or create any other files under `/home/chaschel/.chase/`:

- Do not edit `local.env`.
- Do not edit anything under `keys/` (Core/Agent identities and the Gmail vault
  key are already generated there or in `live.env`).
- Do not edit anything under `state/` (provenance, plan, approval key, and
  consumption markers are agent-managed).
- Do not add any environment variable that is not listed below; unknown keys
  are rejected by the configuration validator.

Keep `/home/chaschel/.chase/` at mode `0700` and `live.env` at mode `0600`.

## Variables to add to `/home/chaschel/.chase/live.env`

These exact five variables are currently missing and are required to complete
the live configuration for the demo:

```dotenv
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
CHASE_CLIENT_SENDER_EMAILS=
INFERENCE_BASE_URL=
INFERENCE_API_KEY=
```

What each one must be:

| Variable | Required value |
|---|---|
| `GOOGLE_CLIENT_ID` | Google OAuth 2.0 Web client ID for the CHASE Core/approval OAuth flows. |
| `GOOGLE_CLIENT_SECRET` | Matching Google OAuth 2.0 client secret. |
| `CHASE_CLIENT_SENDER_EMAILS` | Comma-separated Gmail address(es) of the controlled client sender account(s) that will deliver the 14-message/5-thread demo corpus. Do not include the distractor or accounts-payable sender addresses. |
| `INFERENCE_BASE_URL` | Base URL of the OpenAI-compatible chat-completions endpoint, for example `https://api.openai.com/v1` (for a Fly connector gateway, use the gateway URL discovered by the coding agent). |
| `INFERENCE_API_KEY` | API key for that inference endpoint (if the endpoint requires bearer authentication). |

`GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` require a Google OAuth client
configured with these exact authorized redirect URIs:

- `https://chase-core.fly.dev/auth/google/callback`
- `https://chase-core.fly.dev/gmail/callback`
- `http://localhost:8099/auth/callback` (local Owner plan-approval server — canonical browser-facing host; the server binds `127.0.0.1`, but always start the flow from `localhost`, never `127.0.0.1`, or the OAuth cookie will not match the callback)

Enable the Gmail API for that Google Cloud project and add the Owner Google
account as an authorized test user if the OAuth consent screen is in testing
mode.

## Existing lines in `/home/chaschel/.chase/live.env` that must be changed

These variables already exist in `live.env`. Edit the existing lines; do not
add duplicate lines (the parser rejects duplicate keys).

| Variable | Current value | Required value |
|---|---|---|
| `CHASE_GMAIL_SEND_MODE` | `disabled` | Keep `disabled`. `resend` and `option-a` customer-send modes were removed in v0.1.0 (D8) and are rejected explicitly; customer delivery is unavailable. |
| `INFERENCE_MODEL` | `gpt-4o-mini` | Leave as is if your endpoint serves `gpt-4o-mini`; otherwise change it to the exact model identifier used by your inference endpoint. |

## Complete set for the live demo

That is the complete manual input set:

1. Add: `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`,
   `CHASE_CLIENT_SENDER_EMAILS`, `INFERENCE_BASE_URL`, `INFERENCE_API_KEY`.
2. Keep: `CHASE_GMAIL_SEND_MODE=disabled` (resend/option-a are rejected).
3. Change only if needed: `INFERENCE_MODEL` from `gpt-4o-mini` to your actual
   model ID.

Everything else needed for the live demo is already populated or will be
populated automatically by the coding agent during authorized provisioning and
seeding:

- Fly/Neon authentication, organization, app names, Neon project, and
  Box/Pinecone/Stripe/Resend connector gateway URLs.
- Core/Agent private identities, public keys, Gmail vault key, and Gmail key
  version.
- Google endpoint URLs and OAuth callback URLs already in `live.env`.
- Neon branch/database roles and DSNs (during `owner:live:provision`).
- Worker Sprite URLs and Core URL (during `owner:live:provision`).
- Stripe SaaS test price ID (during `owner:live:provision`).
- Box tenant root folder ID (during `owner:live:seed`).

No other `/home/chaschel/.chase/` file or environment variable needs to be
populated.

After editing `live.env`, tell the coding agent so it can record the
Owner-provided acquisition provenance in `state/provenance-live.json`, validate
the configuration, and continue with the plan/approval/provisioning sequence.
Do not edit files under `state/` yourself.



