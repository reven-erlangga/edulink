"""Create/clean template DB utk provisioning — plans/22 (PC-0).

Source schema: `edulink_tenant` (pooled, selalu head alembic).
Template: `edulink_tenant_template` — schema penuh + config_registry seed,
TANPA data operasional (organization/school/users/audit/overrides NOL row).

Idempotent: DROP → CREATE TEMPLATE → truncate (semua kecuali config_registry).
Jalankan: make template
"""
from __future__ import annotations

import psycopg

from app.core.config import settings

ADMIN_URL = settings().migration_url_tenant.replace("+psycopg", "")
ADMIN_BASE = ADMIN_URL.rsplit("/", 1)[0]  # .../postgres (owner)

TEMPLATE_DB = "edulink_tenant_template"
SOURCE_DB = "edulink_tenant"

KEEP = {
    "config_registry",
    "alembic_tenant",  # version table milik alembic
}


def _tables_to_truncate(cur) -> list[str]:
    cur.execute(
        """
        SELECT table_name FROM information_schema.tables
        WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
        """
    )
    return [r[0] for r in cur.fetchall() if r[0] not in KEEP]


def main() -> None:
    owner_url = ADMIN_BASE + "/postgres"

    with psycopg.connect(owner_url) as conn:
        conn.autocommit = True  # CREATE/DROP DATABASE outside transaction
        with conn.cursor() as cur:
            cur.execute("SELECT 1 FROM pg_database WHERE datname = %s", (TEMPLATE_DB,))
            if cur.fetchone():
                # re-create secara keseluruhan (dev; template selalu source-of-truth)
                cur.execute('DROP DATABASE "%s"' % TEMPLATE_DB)
                print(f"dropped old {TEMPLATE_DB}")
            # source db mungkin berkoneksi aktif (RLS smoke dll); FORCE? postgres
            # versi 13+: WITH (FORCE)
            cur.execute(
                'CREATE DATABASE "%s" TEMPLATE "%s"' % (TEMPLATE_DB, SOURCE_DB)
            )
            print(f"created {TEMPLATE_DB} from {SOURCE_DB}")

        # bersihkan data operasional
        db_url = ADMIN_BASE + f"/{TEMPLATE_DB}"
        with psycopg.connect(db_url) as tconn, tconn.transaction():
            with tconn.cursor() as cur:
                tables = _tables_to_truncate(cur)
                if tables:
                    quoted = ", ".join(f'"{t}"' for t in tables)
                    cur.execute(f"TRUNCATE {quoted} CASCADE")
                cur.execute("SELECT count(*) FROM config_registry")
                n_keys = cur.fetchone()[0]
        print(f"cleaned — tables truncated: {len(tables)}; config_registry keys: {n_keys}")


if __name__ == "__main__":
    main()
