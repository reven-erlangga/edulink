#!/bin/sh
set -eu

export PLUNK_RESET_TEMPLATE_BODY="$(cat /templates/password-reset.html)"
psql -v ON_ERROR_STOP=1 -f /seed/seed.sql
