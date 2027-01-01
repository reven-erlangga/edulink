#!/usr/bin/env bash
# Run Go tests and optionally report them to ReportPortal via the official goRP CLI.
# Usage: run-go-tests.sh <module-dir> <launch-name> [go test args...]
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <module-dir> <launch-name> [go test args...]" >&2
  exit 2
fi

module_dir="$1"
launch_name="$2"
if [ -n "${RP_LAUNCH:-}" ]; then
  launch_name="$RP_LAUNCH"
fi
shift 2

case "$module_dir" in
  /*) workdir="$module_dir" ;;
  *) workdir="$ROOT/$module_dir" ;;
esac
if [ ! -d "$workdir" ]; then
  echo "module dir not found: $module_dir" >&2
  exit 2
fi
cd "$workdir"

rp_enabled=0
if [ -n "${RP_API_KEY:-}" ] && [ -n "${RP_ENDPOINT:-}" ] && [ -n "${RP_PROJECT:-}" ]; then
  rp_enabled=1
fi

if [ "$rp_enabled" -eq 0 ]; then
  exec go test -count=1 "$@"
fi

out_dir="$ROOT/.reportportal"
mkdir -p "$out_dir"
safe_name="$(printf '%s' "$launch_name" | tr -c 'A-Za-z0-9._-' '_')"
json_file="$out_dir/${safe_name}.jsonl"

echo "[reportportal] go test -> launch '$launch_name' ($RP_ENDPOINT / $RP_PROJECT)"
go test -count=1 -json "$@" >"$json_file"
test_status=$?

if command -v python3 >/dev/null 2>&1; then
  python3 - "$json_file" <<'PY'
import json, sys
path = sys.argv[1]
for line in open(path, encoding="utf-8"):
    try:
        event = json.loads(line)
    except json.JSONDecodeError:
        continue
    if event.get("Action") == "output":
        sys.stdout.write(event.get("Output", ""))
    elif event.get("Action") in ("pass", "fail", "skip") and event.get("Test") is None:
        sys.stdout.write(f"[{event['Action']}] {event.get('Package','')}\n")
PY
else
  cat "$json_file"
fi

gorp_bin=""
if gorp_bin="$("$ROOT/scripts/reportportal/install-gorp.sh" 2>/dev/null)"; then
  args=(
    report test2json
    --file "$json_file"
    --launchName "$launch_name"
    --print-launch-uuid
    --attr "service:${RP_SERVICE:-edulink}"
    --attr "layer:${RP_LAYER:-unknown}"
  )
  if [ -n "${RP_ATTRIBUTES:-}" ]; then
    IFS=';' read -ra extra_attrs <<< "$RP_ATTRIBUTES"
    for attr in "${extra_attrs[@]}"; do
      [ -n "$attr" ] && args+=(--attr "$attr")
    done
  fi
  echo "[reportportal] uploading $json_file via goRP"
  if ! GORP_HOST="${RP_ENDPOINT%/}" GORP_API_KEY="$RP_API_KEY" GORP_PROJECT="$RP_PROJECT" \
    "$gorp_bin" "${args[@]}"; then
    echo "[reportportal] warning: failed to upload Go test results" >&2
    if [ "${RP_STRICT:-0}" = "1" ] && [ "$test_status" -eq 0 ]; then
      test_status=1
    fi
  fi
else
  echo "[reportportal] warning: could not download goRP; keeping local test results" >&2
  if [ "${RP_STRICT:-0}" = "1" ] && [ "$test_status" -eq 0 ]; then
    test_status=1
  fi
fi

exit "$test_status"
