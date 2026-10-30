"""Init 2 database + roles — portabel (tanpa psql binary), via psycopg.

Target: postgres EnvKit (native, 127.0.0.1:5432) maupun docker ke depan —
saat dockerization, override URL via EDULINK_MIGRATION_URL_* env.
Jalankan: make db-init
Idempotent: CREATE DATABASE hanya bila belum ada; role CREATE via DO-block.
"""
from __future__ import annotations

from pathlib import Path

import psycopg

from app.core.config import settings

REPO_ROOT = Path(__file__).resolve().parents[2]
ROLES_SQL = (REPO_ROOT / "db" / "init" / "02-create-roles.sql").read_text()

NEW_DBS = ("edulink_tenant", "edulink_platform")


def main() -> None:
    # settings URLs memakai scheme SQLAlchemy (`postgresql+psycopg://`) — psycopg
    # menerima URI `postgresql://`; strip driver token.
    owner = settings().migration_url_tenant.replace("+psycopg", "")
    admin_url = owner.rsplit("/", 1)[0] + "/postgres"  # alamat administrasi cluster

    with psycopg.connect(admin_url) as conn:
        conn.autocommit = True  # CREATE DATABASE tidak boleh di dalam transaksi
        with conn.cursor() as cur:
            cur.execute("SELECT datname FROM pg_database")
            existing = {row[0] for row in cur.fetchall()}
            for db in NEW_DBS:
                if db not in existing:
                    print(f"creating database {db}")
                    cur.execute(f'CREATE DATABASE "{db}"')
                else:
                    print(f"exists: {db}")

    for db in NEW_DBS:
        db_url = admin_url.rsplit("/", 1)[0] + f"/{db}"
        with psycopg.connect(db_url) as conn, conn.transaction():
            with conn.cursor() as cur:
                cur.execute(ROLES_SQL)
        print(f"roles ok in {db}")


if __name__ == "__main__":
    main()
