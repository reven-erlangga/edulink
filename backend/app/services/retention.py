"""Retention & purge (plans/06 MVP #13, plans/11 §11.6) — hapus data kedaluwarsa.

Ambang hari adalah parameter operasional operator (argumen CLI), bukan
aturan bisnis aplikasi. Fungsi di sini murni per-koneksi agar mudah diuji;
orkestrasi multi-tenant ada di `scripts/retention_purge.py`.
"""
from __future__ import annotations

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def purge_tenant(
    conn: AsyncConnection,
    *,
    session_days: int = 0,
    notification_days: int = 90,
    audit_days: int = 365,
    dry_run: bool = False,
) -> dict[str, int]:
    """Hapus sesi kedaluwarsa, notifikasi lama, dan audit melewati retensi."""
    counts: dict[str, int] = {}
    statements = {
        "sessions": (
            "DELETE FROM user_sessions WHERE expires_at < now() - CAST(CAST(:d AS text) || ' days' AS interval)",
            session_days,
        ),
        "notifications": (
            "DELETE FROM notifications WHERE read_at IS NOT NULL "
            "AND created_at < now() - CAST(CAST(:d AS text) || ' days' AS interval)",
            notification_days,
        ),
        "audit_logs": (
            "DELETE FROM audit_logs WHERE created_at < now() - CAST(CAST(:d AS text) || ' days' AS interval)",
            audit_days,
        ),
    }
    for name, (sql, days) in statements.items():
        if dry_run:
            n = (await conn.execute(
                sa_text(sql.replace("DELETE FROM", "SELECT count(*) FROM", 1)), {"d": str(days)},
            )).scalar()
        else:
            n = (await conn.execute(sa_text(sql), {"d": str(days)})).rowcount
        counts[name] = int(n or 0)
    return counts


async def purge_platform_events(conn: AsyncConnection, *, event_days: int = 180, dry_run: bool = False) -> int:
    sql = "DELETE FROM product_events WHERE occurred_at < now() - CAST(CAST(:d AS text) || ' days' AS interval)"
    if dry_run:
        n = (await conn.execute(
            sa_text(sql.replace("DELETE FROM", "SELECT count(*) FROM", 1)), {"d": str(event_days)},
        )).scalar()
    else:
        n = (await conn.execute(sa_text(sql), {"d": str(event_days)})).rowcount
    return int(n or 0)
