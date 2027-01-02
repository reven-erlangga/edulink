#!/bin/sh
# Load secrets from DopBase, then run the service with them in the environment.
# The second pass does not recurse because `dopbase run` strips DOPBASE_TOKEN
# from the child process.
set -e

if [ -n "${DOPBASE_ENV:-}" ] && [ -n "${DOPBASE_TOKEN:-}" ] && command -v dopbase >/dev/null 2>&1; then
  exec dopbase run "$DOPBASE_ENV" -- "$0" "$@"
fi

exec "$@"
