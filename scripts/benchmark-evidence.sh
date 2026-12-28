#!/usr/bin/env bash
# Generate a durable per-run benchmark evidence summary from a raw
# transcript. Raw transcripts are gitignored under plans/evidence/raw/;
# summaries under plans/evidence/summaries/ are the tracked record.
# Usage: benchmark-evidence.sh <kind> <raw-log> <exit-code>
set -u
kind=${1:?kind required}
log=${2:?raw log required}
code=${3:?exit code required}

ts=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p plans/evidence/summaries plans/evidence/raw
out="plans/evidence/summaries/${kind}-${ts}.md"

sha=$(git rev-parse --short HEAD 2>/dev/null || echo unknown)
status=PASS
[ "$code" -ne 0 ] && status=FAIL
passes=$(grep -c -- '^--- PASS' "$log" 2>/dev/null || true)
fails=$(grep -c -- '^--- FAIL' "$log" 2>/dev/null || true)
passes=${passes:-0}
fails=${fails:-0}

{
  echo "# Benchmark evidence summary: benchmark:${kind}"
  echo
  echo "- UTC: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "- Task: benchmark:${kind}"
  echo "- HEAD: ${sha}"
  echo "- Exit code: ${code} (${status})"
  echo "- Tests: ${passes} PASS, ${fails} FAIL (top-level events in raw log)"
  echo "- Raw log: ${log} (gitignored under plans/evidence/raw/)"
  echo
  echo "## Scenario locks"
  for lock in benchmarks/scenarios/*/corpus.lock; do
    echo
    echo "### ${lock}"
    sed 's/^/- /' "$lock"
  done
  echo
  echo "## Result digests (from raw log)"
  grep -E 'determinism .*run1=|BENCHMARK PASS' "$log" 2>/dev/null | sed 's/^/- /' || echo "- (none recorded)"
} > "$out"

# Secrets scan over summary and raw log; a hit fails generation so a
# credential can never ride along into the tracked summary.
if grep -Eq 'sk_live_|ghp_[A-Za-z0-9]|AKIA[0-9A-Z]{16}|BEGIN [A-Z ]*PRIVATE KEY|client_secret' "$out" "$log" 2>/dev/null; then
  echo "benchmark-evidence: SECRETS SCAN HIT in ${out} or ${log}" >&2
  exit 2
fi
echo "summary: ${out}"
