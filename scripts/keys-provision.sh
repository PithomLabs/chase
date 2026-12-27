#!/usr/bin/env bash
# Agent-run, zero-Owner-CLI key provisioning for CHASE Core and Agent.
# Generates Ed25519 keys into a private 0600 temp directory and installs them
# through the authenticated Fly CLI/API. Values are never printed to stdout,
# stderr, or logs. Removes dead worker private-key requirements: workers hold
# only the Core public verification key and use durable Core JTI replay checks.
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

if ! command -v fly >/dev/null 2>&1; then
  echo "keys-provision: fly CLI unavailable; coding agent needs Fly authentication (task owner:fly-auth or FLY_API_TOKEN in agent environment)" >&2
  exit 3
fi
if [ -z "${FLY_API_TOKEN:-}" ] && ! fly auth whoami >/dev/null 2>&1; then
  echo "keys-provision: Fly authentication missing; run task owner:fly-auth (browser-mediated) or have FLY_API_TOKEN available to the coding agent" >&2
  exit 2
fi

: "${CHASE_CORE_APP:?CHASE_CORE_APP app name required for agent-run provisioning}"
: "${CHASE_AGENT_APP:?CHASE_AGENT_APP app name required for agent-run provisioning}"
: "${CHASE_PROVIDER_WORKER_APP:?CHASE_PROVIDER_WORKER_APP app name required}"
: "${CHASE_NOTIFICATION_WORKER_APP:?CHASE_NOTIFICATION_WORKER_APP app name required}"
: "${CHASE_INFERENCE_WORKER_APP:?CHASE_INFERENCE_WORKER_APP app name required}"

CONFIG_DIR="${CHASE_CONFIG_DIR:-$HOME/.chase}"
if [ -f "$CONFIG_DIR/keys/core.env" ] && [ -f "$CONFIG_DIR/keys/agent.env" ] && [ -f "$CONFIG_DIR/keys/workers.env" ]; then
  TMPDIR_KEYS="$CONFIG_DIR/keys"
  cleanup() { :; }
  trap cleanup EXIT
else
  TMPDIR_KEYS="$(mktemp -d "${TMPDIR:-/tmp}/chase-keys.XXXXXX")"
  cleanup() { rm -rf "$TMPDIR_KEYS"; }
  trap cleanup EXIT
  chmod 700 "$TMPDIR_KEYS"
  go run ./cmd/chase-keygen -dir "$TMPDIR_KEYS" -kid "${CHASE_CORE_SIGNING_KID:-core-v1}"
fi

# fly secrets import reads KEY=VALUE lines from stdin; secret values never enter
# argv or output.
fly secrets import --app "$CHASE_CORE_APP" < "$TMPDIR_KEYS/core.env"
fly secrets import --app "$CHASE_AGENT_APP" < "$TMPDIR_KEYS/agent.env"
fly secrets import --app "$CHASE_PROVIDER_WORKER_APP" < "$TMPDIR_KEYS/workers.env"
fly secrets import --app "$CHASE_NOTIFICATION_WORKER_APP" < "$TMPDIR_KEYS/workers.env"
fly secrets import --app "$CHASE_INFERENCE_WORKER_APP" < "$TMPDIR_KEYS/workers.env"
echo "keys-provision: installed Core/Agent identities and Core public keys; values withheld"
