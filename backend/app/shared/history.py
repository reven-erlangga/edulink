"""Generic (morph) history for all models — one `model_histories` table.

Contract:
- Model identity uses the morph pair `model_type` (short alias, e.g.
  `attendance_record`) + `model_id` (uuid).
- `action` is one of `created` / `updated` / `deleted`.
- `changes` JSONB: `{"before": {...}, "after": {...}}` (changed fields only).
- `meta` JSONB: free-form context; the **`reason` convention** lives in
  `meta.reason` so it stays backward compatible and readable across features.

This module is part of the shared kernel; callers must run inside a
`pinned_session` transaction (RLS active).
"""
from __future__ import annotations

import json
import uuid
from collections.abc import Mapping
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

# Known morph aliases (add here when a new model uses history).
MODEL_ATTENDANCE_SESSION = "attendance_session"
MODEL_ATTENDANCE_RECORD = "attendance_record"
MODEL_ATTENDANCE_ATTACHMENT = "attendance_attachment"
MODEL_ATTENDANCE_CHECKIN = "attendance_checkin"

HISTORY_ACTIONS = frozenset({"created", "updated", "deleted"})


def diff_changes(
    before: Mapping[str, Any] | None,
    after: Mapping[str, Any] | None,
) -> dict[str, Any]:
    """Compute before/after changes; unchanged fields are omitted."""
    if before is None and after is None:
        return {}
    if before is None:
        return {"after": dict(after or {})}
    if after is None:
        return {"before": dict(before)}
    changed_keys = sorted(
        k for k in set(before) | set(after)
        if before.get(k) != after.get(k)
    )
    if not changed_keys:
        return {}
    return {
        "before": {k: before.get(k) for k in changed_keys},
        "after": {k: after.get(k) for k in changed_keys},
    }


def build_meta(reason: str | None = None, **extra: Any) -> dict[str, Any]:
    """Build `meta` with the `reason` convention (trimmed, None when empty)."""
    meta: dict[str, Any] = {}
    cleaned = (reason or "").strip()
    if cleaned:
        meta["reason"] = cleaned
    for key, value in extra.items():
        if value is not None:
            meta[key] = value
    return meta


def _json_default(value: Any) -> str:
    if isinstance(value, uuid.UUID):
        return str(value)
    return str(value)


async def record_history(
    conn: AsyncConnection,
    *,
    organization_id: str | uuid.UUID,
    school_id: str | uuid.UUID | None,
    model_type: str,
    model_id: str | uuid.UUID,
    action: str,
    actor_user_id: str | uuid.UUID | None = None,
    changes: Mapping[str, Any] | None = None,
    meta: Mapping[str, Any] | None = None,
) -> str:
    """Write one history row; returns the row id."""
    if action not in HISTORY_ACTIONS:
        raise ValueError(f"invalid history action: {action}")
    history_id = uuid.uuid4()
    await conn.execute(
        sa_text(
            "INSERT INTO model_histories "
            "(id, organization_id, school_id, model_type, model_id, action, changes, meta, actor_user_id) "
            "VALUES (:id, :org, :school, :mt, :mid, :action, CAST(:changes AS jsonb), "
            "CAST(:meta AS jsonb), :actor)"
        ),
        {
            "id": history_id,
            "org": str(organization_id),
            "school": str(school_id) if school_id else None,
            "mt": model_type,
            "mid": str(model_id),
            "action": action,
            "changes": json.dumps(dict(changes or {}), default=_json_default, ensure_ascii=False),
            "meta": json.dumps(dict(meta or {}), default=_json_default, ensure_ascii=False),
            "actor": str(actor_user_id) if actor_user_id else None,
        },
    )
    return str(history_id)
