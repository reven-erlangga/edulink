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


async def insert_dpa_acceptance(
    conn: AsyncConnection, *, acceptance_id: str, organization_id: str, user_id: str,
    dpa_version: str, document_hash: str, ip_address: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO dpa_acceptances (id, organization_id, user_id, dpa_version, document_hash, ip_address) "
            "VALUES (:i, :o, :u, :v, :h, :ip)"
        ),
        {"i": acceptance_id, "o": organization_id, "u": user_id, "v": dpa_version, "h": document_hash, "ip": ip_address},
    )


async def fetch_latest_dpa_acceptance(conn: AsyncConnection, organization_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT a.dpa_version, a.document_hash, a.accepted_at, u.full_name AS user_name "
            "FROM dpa_acceptances a JOIN users u ON u.id = a.user_id "
            "WHERE a.organization_id = :o ORDER BY a.accepted_at DESC LIMIT 1"
        ),
        {"o": organization_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def insert_incident_notifications(
    conn: AsyncConnection, *, organization_id: str, school_id: str | None, title: str, body: str,
) -> int:
    """Notifikasi insiden ke semua admin (owner/admin/principal/it) organisasi."""
    res = await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "SELECT DISTINCT gen_random_uuid(), CAST(:org AS uuid), CAST(:sc AS uuid), ur.user_id, "
            "CAST(:t AS text), CAST(:b AS text), 'security', '/settings/profile' "
            "FROM user_roles ur WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
            "AND ur.role IN ('owner','admin','principal','it') "
            "AND (CAST(:sc AS uuid) IS NULL OR ur.school_id IS NULL OR ur.school_id = CAST(:sc AS uuid))"
        ),
        {"org": organization_id, "sc": school_id, "t": title, "b": body},
    )
    return int(res.rowcount or 0)


async def fetch_schools(conn: AsyncConnection) -> list[dict[str, Any]]:
    res = await conn.execute(
        sa_text("SELECT id, name, code FROM schools WHERE is_active ORDER BY name")
    )
    return [dict(r._mapping) for r in res.fetchall()]
