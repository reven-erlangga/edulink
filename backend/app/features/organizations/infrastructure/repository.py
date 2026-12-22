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


async def fetch_organization_branding(conn: AsyncConnection, organization_id: str) -> dict[str, Any]:
    row = (await conn.execute(
        sa_text("SELECT COALESCE(branding, '{}'::jsonb) AS branding FROM organizations WHERE id = :o"),
        {"o": organization_id},
    )).mappings().first()
    if row is None:
        return {}
    branding = row["branding"]
    return dict(branding) if isinstance(branding, dict) else {}


async def update_organization_logo(conn: AsyncConnection, organization_id: str, logo_url: str) -> None:
    await conn.execute(
        sa_text(
            "UPDATE organizations "
            "SET branding = COALESCE(branding, '{}'::jsonb) || jsonb_build_object('logo_url', CAST(:url AS text)), "
            "updated_at = now() WHERE id = :o"
        ),
        {"o": organization_id, "url": logo_url},
    )


async def fetch_schools(conn: AsyncConnection) -> list[dict[str, Any]]:
    res = await conn.execute(
        sa_text("SELECT id, name, code FROM schools WHERE is_active ORDER BY name")
    )
    return [dict(r._mapping) for r in res.fetchall()]
