"""Role assignment service — plans/21 §21.3 D1–D6 + `08` §8.5.

- Validation = rbac.assign_role / unassign_role (invariant D1–D6).
- Allowlist `it` dari **config engine** (`school.it_assignable_roles` /
  `school.it_can_manage_admins`) — tidak konstanta.
- Write pakai owner connection + audit D6 (allow & deny).
- Role dilepas → revoke semua session user (R7).
"""
from __future__ import annotations

import uuid
from uuid import UUID

from sqlalchemy import Engine, create_engine, text as sa_text

from app.core.config import settings
from app.core.permissions import IT_ASSIGNABLE_ROLES_DEFAULT
from app.core.rbac import (
    ItConfig,
    PermissionDenied,
    UserRoleRow,
    assign_role as assign_role_rules,
    unassign_role as unassign_role_rules,
)
from app.domains.tenant.services import audit
from app.domains.tenant.services.audit import audit as write_audit
from app.domains.tenant.services.auth import revoke_all
from app.domains.tenant.services.scope import Access


def _owner_engine() -> Engine:
    return create_engine(settings().migration_url_tenant)


def it_config_from_resolution(assignable_csv: str | None, can_manage_admins: bool | str | None) -> ItConfig:
    """Key dari config engine (plans/17 §17.2) — string dipisah koma."""
    if assignable_csv is None or not assignable_csv.strip():
        assignable = IT_ASSIGNABLE_ROLES_DEFAULT
    else:
        assignable = tuple(r.strip() for r in assignable_csv.split(",") if r.strip())
    return ItConfig(assignable_roles=assignable, can_manage_admins=bool(can_manage_admins))


def role_assign(
    access: Access,
    it_cfg: ItConfig,
    target_user_id: UUID,
    target_school_id: UUID | None,
    role: str,
) -> UserRoleRow:
    try:
        assign_role_rules(
            actor=access.authz,
            target_user_id=target_user_id,
            target_organization_id=access.organization_id,
            target_school_id=target_school_id,
            role=role,
        )
    except PermissionDenied as d:
        audit.audit_deny(
            "role.assign",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            reason=str(d),
        )
        raise

    engine = _owner_engine()
    new_id = uuid.uuid4()
    with engine.begin() as conn:
        conn.execute(
            sa_text(
                """
                INSERT INTO user_roles
                  (id, organization_id, user_id, school_id, role, is_active,
                   granted_by, granted_at)
                VALUES (:id, :o, :u, :s, :r, true, :by, now())
                ON CONFLICT (user_id, school_id) WHERE school_id IS NOT NULL
                DO UPDATE SET role = EXCLUDED.role, is_active = true,
                   granted_by = EXCLUDED.granted_by, granted_at = now()
                """
            ),
            {"id": new_id, "o": access.organization_id, "u": target_user_id,
             "s": target_school_id, "r": role, "by": access.user_id},
        )

    write_audit(
        action="role.assign",
        actor_user_id=access.user_id,
        organization_id=access.organization_id,
        school_id=target_school_id,
        entity_type="user_roles",
        entity_id=new_id,
        after={
            "role": role,
            "user_id": str(target_user_id),
            "school_id": str(target_school_id) if target_school_id else None,
        },
        meta={"via": "graphql", "allowlist": ",".join(it_cfg.assignable_roles)},
    )
    return UserRoleRow(
        user_id=target_user_id,
        organization_id=access.organization_id,
        role=role,
        school_id=target_school_id,
    )


def role_unassign(
    access: Access,
    it_cfg: ItConfig,
    target_user_id: UUID,
    target_school_id: UUID | None,
    role: str,
) -> bool:
    engine = _owner_engine()
    target_rows = _fetch_target_roles(engine, target_user_id)
    try:
        unassign_role_rules(
            actor=access.authz,
            target_user_id=target_user_id,
            target_organization_id=access.organization_id,
            target_school_id=target_school_id,
            role=role,
            target_roles=target_rows,
        )
    except PermissionDenied as d:
        audit.audit_deny(
            "role.unassign",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            reason=str(d),
        )
        raise

    with engine.begin() as conn:
        res = conn.execute(
            sa_text(
                """
                UPDATE user_roles
                   SET is_active = false, revoked_by = :by, revoked_at = now()
                 WHERE user_id = :u AND role = :r AND is_active
                   AND (CAST(:s AS uuid) IS NULL AND school_id IS NULL
                        OR school_id = CAST(:s AS uuid))
                """
            ),
            {
                "u": target_user_id,
                "r": role,
                "s": str(target_school_id) if target_school_id else None,
                "by": access.user_id,
            },
        )
        affected = res.rowcount or 0

    if affected:
        revoke_all(target_user_id, db_name=access.db_name)  # R7 — session revoke
        write_audit(
            action="role.unassign",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            school_id=target_school_id,
            entity_type="user_roles",
            entity_id=target_user_id,
            before={"role": role, "user_id": str(target_user_id)},
            meta={"sessions_revoked": True},
        )
    return bool(affected)


def _fetch_target_roles(engine: Engine, user_id: UUID) -> list[UserRoleRow]:
    with engine.connect() as conn:
        rows = conn.execute(
            sa_text(
                "SELECT user_id, organization_id, role, school_id "
                "FROM user_roles WHERE user_id = :u AND is_active"
            ),
            {"u": user_id},
        ).all()
    return [
        UserRoleRow(user_id=r[0], organization_id=r[1], role=r[2], school_id=r[3])
        for r in rows
    ]
