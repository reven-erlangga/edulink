#!/bin/sh
# EduLink backend — init DB (idempotent) + migrasi, lalu jalankan perintah.
# db_init membuat database edulink_tenant/platform + roles & grants
# per-database; aman dijalankan ulang setiap container start.
# Catatan: asumsi 1 replica — untuk multi-replica, migrasi dipindah ke job terpisah.
set -e

# Ambil secret dari DopBase lalu jalankan ulang entrypoint ini dengan env terisi.
# Guard DOPBASE_TOKEN: dopbase run mencabut token dari proses anak, jadi
# pemanggilan kedua tidak akan recurse.
if [ -n "${DOPBASE_ENV:-}" ] && [ -n "${DOPBASE_TOKEN:-}" ] && command -v dopbase >/dev/null 2>&1; then
  exec dopbase run "$DOPBASE_ENV" -- "$0" "$@"
fi

python scripts/db_init.py
alembic -c migrations/alembic-tenant.ini upgrade head
alembic -c migrations/alembic-platform.ini upgrade head

exec "$@"
