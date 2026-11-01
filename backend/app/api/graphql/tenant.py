"""GraphQL tenant schema — `/graphql`  (Fase 1: auth + context + guards).

Setiap request: JWT → verify_access() → compute_access() → context.
Resolver memakai guards require_permission + pinned runtime session (RLS).
"""
from __future__ import annotations

import uuid

import strawberry
from fastapi import Depends, Request
from strawberry.fastapi import BaseContext, GraphQLRouter

from app.core.permissions import Permission
from app.core.rbac import PermissionDenied
from app.db.tenant_router import TenantInactiveError, TenantNotFoundError, router
from app.domains.tenant.services import auth as auth_service
from app.domains.tenant.services import onboarding
from app.domains.tenant.services.auth import AuthError
from app.domains.tenant.services.scope import (
    Access,
    compute_access,
    pinned_session,
    session_factory,
)
from app.api.graphql.guards import require_permission

from sqlalchemy import text as sa_text


async def _it_config(ctx: TenantContext):
    """Baca allowlist `it` dari config engine (RLS-filtered) — Fase 1 wire."""
    from app.services.config import ConfigContext as Ctx, make_service
    from app.services.config_repo import SqlConfigRepo

    access = await ctx.authenticate()
    svc = make_service(SqlConfigRepo(ctx.db))
    c = Ctx(organization_id=str(access.organization_id))
    assignable = await svc.resolve(c, "school.it_assignable_roles")
    can_manage = await svc.resolve(c, "school.it_can_manage_admins")
    from app.domains.tenant.services.roles import it_config_from_resolution

    return it_config_from_resolution(str(assignable), bool(can_manage))


def _auth_error(e: AuthError) -> strawberry.exceptions.GraphQLError:
    return strawberry.exceptions.GraphQLError(
        str(e), extensions={"code": e.code}
    )


def _config_denied(e: PermissionDenied) -> strawberry.exceptions.GraphQLError:
    return strawberry.exceptions.GraphQLError(
        str(e), extensions={"code": "PERMISSION_DENIED", "reason": e.args[0]}
    )


# ---------------------------------------------------------------------------
# Context
# ---------------------------------------------------------------------------
class TenantContext(BaseContext):
    def __init__(self, request: Request) -> None:
        self.request = request
        self.access: Access | None = None
        self.db = None  # engine tenant aktif (diisi saat authenticate)

    def _token(self) -> str | None:
        h = self.request.headers.get("authorization") or ""
        return h[7:] if h.lower().startswith("bearer ") else None

    def subdomain_hint(self) -> str | None:
        """PC-4: header testing `X-Tenant-Host` — dipakai hanya oleh resolver
        yang butuh routing tanpa JWT (mis. login dari client)."""
        v = self.request.headers.get("x-tenant-host")
        return v.split(".")[0].lower() if v else None

    async def authenticate(self) -> Access:
        if self.access is not None:
            return self.access
        token = self._token()
        if token is None:
            raise strawberry.exceptions.GraphQLError(
                "Autentikasi diperlukan", extensions={"code": "UNAUTHENTICATED"}
            )
        payload = auth_service.verify_access(token)
        org_id = uuid.UUID(payload["org"])
        # PC-3: catalog resolve → status gating + engine per tenant
        try:
            tenant_row = await router.catalog.get_by_id(org_id)
        except TenantNotFoundError:
            raise strawberry.exceptions.GraphQLError(
                "Tenant tidak terdaftar di katalog",
                extensions={"code": "TENANT_NOT_FOUND"},
            )
        except TenantInactiveError as e:
            raise strawberry.exceptions.GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            )
        try:
            engine = router.acquire_by_row(tenant_row)
        except TenantInactiveError as e:
            raise strawberry.exceptions.GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            )
        self.db = engine
        self.access = compute_access(
            uuid.UUID(payload["sub"]), org_id, db_name=tenant_row.db_name
        )
        return self.access


async def tenant_context_getter(request: Request) -> TenantContext:
    return TenantContext(request)


# ---------------------------------------------------------------------------
# Types & resolvers
# ---------------------------------------------------------------------------
@strawberry.type
class SchoolType:
    id: strawberry.ID
    name: str
    code: str


@strawberry.type
class StudentType:
    id: strawberry.ID
    nis: str
    full_name: str
    current_school_id: strawberry.ID | None


@strawberry.input
class CreateStudentArgs:
    nis: str
    full_name: str
    gender: str | None = None
    school_id: strawberry.ID | None = None          # jika null = org-level pool


@strawberry.input
class CreateGuardianArgs:
    full_name: str
    phone: str | None = None
    relationship: str | None = None                  # ayah|ibu|wali
    occupation: str | None = None


@strawberry.type
class ActivationIssued:
    code: str
    role: str


@strawberry.type
class StudentActivationOK:
    ok: bool
    user_id: strawberry.ID


@strawberry.type
class GuardianOut:
    id: strawberry.ID
    full_name: str
    phone: str | None
    relationship: str | None


@strawberry.type
class TeacherOut:
    id: strawberry.ID
    user_id: strawberry.ID
    full_name: str
    email: str
    nip: str | None


@strawberry.type
class RoleType:
    role: str
    school_id: strawberry.ID | None


@strawberry.type
class MeType:
    user_id: strawberry.ID
    organization_id: strawberry.ID
    roles: list[RoleType]
    permissions: list[str]
    accessible_school_ids: list[strawberry.ID]


@strawberry.input
class LoginArgs:
    subdomain: str | None = None
    email: str
    password: str


@strawberry.type
class AuthPayload:
    access_token: str
    refresh_token: str


async def _resolve_me(info: "strawberry.Info") -> MeType:
    access = await info.context.authenticate()
    return MeType(
        user_id=str(access.user_id),
        organization_id=str(access.organization_id),
        roles=[RoleType(role=r.role, school_id=str(r.school_id) if r.school_id else None)
               for r in access.authz.user_roles],
        permissions=list(sorted(access.permissions)),
        accessible_school_ids=[str(s) for s in access.accessible_schools],
    )


@strawberry.type
class TenantMutation:
    @strawberry.mutation
    async def create_school(self, info: "strawberry.Info", name: str, code: str) -> SchoolType:
        """Wizard B (inti) — guard `org.school.create` (org-level role)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_SCHOOL_CREATE)
        try:
            school_id = onboarding.create_school(
                organization_id=access.organization_id, name=name, code=code,
                actor_user_id=access.user_id,
            )
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "CONFLICT"}) from ve
        return SchoolType(id=str(school_id), name=name, code=code)

    @strawberry.mutation
    async def assign_role(
        self, info: "strawberry.Info", user_id: strawberry.ID, role: str,
        school_id: strawberry.ID | None = None,
    ) -> bool:
        """Guarded RBAC — delegasi `it` & org admin, invariant D1–D6 (`21` §21.3)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        # org admin pakai `org.role.assign`, `it` memakai `role.assign`
        if any(r.role in ("owner", "admin") and r.school_id is None for r in access.authz.user_roles):
            require_permission(access, Permission.ORG_ROLE_ASSIGN)
        else:
            require_permission(access, Permission.ROLE_ASSIGN)
        it_cfg = await _it_config(ctx)
        from app.domains.tenant.services.roles import role_assign as _assign
        from app.core.rbac import PermissionDenied
        try:
            _assign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise strawberry.exceptions.GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
        return True

    @strawberry.mutation
    async def unassign_role(
        self, info: "strawberry.Info", user_id: strawberry.ID, role: str,
        school_id: strawberry.ID | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if any(r.role in ("owner", "admin") and r.school_id is None for r in access.authz.user_roles):
            require_permission(access, Permission.ORG_ROLE_ASSIGN)
        else:
            require_permission(access, Permission.ROLE_ASSIGN)
        it_cfg = await _it_config(ctx)
        from app.domains.tenant.services.roles import role_unassign as _unassign
        from app.core.rbac import PermissionDenied
        try:
            _unassign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise strawberry.exceptions.GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
        return True

    @strawberry.mutation
    async def create_student(self, info: "strawberry.Info", args: CreateStudentArgs) -> StudentType:
        """`student.create` (school admin/principal/org) — RLS via pin session."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)

        if args.school_id is not None:
            from uuid import UUID as UUID_
            school = UUID_(str(args.school_id))
            if school not in access.accessible_schools:
                raise strawberry.exceptions.GraphQLError(
                    "Sekolah di luar scope access", extensions={"code": "PERMISSION_DENIED"}
                )
        else:
            school = None

        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            dup = (await conn.execute(
                sa_text("SELECT 1 FROM students WHERE organization_id = :o AND nis = :n"),
                {"o": str(access.organization_id), "n": args.nis},
            )).scalar()
            if dup:
                raise strawberry.exceptions.GraphQLError(
                    f"NIS '{args.nis}' sudah digunakan", extensions={"code": "CONFLICT"}
                )
            student_id = uuid.uuid4()
            await conn.execute(
                sa_text(
                    "INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) "
                    "VALUES (:id, :o, :s, :n, :fn, :g)"
                ),
                {"id": student_id, "o": str(access.organization_id),
                 "s": str(school) if school else None, "n": args.nis,
                 "fn": args.full_name, "g": args.gender},
            )
            await conn.commit()
        return StudentType(id=str(student_id), nis=args.nis,
                           full_name=args.full_name,
                           current_school_id=str(school) if school else None)

    @strawberry.mutation
    async def create_guardian(self, info: "strawberry.Info", args: CreateGuardianArgs) -> strawberry.ID:
        """Guardian (ortu/wali) — guard `student.create` (paired flow entri siswa)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        engine = ctx.db
        guardian_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await conn.execute(
                sa_text(
                    "INSERT INTO guardians (id, organization_id, full_name, phone, relationship, occupation) "
                    "VALUES (:id, :o, :n, :p, :r, :oc)"
                ),
                {"id": guardian_id, "o": str(access.organization_id), "n": args.full_name,
                 "p": args.phone, "r": args.relationship, "oc": args.occupation},
            )
            await conn.commit()
        return strawberry.ID(str(guardian_id))

    @strawberry.mutation
    async def issue_activation_code(
        self, info: "strawberry.Info",
        role: str,                                     # student|parent
        student_id: strawberry.ID | None = None,
        guardian_id: strawberry.ID | None = None,
    ) -> ActivationIssued:
        """Kartu aktivasi (`10` §10.3) — guard `student.create`; school scope dari siswa."""
        if role not in ("student", "parent"):
            raise strawberry.exceptions.GraphQLError(
                "role harus student|parent", extensions={"code": "BAD_REQUEST"}
            )
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)

        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            school_id = None
            target_id = None
            if role == "student":
                if student_id is None:
                    raise strawberry.exceptions.GraphQLError(
                        "studentId wajib", extensions={"code": "BAD_REQUEST"}
                    )
                row = (await conn.execute(
                    sa_text("SELECT current_school_id FROM students WHERE id = :s"),
                    {"s": str(student_id)},
                )).first()
                if row is None:
                    raise strawberry.exceptions.GraphQLError(
                        "siswa tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                    )
                target_id = uuid.UUID(str(student_id))
                school_id = row[0]
                if school_id is None:
                    raise strawberry.exceptions.GraphQLError(
                        "siswa belum ter-enroll di sekolah — enroll dulu",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                school_uuid = school_id if isinstance(school_id, uuid.UUID) else uuid.UUID(str(school_id))
                if school_uuid not in access.accessible_schools:
                    raise strawberry.exceptions.GraphQLError(
                        "sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"}
                    )
            else:  # parent
                if guardian_id is not None:
                    row = (await conn.execute(
                        sa_text("SELECT organization_id FROM guardians WHERE id = :g"),
                        {"g": str(guardian_id)},
                    )).first()
                    if row is None or str(row[0]) != str(access.organization_id):
                        raise strawberry.exceptions.GraphQLError(
                            "guardian tidak ditemukan", extensions={"code": "NOT_FOUND"}
                        )
                    target_id = uuid.UUID(str(guardian_id))

            import secrets
            code = "EDU" + secrets.token_hex(3).upper()
            await conn.execute(
                sa_text(
                    "INSERT INTO activation_codes (id, organization_id, school_id, code, role, target_id, issued_by) "
                    "VALUES (:id, :o, :s, :c, :r, :t, :by)"
                ),
                {"id": uuid.uuid4(), "o": str(access.organization_id),
                 "s": school_id, "c": code, "r": role,
                 "t": str(target_id) if target_id else None,
                 "by": str(access.user_id)},
            )
            await conn.commit()
        return ActivationIssued(code=code, role=role)

    @strawberry.mutation
    async def activate_code(
        self, info: "strawberry.Info", code: str, email: str, password: str,
        full_name: str | None = None, phone: str | None = None,
        subdomain: str | None = None,
    ) -> StudentActivationOK:
        """Self-service aktivasi kartu (TANPA auth) — `10` §10.3–10.4.

        Routing DB: subdomain → catalog (provisioning PUTUS disini bila tidak ada)."""
        from app.db.tenant_router import router as tenant_router
        from app.domains.tenant.services.auth import (
            AuthError, _owner_engine as auth_owner_engine,
        )
        from app.domains.tenant.services.scope import owner_engine_for

        sd = (subdomain or info.context.subdomain_hint())
        if not sd:
            raise strawberry.exceptions.GraphQLError(
                "subdomain diperlukan", extensions={"code": "BAD_REQUEST"}
            )
        row = None
        try:
            row = await tenant_router.catalog.get_by_subdomain(sd.strip().lower())
        except Exception as e:
            raise strawberry.exceptions.GraphQLError(
                "tenant tidak dikenal", extensions={"code": "TENANT_NOT_FOUND"}
            ) from e
        if row is None or not row.is_active:
            raise strawberry.exceptions.GraphQLError(
                "tenant tidak aktif", extensions={"code": "TENANT_SUSPENDED"}
            )

        import secrets

        engine = auth_owner_engine(row.db_name)  # owner conn (controlled bypass + audit)
        user_id = uuid.uuid4()
        with engine.begin() as conn:
            code_row = conn.execute(
                sa_text(
                    "SELECT organization_id, school_id, role, target_id, status "
                    "FROM activation_codes WHERE code = :c"
                ),
                {"c": code.strip().upper()},
            ).first()
            if code_row is None:
                raise strawberry.exceptions.GraphQLError(
                    "kode tidak valid", extensions={"code": "NOT_FOUND"}
                )
            org_id, school_id, role, target_id, status = code_row

            if status != "unused":
                raise strawberry.exceptions.GraphQLError(
                    "kode sudah dipakai", extensions={"code": "CONFLICT"}
                )

            email_norm = email.strip().lower()
            dup = conn.execute(
                sa_text("SELECT 1 FROM users WHERE organization_id = :o AND email = :e"),
                {"o": str(org_id), "e": email_norm},
            ).scalar()
            if dup:
                raise strawberry.exceptions.GraphQLError(
                    "email sudah digunakan", extensions={"code": "CONFLICT"}
                )
            fullname = full_name or "Pengguna Baru"
            from argon2 import PasswordHasher as _Argon2Ph

            pw_hash = _Argon2Ph().hash(password)

            if role != "student":
                conn.execute(
                    sa_text(
                        "INSERT INTO users (id, organization_id, email, password_hash, full_name, phone) "
                        "VALUES (:id, :o, :e, :h, :n, :p)"
                    ),
                    {"id": user_id, "o": str(org_id), "e": email_norm,
                     "h": pw_hash, "n": fullname, "p": phone},
                )
                conn.execute(
                    sa_text("UPDATE guardians SET user_id = :u, phone = COALESCE(:p, phone) WHERE id = :id"),
                    {"u": user_id, "p": phone, "id": str(target_id) if target_id else None},
                )
            else:  # student
                school_id = school_id or conn.execute(
                    sa_text("SELECT current_school_id FROM students WHERE id = :id"),
                    {"id": str(target_id)},
                ).scalar()
                if school_id is None:
                    raise strawberry.exceptions.GraphQLError(
                        "siswa belum ter-enroll — tidak bisa meng-user-kan",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                conn.execute(
                    sa_text(
                        "INSERT INTO users (id, organization_id, email, password_hash, full_name, phone) "
                        "VALUES (:id, :o, :e, :h, :n, :p)"
                    ),
                    {"id": user_id, "o": str(org_id), "e": email_norm,
                     "h": pw_hash, "n": fullname, "p": phone},
                )
                conn.execute(
                    sa_text("UPDATE students SET user_id = :u WHERE id = :id"),
                    {"u": user_id, "id": str(target_id)},
                )
            if role == "parent":
                conn.execute(
                    sa_text(
                        "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
                        "VALUES (:id, :o, :u, NULL, 'parent', :u)"
                    ),
                    {"id": uuid.uuid4(), "o": str(org_id), "u": str(user_id)},
                )
            else:
                if school_id is None:
                    raise strawberry.exceptions.GraphQLError(
                        "siswa belum ter-enroll — tidak bisa meng-user-kan",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                conn.execute(
                    sa_text(
                        "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
                        "VALUES (:id, :o, :u, :s, 'student', :u)"
                    ),
                    {"id": uuid.uuid4(), "o": str(org_id), "u": str(user_id), "s": school_id},
                )
            conn.execute(
                sa_text(
                    "UPDATE activation_codes SET user_id = :u, status = 'used', used_at = now() "
                    "WHERE code = :c"
                ),
                {"u": str(user_id), "c": code.strip().upper()},
            )
        # audit — TERPISAH dari txn utk FK (users row sudah commit)
        from app.domains.tenant.services import audit as tenant_audit

        tenant_audit.audit(
            action="activation.used",
            actor_user_id=user_id,
            organization_id=org_id,
            school_id=school_id,
            entity_type="activation_codes",
            after={"role": role, "user_id": str(user_id), "code": code.strip().upper()},
        )
        return StudentActivationOK(ok=True, user_id=strawberry.ID(str(user_id)))

    @strawberry.mutation
    async def create_enrollment(
        self, info: "strawberry.Info",
        student_id: strawberry.ID, class_id: strawberry.ID, academic_year_id: strawberry.ID,
    ) -> bool:
        """Enroll siswa → kelas (boundary data). Guard `enrollment.manage`."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ENROLLMENT_MANAGE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            print("DEBUG createEnrollment try class:", class_id, "accessible:", access.accessible_schools)
            cls = (await conn.execute(
                sa_text("SELECT school_id FROM classes WHERE id = :c"),
                {"c": str(class_id)},
            )).first()
            print("DEBUG result:", cls)
            if cls is None:
                raise strawberry.exceptions.GraphQLError(
                    "kelas tidak ditemukan/out-of-scope",
                    extensions={"code": "NOT_FOUND"},
                )
            school_id = cls[0]
            school_u = uuid.UUID(school_id) if not isinstance(school_id, uuid.UUID) else school_id
            if school_u not in access.accessible_schools:
                raise strawberry.exceptions.GraphQLError(
                    "kelas di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )
            stu = (await conn.execute(
                sa_text("SELECT organization_id, current_school_id FROM students WHERE id = :s"),
                {"s": str(student_id)},
            )).first()
            if stu is None or str(stu[0]) != str(access.organization_id):
                raise strawberry.exceptions.GraphQLError(
                    "siswa tidak ditemukan/out-of-scope",
                    extensions={"code": "NOT_FOUND"},
                )
            await conn.execute(
                sa_text(
                    """
                    INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id)
                    VALUES (:id, :school, :student, :class, :ay)
                    ON CONFLICT (student_id, academic_year_id, school_id)
                    DO UPDATE SET class_id = EXCLUDED.class_id, status = 'active'
                    """
                ),
                {"id": uuid.uuid4(), "school": school_id, "student": str(student_id),
                 "class": str(class_id), "ay": str(academic_year_id)},
            )
            # siswa.ident Plata perpindahan current_school_id → school yang terbaru
            await conn.execute(
                sa_text("UPDATE students SET current_school_id = :s WHERE id = :id"),
                {"s": school_id, "id": str(student_id)},
            )
            await conn.commit()
        return True

    @strawberry.mutation
    async def create_class_subject(
        self, info: "strawberry.Info", class_id: strawberry.ID,
        subject_id: strawberry.ID, teacher_id: strawberry.ID | None = None,
        weekly_hours: int = 2, passing_grade: float | None = None,
    ) -> bool:
        """Guard `subject.manage`; validasi class/subject/teacher satu org + teacher role school."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SUBJECT_MANAGE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            advance = await conn.execute(
                sa_text("SELECT school_id FROM classes WHERE id = :c"),
                {"c": str(class_id)},
            )
            cls = advance.first()
            print("DEBUG createEnrollment class lookup:", class_id, "→", cls)
            if cls is None:
                raise strawberry.exceptions.GraphQLError(
                    "kelas tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                )
            school_id = cls[0]
            if uuid.UUID(school_id) if not isinstance(school_id, uuid.UUID) else school_id not in access.accessible_schools:
                raise strawberry.exceptions.GraphQLError(
                    "kelas di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )

            subj = (await conn.execute(
                sa_text("SELECT organization_id FROM subjects WHERE id = :s"),
                {"s": str(subject_id)},
            )).first()
            if subj is None or str(subj[0]) != str(access.organization_id):
                raise strawberry.exceptions.GraphQLError(
                    "subject tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                )

            if teacher_id:
                tr = (await conn.execute(
                    sa_text(
                        "SELECT 1 FROM user_roles "
                        "WHERE user_id = :u AND school_id = :s AND role = 'teacher' AND is_active"
                    ),
                    {"u": str(teacher_id), "s": school_id},
                )).scalar()
                if not tr:
                    raise strawberry.exceptions.GraphQLError(
                        "teacher tidak memegang role teacher di sekolah itu",
                        extensions={"code": "PERMISSION_DENIED"},
                    )
            await conn.execute(
                sa_text(
                    "INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id, weekly_hours, passing_grade) "
                    "VALUES (:id, :s, :c, :su, :t, :wh, :pg) "
                    "ON CONFLICT (class_id, subject_id) DO UPDATE "
                    "SET teacher_id = EXCLUDED.teacher_id, weekly_hours = EXCLUDED.weekly_hours"
                ),
                {"id": uuid.uuid4(), "s": school_id, "c": str(class_id),
                 "su": str(subject_id), "t": str(teacher_id) if teacher_id else None,
                 "wh": weekly_hours, "pg": passing_grade},
            )
            await conn.commit()
        return True

    @strawberry.mutation
    async def auth_login(self, info: "strawberry.Info", args: LoginArgs) -> AuthPayload:
        req = info.context.request
        try:
            pair = await auth_service.login(
                args.email, args.password, args.subdomain,
                device=req.client.host if req.client else None,
                ip=req.client.host if req.client else None,
                user_agent=req.headers.get("user-agent"),
            )
        except AuthError as e:
            raise _auth_error(e) from e
        return AuthPayload(access_token=pair.access_token, refresh_token=pair.refresh_token)

    @strawberry.mutation
    async def auth_refresh(
        self, info: "strawberry.Info", refresh_token: str, subdomain: str | None = None
    ) -> AuthPayload:
        req = info.context.request
        try:
            pair = await auth_service.refresh(
                refresh_token,
                subdomain=subdomain,
                device=req.client.host if req.client else None,
                ip=req.client.host if req.client else None,
                user_agent=req.headers.get("user-agent"),
            )
        except AuthError as e:
            raise _auth_error(e) from e
        return AuthPayload(access_token=pair.access_token, refresh_token=pair.refresh_token)

    @strawberry.mutation
    async def auth_logout(
        self, info: "strawberry.Info", refresh_token: str, subdomain: str | None = None
    ) -> bool:
        try:
            await auth_service.logout(refresh_token, subdomain=subdomain)
        except AuthError as e:
            raise _auth_error(e) from e
        return True


@strawberry.type
class TenantQuery:
    me: MeType = strawberry.field(resolver=_resolve_me)

    @strawberry.field
    async def students(self, info: "strawberry.Info", search: str | None = None, limit: int = 50) -> list[StudentType]:
        """`student.read` — hasil dibatasi RLF pin (students berorg-scope)
        + filter school aktif bila school-level roles berarti scope school saja."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)

        engine = ctx.db
        scope_sql, scope_params = access.students_scope()

        base = (
            "SELECT id, nis, full_name, current_school_id FROM students "
            "WHERE deleted_at IS NULL AND (CAST(:q AS text) IS NULL OR full_name ILIKE :pat OR nis ILIKE :pat)"
        )
        if scope_sql:
            # scope terbatas (teacher/student/parent) — school filter implisit di scope
            q = base + " AND " + scope_sql + " ORDER BY nis LIMIT :lim"
            params = {**scope_params, "q": search, "pat": f"%{search or ''}%", "lim": limit}
        elif access.has_org_role:
            # org-level: semua students dalam org (RLS org filter)
            q = base + " ORDER BY nis LIMIT :lim"
            params = {"q": search, "pat": f"%{search or ''}%", "lim": limit}
        else:
            # school-staff: batasi ke sekolah dalam snapshot
            q = base + " AND current_school_id = ANY(:sids) ORDER BY nis LIMIT :lim"
            params = {"sids": [str(s) for s in access.accessible_schools] or ["00000000-0000-0000-0000-000000000000"],
                       "q": search, "pat": f"%{search or ''}%", "lim": limit}
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = (await conn.execute(sa_text(q), params)).all()
        return [
            StudentType(id=str(r[0]), nis=r[1], full_name=r[2],
                        current_school_id=str(r[3]) if r[3] else None)
            for r in rows
        ]

    @strawberry.field
    async def guardians(self, info: "strawberry.Info") -> list[GuardianOut]:
        """Guard `user.read` + staff-only (08 §8.5: parent/teacher = own-scope →
        sampe list-all itu berbahaya; narrowing own-class menyusul P2)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        private = set(access.roles) & {"teacher", "student", "parent"}
        if private:
            raise strawberry.exceptions.GraphQLError(
                "list wali untuk staff saja", extensions={"code": "PERMISSION_DENIED"}
            )
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = (await conn.execute(
                sa_text(
                    "SELECT id, full_name, phone, relationship FROM guardians "
                    "WHERE deleted_at IS NULL ORDER BY full_name LIMIT 200"
                )
            )).all()
        return [GuardianOut(id=str(r[0]), full_name=r[1], phone=r[2], relationship=r[3]) for r in rows]

    @strawberry.field
    async def teachers(self, info: "strawberry.Info") -> list[TeacherOut]:
        """Guard `user.read`; school-level user hanya melihat teachers yang
        memegang role teacher di sekolah dalam snapshot; org-level semua."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        private = set(access.roles) & {"student", "parent", "teacher"}
        if private:
            raise strawberry.exceptions.GraphQLError(
                "list guru untuk staff saja", extensions={"code": "PERMISSION_DENIED"}
            )
        engine = ctx.db
        if access.has_org_role:
            q = (
                "SELECT t.id, t.user_id, u.full_name, u.email, t.nip FROM teachers t "
                "JOIN users u ON u.id = t.user_id WHERE t.is_active ORDER BY u.full_name LIMIT 200"
            )
            params: dict[str, object] = {}
        else:
            q = (
                "SELECT t.id, t.user_id, u.full_name, u.email, t.nip FROM teachers t "
                "JOIN users u ON u.id = t.user_id WHERE t.is_active AND EXISTS ("
                "SELECT 1 FROM user_roles ur WHERE ur.user_id = t.user_id AND ur.role = 'teacher' "
                "AND ur.school_id = ANY(:sids) AND ur.is_active) ORDER BY u.full_name LIMIT 200"
            )
            params = {"sids": [str(s) for s in access.accessible_schools] or ["00000000-0000-0000-0000-000000000000"]}
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = (await conn.execute(sa_text(q), params)).all()
        return [TeacherOut(id=str(r[0]), user_id=str(r[1]), full_name=r[2],
                           email=r[3], nip=r[4]) for r in rows]

    @strawberry.field
    async def schools(self, info: "strawberry.Info") -> list[SchoolType]:
        """Guarded `school.read`; hasil dibatasi RLS snapshot accessible_schools."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_READ)
        engine = ctx.db  # PC-3: engine tenant dari router (bukan global)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            res = await conn.execute(
                sa_text("SELECT id, name, code FROM schools WHERE is_active ORDER BY name")
            )
            rows = res.fetchall()
        return [SchoolType(id=str(r[0]), name=r[1], code=r[2]) for r in rows]


_schema = strawberry.Schema(query=TenantQuery, mutation=TenantMutation)


graphql_tenant_router: GraphQLRouter = GraphQLRouter(
    _schema,
    path="/graphql",
    context_getter=tenant_context_getter,
    graphql_ide="in-playground",
)
