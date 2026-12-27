#!/usr/bin/env bash
# Live-configuration preflight for the coding agent. Emits only setting names
# and exactly CONFIGURED / MISSING / INVALID; never prints values or secrets.
set -euo pipefail

missing=0
invalid=0

print_state() {
  local name="$1" state="$2"
  echo "${state}: ${name}"
  case "$state" in
    MISSING) missing=1 ;;
    INVALID) invalid=1 ;;
  esac
}

check_present() {
  local name="$1"
  if [ -z "${!name:-}" ]; then print_state "$name" MISSING; else print_state "$name" CONFIGURED; fi
}

check_enum() {
  local name="$1" allowed="$2"
  local value="${!name:-}"
  if [ -z "$value" ]; then print_state "$name" MISSING; return; fi
  case " $allowed " in
    *" $value "*) print_state "$name" CONFIGURED ;;
    *) print_state "$name" INVALID ;;
  esac
}

# Validate encoded key material using the environment variable name only; the
# value never leaves the process and is never echoed.
check_key() {
  local name="$1" kind="$2"
  local value="${!name:-}"
  if [ -z "$value" ]; then print_state "$name" MISSING; return; fi
  if NAME="$name" KIND="$kind" python3 - <<'PY'
import base64, os
raw = os.environ.get("NAME", "")
v = os.environ.get(raw, "").strip()
kind = os.environ.get("KIND", "")
def dec(s):
    try:
        return bytes.fromhex(s)
    except Exception:
        pass
    for pad in ("", "=", "==", "==="):
        for decfn in (base64.b64decode, base64.urlsafe_b64decode):
            try:
                out = decfn(s + pad, validate=True)
                if out:
                    return out
            except Exception:
                continue
    return None
if kind == "public":
    key = dec(v)
    ok = key is not None and len(key) == 32
elif kind == "private":
    key = dec(v)
    ok = key is not None and len(key) in (32, 64)
elif kind == "core_public_map":
    ok = False
    for part in v.split(","):
        part = part.strip()
        if not part:
            continue
        if ":" not in part:
            ok = False
            break
        kid, keyraw = part.split(":", 1)
        key = dec(keyraw.strip())
        if not kid.strip() or key is None or len(key) != 32:
            ok = False
            break
        ok = True
elif kind == "gmail_key":
    key = dec(v)
    ok = key is not None and len(key) == 32
else:
    ok = False
raise SystemExit(0 if ok else 1)
PY
  then print_state "$name" CONFIGURED; else print_state "$name" INVALID; fi
}

check_present CHASE_DATABASE_URL
check_present CHASE_MIGRATION_DATABASE_URL
check_enum CHASE_DB_MODE "neon"
check_key CHASE_CORE_SIGNING_KEY private
check_present CHASE_CORE_SIGNING_KID
check_key CHASE_CORE_PUBLIC_KEYS core_public_map
check_key CHASE_AGENT_PRIVATE_KEY private
check_key CHASE_AGENT_PUBLIC_KEY public
check_present CHASE_CORE_URL
check_present CHASE_TENANT_ID
check_present CHASE_OWNER_EMAIL
check_present CHASE_CLIENT_SENDER_EMAILS
check_present CHASE_HTTP_ADDR
check_present CHASE_PROVIDER_WORKER_URL
check_present CHASE_NOTIFICATION_WORKER_URL
check_present CHASE_INFERENCE_WORKER_URL
check_enum CHASE_GMAIL_SEND_MODE "disabled option-a"
check_present GOOGLE_CLIENT_ID
check_present GOOGLE_CLIENT_SECRET
check_present CHASE_OIDC_REDIRECT_URL
check_present CHASE_GMAIL_REDIRECT_URL
check_key CHASE_GMAIL_KEY gmail_key
check_present CHASE_GMAIL_KEY_VERSION
check_present BOX_ACCESS_TOKEN
check_enum CHASE_PROVIDER_MODE "live"
check_present PINECONE_API_KEY
check_present PINECONE_INDEX_HOST
check_present STRIPE_SECRET_KEY
check_present STRIPE_PRICE_ID
check_present STRIPE_WEBHOOK_SECRET
check_enum CHASE_NOTIFICATION_MODE "live"
check_present RESEND_API_KEY
check_present RESEND_WEBHOOK_SECRET
check_enum CHASE_INFERENCE_MODE "live"
check_present INFERENCE_BASE_URL
check_present INFERENCE_API_KEY
check_present INFERENCE_MODEL

if [ "$missing" -ne 0 ] || [ "$invalid" -ne 0 ]; then
  echo "LIVE GATES BLOCKED/NOT RUN: configuration MISSING or INVALID."
  exit 1
fi
echo "LIVE PREFLIGHT: all required settings CONFIGURED (live network/provider calls intentionally not made)."
