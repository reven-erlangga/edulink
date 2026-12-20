"""Scope resolution — `08` §8.4 (accessible_school_ids).

Dipanggil SEKALI (per login-verified identity) lalu snapshot untuk RLS.
Resolver TIDAK melakukan query scope sendiri. Penurunan own_subject /
own_class menyusul Fase 2 (butuh class_subjects).
"""
from __future__ import annotations

from contextlib import asynccontextmanager
from typing import Any, AsyncIterator
from uuid import UUID

from app.core.config import settings
from app.core.permissions import ORG_LEVEL_ROLES
from app.core.rbac import Context as AuthzContext
from app.core.rbac import UserRoleRow
from sqlalchemy import create_engine, text as sa_text
from sqlalchemy.ext.asyncio import AsyncEngine, async_sessionmaker


def owner_engine() -> Any:
    return create_engine(settings().migration_url_tenant)


class Access:
    """Pasca-login identitas + scope; authz = rbac.Context (permissions union)."""

    def __init__(self, user_id: UUID, organization_id: UUID, roles: list[str], roles_rows: list[UserRoleRow], org_schools: set[UUID], db_name: str | None = None) -> None:
        self.user_id = user_id
        self.organization_id = organization_id
        self.db_name = db_name
        self.roles: list[str] = roles
        self.authz = AuthzContext(user_id=user_id, organization_id=organization_id, user_roles=roles_rows)
        # org-level role → scope semua sekolah org; school-level → sekolahnya saja
        schools: set[UUID] = set()
        if any(r in ORG_LEVEL_ROLES for r in roles):
            schools |= org_schools
        for row in roles_rows:
            if row.school_id is not None:
                # batasi ke sekolah aktif org-nya sama
                if row.school_id in org_schools:
                    schools.add(row.school_id)
        # Parent/student bisa org-wide (school_id NULL — migrasi 0006): snapshot RLS
        # memakai seluruh sekolah org; narrowing data tetap lewat students_scope.
        if not schools and ("parent" in roles or "student" in roles):
            schools |= org_schools
        self.accessible_schools = schools

    @property
    def permissions(self) -> frozenset[str]:
        return self.authz.effective_permissions()

    @property
    def has_org_role(self) -> bool:
        return any(r in ORG_LEVEL_ROLES for r in self.roles)

    def students_scope(self) -> tuple[str, dict[str, Any]]:
        """Narrowing row-level `students` — plans/08 §8.4–§8.5.

        Return (where_sql, params). Lookup memakai tabel `students` tanpa alias.
        - org-level (owner/admin/treasurer) & school-staff (principal/finance/
          librarian/staff/it): tidak ada narrowing tambahan (RLS school snapshot
          yang menahan) — sesuai matrix §8.5.
        - teacher: siswa yang TER-ENROLL di kelas diajar (class_subjects) ATAU
          kelas perwalian (classes.homeroom_teacher_id).
        - student: self (students.user_id).
        - parent: anak via student_guardians join guardians.user_id.
        - tanpa role yang cocok → `false` (deny explicit).
        """
        roles = set(self.roles)
        if self.has_org_role:
            return "", {}
        if roles & {"principal", "finance", "librarian", "staff", "it"}:
            return "", {}
        scope_sql: list[str] = []
        params: dict[str, Any] = {"uid": str(self.user_id)}
        if "teacher" in roles:
            scope_sql.append(
                "EXISTS (SELECT 1 FROM enrollments e JOIN classes c2 ON c2.id = e.class_id "
                "WHERE e.student_id = students.id AND e.status = 'active' "
                "AND (c2.homeroom_teacher_id = :uid OR c2.id IN ("
                "SELECT cs.class_id FROM class_subjects cs "
                "WHERE cs.teacher_id = :uid AND cs.school_id = c2.school_id)))"
            )
        if "student" in roles:
            scope_sql.append("students.user_id = :uid")
        if "parent" in roles:
            scope_sql.append(
                "EXISTS (SELECT 1 FROM student_guardians sg JOIN guardians g ON g.id = sg.guardian_id "
                "WHERE sg.student_id = students.id AND g.user_id = :uid)"
            )
        if not scope_sql:
            return "false", {}
        return "(" + " OR ".join(scope_sql) + ")", params


def owner_engine_for(db_name: str | None = None) -> Any:
    """Owner engine untuk tenant DB tertentu (provisioning/auth bootstrap).

    None = pooled `edulink_tenant` (dev/QA + template master)."""
    base = settings().migration_url_tenant
    if db_name is None:
        return create_engine(base)
    return create_engine(f"{base.rsplit('/', 1)[0]}/{db_name}")


def compute_access(
    user_id: UUID, organization_id: UUID, db_name: str | None = None
) -> Access:
    """Bootstrap per request (owner conn; Redis cache menyusul Fase 2)."""
    engine = owner_engine_for(db_name)
    try:
        with engine.connect() as conn:
            roles_rows = [
                UserRoleRow(
                    user_id=user_id,
                    organization_id=organization_id,
                    role=r,
                    school_id=sid,
                )
                for r, sid in conn.execute(
                    sa_text(
                        "SELECT role, school_id FROM user_roles "
                        "WHERE user_id = :u AND organization_id = :o AND is_active"
                    ),
                    {"u": user_id, "o": organization_id},
                )
            ]
            org_schools = {
                r[0]
                for r in conn.execute(
                    sa_text(
                        "SELECT id FROM schools WHERE organization_id = :o AND is_active"
                    ),
                    {"o": organization_id},
                )
            }
        return Access(
            user_id=user_id,
            organization_id=organization_id,
            roles=[row.role for row in roles_rows],
            roles_rows=roles_rows,
            org_schools=org_schools,
            db_name=db_name,
        )
    finally:
        engine.dispose()


@asynccontextmanager
async def pinned_session(
    engine: AsyncEngine | None, organization_id: UUID, accessible_schools: set[UUID]
) -> AsyncIterator[Any]:
    if engine is None:
        raise RuntimeError("tenant engine belum tersedia — authenticate() harus dipanggil lebih dulu")
    """Koneksi runtime role (edulink_api) + pin RLS context dalam satu transaksi.

    set_config(...) dipasang SEKALI transaksi; commit/rollback menghapusnya —
    jadi tidak ada kebocoran antar-group resolvers."""
    async with engine.connect() as conn:
        await conn.execute(
            sa_text("SELECT set_config('app.current_organization', :o, false)"),
            {"o": str(organization_id)},
        )
        await conn.execute(
            sa_text("SELECT set_config('app.accessible_schools', :s, false)"),
            {"s": ",".join(str(s) for s in sorted(accessible_schools))},
        )
        yield conn


def runtime_engine() -> AsyncEngine:
    from sqlalchemy.ext.asyncio import create_async_engine

    return create_async_engine(settings().database_url_tenant.replace("+psycopg", "+asyncpg"))


def session_factory(engine: AsyncEngine) -> async_sessionmaker[Any]:
    return async_sessionmaker(bind=engine, expire_on_commit=False)
