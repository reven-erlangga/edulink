"""Resolver GraphQL feature academics (plans/33).

Dipindah verbatim dari `TenantQuery`/`TenantMutation` di `app.api.graphql.tenant`
(kecuali nama kelas gabungan untuk `merge_types`). Logika bisnis tetap
didelegasikan ke service domain lama — tidak ada lapisan kosong baru.
"""
from __future__ import annotations

import uuid
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.scope import pinned_session
from app.features.academics.api.types import (
    AcademicContextType,
    AcademicYearType,
    ClassDetailType,
    ClassType,
    CurriculumType,
    EnrollmentType,
    SemesterType,
    SubjectType,
    TimetableSlotType,
)
from app.features.academics.infrastructure import repository as academics_repo
from app.features.academics.period_service import CURRICULUM_SEED, semester_bounds, shifted_periods
from app.gateway.adapters import AcademicServiceGateway
from app.gateway.config import domain_enabled
from app.shared.academic_context import (
    AcademicContextError,
    resolve_academic_context,
)
from app.shared.context import TenantContext
from app.shared.errors import AppError
from app.shared.graphql_ids import gid, gid_opt


def _d(v: Any) -> str | None:
    return v.isoformat() if v else None


def _gw_headers(ctx: TenantContext) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _ay_type(r: dict[str, Any]) -> AcademicYearType:
    return AcademicYearType(id=gid(r["id"]), name=r["name"], is_active=bool(r["is_active"]),
                            start_date=_d(r.get("start_date")), end_date=_d(r.get("end_date")),
                            curriculum_code=r.get("curriculum_code"))


def _parse_date(s: str, field: str) -> Any:
    from datetime import date as _date

    try:
        return _date.fromisoformat(s.strip())
    except ValueError:
        raise GraphQLError(f"{field} harus format YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None


def _context_type(c: dict[str, Any]) -> AcademicContextType:
    return AcademicContextType(
        school_id=gid(c["school_id"]),
        school_name=c["school_name"],
        timezone=c["timezone"],
        academic_year_id=gid_opt(c.get("academic_year_id")),
        academic_year_name=c.get("academic_year_name"),
        academic_year_start=c.get("academic_year_start"),
        academic_year_end=c.get("academic_year_end"),
        academic_year_is_active=bool(c.get("academic_year_is_active")),
        semester_id=gid_opt(c.get("semester_id")),
        semester_name=c.get("semester_name"),
        semester_start=c.get("semester_start"),
        semester_end=c.get("semester_end"),
        semester_is_active=bool(c.get("semester_is_active")),
        today=c["today"],
        local_time=c["local_time"],
        now_minutes=int(c["now_minutes"]),
        weekday=int(c["weekday"]),
    )


@strawberry.type
class AcademicsQuery:
    @strawberry.field
    async def academic_context(
        self,
        info: "strawberry.Info",
        school_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
        semester_id: strawberry.ID | None = None,
    ) -> AcademicContextType:
        """Konteks akademik efektif yang reusable untuk seluruh filter data.

        Bila argumen kosong: default sekolah pertama yang dapat diakses → tahun
        ajaran aktif/terbaru → semester aktif/pertama. Di luar cakupan → NOT_FOUND.
        """
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token():
            try:
                resolved_gw = await AcademicServiceGateway().academic_context(
                    token=ctx._token() or "",
                    school_id=str(school_id) if school_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    semester_id=str(semester_id) if semester_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _context_type(resolved_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            try:
                resolved = await resolve_academic_context(
                    conn,
                    organization_id=str(access.organization_id),
                    accessible_schools=access.accessible_schools,
                    school_id=str(school_id) if school_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    semester_id=str(semester_id) if semester_id else None,
                )
            except AcademicContextError as exc:
                raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
        return _context_type(resolved)

    @strawberry.field
    async def classes(
        self, info: "strawberry.Info", academic_year_id: strawberry.ID | None = None,
        school_id: strawberry.ID | None = None,
    ) -> list[ClassType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().classes(
                    token=ctx._token() or "",
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    school_id=str(school_id) if school_id else None,
                    request_headers=dict(info.context.request.headers),
                )
            except AppError as exc:
                raise GraphQLError(exc.message, extensions=exc.to_graphql_extensions()) from exc
            return [
                ClassType(
                    id=gid(r.get("id")),
                    name=str(r.get("name") or ""),
                    school_id=gid(r.get("school_id")),
                    academic_year_id=gid(r.get("academic_year_id")),
                    capacity=int(r.get("capacity") or 0),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_classes(
                conn,
                str(academic_year_id) if academic_year_id else None,
                str(school_id) if school_id else None,
            )
        return [ClassType(id=gid(r["id"]), name=r["name"], school_id=gid(r["school_id"]),
                          academic_year_id=gid(r["academic_year_id"]), capacity=r["capacity"]) for r in rows]


    @strawberry.field
    async def class_detail(self, info: "strawberry.Info", class_id: strawberry.ID) -> ClassDetailType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                c_gw = await AcademicServiceGateway().class_detail(
                    token=ctx._token() or "", class_id=str(class_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            if not c_gw:
                raise GraphQLError("kelas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            return ClassDetailType(
                id=gid(c_gw["id"]), name=str(c_gw.get("name") or ""),
                school_id=gid(c_gw["school_id"]),
                academic_year_id=gid(c_gw["academic_year_id"]),
                capacity=int(c_gw.get("capacity") or 0),
                student_count=int(c_gw.get("student_count") or 0),
                homeroom_teacher_name=c_gw.get("homeroom_teacher_name") or None,
            )
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            c = await academics_repo.fetch_class_detail_row(conn, str(class_id))
            if c is None or uuid.UUID(str(c["school_id"])) not in access.accessible_schools:
                raise GraphQLError("kelas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            n = await academics_repo.fetch_active_enrollment_count(conn, str(class_id))
        return ClassDetailType(id=gid(c["id"]), name=c["name"], school_id=gid(c["school_id"]),
                               academic_year_id=gid(c["academic_year_id"]), capacity=c["capacity"], student_count=int(n),
                               homeroom_teacher_name=c["full_name"])


    @strawberry.field
    async def semesters(self, info: "strawberry.Info", academic_year_id: strawberry.ID) -> list[SemesterType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().semesters(
                    token=ctx._token() or "", academic_year_id=str(academic_year_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                SemesterType(
                    id=gid(r["id"]), academic_year_id=gid(r["academic_year_id"]),
                    name=str(r.get("name") or ""), is_active=bool(r.get("is_active")),
                    start_date=_d(r.get("start_date")), end_date=_d(r.get("end_date")),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_semesters(conn, str(academic_year_id))
        return [SemesterType(id=gid(r["id"]), academic_year_id=gid(r["academic_year_id"]), name=r["name"], is_active=bool(r["is_active"]), start_date=_d(r.get("start_date")), end_date=_d(r.get("end_date"))) for r in rows]


    @strawberry.field
    async def enrollments(
        self, info: "strawberry.Info", class_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
        limit: int = 500, offset: int = 0,
    ) -> list[EnrollmentType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_enrollments(
                conn,
                str(class_id) if class_id else None,
                str(academic_year_id) if academic_year_id else None,
                limit, offset,
            )
        return [EnrollmentType(id=gid(r["id"]), student_id=gid(r["student_id"]), student_nis=r["nis"], student_name=r["full_name"],
                               class_id=gid(r["class_id"]), class_name=r["name"], academic_year_id=gid(r["academic_year_id"]), status=r["status"]) for r in rows]


    @strawberry.field
    async def subjects(self, info: "strawberry.Info") -> list[SubjectType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SUBJECT_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().subjects(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                SubjectType(
                    id=gid(r["id"]), code=str(r.get("code") or ""),
                    name=str(r.get("name") or ""), is_active=bool(r.get("is_active")),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_subjects(conn, str(access.organization_id))
        return [SubjectType(id=gid(r["id"]), code=r["code"], name=r["name"], is_active=bool(r["is_active"])) for r in rows]


    @strawberry.field
    async def academic_years(
        self, info: "strawberry.Info", school_id: strawberry.ID | None = None
    ) -> list[AcademicYearType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().academic_years(
                    token=ctx._token() or "",
                    school_id=str(school_id) if school_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_ay_type(r) for r in rows_gw]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_academic_years(
                conn, str(school_id) if school_id else None
            )
        return [_ay_type(r) for r in rows]


    @strawberry.field
    async def curricula(self, info: "strawberry.Info") -> list[CurriculumType]:
        """Katalog kurikulum (K13/Merdeka per jenjang) — owner seed idempoten bila kosong."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().curricula(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                CurriculumType(
                    code=str(r.get("code") or ""), name=str(r.get("name") or ""),
                    description=r.get("description") or None,
                    is_active=bool(r.get("is_active")),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.seed_curricula(conn, [dict(r) for r in CURRICULUM_SEED])
            await conn.commit()
            rows = await academics_repo.fetch_curricula(conn)
        return [CurriculumType(code=r["code"], name=r["name"], description=r.get("description"), is_active=bool(r["is_active"])) for r in rows]


    @strawberry.field
    async def timetable_slots(
        self,
        info: "strawberry.Info",
        class_id: strawberry.ID | None = None,
        school_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
        semester_id: strawberry.ID | None = None,
        teacher_id: strawberry.ID | None = None,
    ) -> list[TimetableSlotType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().timetable_slots(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    school_id=str(school_id) if school_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    semester_id=str(semester_id) if semester_id else None,
                    teacher_id=str(teacher_id) if teacher_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                TimetableSlotType(
                    id=gid(r["id"]), class_id=gid(r["class_id"]),
                    subject_id=gid_opt(r.get("subject_id")) if r.get("subject_id") else None,
                    teacher_id=gid_opt(r.get("teacher_id")) if r.get("teacher_id") else None,
                    day_of_week=int(r.get("day_of_week") or 0),
                    start_time=str(r.get("start_time") or ""),
                    end_time=str(r.get("end_time") or ""),
                    room=r.get("room") or None,
                    semester_id=gid_opt(r.get("semester_id")) if r.get("semester_id") else None,
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_timetable_slots(
                conn,
                str(class_id) if class_id else None,
                str(school_id) if school_id else None,
                str(academic_year_id) if academic_year_id else None,
                str(semester_id) if semester_id else None,
                str(teacher_id) if teacher_id else None,
            )
        return [TimetableSlotType(id=gid(r["id"]), class_id=gid(r["class_id"]),
                subject_id=gid_opt(r["subject_id"]), teacher_id=gid_opt(r["teacher_id"]),
                day_of_week=r["day_of_week"], start_time=r["start_time"], end_time=r["end_time"], room=r["room"],
                semester_id=gid_opt(r.get("semester_id"))) for r in rows]


@strawberry.type
class AcademicsMutation:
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
            school_id = await academics_repo.fetch_class_school_id(conn, str(class_id))
            print("DEBUG result:", (school_id,) if school_id is not None else None)
            if school_id is None:
                raise GraphQLError(
                    "kelas tidak ditemukan/out-of-scope",
                    extensions={"code": "NOT_FOUND"},
                )
            school_u = uuid.UUID(school_id) if not isinstance(school_id, uuid.UUID) else school_id
            if school_u not in access.accessible_schools:
                raise GraphQLError(
                    "kelas di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )
            stu = await academics_repo.fetch_student_org_and_school(conn, str(student_id))
            if stu is None or str(stu["organization_id"]) != str(access.organization_id):
                raise GraphQLError(
                    "siswa tidak ditemukan/out-of-scope",
                    extensions={"code": "NOT_FOUND"},
                )
            await academics_repo.insert_enrollment_upsert(
                conn, uuid.uuid4(), school_id, str(student_id), str(class_id), str(academic_year_id))
            # siswa.ident Plata perpindahan current_school_id → school yang terbaru
            await academics_repo.update_student_current_school(conn, school_id, str(student_id))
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
        if domain_enabled("academic") and ctx._token():
            try:
                await AcademicServiceGateway().upsert_class_subject(
                    token=ctx._token() or "", class_id=str(class_id),
                    subject_id=str(subject_id),
                    teacher_id=str(teacher_id) if teacher_id else None,
                    weekly_hours=weekly_hours, passing_grade=passing_grade,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            school_id = await academics_repo.fetch_class_school_id(conn, str(class_id))
            cls = (school_id,) if school_id is not None else None
            print("DEBUG createEnrollment class lookup:", class_id, "→", cls)
            if cls is None:
                raise GraphQLError(
                    "kelas tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                )
            if uuid.UUID(school_id) if not isinstance(school_id, uuid.UUID) else school_id not in access.accessible_schools:
                raise GraphQLError(
                    "kelas di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )

            subj_org = await academics_repo.fetch_subject_organization_id(conn, str(subject_id))
            if subj_org is None or str(subj_org) != str(access.organization_id):
                raise GraphQLError(
                    "subject tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                )

            if teacher_id:
                tr = await academics_repo.fetch_teacher_role_scalar(conn, str(teacher_id), school_id)
                if not tr:
                    raise GraphQLError(
                        "teacher tidak memegang role teacher di sekolah itu",
                        extensions={"code": "PERMISSION_DENIED"},
                    )
            if passing_grade is None:
                # plans/17: KKM default dari config, bukan hardcoded 70
                try:
                    from app.services.config import ConfigContext as _CCtx
                    from app.services.config import make_service as _mk
                    from app.services.config_repo import SqlConfigRepo as _Repo

                    _svc = _mk(_Repo(engine))
                    passing_grade = float(await _svc.resolve(
                        _CCtx(organization_id=str(access.organization_id)), "assessment.default_passing_grade"))
                except Exception:
                    passing_grade = 70.0
            await academics_repo.insert_class_subject_upsert(
                conn, uuid.uuid4(), school_id, str(class_id), str(subject_id),
                str(teacher_id) if teacher_id else None, weekly_hours, passing_grade)
            await conn.commit()
        return True


    @strawberry.mutation
    async def create_class(
        self, info: "strawberry.Info", name: str, academic_year_id: strawberry.ID,
        grade_level_id: strawberry.ID | None = None, homeroom_teacher_id: strawberry.ID | None = None,
        capacity: int = 32,
    ) -> ClassType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        school_id = None
        if access.accessible_schools:
            school_id = sorted(access.accessible_schools)[0]
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_class(
                    token=ctx._token() or "",
                    school_id=str(school_id) if school_id else "",
                    name=name, academic_year_id=str(academic_year_id),
                    grade_level_id=str(grade_level_id) if grade_level_id else None,
                    homeroom_teacher_id=str(homeroom_teacher_id) if homeroom_teacher_id else None,
                    capacity=capacity, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return ClassType(
                id=gid(created_gw["id"]), name=str(created_gw.get("name") or name),
                school_id=gid(created_gw["school_id"]),
                academic_year_id=gid(created_gw["academic_year_id"]),
                capacity=int(created_gw.get("capacity") or capacity),
            )
        engine = ctx.db
        class_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.insert_class(
                conn, class_id, str(school_id), str(academic_year_id), name,
                str(grade_level_id) if grade_level_id else None,
                str(homeroom_teacher_id) if homeroom_teacher_id else None, capacity)
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(action="class.create", actor_user_id=access.user_id,
                          organization_id=access.organization_id, school_id=school_id,
                          entity_type="classes", entity_id=class_id, after={"name": name})
        return ClassType(id=gid(class_id), name=name, school_id=gid(school_id),
                         academic_year_id=gid(academic_year_id), capacity=capacity)


    @strawberry.mutation
    async def create_subject(self, info: "strawberry.Info", code: str, name: str) -> SubjectType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SUBJECT_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_subject(
                    token=ctx._token() or "", code=code, name=name,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return SubjectType(
                id=gid(created_gw["id"]), code=str(created_gw.get("code") or code),
                name=str(created_gw.get("name") or name),
                is_active=bool(created_gw.get("is_active", True)),
            )
        engine = ctx.db
        subject_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.insert_subject(
                conn, subject_id, str(access.organization_id), code, name)
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(action="subject.create", actor_user_id=access.user_id,
                          organization_id=access.organization_id, entity_type="subjects",
                          entity_id=subject_id, after={"code": code, "name": name})
        return SubjectType(id=gid(subject_id), code=code, name=name, is_active=True)


    @strawberry.mutation
    async def create_academic_year(self, info: "strawberry.Info", name: str, is_active: bool = False) -> AcademicYearType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        school_id = sorted(access.accessible_schools)[0] if access.accessible_schools else None
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_academic_year(
                    token=ctx._token() or "", name=name.strip(), is_active=is_active,
                    school_id=str(school_id) if school_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _ay_type(created_gw)
        engine = ctx.db
        ay_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            if is_active and school_id:
                await academics_repo.deactivate_academic_years_for_school(conn, str(school_id))
            await academics_repo.insert_academic_year(conn, ay_id, str(school_id), name.strip(), is_active)
            await conn.commit()
        return AcademicYearType(id=gid(ay_id), name=name, is_active=is_active)


    @strawberry.mutation
    async def create_academic_year_period(
        self, info: "strawberry.Info", start_date: str, end_date: str, curriculum_code: str,
        school_id: strawberry.ID | None = None, auto_years: int = 1, make_active: bool = False,
    ) -> list[AcademicYearType]:
        """Buat periode (mis. 2025-07-01 → 2026-06-30) + semester Ganjil/Genap otomatis.

        `auto_years` membuat tahun-tahun berikutnya dengan pola tanggal sama (+1 tahun).
        Abnormal: rentang tak normal, kurikulum tak dikenal/nonaktif, nama duplikat,
        atau periode tumpang-tindih dengan tahun ajaran lain di sekolah yang sama →
        seluruhnya ditolak (transaksi, tidak ada yang setengah jadi).
        """
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().create_academic_year_period(
                    token=ctx._token() or "", start_date=start_date, end_date=end_date,
                    curriculum_code=curriculum_code,
                    school_id=str(school_id) if school_id else None,
                    auto_years=auto_years, make_active=make_active,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_ay_type(r) for r in rows_gw]
        start, end = _parse_date(start_date, "start_date"), _parse_date(end_date, "end_date")
        try:
            periods = shifted_periods(start, end, auto_years)
        except ValueError as exc:
            raise GraphQLError(str(exc), extensions={"code": "BAD_REQUEST"}) from exc
        engine = ctx.db
        created: list[AcademicYearType] = []
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.seed_curricula(conn, [dict(r) for r in CURRICULUM_SEED])
            if not await academics_repo.fetch_curriculum_active(conn, curriculum_code):
                raise GraphQLError(f"kurikulum '{curriculum_code}' tidak ditemukan/nonaktif", extensions={"code": "BAD_REQUEST"})
            school = str(school_id) if school_id else (str(sorted(access.accessible_schools)[0]) if access.accessible_schools else None)
            if school is None or uuid.UUID(school) not in access.accessible_schools:
                raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
            for i, (name, s, end_d) in enumerate(periods):
                if await academics_repo.fetch_ay_name_exists(conn, school, name):
                    raise GraphQLError(f"tahun ajaran '{name}' sudah ada di sekolah ini", extensions={"code": "CONFLICT"})
                clash = await academics_repo.fetch_overlapping_ay_name(conn, school, s, end_d)
                if clash:
                    raise GraphQLError(f"periode {name} tumpang-tindih dengan '{clash}'", extensions={"code": "CONFLICT"})
                ay_id = uuid.uuid4()
                active = bool(make_active and i == 0)
                if active:
                    await academics_repo.deactivate_academic_years_for_school(conn, school)
                await academics_repo.insert_academic_year_period(conn, ay_id, school, name, s, end_d, curriculum_code, active)
                for j, (sname, ss, se) in enumerate(semester_bounds(s, end_d)):
                    await academics_repo.insert_semester_period(conn, uuid.uuid4(), str(ay_id), sname, ss, se, active and j == 0)
                created.append(AcademicYearType(id=gid(ay_id), name=name, is_active=active,
                                                start_date=s.isoformat(), end_date=end_d.isoformat(), curriculum_code=curriculum_code))
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit

        tenant_audit.audit(action="academic_year.period.create", actor_user_id=access.user_id,
                           organization_id=access.organization_id, entity_type="academic_years",
                           entity_id=uuid.UUID(created[0].id) if created else None,
                           after={"curriculum": curriculum_code, "auto_years": auto_years, "years": [c.name for c in created]})
        return created


    @strawberry.mutation
    async def update_academic_year_period(
        self, info: "strawberry.Info", academic_year_id: strawberry.ID, start_date: str, end_date: str,
        curriculum_code: str | None = None, force: bool = False,
    ) -> AcademicYearType:
        """Ubah periode/kurikulum tahun ajaran — kondisi abnormal dijaga di sini.

        Ganti periode di tengah jalan mengganggu: enrollment aktif, kelas, absensi &
        nilai mengikat ke tahun ini. Maka bila tahun ini AKTIF, atau berisi enrollment/
        kelas, atau hari ini berada di dalamnya → ditolak kecuali `force=true`
        (konfirmasi sadar di UI). Dengan force: batas semester Ganjil/Genap ikut
        dihitung ulang dari rentang baru, nama tahun TIDAK berubah (riwayat aman),
        dan aksi tercatat di audit. Tumpang-tindih dengan tahun lain selalu ditolak.
        """
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                updated_gw = await AcademicServiceGateway().update_academic_year_period(
                    token=ctx._token() or "", academic_year_id=str(academic_year_id),
                    start_date=start_date, end_date=end_date,
                    curriculum_code=curriculum_code, force=force,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _ay_type(updated_gw)
        start, end = _parse_date(start_date, "start_date"), _parse_date(end_date, "end_date")
        try:
            shifted_periods(start, end, 1)
        except ValueError as exc:
            raise GraphQLError(str(exc), extensions={"code": "BAD_REQUEST"}) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            row = await academics_repo.fetch_academic_year_row(conn, str(academic_year_id))
            if row is None or uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
                raise GraphQLError("tahun ajaran tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            if curriculum_code and not await academics_repo.fetch_curriculum_active(conn, curriculum_code):
                raise GraphQLError(f"kurikulum '{curriculum_code}' tidak ditemukan/nonaktif", extensions={"code": "BAD_REQUEST"})
            clash = await academics_repo.fetch_overlapping_ay_name(conn, str(row["school_id"]), start, end, exclude_id=str(academic_year_id))
            if clash:
                raise GraphQLError(f"periode baru tumpang-tindih dengan '{clash}'", extensions={"code": "CONFLICT"})
            impact = await academics_repo.fetch_period_impact(conn, str(academic_year_id))
            from datetime import date as _date

            today = _date.today()
            in_period = bool(row.get("start_date") and row.get("end_date") and row["start_date"] <= today <= row["end_date"])
            disruptive = bool(row["is_active"] or impact["enrollments"] or impact["classes"] or in_period)
            if disruptive and not force:
                raise GraphQLError(
                    f"ganti periode berisiko: tahun '{row['name']}' "
                    f"{'aktif, ' if row['is_active'] else ''}berisi {impact['enrollments']} enrollment & {impact['classes']} kelas"
                    f"{', dan hari ini di dalam periodenya' if in_period else ''} — centang konfirmasi paksa bila memang disengaja",
                    extensions={"code": "PRECONDITION_FAILED"})
            await academics_repo.update_academic_year_period(conn, str(academic_year_id), start, end, curriculum_code)
            for sname, ss, se in semester_bounds(start, end):
                await academics_repo.update_semester_bounds(conn, str(academic_year_id), sname, ss, se)
            if force and disruptive:
                recipients = await academics_repo.fetch_period_recipient_user_ids(conn, [str(academic_year_id)])
                await academics_repo.insert_period_notifications(
                    conn, recipients, str(access.organization_id), str(row["school_id"]),
                    "Periode pembelajaran berubah",
                    f"Periode tahun ajaran {row['name']} diubah menjadi {start.isoformat()} – {end.isoformat()} "
                    "oleh sekolah. Jadwal dan semester terkait ikut menyesuaikan.")
            await conn.commit()
            result = AcademicYearType(id=gid(row["id"]), name=row["name"], is_active=bool(row["is_active"]),
                                      start_date=start.isoformat(), end_date=end.isoformat(),
                                      curriculum_code=curriculum_code or row.get("curriculum_code"))
        from app.domains.tenant.services import audit as tenant_audit

        tenant_audit.audit(action="academic_year.period.update", actor_user_id=access.user_id,
                           organization_id=access.organization_id, entity_type="academic_years",
                           entity_id=uuid.UUID(str(academic_year_id)),
                           after={"start": start.isoformat(), "end": end.isoformat(), "force": force, "impact": impact})
        return result


    @strawberry.mutation
    async def set_active_academic_year(
        self, info: "strawberry.Info", academic_year_id: strawberry.ID, force: bool = False,
    ) -> bool:
        """Aktifkan 1 tahun ajaran per sekolah (yang lain otomatis nonaktif).

        Abnormal: mengaktifkan tahun lain saat tahun aktif masih berisi enrollment
        (265 siswa bisa tiba-tiba kehilangan konteks) → ditolak kecuali `force=true`.
        """
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().set_active_academic_year(
                    token=ctx._token() or "", academic_year_id=str(academic_year_id),
                    force=force, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            school_id = await academics_repo.fetch_academic_year_school_id(conn, str(academic_year_id))
            if school_id is None:
                raise GraphQLError("tahun ajaran tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if uuid.UUID(str(school_id)) not in access.accessible_schools:
                raise GraphQLError("di luar scope", extensions={"code": "PERMISSION_DENIED"})
            current = await academics_repo.fetch_active_ay_for_school(conn, str(school_id))
            if current and str(current["id"]) != str(academic_year_id) and not force:
                impact = await academics_repo.fetch_period_impact(conn, str(current["id"]))
                if impact["enrollments"]:
                    raise GraphQLError(
                        f"tahun aktif '{current['name']}' masih berisi {impact['enrollments']} enrollment aktif — "
                        "aktifkan tahun baru hanya bila transisi memang disengaja (centang konfirmasi paksa)",
                        extensions={"code": "PRECONDITION_FAILED"})
            await academics_repo.deactivate_academic_years_for_school(conn, str(school_id))
            await academics_repo.activate_academic_year(conn, str(academic_year_id))
            if force and current and str(current["id"]) != str(academic_year_id):
                recipients = await academics_repo.fetch_period_recipient_user_ids(
                    conn, [str(current["id"]), str(academic_year_id)])
                target = await academics_repo.fetch_academic_year_row(conn, str(academic_year_id))
                await academics_repo.insert_period_notifications(
                    conn, recipients, str(access.organization_id), str(school_id),
                    "Tahun ajaran aktif berubah",
                    f"Sekolah mengaktifkan tahun ajaran {target['name'] if target else ''} "
                    f"(sebelumnya {current['name']}). Pastikan kelas dan jadwal Anda sudah sesuai tahun ini.")
            await conn.commit()
        return True


    @strawberry.mutation
    async def create_semester(
        self, info: "strawberry.Info", academic_year_id: strawberry.ID, name: str,
        is_active: bool = False,
    ) -> SemesterType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_semester(
                    token=ctx._token() or "", academic_year_id=str(academic_year_id),
                    name=name.strip(), is_active=is_active,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return SemesterType(
                id=gid(created_gw["id"]),
                academic_year_id=gid(created_gw["academic_year_id"]),
                name=str(created_gw.get("name") or name.strip()),
                is_active=bool(created_gw.get("is_active", is_active)),
                start_date=_d(created_gw.get("start_date")),
                end_date=_d(created_gw.get("end_date")),
            )
        engine = ctx.db
        sem_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            ay_school_id = await academics_repo.fetch_academic_year_school_id(conn, str(academic_year_id))
            if ay_school_id is None:
                raise GraphQLError("tahun ajaran tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if uuid.UUID(str(ay_school_id)) not in access.accessible_schools:
                raise GraphQLError("di luar scope", extensions={"code": "PERMISSION_DENIED"})
            dup = await academics_repo.fetch_semester_duplicate(
                conn, str(academic_year_id), name.strip().lower())
            if dup:
                raise GraphQLError(
                    f"semester '{name}' sudah ada di tahun ajaran ini", extensions={"code": "CONFLICT"}
                )
            if is_active:
                await academics_repo.deactivate_semesters_for_year(conn, str(academic_year_id))
            await academics_repo.insert_semester(
                conn, sem_id, str(academic_year_id), name.strip(), is_active)
            await conn.commit()
        return SemesterType(id=gid(sem_id), academic_year_id=gid(academic_year_id), name=name.strip(), is_active=is_active)


    @strawberry.mutation
    async def update_class(
        self, info: "strawberry.Info", class_id: strawberry.ID,
        name: str | None = None, capacity: int | None = None,
        homeroom_teacher_id: strawberry.ID | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().update_class(
                    token=ctx._token() or "", class_id=str(class_id),
                    name=name, capacity=capacity,
                    homeroom_teacher_id=str(homeroom_teacher_id) if homeroom_teacher_id is not None else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        sets: list[str] = []
        params: dict[str, Any] = {"c": str(class_id)}
        if name is not None:
            if not name.strip():
                raise GraphQLError("nama kelas kosong", extensions={"code": "BAD_REQUEST"})
            sets.append("name = :n")
            params["n"] = name.strip()
        if capacity is not None:
            if capacity < 1 or capacity > 200:
                raise GraphQLError("kapasitas 1–200", extensions={"code": "BAD_REQUEST"})
            sets.append("capacity = :cap")
            params["cap"] = capacity
        if homeroom_teacher_id is not None:
            sets.append("homeroom_teacher_id = :ht")
            params["ht"] = str(homeroom_teacher_id) if str(homeroom_teacher_id) else None
        if not sets:
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls_school_id = await academics_repo.fetch_class_school_id(conn, str(class_id))
            if cls_school_id is None or uuid.UUID(str(cls_school_id)) not in access.accessible_schools:
                raise GraphQLError("kelas tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            if "name = :n" in sets:
                dup = await academics_repo.fetch_duplicate_class_name_scalar(
                    conn, str(cls_school_id), str(class_id), params["n"].lower())
                if dup:
                    raise GraphQLError("nama kelas sudah dipakai di tahun ajaran ini", extensions={"code": "CONFLICT"})
            await academics_repo.update_class(conn, sets, params)
            await conn.commit()
        return True


    @strawberry.mutation
    async def delete_class(self, info: "strawberry.Info", class_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().delete_class(
                    token=ctx._token() or "", class_id=str(class_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls_school_id = await academics_repo.fetch_class_school_id(conn, str(class_id))
            if cls_school_id is None or uuid.UUID(str(cls_school_id)) not in access.accessible_schools:
                raise GraphQLError("kelas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            n = await academics_repo.fetch_active_enrollment_count(conn, str(class_id))
            if int(n) > 0:
                raise GraphQLError(
                    f"kelas masih berisi {n} siswa aktif — pindahkan dulu", extensions={"code": "PRECONDITION_FAILED"})
            await academics_repo.delete_class_subjects(conn, str(class_id))
            await academics_repo.delete_class_row(conn, str(class_id))
            await conn.commit()
        return True


    @strawberry.mutation
    async def update_subject(
        self, info: "strawberry.Info", subject_id: strawberry.ID,
        name: str | None = None, is_active: bool | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SUBJECT_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().update_subject(
                    token=ctx._token() or "", subject_id=str(subject_id),
                    name=name, is_active=is_active,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        sets: list[str] = []
        params: dict[str, Any] = {"s": str(subject_id), "o": str(access.organization_id)}
        if name is not None:
            if not name.strip():
                raise GraphQLError("nama mapel kosong", extensions={"code": "BAD_REQUEST"})
            sets.append("name = :n")
            params["n"] = name.strip()
        if is_active is not None:
            sets.append("is_active = :a")
            params["a"] = is_active
        if not sets:
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rowcount = await academics_repo.update_subject(conn, sets, params)
            await conn.commit()
            if (rowcount or 0) == 0:
                raise GraphQLError("mapel tidak ditemukan", extensions={"code": "NOT_FOUND"})
        return True


    @strawberry.mutation
    async def move_enrollment(
        self, info: "strawberry.Info", student_id: strawberry.ID, to_class_id: strawberry.ID,
    ) -> bool:
        """US-13: pindah kelas dalam TA yang sama (warning bila target beda TA ditolak)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ENROLLMENT_MANAGE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls = await academics_repo.fetch_target_class_for_move(conn, str(to_class_id))
            if cls is None or uuid.UUID(str(cls["school_id"])) not in access.accessible_schools:
                raise GraphQLError("kelas tujuan tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            cur = await academics_repo.fetch_current_enrollment_for_move(conn, str(student_id))
            if cur is not None and str(cur["academic_year_id"]) != str(cls["academic_year_id"]):
                raise GraphQLError(
                    "pindah antar tahun ajaran tidak lewat sini — pakai kenaikan kelas",
                    extensions={"code": "PRECONDITION_FAILED"},
                )
            await academics_repo.update_enrollment_class_and_school(
                conn, str(to_class_id), str(cls["school_id"]), str(student_id))
            await academics_repo.update_student_current_school_for_move(
                conn, str(cls["school_id"]), str(student_id))
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="enrollment.move", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="enrollments",
                     entity_id=uuid.UUID(str(student_id)),
                     after={"to_class": str(to_class_id)})
        return True


    @strawberry.mutation
    async def copy_class_structure(
        self, info: "strawberry.Info", school_id: strawberry.ID,
        from_academic_year_id: strawberry.ID, to_academic_year_id: strawberry.ID,
    ) -> int:
        """US-14: salin struktur kelas + mapel dari tahun lalu (idempoten)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if uuid.UUID(str(school_id)) not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().copy_class_structure(
                    token=ctx._token() or "", school_id=str(school_id),
                    from_academic_year_id=str(from_academic_year_id),
                    to_academic_year_id=str(to_academic_year_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        n = 0
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            classes = await academics_repo.fetch_classes_for_copy(
                conn, str(school_id), str(from_academic_year_id))
            for c in classes:
                exists = await academics_repo.fetch_existing_class_id_for_copy(
                    conn, str(school_id), str(to_academic_year_id), str(c["name"]).lower())
                if exists:
                    new_cid = exists
                else:
                    new_cid = uuid.uuid4()
                    await academics_repo.insert_copied_class(
                        conn, new_cid, str(school_id), str(to_academic_year_id),
                        c["name"], c["grade_level_id"], c["major_id"], c["homeroom_teacher_id"], c["capacity"])
                    n += 1
                subs = await academics_repo.fetch_class_subjects_for_copy(conn, str(c["id"]))
                for cs in subs:
                    await academics_repo.insert_copied_class_subject(
                        conn, uuid.uuid4(), str(school_id), str(new_cid),
                        str(cs["subject_id"]), str(cs["teacher_id"]) if cs["teacher_id"] else None, cs["weekly_hours"], cs["passing_grade"])
            await conn.commit()
        return n


    @strawberry.mutation
    async def update_class_subject(
        self, info: "strawberry.Info", class_id: strawberry.ID, subject_id: strawberry.ID,
        teacher_id: strawberry.ID | None = None, weekly_hours: int | None = None,
        passing_grade: float | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SUBJECT_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().update_class_subject(
                    token=ctx._token() or "", class_id=str(class_id),
                    subject_id=str(subject_id),
                    teacher_id=str(teacher_id) if teacher_id is not None else None,
                    weekly_hours=weekly_hours, passing_grade=passing_grade,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        sets: list[str] = []
        params: dict[str, Any] = {"c": str(class_id), "su": str(subject_id)}
        if teacher_id is not None:
            sets.append("teacher_id = :t")
            params["t"] = str(teacher_id) if str(teacher_id) else None
        if weekly_hours is not None:
            if weekly_hours < 1 or weekly_hours > 40:
                raise GraphQLError("JP 1–40", extensions={"code": "BAD_REQUEST"})
            sets.append("weekly_hours = :wh")
            params["wh"] = weekly_hours
        if passing_grade is not None:
            if passing_grade < 0 or passing_grade > 100:
                raise GraphQLError("KKM 0–100", extensions={"code": "BAD_REQUEST"})
            sets.append("passing_grade = :pg")
            params["pg"] = passing_grade
        if not sets:
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rowcount = await academics_repo.update_class_subject(conn, sets, params)
            await conn.commit()
            if (rowcount or 0) == 0:
                raise GraphQLError("pasangan kelas-mapel tidak ditemukan", extensions={"code": "NOT_FOUND"})
        return True


    @strawberry.mutation
    async def create_timetable_slot(
        self, info: "strawberry.Info", class_id: strawberry.ID,
        day_of_week: int, start_time: str, end_time: str,
        subject_id: strawberry.ID | None = None, teacher_id: strawberry.ID | None = None,
        room: str | None = None, semester_id: strawberry.ID | None = None,
    ) -> TimetableSlotType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if day_of_week < 0 or day_of_week > 6:
            raise GraphQLError("hari tidak valid", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("academic") and ctx._token():
            try:
                slot_gw = await AcademicServiceGateway().create_timetable_slot(
                    token=ctx._token() or "", class_id=str(class_id),
                    day_of_week=day_of_week, start_time=start_time, end_time=end_time,
                    subject_id=str(subject_id) if subject_id else None,
                    teacher_id=str(teacher_id) if teacher_id else None,
                    room=room,
                    semester_id=str(semester_id) if semester_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return TimetableSlotType(
                id=gid(slot_gw["id"]), class_id=gid(slot_gw["class_id"]),
                subject_id=gid_opt(slot_gw.get("subject_id")) if slot_gw.get("subject_id") else None,
                teacher_id=gid_opt(slot_gw.get("teacher_id")) if slot_gw.get("teacher_id") else None,
                day_of_week=int(slot_gw.get("day_of_week") or day_of_week),
                start_time=str(slot_gw.get("start_time") or start_time),
                end_time=str(slot_gw.get("end_time") or end_time),
                room=slot_gw.get("room") or room,
                semester_id=gid_opt(slot_gw.get("semester_id")) if slot_gw.get("semester_id") else None,
            )
        engine = ctx.db
        slot_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            class_row = await academics_repo.fetch_target_class_for_move(conn, str(class_id))
            if class_row is None:
                raise GraphQLError("kelas tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            if semester_id:
                sem_row = await academics_repo.fetch_semester_year_and_school(conn, str(semester_id))
                if sem_row is None or str(sem_row["academic_year_id"]) != str(class_row["academic_year_id"]):
                    raise GraphQLError(
                        "semester tidak sesuai dengan tahun ajaran kelas",
                        extensions={"code": "BAD_REQUEST"},
                    )
            # US-25: bentrok dicek untuk kelas, guru, DAN ruang (09 §9.11, 17 §7.6)
            conflict = await academics_repo.fetch_timetable_conflict(
                conn, day_of_week, str(class_id), str(teacher_id) if teacher_id else None,
                start_time, end_time, room)
            if conflict:
                label = {"kelas": "kelas", "guru": "guru", "ruang": "ruang"}.get(str(conflict), "jadwal")
                raise GraphQLError(
                    f"jadwal bentrok ({label}) — waktu bertabrakan di hari yang sama",
                    extensions={"code": "CONFLICT"},
                )
            # US-25 AC4: guru >24 JP/minggu = warning, bukan hard block
            jp_warn = False
            if teacher_id:
                try:
                    cnt = await academics_repo.fetch_teacher_timetable_count(conn, str(teacher_id))
                    jp_warn = int(cnt) >= 24
                except Exception:
                    jp_warn = False
            await academics_repo.insert_timetable_slot(
                conn, slot_id, str(class_id), str(subject_id) if subject_id else None,
                str(teacher_id) if teacher_id else None, day_of_week, start_time, end_time, room,
                semester_id=str(semester_id) if semester_id else None)
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(action="timetable.create", actor_user_id=access.user_id,
                          organization_id=access.organization_id, entity_type="timetable_slots",
                          entity_id=slot_id, after={"class_id": str(class_id), "day": day_of_week,
                                                   "jp_warning": jp_warn,
                                                   "semester_id": str(semester_id) if semester_id else None})
        return TimetableSlotType(id=gid(slot_id), class_id=gid(class_id),
                                subject_id=gid_opt(subject_id),
                                teacher_id=gid_opt(teacher_id),
                                day_of_week=day_of_week, start_time=start_time,
                                end_time=end_time, room=room,
                                semester_id=gid_opt(semester_id))


    @strawberry.mutation
    async def delete_timetable_slot(self, info: "strawberry.Info", slot_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().delete_timetable_slot(
                    token=ctx._token() or "", slot_id=str(slot_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.delete_timetable_slot(conn, str(slot_id))
            await conn.commit()
        return True
