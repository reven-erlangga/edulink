"""Repository feature school_settings — semua SQL feature ini tinggal di sini (plans/33 §4)."""

from __future__ import annotations

from typing import Any
from uuid import UUID

from sqlalchemy import Row
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def fetch_school_geofence(conn: AsyncConnection, school_id: str) -> dict[str, Any] | None:
    sch = (await conn.execute(
        sa_text("SELECT id, name, latitude, longitude, geofence_radius_m FROM schools WHERE id = :s"),
        {"s": school_id},
    )).mappings().first()
    return dict(sch) if sch is not None else None


async def fetch_school_classes(conn: AsyncConnection, school_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, name, room_name, latitude, longitude, geofence_radius_m "
                "FROM classes WHERE school_id = :s ORDER BY name"),
        {"s": school_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_latest_voice_consent(
    conn: AsyncConnection, organization_id: UUID, school_id: UUID
) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT policy_version, accepted_at FROM consent_records "
            "WHERE organization_id = :org AND school_id = :sc AND consent_type = 'attendance_voice_policy' "
            "ORDER BY accepted_at DESC LIMIT 1"
        ),
        {"org": str(organization_id), "sc": str(school_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_config_registry(conn: AsyncConnection, key: str) -> dict[str, Any] | None:
    reg = (
        await conn.execute(
            sa_text(
                "SELECT value_type, allowed_values, min_value, max_value, scope, label, "
                "config_group AS \"group\", description, default_value, is_sensitive "
                "FROM config_registry WHERE config_key = :k"
            ),
            {"k": key},
        )
    ).mappings().first()
    return dict(reg) if reg is not None else None


async def update_config_override(conn: AsyncConnection, params: dict[str, Any]) -> Row[Any] | None:
    return (
        await conn.execute(
            sa_text(
                "UPDATE config_overrides "
                "SET config_value = CAST(:v AS jsonb), set_by = :u, set_at = now() "
                "WHERE config_key = :k AND scope = :st AND organization_id = :org "
                "AND ((:st = 'organization' AND school_id IS NULL) "
                "  OR (:st = 'school' AND school_id = CAST(:sid AS uuid))) "
                "RETURNING id"
            ),
            params,
        )
    ).first()


async def insert_config_override(conn: AsyncConnection, params: dict[str, Any]) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO config_overrides "
            "(config_key, scope, organization_id, school_id, config_value, set_by, set_at) "
            "VALUES (:k, :st, :org, CAST(:sid AS uuid), CAST(:v AS jsonb), :u, now())"
        ),
        params,
    )


async def school_exists(conn: AsyncConnection, school_id: str) -> Row[Any] | None:
    return (await conn.execute(sa_text("SELECT 1 FROM schools WHERE id = :s"), {"s": school_id})).first()


async def update_school_geofence(
    conn: AsyncConnection, *, latitude: float | None, longitude: float | None, radius_m: int | None, school_id: str
) -> None:
    await conn.execute(
        sa_text("UPDATE schools SET latitude = :lat, longitude = :lng, geofence_radius_m = :r WHERE id = :s"),
        {"lat": latitude, "lng": longitude, "r": radius_m, "s": school_id},
    )


async def fetch_class_for_geofence(conn: AsyncConnection, class_id: str) -> dict[str, Any] | None:
    cls = (await conn.execute(
        sa_text("SELECT id, school_id, name FROM classes WHERE id = :c"), {"c": class_id}
    )).mappings().first()
    return dict(cls) if cls is not None else None


async def update_class_geofence(
    conn: AsyncConnection, *, room: str | None, latitude: float | None, longitude: float | None, radius_m: int | None, class_id: str
) -> None:
    await conn.execute(
        sa_text("UPDATE classes SET room_name = :room, latitude = :lat, longitude = :lng, geofence_radius_m = :r WHERE id = :c"),
        {"room": room, "lat": latitude, "lng": longitude,
         "r": radius_m, "c": class_id},
    )


async def insert_school_consent(
    conn: AsyncConnection, *, consent_id: str, organization_id: UUID, school_id: UUID, user_id: UUID, policy_version: str
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO consent_records (id, organization_id, school_id, user_id, consent_type, policy_version) "
            "VALUES (:id, :org, :sc, :u, 'attendance_voice_policy', :pv)"
        ),
        {"id": consent_id, "org": str(organization_id), "sc": str(school_id),
         "u": str(user_id), "pv": policy_version},
    )


async def insert_consent(
    conn: AsyncConnection, *, consent_id: str, organization_id: UUID, user_id: UUID, student_id: str | UUID | None, consent_type: str, policy_version: str
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO consent_records (id, organization_id, user_id, student_id, consent_type, policy_version) "
            "VALUES (:id, :org, :u, :st, :ct, :pv)"
        ),
        {
            "id": consent_id,
            "org": str(organization_id),
            "u": str(user_id),
            "st": str(student_id) if student_id else None,
            "ct": consent_type,
            "pv": policy_version,
        },
    )
