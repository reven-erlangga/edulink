#!/bin/sh
# EduLink Platform — load runtime secrets from DopBase when configured, then exec.
set -e

if [ -n "${DOPBASE_ENV:-}" ] && [ -n "${DOPBASE_TOKEN:-}" ] && command -v dopbase >/dev/null 2>&1; then
  exec dopbase run "$DOPBASE_ENV" -- "$@"
fi
exec "$@"
