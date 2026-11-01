"""Seed catalog `tenants` dari tenant DB yang sudah ada (PC-3 helper).

Contoh: org `demo` di pooled `edulink_tenant` → row catalog
  subdomain=demo · db_name=edulink_tenant · status=active
(dengan organization id = tenants.id). Idempotent.
Jalankan: python scripts/seed_tenants_catalog.py
"""
from __future__ import annotations

import asyncio
import sys

from sqlalchemy import create_engine, text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings


async def main() -> None:
    pooled_owner = settings().migration_url_tenant.replace("+psycopg", "+asyncpg")
    ta = create_async_engine(pooled_owner)
    pl = create_engine(settings().database_url_platform)

    orgs: list[tuple] = []
    async with ta.connect() as c:
        result = await c.execute(
            sa_text("SELECT id, subdomain, name FROM organizations WHERE is_active")
        )
        orgs = result.all()

    inserted = 0
    with pl.begin() as c:
        for oid, subdomain, name in orgs:
            exists = c.execute(
                sa_text("SELECT 1 FROM tenants WHERE id = :i OR db_name = :db"),
                {"i": str(oid), "db": "edulink_tenant"},
            ).scalar()
            if exists:
                print(f"skip (sudah ada): {subdomain}")
                continue
            c.execute(
                sa_text(
                    "INSERT INTO tenants (id, subdomain, name, db_name, plan_code, status, owner_email, provisioned_at) "
                    "VALUES (:i, :sd, :n, 'edulink_tenant', 'enterprise', 'active', NULL, now())"
                ),
                {"i": str(oid), "sd": subdomain or "demo", "n": name},
            )
            inserted += 1
            print(f"catalog row inserted: {subdomain or 'demo'} → pooled edulink_tenant")
    await ta.dispose(); pl.dispose()
    if inserted == 0 and not orgs:
        print("tidak ada org aktif di pooled db")
    sys.exit(0)


if __name__ == "__main__":
    asyncio.run(main())
