"""Test RBAC — matriks + invariant delegasi (plans/08 §8.5, plans/21 §21.3/§21.6).

Pure-logic: tidak butuh database. Test DB (IDOR T1–T22) menyusul di CI.
"""
from __future__ import annotations

from uuid import uuid4

import pytest

from app.core.permissions import (
    DEFAULT_ROLE_PERMISSIONS,
    ORG_LEVEL_ROLES,
    Permission,
    Role,
)
from app.core.rbac import Context, PermissionDenied, UserRoleRow, assign_role, unassign_role


ORG = uuid4()
SMP = uuid4()
SMA = uuid4()


def org_ctx(role: str) -> Context:
    return Context(
        user_id=uuid4(), organization_id=ORG,
        user_roles=[UserRoleRow(user_id=uuid4(), organization_id=ORG, role=role, school_id=None)],
    )


def it_ctx() -> Context:
    """IT di SMP saja."""
    return Context(
        user_id=uuid4(), organization_id=ORG,
        user_roles=[UserRoleRow(user_id=uuid4(), organization_id=ORG, role=Role.IT, school_id=SMP)],
    )


# --- matrix ----------------------------------------------------------------
def test_semua_role_punya_default_permissions():
    assert set(DEFAULT_ROLE_PERMISSIONS) == {r.value for r in Role}


def test_it_punya_role_assign():
    it = DEFAULT_ROLE_PERMISSIONS[Role.IT]
    assert Permission.ROLE_ASSIGN.value in it
    assert Permission.USER_RESET_PASSWORD.value in it


def test_it_tidak_bisa_nulis_nilai_atau_tagihan():
    it = DEFAULT_ROLE_PERMISSIONS[Role.IT]
    assert Permission.GRADE_WRITE.value not in it
    assert Permission.BILL_WRITE.value not in it
    assert Permission.EXPORT_THIS_SCHOOL.value not in it


def test_teacher_nulis_absensi_dan_nilai():
    t = DEFAULT_ROLE_PERMISSIONS[Role.TEACHER]
    assert Permission.ATTENDANCE_WRITE.value in t
    assert Permission.GRADE_WRITE.value in t


def test_treasurer_tidak_bisa_tulis():
    tr = DEFAULT_ROLE_PERMISSIONS[Role.TREASURER]
    assert Permission.GRADE_WRITE not in tr
    assert Permission.BILL_WRITE not in tr


def test_student_delete_hanya_owner():
    assert Permission.STUDENT_DELETE not in DEFAULT_ROLE_PERMISSIONS[Role.ADMIN]
    assert Permission.STUDENT_DELETE in DEFAULT_ROLE_PERMISSIONS[Role.OWNER]


# --- delegasi TD1–TD14 ------------------------------------------------------
def test_TD1_it_assign_teacher_di_sekolahnya():
    assign_role(it_ctx(), uuid4(), ORG, SMP, Role.TEACHER)


def test_TD2_it_assign_di_sekolah_lain_ditolak():
    with pytest.raises(PermissionDenied, match="D1"):
        assign_role(it_ctx(), uuid4(), ORG, SMA, Role.TEACHER)


def test_TD3_it_assign_admin_ditolak_allowlist():
    with pytest.raises(PermissionDenied, match="D2"):
        assign_role(it_ctx(), uuid4(), ORG, SMP, Role.ADMIN)


def test_TD3b_it_assign_role_org_level_ditolak():
    with pytest.raises(PermissionDenied, match="D1"):
        assign_role(it_ctx(), uuid4(), ORG, None, Role.OWNER)


def test_TD4_it_can_manage_admins_tanpa_containment_ditolak():
    ctx = it_ctx()
    ctx.it_config.can_manage_admins = True
    # D4: `it` hanya memegang `it`, allowlist default tanpa `admin`
    with pytest.raises(PermissionDenied, match="D4"):
        assign_role(ctx, uuid4(), ORG, SMP, Role.ADMIN)


def test_TD5_it_self_assign_ditolak():
    ctx = it_ctx()
    target = ctx.user_id
    with pytest.raises(PermissionDenied, match="D3"):
        assign_role(ctx, target, ORG, SMP, Role.TEACHER)


def test_TD7_teacher_tidak_boleh_assign():
    with pytest.raises(PermissionDenied, match="hanya owner/admin"):
        assign_role(org_ctx(Role.TEACHER), uuid4(), ORG, SMP, Role.TEACHER)


def test_owner_assign_admin_per_sekolah():
    assign_role(org_ctx(Role.OWNER), uuid4(), ORG, SMA, Role.ADMIN)


# --- D5 last-admin ----------------------------------------------------------
def test_TD9_org_admin_melepas_admin_terakhir_ditolak():
    target = uuid4()
    target_roles = [UserRoleRow(user_id=target, organization_id=ORG, role=Role.ADMIN, school_id=SMP)]
    with pytest.raises(PermissionDenied, match="D5"):
        unassign_role(org_ctx(Role.ADMIN), target, ORG, SMP, Role.ADMIN, target_roles)


def test_TD10_melepas_admin_kedua_ok():
    target = uuid4()
    target_roles = [
        UserRoleRow(user_id=target, organization_id=ORG, role=Role.ADMIN, school_id=SMP),
        UserRoleRow(user_id=uuid4(), organization_id=ORG, role=Role.ADMIN, school_id=SMP),
    ]
    unassign_role(org_ctx(Role.OWNER), target, ORG, SMP, Role.ADMIN, target_roles)


def test_TD12_it_lepas_role_org_ditolak():
    with pytest.raises(PermissionDenied, match="D1"):
        unassign_role(it_ctx(), uuid4(), ORG, None, Role.OWNER, [])
