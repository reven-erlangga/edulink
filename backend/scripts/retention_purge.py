"""Retention & purge terjadwal (MVP #13) — jalankan dari cron/CI terjadwal.

Contoh:
    uv run python scripts/retention_purge.py --dry-run
    uv run python scripts/retention_purge.py --audit-days 365 --notification-days 90

Iterasi semua tenant DB dari katalog platform; event produk dibersihkan
sekali di DB platform.
"""
from __future__ import annotations

import argparse
import asyncio
import json

from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings
from app.db.tenant_router import router
from app.domains.tenant.services.scope import pinned_session
from app.services.retention import purge_platform_events, purge_tenant


async def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--session-days", type=int, default=0)
    ap.add_argument("--notification-days", type=int, default=90)
    ap.add_argument("--audit-days", type=int, default=365)
    ap.add_argument("--event-days", type=int, default=180)
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()

    tenants = await router.catalog.list_tenants()
    report: dict = {"dry_run": args.dry_run, "tenants": {}, "platform_events": 0}
    for row in tenants:
        engine = router.acquire_by_row(row)
        async with pinned_session(engine, row.id, set()) as conn:
            counts = await purge_tenant(
                conn,
                session_days=args.session_days,
                notification_days=args.notification_days,
                audit_days=args.audit_days,
                dry_run=args.dry_run,
            )
            if not args.dry_run:
                await conn.commit()
        report["tenants"][row.subdomain] = counts

    plat = create_async_engine(settings().migration_url_platform.replace("+psycopg", "+asyncpg"))
    try:
        async with plat.connect() as conn:
            report["platform_events"] = await purge_platform_events(conn, event_days=args.event_days, dry_run=args.dry_run)
            if not args.dry_run:
                await conn.commit()
    finally:
        await plat.dispose()
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    asyncio.run(main())
