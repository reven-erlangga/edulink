#!/bin/sh
set -e

if [ -n "${DOPBASE_ENV:-}" ]; then
  exec dopbase run "$DOPBASE_ENV" -- "$@"
fi
exec "$@"
