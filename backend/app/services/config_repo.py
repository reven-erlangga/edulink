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
    def __init__(self, engine: AsyncEngine | None) -> None:
        if engine is None:
            raise RuntimeError("tenant engine belum tersedia — authenticate() harus dipanggil lebih dulu")
        self.engine = engine

    async def default_of(self, key: str) -> dict[str, Any] | None:
        async with self.engine.connect() as conn:
            row = (
                await conn.execute(
                    sa_text(
                        "SELECT config_key AS key, value_type, default_value, allowed_values "
                        "FROM config_registry WHERE config_key = :key"
                    ),
                    {"key": key},
                )
            ).mappings().first()
        return dict(row) if row else None

    @staticmethod
    async def _bind_rls(conn: Any, ctx_ids: dict[str, Any]) -> None:
        """Pin session RLS local ke transaksi ini (transaction-local, aman dari pooling)."""
        org = ctx_ids.get("organization_id")
        schools = ctx_ids.get("accessible_schools")
        if not schools and ctx_ids.get("school_id"):
            schools = str(ctx_ids["school_id"])
        await conn.execute(
            sa_text("SELECT set_config('app.current_organization', :v, true)"),
            {"v": str(org) if org else ""},
        )
        await conn.execute(
            sa_text("SELECT set_config('app.accessible_schools', :v, true)"),
            {"v": str(schools) if schools else ""},
        )

    @staticmethod
    async def _fetch_overrides(conn: Any, ctx_ids: dict[str, Any]) -> dict[str, list[tuple[str, str | None, Any]]]:
        params = {
            "oid": _uuid_or_none(ctx_ids.get("organization_id")),
            "sid": _uuid_or_none(ctx_ids.get("school_id")),
            "uid": _uuid_or_none(ctx_ids.get("user_id")),
            "pid": _uuid_or_none(ctx_ids.get("plan_id")),
        }
        sql = sa_text(
            """
            SELECT config_key AS key, scope,
                   CASE scope
                     WHEN 'organization' THEN organization_id
                     WHEN 'school' THEN school_id
                     WHEN 'plan' THEN plan_id
                     WHEN 'user' THEN user_id
                     ELSE NULL
                   END AS scope_id,
                   config_value AS value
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
        rows = (await conn.execute(sql, params)).all()
        out: dict[str, list[tuple[str, str | None, Any]]] = {}
        for key, scope, scope_id, value in rows:
            sid = str(scope_id) if scope_id is not None else None
            out.setdefault(key, []).append((scope, sid, value))
        return out

    async def overrides_for(
        self, ctx_ids: dict[str, str | None]
    ) -> dict[str, list[tuple[str, str | None, Any]]]:
        """Semua overrides relevan; balik (scope, scope_id, value) — engine mencocokkan konteks."""
        async with self.engine.begin() as conn:
            await self._bind_rls(conn, ctx_ids)
            return await self._fetch_overrides(conn, ctx_ids)

    async def all_effective(self, ctx_ids: dict[str, Any]) -> list[dict[str, Any]]:
        """Registry + override effective untuk konteks (1 transaksi, RLS pinned)."""
        from app.services.config import resolve_registry_row

        async with self.engine.begin() as conn:
            await self._bind_rls(conn, ctx_ids)
            reg_rows = (
                await conn.execute(
                    sa_text(
                        "SELECT config_key AS key, value_type, default_value, label, description, config_group AS \"group\", "
                        "scope, allowed_values, min_value, max_value, options, sort_order, is_sensitive "
                        "FROM config_registry ORDER BY config_group, sort_order, config_key"
                    )
                )
            ).mappings().all()
            overrides = await self._fetch_overrides(conn, ctx_ids)
        out: list[dict[str, Any]] = []
        for reg in reg_rows:
            row = dict(reg)
            value, scope = resolve_registry_row(row, overrides.get(row["key"], []), ctx_ids)
            row["effective_value"] = value
            row["effective_scope"] = scope
            out.append(row)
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
      (config_key, value_type, default_value, label, description, config_group, sort_order, is_sensitive, scope,
       allowed_values, min_value, max_value, options)
    VALUES
      (:key, :value_type, CAST(:default AS jsonb), :label, :description, :group, :sort, :sensitive,
       :scope, :allowed_values, :min_value, :max_value, CAST(:options AS jsonb))
    ON CONFLICT (config_key) DO UPDATE SET
      value_type = EXCLUDED.value_type,
      default_value = EXCLUDED.default_value,
      label = EXCLUDED.label,
      description = EXCLUDED.description,
      config_group = EXCLUDED.config_group,
      sort_order = EXCLUDED.sort_order,
      is_sensitive = EXCLUDED.is_sensitive,
      scope = EXCLUDED.scope,
      allowed_values = EXCLUDED.allowed_values,
      min_value = EXCLUDED.min_value,
      max_value = EXCLUDED.max_value,
      options = EXCLUDED.options
    """
)


async def seed_registry(conn: Any, keys: list[dict[str, Any]]) -> int:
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
                "scope": list(row.get("scope") or ["organization"]),
                "allowed_values": list(row["allowed_values"]) if row.get("allowed_values") is not None else None,
                "min_value": row.get("min_value"),
                "max_value": row.get("max_value"),
                "options": json.dumps(row["options"]) if row.get("options") is not None else None,
            },
        )
        total += result.rowcount or 0
    return total


async def upsert_override(
    conn: Any,
    key: str,
    scope: str,
    scope_id: uuid.UUID | str | None,
    value: Any,
) -> bool:
    """Upsert 1 baris override (org/school/user/plan) — dipakai admin UI (Fase 2).

    Catatan: UNIQUE constraint penuh per kolom scope membuat ON CONFLICT generic
    perlu index predicate; versi simple: DELETE lalu INSERT dalam transaksi caller.
    """
    sql_params: dict[str, Any] = {"key": key, "scope": scope, "value": json.dumps(value)}
    if scope == "organization":
        del_sql = "DELETE FROM config_overrides WHERE config_key = :k AND scope = 'organization' AND organization_id = :i"
        sql_params["org"] = scope_id
        sql_params["sid"] = None
    elif scope == "school":
        del_sql = "DELETE FROM config_overrides WHERE config_key = :k AND scope = 'school' AND school_id = :i"
        sql_params["org"] = None
        sql_params["sid"] = scope_id
    elif scope == "user":
        del_sql = "DELETE FROM config_overrides WHERE config_key = :k AND scope = 'user' AND user_id = :i"
        sql_params["org"] = None
        sql_params["sid"] = None
    else:
        raise ValueError(f"scope `{scope}` belum didukung upsert helper ini")
    await conn.execute(sa_text(del_sql), {"k": key, "i": scope_id})
    result = await conn.execute(
        sa_text(
            "INSERT INTO config_overrides (config_key, scope, organization_id, school_id, config_value, set_by) VALUES "
            "(:key, :scope, :org, :sid, CAST(:value AS jsonb), NULL)"
        ),
        sql_params,
    )
    return (result.rowcount or 0) > 0
