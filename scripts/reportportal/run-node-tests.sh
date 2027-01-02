#!/usr/bin/env bash
# Run node --test and optionally report results to ReportPortal.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

if [ "$#" -eq 0 ]; then
  echo "usage: $0 <test files/globs...>" >&2
  exit 2
fi

if [ -n "${RP_API_KEY:-}" ] && [ -n "${RP_ENDPOINT:-}" ] && [ -n "${RP_PROJECT:-}" ]; then
  export RP_LAUNCH="${RP_LAUNCH:-edulink-frontend-unit}"
  export RP_SERVICE="${RP_SERVICE:-frontend}"
  export RP_LAYER="${RP_LAYER:-unit}"
  echo "[reportportal] node:test -> launch '$RP_LAUNCH' ($RP_ENDPOINT / $RP_PROJECT)"
  exec node \
    --test \
    --test-reporter=spec --test-reporter-destination=stdout \
    --test-reporter="$ROOT/scripts/reportportal/node-test-reporter.mjs" --test-reporter-destination=stdout \
    "$@"
fi

exec node --test "$@"
