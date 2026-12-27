#!/usr/bin/env bash
# Coding-agent live configuration preflight. Delegates to the single external
# config validator so it reports the same CONFIGURED/MISSING/INVALID names as
# owner:config:status, never reading arbitrary ambient secret values.
set -euo pipefail
ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"
exec go run ./cmd/chase-config status --profile live
