"""Repo ad-hoc (SQL mentah) untuk config engine — `edulink_tenant`.

- Runtime service memakai connection edulink_api → RLS membatasi baris overrides.
- Seed/ops memakai connection owner → upsert registry & override bebas.
"""
from __future__ import annotations

import json
import uuid
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncEngine


class SqlConfigRepo:
    def __init__(self, engine: AsyncEngine) -> None:
        self.engine = engine

    async def default_of(self, key: str) -> dict | None:
        async with self.engine.connect() as conn:
            row = (
                await conn.execute(
                    sa_text(
                        "SELECT key, value_type, default_value, allowed_values "
                        "FROM config_registry WHERE key = :key"
                    ),
                    {"key": key},
                )
            ).mappings().first()
        return dict(row) if row else None

    async def overrides_for(
        self, ctx_ids: dict[str, str | None]
    ) -> dict[str, list[tuple[str, str | None, Any]]]:
        """Semua overrides relevan; balik (scope, scope_id, value) — engine mencocokkan konteks."""
        params = {
            "oid": _uuid_or_none(ctx_ids.get("organization_id")),
            "sid": _uuid_or_none(ctx_ids.get("school_id")),
            "uid": _uuid_or_none(ctx_ids.get("user_id")),
            "pid": _uuid_or_none(ctx_ids.get("plan_id")),
        }
        sql = sa_text(
            """
            SELECT key, scope,
                   CASE scope
                     WHEN 'organization' THEN organization_id
                     WHEN 'school' THEN school_id
                     WHEN 'plan' THEN plan_id
                     WHEN 'user' THEN user_id
                     ELSE NULL
                   END AS scope_id,
                   value
            FROM config_overrides
            WHERE (scope = 'organization' AND organization_id = :oid)
               OR (scope = 'school'      AND school_id       = :sid)
               OR (scope = 'user'        AND user_id         = :uid)
               OR (scope = 'plan'        AND plan_id         = :pid)
            ORDER BY CASE scope
                WHEN 'user' THEN 0 WHEN 'school' THEN 1
                WHEN 'organization' THEN 2 WHEN 'plan' THEN 3
                ELSE 4 END
            """
        )
        async with self.engine.connect() as conn:
            res = await conn.execute(sql, params)
        out: dict[str, list[tuple[str, str | None, Any]]] = {}
        for key, scope, scope_id, value in res:
            sid = str(scope_id) if scope_id is not None else None
            out.setdefault(key, []).append((scope, sid, value))
        return out


def _uuid_or_none(v: str | None) -> uuid.UUID | None:
    if v in (None, ""):
        return None
    try:
        return uuid.UUID(str(v))
    except ValueError:
        return None


# -----------------------------------------------------------------------------
# Seed helpers (dipakai scripts/seed_config.py + fixtures test)
# -----------------------------------------------------------------------------
INSERT_REGISTRY_SQL = sa_text(
    """
    INSERT INTO config_registry
      (key, value_type, default_value, label, description, "group", sort_order, is_sensitive)
    VALUES
      (:key, :value_type, CAST(:default AS jsonb), :label, :description, :group, :sort, :sensitive)
    ON CONFLICT (key) DO NOTHING
    """
)


async def seed_registry(conn, keys: list[dict]) -> int:
    """Idempotent: ON CONFLICT DO NOTHING."""
    total = 0
    for row in keys:
        result = await conn.execute(
            INSERT_REGISTRY_SQL,
            {
                "key": row["key"],
                "value_type": row["value_type"],
                "default": json.dumps(row["default"]),
                "label": row.get("label") or row["key"],
                "description": row.get("description"),
                "group": row.get("group", "Umum"),
                "sort": row.get("sort", 0),
                "sensitive": row.get("sensitive", False),
            },
        )
        total += result.rowcount or 0
    return total


async def upsert_override(
    conn,
    key: str,
    scope: str,
    scope_id: uuid.UUID | str | None,
    value: Any,
) -> bool:
    """Upsert 1 baris override (org/school/user/plan) — dipakai admin UI (Fase 2).

    Catatan: UNIQUE constraint penuh per kolom scope membuat ON CONFLICT generic
    perlu index predicate; versi simple: DELETE lalu INSERT dalam transaksi caller.
    """
    if scope == "organization":
        del_sql = "DELETE FROM config_overrides WHERE key = :k AND scope = 'organization' AND organization_id = :i"
    elif scope == "school":
        del_sql = "DELETE FROM config_overrides WHERE key = :k AND scope = 'school' AND school_id = :i"
    elif scope == "user":
        del_sql = "DELETE FROM config_overrides WHERE key = :k AND scope = 'user' AND user_id = :i"
    else:
        raise ValueError(f"scope `{scope}` belum didukung upsert helper ini")
    await conn.execute(sa_text(del_sql), {"k": key, "i": scope_id})
    result = await conn.execute(
        sa_text(
            "INSERT INTO config_overrides (key, scope, value, set_by) VALUES "
            "(:key, :scope, CAST(:value AS jsonb), NULL)"
        ),
        {"key": key, "scope": scope, "value": json.dumps(value)},
    )
    return (result.rowcount or 0) > 0
