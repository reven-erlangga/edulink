"""Effective permission resolution + delegation invariants D1–D6 (plans/21 §21.3).

Aturan wajib (plans/08 §8.8):
- deny by action, allow by scope — scope dihitung dari user_roles, bukan argumen client.
- union SEMUA role user; scope di-narrow per role lalu diunion (plans/08 §8.4).
"""
from __future__ import annotations

from dataclasses import dataclass, field
from uuid import UUID

from app.core.permissions import (
    DEFAULT_ROLE_PERMISSIONS,
    IT_ASSIGNABLE_ROLES_DEFAULT,
    IT_CAN_MANAGE_ADMINS_DEFAULT,
    ORG_EXCLUSIVE_ROLES,
    ORG_LEVEL_ROLES,
    Permission,
    Role,
)


class PermissionDenied(Exception):
    """Domain error — dipetakan ke Forbidden di API layer."""


@dataclass
class UserRoleRow:
    """Baris user_roles (sama dengan tabel plans/04 §4.3)."""

    user_id: UUID
    organization_id: UUID
    role: str
    school_id: UUID | None = None

    @property
    def level(self) -> str:
        return "org" if self.school_id is None else "school"


@dataclass
class ItConfig:
    """Allowlist delegasi `it` — dari config_registry saat engine (plans/17) siap."""

    assignable_roles: tuple[str, ...] = IT_ASSIGNABLE_ROLES_DEFAULT
    can_manage_admins: bool = IT_CAN_MANAGE_ADMINS_DEFAULT


@dataclass
class Context:
    """Context request — dibangun SEKALI di awal request (plans/08 §8.8)."""

    user_id: UUID | None = None
    organization_id: UUID | None = None
    user_roles: list[UserRoleRow] = field(default_factory=list)
    is_platform_staff: bool = False
    it_config: ItConfig = field(default_factory=ItConfig)

    def effective_permissions(self) -> frozenset[str]:
        """Union SEMUA role user; platform staff memakai namespace platform.* terpisah."""
        if self.is_platform_staff:
            raise PermissionDenied("platform staff memakai namespace platform.* — lihat /admin/graphql")
        perms: set[str] = set()
        for row in self.user_roles:
            perms |= set(DEFAULT_ROLE_PERMISSIONS.get(row.role, set()))
        return frozenset(perms)

    def has_permission(self, permission: str) -> bool:
        return permission in self.effective_permissions()

    def _actor_is_org_admin(self) -> bool:
        return any(r.role in (Role.OWNER, Role.ADMIN) and r.school_id is None for r in self.user_roles)

    def _actor_is_it(self) -> bool:
        return any(r.role == Role.IT for r in self.user_roles)


def assign_role(
    actor: Context,
    target_user_id: UUID,
    target_organization_id: UUID,
    target_school_id: UUID | None,
    role: str,
) -> None:
    """Invariant D1–D4 + D3 untuk assignment (plans/21 §21.3).

    D5 (last-admin) tidak relevan untuk ASSIGN — jalan di `unassign_role`.
    """

    if actor.is_platform_staff:
        raise PermissionDenied("staff platform memakai impersonate, bukan role.assign")

    valid_roles = {r.value for r in Role}
    if role not in valid_roles:
        raise PermissionDenied(f"role `{role}` tidak dikenal")

    # `admin` legal di 2 level — level ditentukan school_id, bukan nama role.
    # org-level (school_id NULL): hanya owner/admin/treasurer.
    # school-level (NOT NULL): semua kecuali owner/treasurer (exclusively-org).
    if target_school_id is None:
        if role not in ORG_LEVEL_ROLES:
            raise PermissionDenied(f"role `{role}` bukan role org-level")
        is_org_level_role = True
    else:
        if role in ORG_EXCLUSIVE_ROLES:
            raise PermissionDenied(f"role `{role}` wajib school_id NULL")
        is_org_level_role = False

    # D1 SCOPE: lintas organization selalu ditolak
    if actor.organization_id != target_organization_id:
        raise PermissionDenied("D1: lintas organization ditolak")

    # D3 NO-SELF: tidak boleh mengubah user_roles diri sendiri (termasuk via akun lain)
    if actor.user_id == target_user_id:
        raise PermissionDenied("D3: tidak boleh mengubah user_roles diri sendiri")

    if actor._actor_is_org_admin():
        return  # owner/admin org: tekanan scope habis di org itu

    # D2 ALLOWLIST & D4 CONTAINMENT untuk delegasi `it`
    if not actor._actor_is_it():
        raise PermissionDenied("hanya owner/admin (org) atau `it` yang boleh menugaskan role sekolah")
    if not actor.has_permission(Permission.ROLE_ASSIGN):
        raise PermissionDenied("`it` tanpa permission role.assign")
    if is_org_level_role:
        raise PermissionDenied("D1: `it` tidak boleh menugaskan role org-level")

    it_schools = {r.school_id for r in actor.user_roles if r.school_id is not None}
    if target_school_id not in it_schools:
        raise PermissionDenied("D1: `it` hanya boleh dalam sekolahnya sendiri")

    actor_school_roles = {r.role for r in actor.user_roles if r.level == "school"}
    if role == Role.ADMIN:
        # `admin` spel khusus: hanya jika org memperluas allowlist, tetap D4
        if not actor.it_config.can_manage_admins:
            raise PermissionDenied("D2: `admin` di luar allowlist default `it`")
        if Role.ADMIN not in actor_school_roles and Role.ADMIN not in actor.it_config.assignable_roles:
            raise PermissionDenied("D4: containment — `it` tidak memegang role yang diberikan")
    elif role not in actor.it_config.assignable_roles:
        raise PermissionDenied(f"D2: `{role}` di luar allowlist school.it_assignable_roles")


def unassign_role(
    actor: Context,
    target_user_id: UUID,
    target_organization_id: UUID,
    target_school_id: UUID | None,
    role: str,
    target_roles: list[UserRoleRow],
) -> None:
    """Lepas role dengan D3 + D5 last-admin + audit wajib D6 (dilakukan service layer)."""

    if not actor._actor_is_org_admin():
        if not actor._actor_is_it():
            raise PermissionDenied("hanya owner/admin (org) atau `it` yang boleh melepas role sekolah")
        if not actor.has_permission(Permission.ROLE_ASSIGN):
            raise PermissionDenied("`it` tanpa permission role.assign")

    # D1
    if actor.organization_id != target_organization_id:
        raise PermissionDenied("D1: lintas organization ditolak")

    # D3 NO-SELF
    if actor.user_id == target_user_id:
        raise PermissionDenied("D3: tidak boleh melepas role diri sendiri")

    if actor._actor_is_it():
        it_schools = {r.school_id for r in actor.user_roles if r.school_id is not None}
        if target_school_id not in it_schools:
            raise PermissionDenied("D1: `it` hanya boleh dalam sekolahnya sendiri")
        if role not in actor.it_config.assignable_roles and not (
            role == Role.ADMIN and actor.it_config.can_manage_admins
        ):
            raise PermissionDenied("D2: role di luar allowlist default `it`")

    # D5 LAST-ADMIN
    if role == Role.ADMIN:
        remaining = [
            r
            for r in target_roles
            if r.user_id != target_user_id
            and r.role == Role.ADMIN
            and (r.school_id == target_school_id)
        ]
        if not remaining:
            raise PermissionDenied("D5: sekolah tidak boleh tanpa `admin` — angkat admin lain dulu")
