#!/usr/bin/env bash
# Agent-run key/secret provisioning wrapper. Delegates to the single tested
# staging/activation path in chase-provision so Fly secret staging semantics
# stay consistent across keys-provision, owner:live:secrets and deploy.
# Requires a genuine plan-bound Owner approval; values are never printed.
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"
exec go run ./cmd/chase-provision secrets --profile live
