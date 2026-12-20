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
    AcademicYearType,
    ClassDetailType,
    ClassType,
    EnrollmentType,
    SemesterType,
    SubjectType,
    TimetableSlotType,
)
from app.features.academics.infrastructure import repository as academics_repo
from app.shared.context import TenantContext
from app.shared.graphql_ids import gid, gid_opt


@strawberry.type
class AcademicsQuery:
    @strawberry.field
    async def classes(
        self, info: "strawberry.Info", academic_year_id: strawberry.ID | None = None,
        school_id: strawberry.ID | None = None,
    ) -> list[ClassType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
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
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_semesters(conn, str(academic_year_id))
        return [SemesterType(id=gid(r["id"]), academic_year_id=gid(r["academic_year_id"]), name=r["name"], is_active=bool(r["is_active"])) for r in rows]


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
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_subjects(conn, str(access.organization_id))
        return [SubjectType(id=gid(r["id"]), code=r["code"], name=r["name"], is_active=bool(r["is_active"])) for r in rows]


    @strawberry.field
    async def academic_years(self, info: "strawberry.Info") -> list[AcademicYearType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_academic_years(conn)
        return [AcademicYearType(id=gid(r["id"]), name=r["name"], is_active=bool(r["is_active"])) for r in rows]


    @strawberry.field
    async def timetable_slots(self, info: "strawberry.Info", class_id: strawberry.ID | None = None) -> list[TimetableSlotType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await academics_repo.fetch_timetable_slots(
                conn, str(class_id) if class_id else None)
        return [TimetableSlotType(id=gid(r["id"]), class_id=gid(r["class_id"]),
                subject_id=gid_opt(r["subject_id"]), teacher_id=gid_opt(r["teacher_id"]),
                day_of_week=r["day_of_week"], start_time=r["start_time"], end_time=r["end_time"], room=r["room"]) for r in rows]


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
        engine = ctx.db
        ay_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            if is_active and school_id:
                await academics_repo.deactivate_academic_years_for_school(conn, str(school_id))
            await academics_repo.insert_academic_year(conn, ay_id, str(school_id), name.strip(), is_active)
            await conn.commit()
        return AcademicYearType(id=gid(ay_id), name=name, is_active=is_active)


    @strawberry.mutation
    async def set_active_academic_year(self, info: "strawberry.Info", academic_year_id: strawberry.ID) -> bool:
        """Aktifkan 1 tahun ajaran per sekolah (yang lain otomatis nonaktif)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            school_id = await academics_repo.fetch_academic_year_school_id(conn, str(academic_year_id))
            if school_id is None:
                raise GraphQLError("tahun ajaran tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if uuid.UUID(str(school_id)) not in access.accessible_schools:
                raise GraphQLError("di luar scope", extensions={"code": "PERMISSION_DENIED"})
            await academics_repo.deactivate_academic_years_for_school(conn, str(school_id))
            await academics_repo.activate_academic_year(conn, str(academic_year_id))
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
        room: str | None = None,
    ) -> TimetableSlotType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        if day_of_week < 0 or day_of_week > 6:
            raise GraphQLError("hari tidak valid", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        slot_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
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
                str(teacher_id) if teacher_id else None, day_of_week, start_time, end_time, room)
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(action="timetable.create", actor_user_id=access.user_id,
                          organization_id=access.organization_id, entity_type="timetable_slots",
                          entity_id=slot_id, after={"class_id": str(class_id), "day": day_of_week,
                                                   "jp_warning": jp_warn})
        return TimetableSlotType(id=gid(slot_id), class_id=gid(class_id),
                                subject_id=gid_opt(subject_id),
                                teacher_id=gid_opt(teacher_id),
                                day_of_week=day_of_week, start_time=start_time,
                                end_time=end_time, room=room)


    @strawberry.mutation
    async def delete_timetable_slot(self, info: "strawberry.Info", slot_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_MANAGE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await academics_repo.delete_timetable_slot(conn, str(slot_id))
            await conn.commit()
        return True
