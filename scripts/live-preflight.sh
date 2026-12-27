#!/usr/bin/env bash
# Owner credential preflight for live Fly/Neon/provider gates.
# Prints only variable names and presence, never values.
set -euo pipefail
missing=0
check() {
  local name="$1"
  if [ -z "${!name:-}" ]; then
    echo "MISSING: $name"
    missing=1
  else
    echo "present: $name"
  fi
}
check CHASE_DATABASE_URL
check CHASE_DB_MODE
check CHASE_CORE_SIGNING_KEY
check CHASE_CORE_SIGNING_KID
check CHASE_CORE_PUBLIC_KEYS
check CHASE_AGENT_PRIVATE_KEY
check CHASE_AGENT_PUBLIC_KEY
check CHASE_PROVIDER_PUBLIC_KEY
check CHASE_NOTIFICATION_PUBLIC_KEY
check CHASE_INFERENCE_PUBLIC_KEY
check CHASE_OWNER_GOOGLE_SUB
check CHASE_GMAIL_SEND_MODE
check GOOGLE_CLIENT_ID
check GOOGLE_CLIENT_SECRET
check CHASE_GMAIL_KEY
check BOX_ACCESS_TOKEN
check PINECONE_API_KEY
check PINECONE_INDEX_HOST
check STRIPE_SECRET_KEY
check STRIPE_PRICE_ID
check RESEND_API_KEY
check INFERENCE_BASE_URL
check INFERENCE_API_KEY
check INFERENCE_MODEL
if [ "$missing" -ne 0 ]; then
  echo "LIVE GATES BLOCKED/NOT RUN: owner credentials or provider configuration missing."
  exit 1
fi
echo "LIVE PREFLIGHT: credentials present (live network/provider calls intentionally not made by preflight)."
