from __future__ import annotations

import uuid
from datetime import date, datetime, timezone
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.scope import Access, pinned_session
from app.features.operations.api.types import (  # noqa: F401
    ExtracurricularGql,
    PpdbApplicationGql,
    StaffAttendanceGql,
    StaffTaskGql,
    TeacherDirectoryGql,
    TeacherLeaveGql,
)
from app.features.operations.infrastructure import repository as ops_repo
from app.gateway.adapters import PlatformServiceGateway
from app.gateway.config import domain_enabled
from app.services.push import schedule_push
from app.shared.errors import AppError
from app.shared.graphql_ids import gid


def _gw_headers(info: "strawberry.Info") -> dict[str, str]:
    return dict(info.context.request.headers)


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _task_from_gw(r: dict[str, Any]) -> StaffTaskGql:
    return StaffTaskGql(
        id=strawberry.ID(str(r.get("id") or "")),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        task_type=str(r.get("task_type") or "general"),
        assignee_user_id=strawberry.ID(str(r.get("assignee_user_id") or "")),
        assignee_name=None,
        assigned_by=strawberry.ID(str(r.get("assigned_by") or "")) if r.get("assigned_by") else None,
        assigned_by_name=None,
        school_id=None,
        due_date=r.get("due_date") or None,
        status=str(r.get("status") or ""),
        created_at=str(r.get("created_at") or ""),
        completed_at=r.get("completed_at") or None,
    )


def _can_manage_tasks(access: Access) -> bool:
    return bool(set(access.roles) & {"owner", "admin", "principal"})


def _task_gql(r: Any) -> StaffTaskGql:
    return StaffTaskGql(
        id=strawberry.ID(str(r[0])), title=r[1], description=r[2], task_type=r[3],
        assignee_user_id=strawberry.ID(str(r[4])), assignee_name=r[5],
        assigned_by=strawberry.ID(str(r[6])) if r[6] else None, assigned_by_name=r[7],
        school_id=strawberry.ID(str(r[8])) if r[8] else None,
        due_date=r[9].isoformat() if r[9] else None, status=r[10],
        created_at=r[11].isoformat() if r[11] else "", completed_at=r[12].isoformat() if r[12] else None,
    )


@strawberry.type
class OperationsQuery:
    @strawberry.field
    async def ppdb_applications(
        self, info: strawberry.Info, status: str | None = None
    ) -> list[PpdbApplicationGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().ppdb_applications(
                    token=ctx._token() or "", status=status, request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                PpdbApplicationGql(
                    id=strawberry.ID(str(r.get("id") or "")),
                    registration_no=str(r.get("registration_no") or ""),
                    full_name=str(r.get("full_name") or ""),
                    nisn=r.get("nisn") or None,
                    parent_name=str(r.get("parent_name") or ""),
                    parent_phone=str(r.get("parent_phone") or ""),
                    previous_school=r.get("previous_school") or None,
                    target_grade=r.get("target_grade") or None,
                    status=str(r.get("status") or ""),
                    created_at=str(r.get("created_at") or ""),
                    converted_student_id=gid(r.get("converted_student_id")) if r.get("converted_student_id") else None,
                )
                for r in rows_gw
            ]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_ppdb_applications(conn, status)
        return [
            PpdbApplicationGql(
                id=strawberry.ID(str(r[0])),
                registration_no=r[1],
                full_name=r[2],
                nisn=r[3],
                parent_name=r[4],
                parent_phone=r[5],
                previous_school=r[6],
                target_grade=r[7],
                status=r[8],
                created_at=r[9].isoformat(),
            )
            for r in rows
        ]
    @strawberry.field
    async def staff_attendances(
        self, info: strawberry.Info, attendance_date: str | None = None
    ) -> list[StaffAttendanceGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().staff_attendances(
                    token=ctx._token() or "", attendance_date=attendance_date,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                StaffAttendanceGql(
                    id=strawberry.ID(str(r.get("id") or "")),
                    user_id=strawberry.ID(str(r.get("user_id") or "")),
                    attendance_date=str(r.get("attendance_date") or ""),
                    check_in_at=r.get("check_in_at") or None,
                    check_out_at=r.get("check_out_at") or None,
                    status=str(r.get("status") or ""),
                    notes=r.get("notes"),
                )
                for r in rows_gw
            ]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_staff_attendances(conn, attendance_date)
        return [
            StaffAttendanceGql(
                id=strawberry.ID(str(r[0])),
                user_id=strawberry.ID(str(r[1])),
                attendance_date=r[2].isoformat(),
                check_in_at=r[3].isoformat() if r[3] else None,
                check_out_at=r[4].isoformat() if r[4] else None,
                status=r[5],
                notes=r[6],
            )
            for r in rows
        ]
    @strawberry.field
    async def teacher_directory(self, info: strawberry.Info) -> list[TeacherDirectoryGql]:
        """Direktori guru ringkas (nama saja) untuk memilih guru pengganti."""
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().teachers(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                TeacherDirectoryGql(
                    id=gid(r.get("id")),
                    user_id=gid(r.get("user_id")),
                    full_name=str(r.get("full_name") or ""),
                )
                for r in rows_gw
            ]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_teacher_directory(conn)
        return [TeacherDirectoryGql(id=gid(r[0]), user_id=gid(r[1]), full_name=r[2]) for r in rows]
    @strawberry.field
    async def teacher_leaves(self, info: strawberry.Info) -> list[TeacherLeaveGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().teacher_leaves(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                TeacherLeaveGql(
                    id=strawberry.ID(str(r.get("id") or "")),
                    user_id=strawberry.ID(str(r.get("user_id") or "")),
                    teacher_name=None,
                    start_date=str(r.get("start_date") or ""),
                    end_date=str(r.get("end_date") or ""),
                    leave_type=str(r.get("leave_type") or ""),
                    reason=r.get("reason") or None,
                    substitute_teacher_id=gid(r.get("substitute_teacher_id")) if r.get("substitute_teacher_id") else None,
                    substitute_name=None,
                    status=str(r.get("status") or ""),
                    created_at=str(r.get("created_at") or ""),
                )
                for r in rows_gw
            ]
        own_only = "teacher" in set(access.roles) and not (access.has_org_role or set(access.roles) & {"principal", "admin", "owner"})
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_teacher_leaves(conn, own_only=own_only, user_id=access.user_id)
        return [
            TeacherLeaveGql(
                id=strawberry.ID(str(r[0])), user_id=strawberry.ID(str(r[1])), teacher_name=r[2],
                start_date=str(r[3]), end_date=str(r[4]), leave_type=r[5], reason=r[6],
                substitute_teacher_id=strawberry.ID(str(r[7])) if r[7] else None,
                substitute_name=r[8], status=r[9], created_at=r[10].isoformat() if r[10] else "",
            )
            for r in rows
        ]
    @strawberry.field
    async def extracurriculars(self, info: strawberry.Info) -> list[ExtracurricularGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().extracurriculars(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                ExtracurricularGql(
                    id=strawberry.ID(str(r.get("id") or "")),
                    school_id=None,
                    name=str(r.get("name") or ""),
                    coach_user_id=gid(r.get("coach_user_id")) if r.get("coach_user_id") else None,
                    schedule=r.get("schedule") or None,
                    description=r.get("description") or None,
                    created_at=str(r.get("created_at") or ""),
                )
                for r in rows_gw
            ]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_extracurriculars(conn)
        return [
            ExtracurricularGql(
                id=strawberry.ID(str(r[0])),
                school_id=strawberry.ID(str(r[1])) if r[1] else None,
                name=r[2],
                coach_user_id=strawberry.ID(str(r[3])) if r[3] else None,
                schedule=r[4], description=r[5],
                created_at=r[6].isoformat() if r[6] else "",
            )
            for r in rows
        ]
    @strawberry.field
    async def staff_tasks(self, info: strawberry.Info) -> list[StaffTaskGql]:
        """Tugas Saya: manajer (owner/admin/principal) melihat semua tugas sekolah;
        guru melihat tugas yang di-assign kepadanya."""
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().staff_tasks(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_task_from_gw(r) for r in rows_gw]
        manager = _can_manage_tasks(access)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_staff_tasks(conn, manager=manager, user_id=access.user_id)
        return [_task_gql(r) for r in rows]
    @strawberry.field
    async def my_tasks(self, info: strawberry.Info) -> list[StaffTaskGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().my_tasks(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_task_from_gw(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await ops_repo.fetch_my_staff_tasks(conn, access.user_id)
        return [_task_gql(r) for r in rows]


@strawberry.type
class OperationsMutation:
    @strawberry.mutation
    async def submit_ppdb_application(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        full_name: str,
        parent_name: str,
        parent_phone: str,
        nisn: str | None = None,
        previous_school: str | None = None,
        target_grade: str | None = None,
    ) -> PpdbApplicationGql:
        ctx = info.context
        access = await ctx.authenticate()
        pid = uuid.uuid4()
        reg_no = f"PPDB-{datetime.now(timezone.utc).strftime('%Y%m%d')}-{str(pid)[:6].upper()}"
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await ops_repo.insert_ppdb_application(
                conn, application_id=pid, school_id=school_id, registration_no=reg_no,
                full_name=full_name, nisn=nisn, parent_name=parent_name,
                parent_phone=parent_phone, previous_school=previous_school,
                target_grade=target_grade,
            )
            await conn.commit()
        return PpdbApplicationGql(
            id=strawberry.ID(str(pid)),
            registration_no=reg_no,
            full_name=full_name,
            nisn=nisn,
            parent_name=parent_name,
            parent_phone=parent_phone,
            previous_school=previous_school,
            target_grade=target_grade,
            status="submitted",
            created_at=now.isoformat(),
        )
    @strawberry.mutation
    async def convert_ppdb_application(
        self, info: strawberry.Info, application_id: strawberry.ID, class_id: strawberry.ID | None = None,
    ) -> PpdbApplicationGql:
        """Konversi pendaftar PPDB menjadi siswa (+wali tertaut, enrollment opsional)."""
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            app_row = await ops_repo.fetch_ppdb_application_one(conn, str(application_id))
            if app_row is None or uuid.UUID(str(app_row["school_id"])) not in access.accessible_schools:
                raise GraphQLError("pendaftaran tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if app_row["status"] == "converted" and app_row["converted_student_id"]:
                raise GraphQLError("pendaftaran sudah dikonversi", extensions={"code": "CONFLICT"})
            nis = (app_row["nisn"] or "").strip() or f"PPDB-{app_row['registration_no']}"[:30]
            if await ops_repo.student_exists_by_nis(conn, str(access.organization_id), nis):
                raise GraphQLError(f"NIS {nis} sudah terdaftar", extensions={"code": "CONFLICT"})
            student_id = uuid.uuid4()
            guardian_id = uuid.uuid4()
            await ops_repo.insert_student_from_ppdb(
                conn, student_id=student_id, organization_id=str(access.organization_id),
                school_id=str(app_row["school_id"]), nis=nis, nisn=app_row["nisn"],
                full_name=app_row["full_name"], gender=app_row["gender"], birth_date=app_row["birth_date"],
            )
            await ops_repo.insert_guardian_and_link(
                conn, guardian_id=guardian_id, organization_id=str(access.organization_id),
                student_id=student_id, full_name=app_row["parent_name"],
                phone=app_row["parent_phone"], email=app_row["parent_email"],
            )
            if class_id:
                academic_year_id = await ops_repo.fetch_class_academic_year(
                    conn, str(class_id), str(app_row["school_id"])
                )
                if academic_year_id is not None:
                    await ops_repo.insert_enrollment_minimal(
                        conn, school_id=str(app_row["school_id"]), student_id=str(student_id),
                        class_id=str(class_id), academic_year_id=str(academic_year_id[0]),
                    )
            await ops_repo.mark_ppdb_converted(conn, str(application_id), student_id)
            await conn.commit()
        return PpdbApplicationGql(
            id=strawberry.ID(str(application_id)),
            registration_no=app_row["registration_no"],
            full_name=app_row["full_name"],
            nisn=app_row["nisn"],
            parent_name=app_row["parent_name"],
            parent_phone=app_row["parent_phone"],
            previous_school=app_row["previous_school"],
            target_grade=app_row["target_grade"],
            status="converted",
            created_at=app_row["created_at"].isoformat() if app_row["created_at"] else "",
            converted_student_id=strawberry.ID(str(student_id)),
        )

    @strawberry.mutation
    async def update_ppdb_status(
        self, info: strawberry.Info, application_id: strawberry.ID, status: str
    ) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_UPDATE)
        if domain_enabled("platform") and ctx._token():
            try:
                await PlatformServiceGateway().update_ppdb_status(
                    token=ctx._token() or "", application_id=str(application_id),
                    status=status, request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return True
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await ops_repo.update_ppdb_status(conn, application_id, status)
            await conn.commit()
        return True
    @strawberry.mutation
    async def record_staff_attendance(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        attendance_date: str,
        status: str = "present",
        is_checkout: bool = False,
        notes: str | None = None,
    ) -> StaffAttendanceGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().record_staff_attendance(
                    token=ctx._token() or "", user_id=str(access.user_id),
                    attendance_date=attendance_date, status=status,
                    is_checkout=is_checkout, notes=notes, request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return StaffAttendanceGql(
                id=strawberry.ID(str(row_gw.get("id") or "")),
                user_id=strawberry.ID(str(row_gw.get("user_id") or access.user_id)),
                attendance_date=str(row_gw.get("attendance_date") or attendance_date),
                check_in_at=row_gw.get("check_in_at") or None,
                check_out_at=row_gw.get("check_out_at") or None,
                status=str(row_gw.get("status") or status),
                notes=row_gw.get("notes"),
            )
        now = datetime.now(timezone.utc)
        d = date.fromisoformat(attendance_date)
        sid = uuid.uuid4()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            if is_checkout:
                row = await ops_repo.checkout_staff_attendance(
                    conn, school_id=school_id, user_id=access.user_id, attendance_date=d, now=now, notes=notes,
                )
            else:
                row = await ops_repo.upsert_staff_attendance(
                    conn, attendance_id=sid, school_id=school_id, user_id=access.user_id,
                    attendance_date=d, now=now, status=status, notes=notes,
                )
            await conn.commit()
        return StaffAttendanceGql(
            id=strawberry.ID(str(row[0])),
            user_id=strawberry.ID(str(row[1])),
            attendance_date=row[2].isoformat(),
            check_in_at=row[3].isoformat() if row[3] else None,
            check_out_at=row[4].isoformat() if row[4] else None,
            status=row[5],
            notes=row[6],
        )
    @strawberry.mutation
    async def create_teacher_leave(
        self, info: strawberry.Info, school_id: strawberry.ID, start_date: str, end_date: str,
        leave_type: str = "izin", reason: str | None = None, substitute_teacher_id: strawberry.ID | None = None,
    ) -> TeacherLeaveGql:
        ctx = info.context
        access = await ctx.authenticate()
        try:
            d1 = date.fromisoformat(start_date)
            d2 = date.fromisoformat(end_date)
        except ValueError as exc:
            raise GraphQLError("Format tanggal harus YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from exc
        if d2 < d1:
            raise GraphQLError("Tanggal selesai tidak boleh sebelum mulai", extensions={"code": "BAD_REQUEST"})
        lt = leave_type.strip().lower()
        if lt not in ("izin", "sakit", "cuti", "dinas"):
            raise GraphQLError("Jenis izin harus izin|sakit|cuti|dinas", extensions={"code": "BAD_REQUEST"})
        if uuid.UUID(str(school_id)) not in access.accessible_schools:
            raise GraphQLError("school out of scope", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().create_teacher_leave(
                    token=ctx._token() or "", user_id=str(access.user_id),
                    start_date=start_date, end_date=end_date, leave_type=lt,
                    reason=reason, substitute_teacher_id=str(substitute_teacher_id) if substitute_teacher_id else None,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return TeacherLeaveGql(
                id=strawberry.ID(str(row_gw.get("id") or "")),
                user_id=strawberry.ID(str(row_gw.get("user_id") or access.user_id)),
                teacher_name=None,
                start_date=str(row_gw.get("start_date") or start_date),
                end_date=str(row_gw.get("end_date") or end_date),
                leave_type=str(row_gw.get("leave_type") or lt),
                reason=row_gw.get("reason") or (reason or "").strip() or None,
                substitute_teacher_id=gid(row_gw.get("substitute_teacher_id")) if row_gw.get("substitute_teacher_id") else substitute_teacher_id,
                substitute_name=None,
                status=str(row_gw.get("status") or "pending"),
                created_at=str(row_gw.get("created_at") or datetime.now(timezone.utc).isoformat()),
            )
        lid = uuid.uuid4()
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await ops_repo.insert_teacher_leave(
                conn, leave_id=lid, school_id=school_id, user_id=access.user_id,
                start_date=d1, end_date=d2, leave_type=lt,
                reason=(reason or "").strip() or None,
                substitute_teacher_id=substitute_teacher_id, now=now,
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="teacher_leave.create", actor_user_id=access.user_id, organization_id=access.organization_id,
                     school_id=uuid.UUID(str(school_id)), entity_type="teacher_leaves", entity_id=lid,
                     after={"type": lt, "start": start_date, "end": end_date})
        return TeacherLeaveGql(
            id=strawberry.ID(str(lid)), user_id=strawberry.ID(str(access.user_id)), teacher_name=None,
            start_date=start_date, end_date=end_date, leave_type=lt, reason=(reason or "").strip() or None,
            substitute_teacher_id=substitute_teacher_id, substitute_name=None, status="requested",
            created_at=now.isoformat(),
        )
    @strawberry.mutation
    async def update_teacher_leave_status(
        self, info: strawberry.Info, id: strawberry.ID, status: str
    ) -> bool:
        """Admin/principal menyetujui/menolak izin guru (requested → approved/rejected)."""
        ctx = info.context
        access = await ctx.authenticate()
        roles = set(access.roles)
        if not (access.has_org_role or roles & {"principal", "admin"}):
            raise GraphQLError("Hanya admin/principal yang dapat memproses izin", extensions={"code": "PERMISSION_DENIED"})
        st = status.strip().lower()
        if st not in ("approved", "rejected"):
            raise GraphQLError("Status harus approved|rejected", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("platform") and ctx._token():
            try:
                await PlatformServiceGateway().update_teacher_leave_status(
                    token=ctx._token() or "", leave_id=str(id), status=st,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return True
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            n = await ops_repo.update_teacher_leave_status(
                conn, str(id), st, [str(s) for s in access.accessible_schools]
            )
            await conn.commit()
        if not n:
            raise GraphQLError("Izin tidak ditemukan / di luar scope", extensions={"code": "NOT_FOUND"})
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="teacher_leave.status", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="teacher_leaves",
                     entity_id=uuid.UUID(str(id)), after={"status": st})
        return True
    @strawberry.mutation
    async def create_extracurricular(
        self, info: strawberry.Info, name: str, school_id: strawberry.ID | None = None,
        schedule: str | None = None, description: str | None = None,
        coach_user_id: strawberry.ID | None = None,
    ) -> ExtracurricularGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if not name.strip():
            raise GraphQLError("Nama ekstrakurikuler wajib diisi", extensions={"code": "BAD_REQUEST"})
        coach = str(coach_user_id) if coach_user_id else str(access.user_id)
        if coach != str(access.user_id) and not _can_manage_tasks(access):
            raise GraphQLError("hanya kepsek/admin yang bisa menunjuk ketua ekstrakurikuler", extensions={"code": "PERMISSION_DENIED"})
        sc = None
        if school_id:
            if uuid.UUID(str(school_id)) not in access.accessible_schools:
                raise GraphQLError("school out of scope", extensions={"code": "PERMISSION_DENIED"})
            sc = str(school_id)
        elif access.accessible_schools:
            sc = str(next(iter(access.accessible_schools)))
        if domain_enabled("platform") and ctx._token():
            try:
                item_gw = await PlatformServiceGateway().create_extracurricular(
                    token=ctx._token() or "", name=name.strip(), coach_user_id=coach,
                    schedule=schedule, description=description, request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return ExtracurricularGql(
                id=strawberry.ID(str(item_gw.get("id") or "")),
                school_id=None,
                name=str(item_gw.get("name") or name.strip()),
                coach_user_id=gid(item_gw.get("coach_user_id")) if item_gw.get("coach_user_id") else strawberry.ID(coach),
                schedule=item_gw.get("schedule") or None,
                description=item_gw.get("description") or None,
                created_at=str(item_gw.get("created_at") or datetime.now(timezone.utc).isoformat()),
            )
        eid = uuid.uuid4()
        now = datetime.now(timezone.utc)
        push_subs: list[dict[str, Any]] = []
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await ops_repo.insert_extracurricular(
                conn, extracurricular_id=eid, school_id=sc, name=name.strip(),
                coach_user_id=coach, schedule=(schedule or "").strip() or None,
                description=(description or "").strip() or None, now=now,
            )
            if coach != str(access.user_id):
                task_title = f"Ketua Ekstrakurikuler: {name.strip()}"
                tid = uuid.uuid4()
                await ops_repo.insert_extracurricular_head_task(
                    conn, task_id=tid, organization_id=access.organization_id, school_id=sc,
                    title=task_title,
                    description=(description or "").strip() or f"Menjadi ketua/pembina {name.strip()}.",
                    assignee_user_id=coach, assigned_by=str(access.user_id), now=now,
                )
                await ops_repo.insert_task_notification(
                    conn, notification_id=uuid.uuid4(), organization_id=access.organization_id,
                    school_id=sc, user_id=coach, title=f"Tugas baru: {task_title}",
                    body=f"Anda ditunjuk sebagai ketua ekstrakurikuler {name.strip()}.",
                )
                push_subs = await ops_repo.fetch_push_subscriptions(conn, coach)
            await conn.commit()
        if coach != str(access.user_id):
            schedule_push(push_subs, f"Tugas baru: Ketua Ekstrakurikuler: {name.strip()}",
                          f"Anda ditunjuk sebagai ketua ekstrakurikuler {name.strip()}.", "/tasks")
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="extracurricular.create", actor_user_id=access.user_id, organization_id=access.organization_id,
                     entity_type="extracurriculars", entity_id=eid, after={"name": name.strip()})
        return ExtracurricularGql(
            id=strawberry.ID(str(eid)), school_id=strawberry.ID(sc) if sc else None, name=name.strip(),
            coach_user_id=strawberry.ID(coach), schedule=(schedule or "").strip() or None,
            description=(description or "").strip() or None, created_at=now.isoformat(),
        )
    @strawberry.mutation
    async def assign_staff_task(
        self, info: strawberry.Info, assignee_user_id: strawberry.ID, task_type: str, title: str,
        description: str | None = None, school_id: strawberry.ID | None = None,
        due_date: str | None = None,
    ) -> StaffTaskGql:
        """Kepsek/admin/owner menugaskan guru: ketua ekstrakurikuler, guru piket, dll."""
        ctx = info.context
        access = await ctx.authenticate()
        if not _can_manage_tasks(access):
            raise GraphQLError("hanya kepsek/admin yang bisa memberi tugas", extensions={"code": "PERMISSION_DENIED"})
        if not title.strip():
            raise GraphQLError("Judul tugas wajib diisi", extensions={"code": "BAD_REQUEST"})
        sc = None
        if school_id:
            if uuid.UUID(str(school_id)) not in access.accessible_schools:
                raise GraphQLError("school out of scope", extensions={"code": "PERMISSION_DENIED"})
            sc = str(school_id)
        elif access.accessible_schools:
            sc = str(next(iter(access.accessible_schools)))
        tid = uuid.uuid4()
        now = datetime.now(timezone.utc)
        due = None
        if due_date:
            try:
                due = date.fromisoformat(due_date)
            except ValueError as exc:
                raise GraphQLError("tanggal tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        tt = (task_type or "general").strip().lower()[:40]
        if domain_enabled("platform") and ctx._token():
            try:
                task_gw = await PlatformServiceGateway().create_staff_task(
                    token=ctx._token() or "", title=title.strip(), task_type=tt,
                    assignee_user_id=str(assignee_user_id), description=description,
                    due_date=due_date, request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _task_from_gw(task_gw)
        push_subs: list[dict[str, Any]] = []
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            target = await ops_repo.fetch_task_user_in_org(conn, assignee_user_id, access.organization_id)
            if target is None:
                raise GraphQLError("guru tidak ditemukan di organisasi ini", extensions={"code": "NOT_FOUND"})
            await ops_repo.insert_staff_task(
                conn, task_id=tid, organization_id=access.organization_id, school_id=sc,
                title=title.strip(), description=(description or "").strip() or None, task_type=tt,
                assignee_user_id=assignee_user_id, assigned_by=access.user_id, due_date=due, now=now,
            )
            await ops_repo.insert_task_notification(
                conn, notification_id=uuid.uuid4(), organization_id=access.organization_id,
                school_id=sc, user_id=str(assignee_user_id), title=f"Tugas baru: {title.strip()}",
                body=(description or "").strip() or f"Anda ditugaskan sebagai {title.strip()}.",
            )
            push_subs = await ops_repo.fetch_push_subscriptions(conn, assignee_user_id)
            row = await ops_repo.fetch_staff_task_by_id(conn, tid)
            await conn.commit()
        schedule_push(push_subs, f"Tugas baru: {title.strip()}",
                      (description or "").strip() or f"Anda ditugaskan sebagai {title.strip()}.", "/tasks")
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="staff_task.assign", actor_user_id=access.user_id, organization_id=access.organization_id,
                     entity_type="staff_tasks", entity_id=tid, after={"assignee": str(assignee_user_id), "type": tt})
        return _task_gql(row)
    @strawberry.mutation
    async def update_staff_task_status(
        self, info: strawberry.Info, task_id: strawberry.ID, status: str,
    ) -> StaffTaskGql:
        ctx = info.context
        access = await ctx.authenticate()
        if status not in {"assigned", "in_progress", "done"}:
            raise GraphQLError("status tidak valid", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("platform") and ctx._token():
            try:
                task_gw = await PlatformServiceGateway().update_staff_task_status(
                    token=ctx._token() or "", task_id=str(task_id), status=status,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _task_from_gw(task_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cur = await ops_repo.fetch_task_for_update(conn, task_id)
            if cur is None:
                raise GraphQLError("tugas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if str(cur[0]) != str(access.user_id) and not _can_manage_tasks(access):
                raise GraphQLError("tidak boleh mengubah tugas ini", extensions={"code": "PERMISSION_DENIED"})
            await ops_repo.update_staff_task_status(conn, task_id, status)
            row = await ops_repo.fetch_staff_task_by_id(conn, task_id)
            await conn.commit()
        return _task_gql(row)
    @strawberry.mutation
    async def delete_staff_task(self, info: strawberry.Info, task_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                return await PlatformServiceGateway().delete_staff_task(
                    token=ctx._token() or "", task_id=str(task_id),
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cur = await ops_repo.fetch_task_for_delete(conn, task_id)
            if cur is None:
                raise GraphQLError("tugas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if str(cur[0] or "") != str(access.user_id) and not _can_manage_tasks(access):
                raise GraphQLError("tidak boleh menghapus tugas ini", extensions={"code": "PERMISSION_DENIED"})
            await ops_repo.delete_staff_task(conn, task_id)
            await conn.commit()
        return True
