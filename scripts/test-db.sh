#!/usr/bin/env bash
# Run CHASE tests against a disposable PostgreSQL 18 container.
# Usage: scripts/test-db.sh [go test flags...]
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
if ! command -v docker >/dev/null 2>&1; then
  echo "test-db: docker unavailable" >&2
  exit 3
fi
NAME="chase-test-pg-$$-$(od -An -tx1 -N3 /dev/urandom | tr -d ' \n')"
PW="chase-test-pw"
IMG="postgres@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71"
cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker run -d --rm --name "$NAME" \
  --label studio.devtest.managed=true \
  --label "studio.devtest.pid=$$" \
  --label studio.devtest.lane=chase-test \
  -e POSTGRES_PASSWORD="$PW" \
  -e POSTGRES_DB=chasetest \
  -p '127.0.0.1::5432' "$IMG" >/dev/null || {
  echo "test-db: container start failed" >&2
  exit 1
}
for _ in $(seq 1 60); do
  docker exec "$NAME" pg_isready -U postgres -h 127.0.0.1 -p 5432 >/dev/null 2>&1 && break
  sleep 1
done
docker exec "$NAME" pg_isready -U postgres -h 127.0.0.1 -p 5432 >/dev/null 2>&1 || {
  echo "test-db: container never became ready" >&2
  exit 1
}
PORT="$(docker port "$NAME" 5432 | head -1 | sed 's/.*://')"
if [ -z "$PORT" ]; then
  echo "test-db: no mapped port" >&2
  exit 1
fi
DSN="postgres://postgres:$PW@127.0.0.1:$PORT/chasetest?sslmode=disable"
cd "$ROOT"
TEST_CHASE_DATABASE_URL="$DSN" go test ./... -count=1 "$@"
