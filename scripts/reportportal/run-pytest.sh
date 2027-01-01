#!/usr/bin/env bash
# Run backend pytest and optionally report to ReportPortal with pytest-reportportal.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
if [ -x "$ROOT/.venv/bin/python" ]; then
  PY="$ROOT/.venv/bin/python"
else
  PY="${PYTHON:-python3}"
fi

cd "$ROOT/backend"
args=("$@")

rp_enabled=0
if [ -n "${RP_API_KEY:-}" ] && [ -n "${RP_ENDPOINT:-}" ] && [ -n "${RP_PROJECT:-}" ]; then
  rp_enabled=1
fi

if [ "$rp_enabled" -eq 1 ]; then
  if "$PY" -c 'import pytest_reportportal' >/dev/null 2>&1; then
    export RP_LAUNCH="${RP_LAUNCH:-edulink-backend-pytest}"
    export RP_LAUNCH_ATTRIBUTES="${RP_LAUNCH_ATTRIBUTES:-service:backend;layer:feature;ci:${CI:-local}}"
    args+=(--reportportal)
    echo "[reportportal] pytest -> launch '$RP_LAUNCH' ($RP_ENDPOINT / $RP_PROJECT)"
  else
    echo "[reportportal] warning: pytest-reportportal is not installed; running without reporting" >&2
    if [ "${RP_STRICT:-0}" = "1" ]; then
      exit 1
    fi
  fi
fi

"$PY" -m pytest "${args[@]}"
