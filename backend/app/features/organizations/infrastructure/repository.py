"""Repository feature organizations — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def fetch_plan_row(conn: AsyncConnection, tenant_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            """
            SELECT p.code, p.name, p.max_schools, p.max_students, p.features
            FROM tenants t
            JOIN plans p ON p.code = t.plan_code
            WHERE t.id = :id
            """
        ),
        {"id": tenant_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_organization_name(conn: AsyncConnection, organization_id: str) -> str | None:
    name = (await conn.execute(
        sa_text("SELECT name FROM organizations WHERE id = :o"),
        {"o": organization_id},
    )).scalar()
    return str(name) if name is not None else None


async def fetch_schools(conn: AsyncConnection) -> list[dict[str, Any]]:
    res = await conn.execute(
        sa_text("SELECT id, name, code FROM schools WHERE is_active ORDER BY name")
    )
    return [dict(r._mapping) for r in res.fetchall()]
