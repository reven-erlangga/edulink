"""Audit writer — `08` §8.8 R8: allow & deny, before→after, selalu.

Dipakai service layer; owner/bypass connection (audit harus bisa nulis).
JSON payload diserialisasi manual (sync psycopg tidak adapt dict → jsonb).
"""
from __future__ import annotations

import json
import uuid
from uuid import UUID

from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings


def _j(v: dict | None) -> str | None:
    return json.dumps(v) if v is not None else None


def audit(
    action: str,
    actor_user_id: UUID | None = None,
    organization_id: UUID | None = None,
    school_id: UUID | None = None,
    entity_type: str | None = None,
    entity_id: UUID | None = None,
    before: dict | None = None,
    after: dict | None = None,
    meta: dict | None = None,
) -> uuid.UUID:
    engine = create_engine(settings().migration_url_tenant)
    audit_id = uuid.uuid4()
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text(
                    """
                    INSERT INTO audit_logs
                      (id, action, actor_user_id, organization_id, school_id,
                       entity_type, entity_id, before, after, meta)
                    VALUES
                      (:id, :action, :actor, :org, :school, :etype, :eid,
                       CAST(:before AS jsonb), CAST(:after AS jsonb), CAST(:meta AS jsonb))
                    """
                ),
                {
                    "id": audit_id,
                    "action": action,
                    "actor": actor_user_id,
                    "org": organization_id,
                    "school": school_id,
                    "etype": entity_type,
                    "eid": entity_id,
                    "before": _j(before),
                    "after": _j(after),
                    "meta": _j(meta),
                },
            )
        return audit_id
    finally:
        engine.dispose()


def audit_deny(
    action: str,
    actor_user_id: UUID | None,
    organization_id: UUID | None,
    reason: str,
) -> None:
    """D6 — aksi DITOLAK juga ter-audit (vital utk review anti-eskalasi)."""
    audit(
        action=f"{action}.denied",
        actor_user_id=actor_user_id,
        organization_id=organization_id,
        after={"denied": True, "requested": action, "reason": reason},
    )


def audit_platform(
    action: str,
    actor_platform_user_id: UUID | None,
    target_type: str | None,
    target_id: UUID | None,
    reason: str | None = None,
    payload: dict | None = None,
) -> None:
    """Audit edulink_platform (`04` platform_audit_logs) — `10` §10.5."""
    engine = create_engine(settings().migration_url_platform)
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text(
                    """
                    INSERT INTO platform_audit_logs
                      (id, actor_platform_user_id, action, target_type, target_id, reason, payload)
                    VALUES
                      (:id, :actor, :action, :ttype, :tid, :reason, CAST(:payload AS jsonb))
                    """
                ),
                {
                    "id": uuid.uuid4(),
                    "actor": actor_platform_user_id,
                    "action": action,
                    "ttype": target_type,
                    "tid": target_id,
                    "reason": reason,
                    "payload": _j(payload),
                },
            )
    finally:
        engine.dispose()
