#!/bin/sh
set -e
if [ -n "${DOPBASE_ENV:-}" ] && [ -n "${DOPBASE_TOKEN:-}" ] && command -v dopbase >/dev/null 2>&1; then
  exec dopbase run "$DOPBASE_ENV" -- "$0" "$@"
fi
exec "$@"
