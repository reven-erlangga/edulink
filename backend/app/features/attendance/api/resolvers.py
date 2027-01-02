from __future__ import annotations

import json
import time
import uuid
from datetime import datetime, timedelta, timezone
from typing import Any

import strawberry
from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncConnection

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.academics import (
    OfflineAttendanceItem,
    reconcile_offline_attendance,
)
from app.domains.tenant.services.scope import pinned_session
from app.features.attendance.api.types import (  # noqa: F401
    AttendanceAttachmentInput,
    AttendanceAttachmentType,
    AttendanceCheckinInfoGql,
    AttendanceCheckinResultGql,
    AttendanceHistoryType,
    AttendanceItemInput,
    AttendanceLiveGql,
    AttendanceLiveStudentGql,
    AttendanceQrTokenGql,
    AttendanceRecordType,
    AttendanceSessionType,
    OfflineAttendanceItemInput,
    StudentAttendanceSessionType,
    SyncAttendanceResultType,
)
from app.features.attendance.infrastructure import repository as att_repo
from app.features.attendance.infrastructure.helpers import (  # noqa: F401
    _att_activate_checkin,
    _att_attachment_obj,
    _att_cfg,
    _att_class_access,
    _att_history_obj,
    _att_session_obj,
    _iso,
    _notify_attendance_push,
)
from app.features.attendance.services.rules import (
    AttendanceRuleError,
    edit_requires_reason,
    lesson_period_bounds,
    parse_arrived_at,
    resolve_arrived_at,
    resolve_edit_reason,
)
from app.gateway.adapters import AcademicServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError
from app.shared.graphql_ids import gid, gid_opt
from app.shared.history import (
    MODEL_ATTENDANCE_ATTACHMENT,
    MODEL_ATTENDANCE_RECORD,
    MODEL_ATTENDANCE_SESSION,
    build_meta,
    diff_changes,
    record_history,
)


async def _fetch_session_obj(
    conn: AsyncConnection, session_id: str | uuid.UUID
) -> AttendanceSessionType | None:
    row = await att_repo.fetch_session_row(conn, session_id)
    return _att_session_obj(row) if row else None


async def _att_attachment_map(
    conn: AsyncConnection, record_ids: list[str]
) -> dict[str, list[AttendanceAttachmentType]]:
    rows = await att_repo.fetch_attachments_for_records(conn, record_ids)
    out: dict[str, list[AttendanceAttachmentType]] = {}
    for row in rows:
        key = str(row["record_id"])
        out.setdefault(key, []).append(_att_attachment_obj(row))
    return out


async def _att_history_map(
    conn: AsyncConnection, record_ids: list[str]
) -> dict[str, list[AttendanceHistoryType]]:
    rows = await att_repo.fetch_histories_for_models(conn, MODEL_ATTENDANCE_RECORD, record_ids)
    out: dict[str, list[AttendanceHistoryType]] = {}
    for row in rows:
        key = str(row["model_id"])
        out.setdefault(key, []).append(_att_history_obj(row))
    return out


async def _student_attendance_objs(
    conn: AsyncConnection, rows: list[dict[str, Any]]
) -> list[StudentAttendanceSessionType]:
    record_ids = [str(r["record_id"]) for r in rows if r.get("record_id")]
    att_map = await _att_attachment_map(conn, record_ids)
    hist_map = await _att_history_map(conn, record_ids)
    out: list[StudentAttendanceSessionType] = []
    for r in rows:
        rid = str(r["record_id"]) if r.get("record_id") else None
        status = r.get("record_status") or (
            "hadir" if r.get("checked_in_at") and r.get("checkin_method") else None
        )
        arrived = r.get("arrived_at") or r.get("checked_in_at")
        out.append(StudentAttendanceSessionType(
            session_id=gid(r["session_id"]),
            record_id=gid(rid) if rid else None,
            session_date=str(r["session_date"]),
            class_id=gid(r["class_id"]),
            class_name=r.get("class_name"),
            subject_id=gid_opt(r.get("subject_id")) if r.get("subject_id") else None,
            subject_name=r.get("subject_name"),
            start_time=r.get("start_time"),
            end_time=r.get("end_time"),
            room=r.get("room"),
            teacher_name=r.get("teacher_name"),
            period_start_at=_iso(r.get("period_start_at")),
            period_end_at=_iso(r.get("period_end_at")),
            status=status,
            note=r.get("note"),
            source=r.get("source") or r.get("checkin_method"),
            arrived_at=_iso(arrived),
            checked_in_at=_iso(r.get("checked_in_at")),
            checkin_method=r.get("checkin_method"),
            attachments=att_map.get(rid or "", []),
            history=hist_map.get(rid or "", []),
        ))
    return out


async def _build_record_objs(
    conn: AsyncConnection,
    rows: Any,
    *,
    with_history: bool = True,
) -> list[AttendanceRecordType]:
    rows_list = list(rows)
    record_ids = [str(r[0]) for r in rows_list]
    att_map = await _att_attachment_map(conn, record_ids)
    hist_map = await _att_history_map(conn, record_ids) if with_history else {}
    result: list[AttendanceRecordType] = []
    for r in rows_list:
        rid = str(r[0])
        result.append(AttendanceRecordType(
            id=gid(r[0]), session_id=gid(r[1]), student_id=gid(r[2]),
            status=r[3], note=r[4], source=str(r[5] or "manual"),
            arrived_at=_iso(r[6]) if len(r) > 6 else None,
            edited_at=_iso(r[7]) if len(r) > 7 else None,
            attachments=att_map.get(rid, []),
            history=hist_map.get(rid, []),
        ))
    return result


def _gw_headers(ctx: TenantContext) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_ts(value: Any) -> str | None:
    if value is None or value == "":
        return None
    return str(value)


def _gw_attachment(row: dict[str, Any]) -> AttendanceAttachmentType:
    from app.core.config import settings as _settings

    key = str(row.get("storage_key") or "")
    base = (_settings().public_base_url or "").rstrip("/")
    url = row.get("url") or (f"{base}/media/object/{key}" if base and key else f"/media/object/{key}")
    return AttendanceAttachmentType(
        id=gid(row["id"]),
        record_id=gid(row["record_id"]),
        storage_key=key,
        url=str(url),
        file_name=row.get("file_name") or None,
        mime_type=row.get("mime_type") or None,
        size_bytes=int(row["size_bytes"]) if row.get("size_bytes") is not None else None,
        created_at=_gw_ts(row.get("created_at")),
    )


def _gw_history(row: dict[str, Any]) -> AttendanceHistoryType:
    return AttendanceHistoryType(
        id=gid(row["id"]),
        model_type=str(row.get("model_type") or ""),
        model_id=gid(row["model_id"]),
        action=str(row.get("action") or ""),
        changes_json=str(row.get("changes_json") or "{}"),
        meta_json=str(row.get("meta_json") or "{}"),
        reason=row.get("reason") or None,
        actor_user_id=gid_opt(row.get("actor_user_id")) if row.get("actor_user_id") else None,
        created_at=_gw_ts(row.get("created_at")),
    )


def _gw_session(row: dict[str, Any]) -> AttendanceSessionType:
    return AttendanceSessionType(
        id=gid(row["id"]),
        class_id=gid(row["class_id"]),
        subject_id=gid_opt(row.get("subject_id")) if row.get("subject_id") else None,
        session_date=str(row.get("session_date") or ""),
        status=str(row.get("status") or "draft"),
        checkin_enabled=bool(row.get("checkin_enabled")),
        checkin_mode=str(row.get("checkin_mode") or "manual"),
        checkin_deadline=_gw_ts(row.get("checkin_deadline")),
        opened_at=_gw_ts(row.get("opened_at")),
        closed_at=_gw_ts(row.get("closed_at")),
        checkin_count=int(row.get("checkin_count") or 0),
        geo_lat=float(row["geo_lat"]) if row.get("geo_lat") is not None else None,
        geo_lng=float(row["geo_lng"]) if row.get("geo_lng") is not None else None,
        geo_radius_m=int(row["geo_radius_m"]) if row.get("geo_radius_m") is not None else None,
        timetable_slot_id=gid_opt(row.get("timetable_slot_id")) if row.get("timetable_slot_id") else None,
        period_start_at=_gw_ts(row.get("period_start_at")),
        period_end_at=_gw_ts(row.get("period_end_at")),
        submitted_at=_gw_ts(row.get("submitted_at")),
        class_name=row.get("class_name") or None,
        subject_name=row.get("subject_name") or None,
        phase=str(row.get("phase") or "unscheduled"),
        edit_requires_reason=bool(row.get("edit_requires_reason")),
    )


def _gw_record(row: dict[str, Any]) -> AttendanceRecordType:
    return AttendanceRecordType(
        id=gid(row["id"]),
        session_id=gid(row["session_id"]),
        student_id=gid(row["student_id"]),
        status=str(row.get("status") or ""),
        note=row.get("note") or None,
        source=str(row.get("source") or "manual"),
        arrived_at=_gw_ts(row.get("arrived_at")),
        edited_at=_gw_ts(row.get("edited_at")),
        attachments=[_gw_attachment(a) for a in row.get("attachments") or []],
        history=[_gw_history(h) for h in row.get("history") or []],
    )


def _gw_student_session(row: dict[str, Any]) -> StudentAttendanceSessionType:
    return StudentAttendanceSessionType(
        session_id=gid(row["session_id"]),
        record_id=gid_opt(row.get("record_id")) if row.get("record_id") else None,
        session_date=str(row.get("session_date") or ""),
        class_id=gid(row["class_id"]),
        class_name=row.get("class_name") or None,
        subject_id=gid_opt(row.get("subject_id")) if row.get("subject_id") else None,
        subject_name=row.get("subject_name") or None,
        start_time=row.get("start_time") or None,
        end_time=row.get("end_time") or None,
        room=row.get("room") or None,
        teacher_name=row.get("teacher_name") or None,
        period_start_at=_gw_ts(row.get("period_start_at")),
        period_end_at=_gw_ts(row.get("period_end_at")),
        status=row.get("status") or None,
        note=row.get("note") or None,
        source=row.get("source") or None,
        arrived_at=_gw_ts(row.get("arrived_at")),
        checked_in_at=_gw_ts(row.get("checked_in_at")),
        checkin_method=row.get("checkin_method") or None,
        attachments=[_gw_attachment(a) for a in row.get("attachments") or []],
        history=[_gw_history(h) for h in row.get("history") or []],
    )


@strawberry.type
class AttendanceQuery:
    @strawberry.field
    async def attendance_sessions(self, info: "strawberry.Info", class_id: strawberry.ID | None = None) -> list[AttendanceSessionType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().attendance_sessions(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_session(r) for r in rows_gw]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await att_repo.fetch_session_rows(conn, str(class_id) if class_id else None)
        return [_att_session_obj(r) for r in rows]
    @strawberry.field
    async def attendance_records(self, info: "strawberry.Info", session_id: strawberry.ID) -> list[AttendanceRecordType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().attendance_records(
                    token=ctx._token() or "", session_id=str(session_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_record(r) for r in rows_gw]
        engine = ctx.db
        roles = set(access.roles)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            allowed: list[str] | None = None
            if "parent" in roles or "student" in roles:
                scope_sql, scope_params = access.students_scope()
                allowed = await att_repo.fetch_scoped_student_ids(conn, scope_sql, scope_params)
            rows = await att_repo.fetch_attendance_records(conn, session_id, allowed)
            objs = await _build_record_objs(conn, rows)
        return objs

    @strawberry.field
    async def attendance_record_history(
        self, info: "strawberry.Info", record_id: strawberry.ID
    ) -> list[AttendanceHistoryType]:
        """Change history for one attendance record (including edit reasons)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().attendance_record_history(
                    token=ctx._token() or "", record_id=str(record_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_history(r) for r in rows_gw]
        engine = ctx.db
        roles = set(access.roles)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rec = await att_repo.fetch_record_full(conn, record_id)
            if rec is None:
                raise GraphQLError("record tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if "parent" in roles or "student" in roles:
                scope_sql, scope_params = access.students_scope()
                ok = await att_repo.fetch_student_in_scope(conn, rec["student_id"], scope_sql, scope_params)
                if ok is None:
                    raise GraphQLError("record tidak ditemukan", extensions={"code": "NOT_FOUND"})
            else:
                await _att_class_access(conn, access, rec["class_id"])
            rows = await att_repo.fetch_histories_for_models(
                conn, MODEL_ATTENDANCE_RECORD, [str(rec["id"])]
            )
        return [_att_history_obj(r) for r in rows]

    @strawberry.field
    async def student_attendance(
        self,
        info: "strawberry.Info",
        student_id: strawberry.ID | None = None,
        from_date: str | None = None,
        to_date: str | None = None,
    ) -> list[StudentAttendanceSessionType]:
        """Per-lesson attendance for a student/parent (arrival time & attachments included)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().student_attendance(
                    token=ctx._token() or "",
                    student_id=str(student_id) if student_id else None,
                    from_date=from_date, to_date=to_date,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_student_session(r) for r in rows_gw]
        roles = set(access.roles)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            target_id = str(student_id) if student_id else None
            if "student" in roles and target_id is None:
                me = await att_repo.fetch_student_by_user_id(conn, access.user_id)
                if me is None:
                    raise GraphQLError("Akun siswa tidak ditemukan", extensions={"code": "NOT_FOUND"})
                target_id = str(me["id"])
            if target_id is None:
                raise GraphQLError("studentId wajib diisi", extensions={"code": "BAD_REQUEST"})
            if "parent" in roles or "student" in roles:
                scope_sql, scope_params = access.students_scope()
                ok = await att_repo.fetch_student_in_scope(conn, target_id, scope_sql, scope_params)
                if ok is None:
                    raise GraphQLError("siswa tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            rows = await att_repo.fetch_student_attendance_list(
                conn, target_id, from_date, to_date
            )
            out = await _student_attendance_objs(conn, rows)
        return out

    @strawberry.field
    async def student_attendance_detail(
        self,
        info: "strawberry.Info",
        session_id: strawberry.ID,
        student_id: strawberry.ID | None = None,
    ) -> StudentAttendanceSessionType:
        """Detail of one attendance session for a student/parent detail page."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                detail_gw = await AcademicServiceGateway().student_attendance_detail(
                    token=ctx._token() or "", session_id=str(session_id),
                    student_id=str(student_id) if student_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            if not detail_gw:
                raise GraphQLError("presensi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            return _gw_student_session(detail_gw)
        roles = set(access.roles)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            candidates: list[str] = []
            if student_id:
                candidates = [str(student_id)]
            elif "student" in roles:
                me = await att_repo.fetch_student_by_user_id(conn, access.user_id)
                if me is None:
                    raise GraphQLError("Akun siswa tidak ditemukan", extensions={"code": "NOT_FOUND"})
                candidates = [str(me["id"])]
            elif "parent" in roles:
                # Parent opens a detail link without ?child=: resolve from linked children.
                candidates = await att_repo.fetch_guardian_student_ids(conn, access.user_id)
            if not candidates:
                raise GraphQLError("studentId wajib diisi", extensions={"code": "BAD_REQUEST"})
            if "parent" in roles or "student" in roles:
                scope_sql, scope_params = access.students_scope()
                scoped: list[str] = []
                for cid in candidates:
                    ok = await att_repo.fetch_student_in_scope(conn, cid, scope_sql, scope_params)
                    if ok is not None:
                        scoped.append(cid)
                candidates = scoped
                if not candidates:
                    raise GraphQLError("siswa tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            for cid in candidates:
                rows = await att_repo.fetch_student_attendance_list(
                    conn, cid, session_id=session_id
                )
                if rows:
                    objs = await _student_attendance_objs(conn, rows)
                    if objs:
                        return objs[0]
            raise GraphQLError("presensi tidak ditemukan", extensions={"code": "NOT_FOUND"})
    @strawberry.field
    async def attendance_session(self, info: "strawberry.Info", session_id: strawberry.ID) -> AttendanceSessionType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                row_gw = await AcademicServiceGateway().attendance_session(
                    token=ctx._token() or "", session_id=str(session_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            if not row_gw:
                raise GraphQLError("session not found", extensions={"code": "NOT_FOUND"})
            return _gw_session(row_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            obj = await _fetch_session_obj(conn, session_id)
            if obj is None:
                raise GraphQLError("session not found", extensions={"code": "NOT_FOUND"})
        return obj
    @strawberry.field
    async def attendance_checkin_info(
        self, info: "strawberry.Info", session_id: strawberry.ID
    ) -> AttendanceCheckinInfoGql:
        """Info sesi check-in untuk siswa terdaftar (deep link push / tombol Saya Hadir)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if "student" not in set(access.roles):
            raise GraphQLError(
                "Hanya siswa yang dapat melihat sesi check-in", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("academic") and ctx._token():
            try:
                info_gw = await AcademicServiceGateway().attendance_checkin_info(
                    token=ctx._token() or "", session_id=str(session_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return AttendanceCheckinInfoGql(
                session_id=gid(info_gw.get("session_id") or session_id),
                class_name=str(info_gw.get("class_name") or ""),
                student_name=str(info_gw.get("student_name") or ""),
                session_date=str(info_gw.get("session_date") or ""),
                checkin_mode=str(info_gw.get("checkin_mode") or "manual"),
                checkin_active=bool(info_gw.get("checkin_active")),
                checkin_deadline=_gw_ts(info_gw.get("checkin_deadline")),
                already_checked_in=bool(info_gw.get("already_checked_in")),
                my_status=info_gw.get("my_status") or None,
                my_checked_in_at=_gw_ts(info_gw.get("my_checked_in_at")),
            )
        engine = ctx.db
        now = datetime.now(timezone.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            me = await att_repo.fetch_student_by_user_id(conn, access.user_id)
            if me is None:
                raise GraphQLError(
                    "Akun siswa tidak ditemukan", extensions={"code": "PERMISSION_DENIED"})
            raw = await att_repo.fetch_session_raw(conn, session_id)
            if raw is None or uuid.UUID(str(raw["school_id"])) not in access.accessible_schools:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            enrolled = await att_repo.fetch_active_enrollment(conn, me["id"], raw["class_id"])
            if enrolled is None:
                raise GraphQLError(
                    "Tidak terdaftar di kelas ini", extensions={"code": "PERMISSION_DENIED"})
            cname = await att_repo.fetch_class_name(conn, raw["class_id"])
            chk = await att_repo.fetch_checkin(conn, session_id, me["id"])
            rec = await att_repo.fetch_record_status(conn, session_id, me["id"])
        deadline = raw["checkin_deadline"]
        if deadline is not None and deadline.tzinfo is None:
            deadline = deadline.replace(tzinfo=timezone.utc)
        active = (
            str(raw["status"] or "draft") == "draft"
            and raw["closed_at"] is None
            and bool(raw["checkin_enabled"])
            and deadline is not None
            and now < deadline
        )
        return AttendanceCheckinInfoGql(
            session_id=gid(raw["id"]), class_name=cname, student_name=me["full_name"],
            session_date=str(raw["session_date"]),
            checkin_mode=str(raw["checkin_mode"] or "manual"), checkin_active=active,
            checkin_deadline=_iso(deadline),
            already_checked_in=chk is not None or (rec is not None and rec["status"] in ("hadir", "terlambat")),
            my_status=chk["status"] if chk is not None else (rec["status"] if rec is not None else None),
            my_checked_in_at=_iso(chk["checked_in_at"]) if chk is not None else None,
        )
    @strawberry.field
    async def attendance_session_qr_token(
        self, info: "strawberry.Info", session_id: strawberry.ID
    ) -> AttendanceQrTokenGql:
        """Token QR dinamis (HMAC per bucket) — hanya guru berhak/admin, tanpa membocorkan secret."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                qr_gw = await AcademicServiceGateway().attendance_qr_token(
                    token=ctx._token() or "", session_id=str(session_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return AttendanceQrTokenGql(
                token=str(qr_gw.get("token") or ""),
                expires_at=str(qr_gw.get("expires_at") or ""),
                rotation_seconds=int(qr_gw.get("rotation_seconds") or 0),
                checkin_deadline=str(qr_gw.get("checkin_deadline") or ""),
            )
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            raw = await att_repo.fetch_session_raw(conn, session_id)
            if raw is None:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, raw["class_id"])
            if str(raw["status"] or "draft") != "draft":
                raise GraphQLError(
                    "Sesi presensi sudah dikunci", extensions={"code": "PRECONDITION_FAILED"})
            if not raw["checkin_enabled"] or not raw["opened_at"] or not raw["checkin_deadline"]:
                raise GraphQLError(
                    "Check-in belum dibuka", extensions={"code": "PRECONDITION_FAILED"})
            if str(raw.get("checkin_mode") or "manual") not in ("qr", "both"):
                raise GraphQLError(
                    "Sesi ini tidak memakai QR", extensions={"code": "PRECONDITION_FAILED"})
            now = datetime.now(timezone.utc)
            deadline = raw["checkin_deadline"]
            if deadline.tzinfo is None:
                deadline = deadline.replace(tzinfo=timezone.utc)
            if now >= deadline:
                raise GraphQLError(
                    "Jendela check-in sudah berakhir", extensions={"code": "SESSION_CLOSED"})
            secret = raw.get("qr_secret")
            if not secret:
                raise GraphQLError(
                    "Check-in belum dibuka", extensions={"code": "PRECONDITION_FAILED"})
            cfg = await _att_cfg(ctx, access, raw["school_id"], [
                "attendance.qr_rotation_seconds", "attendance.qr_ttl_grace_buckets",
            ])
        rotation = int(raw.get("qr_rotation_seconds") or cfg["attendance.qr_rotation_seconds"] or 20)
        grace = max(0, int(cfg["attendance.qr_ttl_grace_buckets"]))
        from app.domains.tenant.services.attendance_qr import (
            bucket_for,
            make_qr_token,
            token_expires_at,
        )
        now_ts = time.time()
        token = make_qr_token(str(session_id), secret, bucket_for(now_ts, rotation))
        expires = token_expires_at(now_ts, rotation, grace)
        return AttendanceQrTokenGql(
            token=token, expires_at=expires.isoformat(), rotation_seconds=rotation,
            checkin_deadline=deadline.isoformat(),
        )
    @strawberry.field
    async def attendance_live(
        self, info: "strawberry.Info", session_id: strawberry.ID
    ) -> AttendanceLiveGql:
        """Daftar live check-in + status record untuk tombol Sync guru/admin."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        perms = access.permissions
        if Permission.ATTENDANCE_WRITE not in perms and Permission.ATTENDANCE_OVERRIDE not in perms:
            raise GraphQLError(
                "Tidak boleh melihat daftar live presensi", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("academic") and ctx._token():
            try:
                live_gw = await AcademicServiceGateway().attendance_live(
                    token=ctx._token() or "", session_id=str(session_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            session_row = live_gw.get("session") or {}
            if not session_row:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            session_obj_gw = _gw_session(session_row)
            students_gw = [
                AttendanceLiveStudentGql(
                    student_id=gid(r.get("student_id") or ""),
                    student_name=str(r.get("student_name") or ""),
                    nis=str(r.get("nis") or ""),
                    status=r.get("status") or None,
                    note=r.get("note") or None,
                    source=r.get("source") or None,
                    checked_in_at=_gw_ts(r.get("checked_in_at")),
                    checkin_method=r.get("checkin_method") or None,
                )
                for r in live_gw.get("students") or []
            ]
            return AttendanceLiveGql(
                session=session_obj_gw,
                students=students_gw,
                checkin_count=int(live_gw.get("checkin_count") or session_obj_gw.checkin_count),
            )
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            raw = await att_repo.fetch_session_raw(conn, session_id)
            if raw is None:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, raw["class_id"])
            session_obj = await _fetch_session_obj(conn, session_id)
            rows = await att_repo.fetch_live_students(conn, session_id, raw["class_id"])
        students = [
            AttendanceLiveStudentGql(
                student_id=gid(r["id"]), student_name=r["full_name"], nis=r["nis"],
                status=r["status"] or r.get("checkin_status"),
                note=r["note"], source=r["source"] or (r["checkin_method"] if r.get("checkin_method") else None),
                checked_in_at=_iso(r["checked_in_at"]), checkin_method=r.get("checkin_method"),
            )
            for r in rows
        ]
        assert session_obj is not None
        return AttendanceLiveGql(session=session_obj, students=students, checkin_count=session_obj.checkin_count)
    @strawberry.field
    async def attendance_recap(
        self, info: "strawberry.Info", class_id: strawberry.ID | None = None,
        year: int | None = None, month: int | None = None,
    ) -> list[str]:
        """US-26: monthly recap per student (JSON rows: nis, name, hadir, ...)."""
        import json as _json
        from datetime import date as _date

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        today = _date.today()
        y, m = year or today.year, month or today.month
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().attendance_recap(
                    token=ctx._token() or "",
                    year=y, month=m,
                    class_id=str(class_id) if class_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                _json.dumps(
                    {
                        "nis": r.get("nis", ""),
                        "name": r.get("name", ""),
                        "hadir": int(r.get("hadir") or 0),
                        "terlambat": int(r.get("terlambat") or 0),
                        "sakit": int(r.get("sakit") or 0),
                        "izin": int(r.get("izin") or 0),
                        "alpa": int(r.get("alpa") or 0),
                    },
                    ensure_ascii=False,
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await att_repo.fetch_attendance_recap(conn, y, m, str(class_id) if class_id else None)
        agg: dict[str, dict[str, Any]] = {}
        for nis, name, st, cnt in rows:
            a = agg.setdefault(nis, {"nis": nis, "name": name, "hadir": 0, "terlambat": 0,
                                     "sakit": 0, "izin": 0, "alpa": 0})
            a[st] = a.get(st, 0) + int(cnt)
        return [_json.dumps(v, ensure_ascii=False) for v in agg.values()]


@strawberry.type
class AttendanceMutation:
    @strawberry.mutation
    async def sync_attendance(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        session_id: strawberry.ID,
        idempotency_key: str,
        items: list[OfflineAttendanceItemInput],
    ) -> SyncAttendanceResultType:
        """Offline-first attendance sync with idempotency & conflict detection (plans/12)."""
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                out_gw = await AcademicServiceGateway().sync_attendance(
                    token=ctx._token() or "", school_id=str(school_id),
                    session_id=str(session_id), idempotency_key=idempotency_key,
                    items=[
                        {
                            "student_id": str(i.student_id),
                            "status": i.status,
                            "recorded_at": i.recorded_at,
                            "notes": i.notes or "",
                        }
                        for i in items
                    ],
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return SyncAttendanceResultType(
                idempotency_key=str(out_gw.get("idempotency_key") or idempotency_key),
                status=str(out_gw.get("status") or "applied"),
                synced_count=int(out_gw.get("synced_count") or 0),
                conflict_count=int(out_gw.get("conflict_count") or 0),
                conflicts_json=str(out_gw.get("conflicts_json") or "[]"),
            )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            dup = await att_repo.fetch_sync_log_by_key(conn, idempotency_key)
            if dup:
                return SyncAttendanceResultType(
                    idempotency_key=idempotency_key,
                    status="duplicate_ignored",
                    synced_count=int(dup[1]),
                    conflict_count=int(dup[2]),
                    conflicts_json="[]",
                )

            existing_rows = await att_repo.fetch_existing_records_for_sync(conn, session_id)
            existing_map = {r[0]: (r[1], r[2]) for r in existing_rows}
            incoming = [
                OfflineAttendanceItem(
                    student_id=str(i.student_id),
                    status=i.status,
                    recorded_at=datetime.fromisoformat(i.recorded_at),
                    notes=i.notes,
                )
                for i in items
            ]
            rec = reconcile_offline_attendance(incoming=incoming, existing_by_student=existing_map)
            for item in rec.applied:
                await att_repo.insert_synced_attendance_record(
                    conn, record_id=str(uuid.uuid4()), session_id=session_id,
                    student_id=item.student_id, status=item.status, notes=item.notes,
                )
            await att_repo.insert_sync_log(
                conn, log_id=str(uuid.uuid4()), school_id=school_id,
                idempotency_key=idempotency_key, user_id=access.user_id,
                synced_count=len(rec.applied), conflict_count=len(rec.conflicts),
            )
            await conn.commit()
        return SyncAttendanceResultType(
            idempotency_key=idempotency_key,
            status="applied",
            synced_count=len(rec.applied),
            conflict_count=len(rec.conflicts),
            conflicts_json=json.dumps(rec.conflicts),
        )
    @strawberry.mutation
    async def create_attendance_session(
        self, info: "strawberry.Info", class_id: strawberry.ID,
        session_date: str, subject_id: strawberry.ID | None = None,
        checkin_enabled: bool = False, checkin_mode: str = "manual",
        timetable_slot_id: strawberry.ID | None = None,
    ) -> AttendanceSessionType:
        """US-20: get-or-create daily session (idempotent per class+date+subject/slot).

        When `timetableSlotId` is provided (or exactly one timetable slot
        matches the class+teacher on that day), the session binds the slot and
        stores the lesson period (`periodStartAt`/`periodEndAt`).
        """
        from datetime import date as _date

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        try:
            session_day = _date.fromisoformat(session_date)
        except ValueError:
            raise GraphQLError("session_date must be YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_attendance_session(
                    token=ctx._token() or "", class_id=str(class_id),
                    session_date=session_date,
                    subject_id=str(subject_id) if subject_id else None,
                    checkin_enabled=checkin_enabled, checkin_mode=checkin_mode,
                    timetable_slot_id=str(timetable_slot_id) if timetable_slot_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_session(created_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls = await att_repo.fetch_class_school(conn, class_id)
            if cls is None or uuid.UUID(str(cls[0])) not in access.accessible_schools:
                raise GraphQLError("class not found/out of scope", extensions={"code": "NOT_FOUND"})
            # Validate teacher access to the class (except org-level/principal).
            await _att_class_access(conn, access, class_id)

            slot: dict[str, Any] | None = None
            if timetable_slot_id:
                slot = await att_repo.fetch_timetable_slot(conn, timetable_slot_id)
                if slot is None or str(slot["class_id"]) != str(class_id):
                    raise GraphQLError("slot jadwal tidak ditemukan di kelas ini", extensions={"code": "BAD_REQUEST"})
                roles = set(access.roles)
                if not (access.has_org_role or "principal" in roles):
                    if slot.get("teacher_id") and str(slot["teacher_id"]) != str(access.user_id):
                        raise GraphQLError("Bukan guru pada slot jadwal ini", extensions={"code": "PERMISSION_DENIED"})
            else:
                candidates = await att_repo.fetch_class_day_slots(conn, class_id, session_day.weekday())
                if subject_id:
                    candidates = [c for c in candidates if str(c.get("subject_id")) == str(subject_id)]
                if not (access.has_org_role or "principal" in set(access.roles)):
                    mine = [c for c in candidates if str(c.get("teacher_id") or "") == str(access.user_id)]
                    if mine:
                        candidates = mine
                if len(candidates) == 1:
                    slot = candidates[0]
            if slot is not None and subject_id is None and slot.get("subject_id"):
                subject_id = gid(slot["subject_id"])
            period_start = None
            period_end = None
            if slot is not None:
                tz_name = await att_repo.fetch_school_timezone(conn, slot["school_id"])
                try:
                    period_start, period_end = lesson_period_bounds(
                        session_date, slot["start_time"], slot["end_time"], tz_name
                    )
                except AttendanceRuleError as exc:
                    raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc

            existing = await att_repo.fetch_existing_session(
                conn, class_id, session_date, subject_id, slot["id"] if slot else None
            )
            if existing is not None:
                sid = existing[0]
                raw_existing = await att_repo.fetch_session_raw(conn, sid)
                if (
                    slot is not None
                    and raw_existing is not None
                    and raw_existing.get("period_end_at") is None
                ):
                    await att_repo.update_session_schedule(
                        conn,
                        session_id=sid,
                        timetable_slot_id=slot["id"],
                        period_start_at=period_start,
                        period_end_at=period_end,
                    )
            else:
                sid = uuid.uuid4()
                await att_repo.insert_attendance_session(
                    conn, session_pk=sid, class_id=class_id, subject_id=subject_id,
                    session_date=session_date, recorded_by=access.user_id,
                    timetable_slot_id=slot["id"] if slot else None,
                    period_start_at=period_start, period_end_at=period_end,
                )
                await record_history(
                    conn,
                    organization_id=access.organization_id,
                    school_id=cls[0],
                    model_type=MODEL_ATTENDANCE_SESSION,
                    model_id=sid,
                    action="created",
                    actor_user_id=access.user_id,
                    changes={"after": {
                        "classId": str(class_id), "subjectId": str(subject_id) if subject_id else None,
                        "sessionDate": session_date,
                        "timetableSlotId": str(slot["id"]) if slot else None,
                        "periodStartAt": period_start.isoformat() if period_start else None,
                        "periodEndAt": period_end.isoformat() if period_end else None,
                    }},
                    meta=build_meta(None),
                )
            opened_info = None
            if checkin_enabled:
                raw = await att_repo.fetch_session_raw(conn, sid)
                mode_arg = checkin_mode if checkin_mode and checkin_mode != "manual" else "qr"
                opened_info = await _att_activate_checkin(
                    conn, ctx, access, raw, mode_arg, datetime.now(timezone.utc)
                )
            await conn.commit()
            obj = await _fetch_session_obj(conn, sid)
        if opened_info is not None and obj is not None:
            from app.domains.tenant.services import audit as _audit
            _audit.audit(
                action="attendance.checkin.open", actor_user_id=access.user_id,
                organization_id=access.organization_id, school_id=uuid.UUID(str(cls[0])),
                entity_type="attendance_sessions", entity_id=uuid.UUID(str(sid)),
                after={"mode": opened_info["mode"], "deadline": opened_info["deadline"].isoformat()},
            )
            from app.services.product_events import emit as _emit_event
            await _emit_event(
                "attendance.checkin.open",
                organization_id=access.organization_id, user_id=access.user_id,
                properties={"mode": opened_info["mode"], "notify": bool(opened_info.get("notify_students"))},
            )
            if opened_info.get("notify_students"):
                await _notify_attendance_push(
                    ctx, access, sid, opened_info["class_id"],
                    opened_info["class_name"], opened_info["deadline"],
                )
        assert obj is not None
        return obj
    @strawberry.mutation
    async def submit_attendance(
        self, info: "strawberry.Info", session_id: strawberry.ID,
        items: list[AttendanceItemInput],
        source: str = "manual",
        reason: str | None = None,
    ) -> bool:
        """US-20: bulk submit from one screen.

        Rules:
        - `note` is required for izin/alpa; empty submit follows config.
        - Edits during the lesson are free; after the lesson (`periodEndAt`)
          `reason` is required. Every change + reason is written to
          `model_histories` (morph, `meta.reason`) so repeated edits with
          different reasons all leave a trail.
        """
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        from datetime import timezone as _tz

        valid = {"hadir", "terlambat", "sakit", "izin", "alpa"}
        src = (source or "manual").strip().lower()
        if src not in ("manual", "voice"):
            raise GraphQLError(
                "source tidak valid", extensions={"code": "BAD_REQUEST"})
        for it in items:
            if (it.status or "") not in valid:
                raise GraphQLError(
                    f"invalid status for {it.student_id}", extensions={"code": "BAD_REQUEST"})
            if it.status in ("izin", "alpa") and not (it.note or "").strip():
                raise GraphQLError(
                    f"note required for {it.status} ({it.student_id})", extensions={"code": "BAD_REQUEST"})
            if it.source is not None and it.source.strip().lower() not in ("manual", "voice"):
                raise GraphQLError(
                    "source item tidak valid", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().submit_attendance(
                    token=ctx._token() or "", session_id=str(session_id),
                    items=[
                        {
                            "student_id": str(it.student_id),
                            "status": it.status,
                            "note": it.note or "",
                            "source": it.source or "",
                            "arrived_at": it.arrived_at or "",
                        }
                        for it in items
                    ],
                    source=src, reason=reason,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        now = datetime.now(_tz.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            sess = await att_repo.fetch_session_for_submit(conn, session_id)
            if sess is None or uuid.UUID(str(sess[0])) not in access.accessible_schools:
                raise GraphQLError("session not found/out of scope", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, sess[1])
            requires_reason = edit_requires_reason(now, sess[5], sess[3])
            try:
                clean_reason = resolve_edit_reason(
                    requires_reason=requires_reason, reason=reason
                )
            except AttendanceRuleError as exc:
                raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
            if not items:
                try:
                    from app.services.config import ConfigContext as _CCtx2
                    from app.services.config import make_service as _mk2
                    from app.services.config_repo import SqlConfigRepo as _Repo2

                    _svc2 = _mk2(_Repo2(engine))
                    allow_empty = bool(await _svc2.resolve(
                        _CCtx2(organization_id=str(access.organization_id)), "attendance.allow_empty_submit"))
                except Exception:
                    allow_empty = True
                if not allow_empty:
                    raise GraphQLError("empty submit not allowed", extensions={"code": "BAD_REQUEST"})
            existing_rows = await att_repo.fetch_existing_records_full(conn, session_id)
            existing_map = {str(r["student_id"]): r for r in existing_rows}
            for it in items:
                student_key = str(it.student_id)
                before = existing_map.get(student_key)
                try:
                    provided_arrival = parse_arrived_at(it.arrived_at)
                except AttendanceRuleError as exc:
                    raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
                arrived_at = resolve_arrived_at(it.status, provided_arrival, now)
                item_source = (it.source or src).strip().lower() if it.source else src
                record_id = before["id"] if before else uuid.uuid4()
                await att_repo.upsert_submit_record(
                    conn, record_id=record_id, session_id=session_id, student_id=it.student_id,
                    status=it.status, note=(it.note or None), source=item_source,
                    arrived_at=arrived_at, edited_by=access.user_id, edited_at=now,
                )
                before_state = (
                    {
                        "status": before["status"], "note": before.get("note"),
                        "source": before.get("source"),
                        "arrivedAt": _iso(before.get("arrived_at")),
                    }
                    if before is not None else None
                )
                after_state = {
                    "status": it.status, "note": (it.note or None),
                    "source": item_source, "arrivedAt": _iso(arrived_at),
                }
                changes = diff_changes(before_state, after_state) if before_state is not None else {"after": after_state}
                if before is None or changes or clean_reason:
                    await record_history(
                        conn,
                        organization_id=access.organization_id,
                        school_id=sess[0],
                        model_type=MODEL_ATTENDANCE_RECORD,
                        model_id=record_id,
                        action="created" if before is None else "updated",
                        actor_user_id=access.user_id,
                        changes=changes or {"after": after_state},
                        meta=build_meta(
                            clean_reason,
                            sessionId=str(session_id),
                            studentId=student_key,
                            source=item_source,
                        ),
                    )
            await att_repo.mark_session_submitted(conn, session_id)
            if sess[2] == "submitted" or clean_reason:
                await record_history(
                    conn,
                    organization_id=access.organization_id,
                    school_id=sess[0],
                    model_type=MODEL_ATTENDANCE_SESSION,
                    model_id=session_id,
                    action="updated",
                    actor_user_id=access.user_id,
                    changes={"before": {"status": sess[2]}, "after": {"status": "submitted"}},
                    meta=build_meta(clean_reason, source=src, count=len(items)),
                )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="attendance.submit", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="attendance_sessions",
                     entity_id=uuid.UUID(str(session_id)), after={"count": len(items), "source": src})
        item_sources: dict[str, int] = {}
        for it in items:
            key = (it.source or src).strip().lower() if it.source else src
            item_sources[key] = item_sources.get(key, 0) + 1
        if src == "voice" or item_sources.get("voice"):
            _audit.audit(action="attendance.voice.apply", actor_user_id=access.user_id,
                         organization_id=access.organization_id, entity_type="attendance_sessions",
                         entity_id=uuid.UUID(str(session_id)),
                         after={"count": item_sources.get("voice", len(items))})
        from app.services.product_events import emit as _emit_event
        await _emit_event(
            "attendance.submit",
            organization_id=access.organization_id, user_id=access.user_id,
            properties={"source": src, "count": len(items), "item_sources": item_sources},
        )
        return True
    @strawberry.mutation
    async def record_attendance(
        self, info: "strawberry.Info", session_id: strawberry.ID,
        student_id: strawberry.ID, status: str, note: str | None = None,
        arrived_at: str | None = None, reason: str | None = None,
    ) -> bool:
        """Single-record path (kept for compat) — same rules as bulk submit."""
        from datetime import timezone as _tz

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if status not in ("hadir", "terlambat", "sakit", "izin", "alpa"):
            raise GraphQLError("invalid status", extensions={"code": "BAD_REQUEST"})
        if status in ("izin", "alpa") and not (note or "").strip():
            raise GraphQLError("note required for izin/alpa", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().record_attendance(
                    token=ctx._token() or "", session_id=str(session_id),
                    student_id=str(student_id), status=status, note=note,
                    arrived_at=arrived_at, reason=reason,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        now = datetime.now(_tz.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            sess = await att_repo.fetch_session_for_submit(conn, session_id)
            if sess is None or uuid.UUID(str(sess[0])) not in access.accessible_schools:
                raise GraphQLError("session not found/out of scope", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, sess[1])
            requires_reason = edit_requires_reason(now, sess[5], sess[3])
            try:
                clean_reason = resolve_edit_reason(requires_reason=requires_reason, reason=reason)
                provided_arrival = parse_arrived_at(arrived_at)
            except AttendanceRuleError as exc:
                raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
            existing_rows = await att_repo.fetch_existing_records_full(conn, session_id)
            before = next((r for r in existing_rows if str(r["student_id"]) == str(student_id)), None)
            record_id = before["id"] if before else uuid.uuid4()
            arrival = resolve_arrived_at(status, provided_arrival, now)
            await att_repo.upsert_record(
                conn, record_id=record_id, session_id=session_id, student_id=student_id,
                status=status, note=note, arrived_at=arrival,
                edited_by=access.user_id, edited_at=now,
            )
            before_state = (
                {"status": before["status"], "note": before.get("note"),
                 "arrivedAt": _iso(before.get("arrived_at"))}
                if before is not None else None
            )
            after_state = {"status": status, "note": (note or None), "arrivedAt": _iso(arrival)}
            changes = diff_changes(before_state, after_state) if before_state is not None else {"after": after_state}
            if before is None or changes or clean_reason:
                await record_history(
                    conn,
                    organization_id=access.organization_id,
                    school_id=sess[0],
                    model_type=MODEL_ATTENDANCE_RECORD,
                    model_id=record_id,
                    action="created" if before is None else "updated",
                    actor_user_id=access.user_id,
                    changes=changes or {"after": after_state},
                    meta=build_meta(clean_reason, sessionId=str(session_id), studentId=str(student_id)),
                )
            await conn.commit()
        return True

    @strawberry.mutation
    async def add_attendance_attachment(
        self, info: "strawberry.Info", record_id: strawberry.ID,
        storage_key: str, file_name: str | None = None,
        mime_type: str | None = None, size_bytes: int | None = None,
        reason: str | None = None,
    ) -> AttendanceAttachmentType:
        """Attach an evidence photo/file (e.g. late letter) to a record."""
        from datetime import timezone as _tz

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        key = (storage_key or "").strip()
        if not key or ".." in key or not key.startswith("attendance/"):
            raise GraphQLError(
                "storageKey tidak valid (harus hasil unggahan attendance/)",
                extensions={"code": "BAD_REQUEST"},
            )
        if domain_enabled("academic") and ctx._token():
            try:
                row_gw = await AcademicServiceGateway().add_attendance_attachment(
                    token=ctx._token() or "", record_id=str(record_id),
                    storage_key=key, file_name=file_name, mime_type=mime_type,
                    size_bytes=size_bytes, reason=reason,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_attachment(row_gw)
        engine = ctx.db
        now = datetime.now(_tz.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rec = await att_repo.fetch_record_full(conn, record_id)
            if rec is None or uuid.UUID(str(rec["school_id"])) not in access.accessible_schools:
                raise GraphQLError("record tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, rec["class_id"])
            sess = await att_repo.fetch_session_for_submit(conn, rec["session_id"])
            requires_reason = edit_requires_reason(now, sess[5] if sess else None, sess[3] if sess else None)
            try:
                clean_reason = resolve_edit_reason(requires_reason=requires_reason, reason=reason)
            except AttendanceRuleError as exc:
                raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
            att_id = uuid.uuid4()
            await att_repo.insert_attachment(
                conn, attachment_id=att_id,
                organization_id=access.organization_id, school_id=rec["school_id"],
                record_id=record_id, storage_key=key, file_name=file_name,
                mime_type=mime_type, size_bytes=size_bytes, uploaded_by=access.user_id,
            )
            await record_history(
                conn,
                organization_id=access.organization_id,
                school_id=rec["school_id"],
                model_type=MODEL_ATTENDANCE_ATTACHMENT,
                model_id=att_id,
                action="created",
                actor_user_id=access.user_id,
                changes={"after": {"recordId": str(record_id), "storageKey": key, "fileName": file_name}},
                meta=build_meta(clean_reason, recordId=str(record_id)),
            )
            await record_history(
                conn,
                organization_id=access.organization_id,
                school_id=rec["school_id"],
                model_type=MODEL_ATTENDANCE_RECORD,
                model_id=record_id,
                action="updated",
                actor_user_id=access.user_id,
                changes={"after": {"attachmentId": str(att_id), "fileName": file_name, "storageKey": key}},
                meta=build_meta(clean_reason, sessionId=str(rec["session_id"])),
            )
            await conn.commit()
            rows = await att_repo.fetch_attachments_for_records(conn, [str(record_id)])
            row = next((r for r in rows if str(r["id"]) == str(att_id)), None)
        if row is None:
            raise GraphQLError("gagal menyimpan lampiran", extensions={"code": "INTERNAL"})
        return _att_attachment_obj(row)

    @strawberry.mutation
    async def delete_attendance_attachment(
        self, info: "strawberry.Info", attachment_id: strawberry.ID,
        reason: str | None = None,
    ) -> bool:
        from datetime import timezone as _tz

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().delete_attendance_attachment(
                    token=ctx._token() or "", attachment_id=str(attachment_id),
                    reason=reason, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        now = datetime.now(_tz.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            att = await att_repo.fetch_attachment(conn, attachment_id)
            if att is None:
                raise GraphQLError("lampiran tidak ditemukan", extensions={"code": "NOT_FOUND"})
            rec = await att_repo.fetch_record_full(conn, att["record_id"])
            if rec is None:
                raise GraphQLError("record tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await _att_class_access(conn, access, rec["class_id"])
            sess = await att_repo.fetch_session_for_submit(conn, rec["session_id"])
            requires_reason = edit_requires_reason(now, sess[5] if sess else None, sess[3] if sess else None)
            try:
                clean_reason = resolve_edit_reason(requires_reason=requires_reason, reason=reason)
            except AttendanceRuleError as exc:
                raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
            await att_repo.soft_delete_attachment(conn, attachment_id)
            await record_history(
                conn,
                organization_id=access.organization_id,
                school_id=att["school_id"],
                model_type=MODEL_ATTENDANCE_ATTACHMENT,
                model_id=attachment_id,
                action="deleted",
                actor_user_id=access.user_id,
                changes={"before": {"recordId": str(att["record_id"]), "storageKey": att["storage_key"]}},
                meta=build_meta(clean_reason, recordId=str(att["record_id"])),
            )
            await record_history(
                conn,
                organization_id=access.organization_id,
                school_id=att["school_id"],
                model_type=MODEL_ATTENDANCE_RECORD,
                model_id=att["record_id"],
                action="updated",
                actor_user_id=access.user_id,
                changes={"before": {"attachmentId": str(attachment_id), "storageKey": att["storage_key"]}},
                meta=build_meta(clean_reason, sessionId=str(att["session_id"])),
            )
            await conn.commit()
        return True
    @strawberry.mutation
    async def start_attendance_checkin(
        self, info: "strawberry.Info", session_id: strawberry.ID, mode: str = "qr"
    ) -> AttendanceSessionType:
        """Aktifkan/perpanjang jendela check-in QR pada sesi draft (guru berhak/admin)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                opened_gw = await AcademicServiceGateway().start_attendance_checkin(
                    token=ctx._token() or "", session_id=str(session_id), mode=mode,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_session(opened_gw)
        engine = ctx.db
        now = datetime.now(timezone.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            raw = await att_repo.fetch_session_raw(conn, session_id)
            if raw is None:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            opened = await _att_activate_checkin(conn, ctx, access, raw, mode, now)
            await conn.commit()
            obj = await _fetch_session_obj(conn, session_id)
        from app.domains.tenant.services import audit as _audit
        _audit.audit(
            action="attendance.checkin.open", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=uuid.UUID(str(raw["school_id"])),
            entity_type="attendance_sessions", entity_id=uuid.UUID(str(session_id)),
            after={"mode": opened["mode"], "deadline": opened["deadline"].isoformat()},
        )
        from app.services.product_events import emit as _emit_event
        await _emit_event(
            "attendance.checkin.open",
            organization_id=access.organization_id, user_id=access.user_id,
            properties={"mode": opened["mode"], "notify": bool(opened.get("notify_students"))},
        )
        if opened.get("notify_students"):
            await _notify_attendance_push(
                ctx, access, session_id, opened["class_id"], opened["class_name"], opened["deadline"],
            )
        assert obj is not None
        return obj
    @strawberry.mutation
    async def check_in_attendance(
        self, info: "strawberry.Info", session_id: strawberry.ID,
        method: str = "qr", token: str | None = None,
        latitude: float | None = None, longitude: float | None = None,
        accuracy_m: float | None = None,
    ) -> AttendanceCheckinResultGql:
        """Check-in siswa via QR dinamis + verifikasi geofence server-side (plans/31 §6)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if "student" not in set(access.roles):
            raise GraphQLError(
                "Hanya siswa yang dapat check-in", extensions={"code": "PERMISSION_DENIED"})
        method_n = (method or "qr").strip().lower()
        if method_n not in ("qr", "push"):
            raise GraphQLError(
                "method check-in tidak dikenal", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("academic") and ctx._token():
            try:
                result_gw = await AcademicServiceGateway().check_in_attendance(
                    token=ctx._token() or "", session_id=str(session_id),
                    method=method_n, token_value=token,
                    latitude=latitude, longitude=longitude, accuracy_m=accuracy_m,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return AttendanceCheckinResultGql(
                status=str(result_gw.get("status") or ""),
                message=str(result_gw.get("message") or ""),
                student_id=gid(result_gw.get("student_id") or ""),
                student_name=str(result_gw.get("student_name") or ""),
                checked_in_at=str(result_gw.get("checked_in_at") or ""),
                distance_m=int(result_gw["distance_m"]) if result_gw.get("distance_m") is not None else None,
                already_checked_in=bool(result_gw.get("already_checked_in")),
            )
        engine = ctx.db
        now = datetime.now(timezone.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            me = await att_repo.fetch_student_by_user_id(conn, access.user_id)
            if me is None:
                raise GraphQLError(
                    "Akun siswa tidak ditemukan", extensions={"code": "PERMISSION_DENIED"})
            raw = await att_repo.fetch_session_raw(conn, session_id)
            if raw is None or uuid.UUID(str(raw["school_id"])) not in access.accessible_schools:
                raise GraphQLError(
                    "sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            enrolled = await att_repo.fetch_active_enrollment(conn, me["id"], raw["class_id"])
            if enrolled is None:
                raise GraphQLError(
                    "Tidak terdaftar di kelas ini", extensions={"code": "PERMISSION_DENIED"})
            if str(raw["status"] or "draft") != "draft" or raw["closed_at"] is not None:
                raise GraphQLError(
                    "Sesi check-in sudah ditutup", extensions={"code": "SESSION_CLOSED"})
            if not raw["checkin_enabled"] or raw["opened_at"] is None or raw["checkin_deadline"] is None:
                raise GraphQLError(
                    "Check-in belum dibuka oleh guru", extensions={"code": "CHECKIN_NOT_ACTIVE"})
            deadline = raw["checkin_deadline"]
            if deadline.tzinfo is None:
                deadline = deadline.replace(tzinfo=timezone.utc)
            if now >= deadline:
                raise GraphQLError(
                    "Sesi check-in sudah ditutup", extensions={"code": "SESSION_CLOSED"})
            cfg = await _att_cfg(ctx, access, raw["school_id"], [
                "attendance.qr_ttl_grace_buckets", "attendance.geofence_max_accuracy_m",
                "attendance.late_after_minutes",
            ])
            session_mode = str(raw.get("checkin_mode") or "manual")
            if method_n == "qr":
                if session_mode not in ("qr", "both"):
                    raise GraphQLError(
                        "Sesi ini tidak memakai QR", extensions={"code": "PRECONDITION_FAILED"})
                from app.domains.tenant.services.attendance_qr import verify_qr_token
                rotation = int(raw.get("qr_rotation_seconds") or 20)
                ok, reason = verify_qr_token(
                    token, str(session_id), raw.get("qr_secret"),
                    now_ts=now.timestamp(), rotation_seconds=rotation,
                    grace_buckets=int(cfg["attendance.qr_ttl_grace_buckets"]),
                )
                if not ok:
                    msg = ("QR sudah kedaluwarsa — scan QR terbaru dari guru"
                           if reason == "QR_EXPIRED" else "QR tidak valid")
                    raise GraphQLError(msg, extensions={"code": reason})
            else:
                if session_mode not in ("push", "both"):
                    raise GraphQLError(
                        "Check-in push tidak aktif untuk sesi ini", extensions={"code": "PRECONDITION_FAILED"})
            geo_ok = True
            distance_m: int | None = None
            if raw["geo_lat"] is not None and raw["geo_lng"] is not None and raw["geo_radius_m"] is not None:
                from app.domains.tenant.services.geo import check_geofence
                gc = check_geofence(
                    center_lat=float(raw["geo_lat"]), center_lng=float(raw["geo_lng"]),
                    radius_m=int(raw["geo_radius_m"]), latitude=latitude, longitude=longitude,
                    accuracy_m=accuracy_m, max_accuracy_m=int(cfg["attendance.geofence_max_accuracy_m"]),
                )
                if not gc.ok:
                    reason_geo = gc.reason or "LOCATION_REQUIRED"
                    msg = {
                        "LOCATION_REQUIRED": "Lokasi diperlukan untuk check-in. Aktifkan izin lokasi lalu coba lagi.",
                        "LOCATION_INACCURATE": "Akurasi lokasi kurang bagus. Coba lagi di tempat terbuka.",
                        "OUTSIDE_GEOFENCE": "Anda berada di luar area sekolah/kelas.",
                    }.get(reason_geo, "Lokasi tidak valid untuk check-in.")
                    raise GraphQLError(
                        msg, extensions={"code": reason_geo, "distanceM": gc.distance_m})
                geo_ok = bool(gc.ok)
                distance_m = gc.distance_m
            existing_chk = await att_repo.fetch_checkin_detail(conn, session_id, me["id"])
            if existing_chk is not None:
                return AttendanceCheckinResultGql(
                    status=existing_chk["status"], message="Anda sudah check-in",
                    student_id=gid(me["id"]), student_name=me["full_name"],
                    checked_in_at=_iso(existing_chk["checked_in_at"]) or now.isoformat(),
                    distance_m=existing_chk["distance_m"], already_checked_in=True,
                )
            existing_rec = await att_repo.fetch_record_status_source(conn, session_id, me["id"])
            if existing_rec is not None and existing_rec["source"] in ("manual", "voice"):
                return AttendanceCheckinResultGql(
                    status=existing_rec["status"], message="Presensi sudah diisi guru",
                    student_id=gid(me["id"]), student_name=me["full_name"],
                    checked_in_at=now.isoformat(), distance_m=distance_m, already_checked_in=True,
                )
            opened_at = raw["opened_at"]
            if opened_at.tzinfo is None:
                opened_at = opened_at.replace(tzinfo=timezone.utc)
            late_min = max(0, int(cfg["attendance.late_after_minutes"]))
            status = "terlambat" if now > opened_at + timedelta(minutes=late_min) else "hadir"
            cid = uuid.uuid4()
            inserted = await att_repo.insert_checkin(
                conn, checkin_id=cid, organization_id=access.organization_id, school_id=raw["school_id"],
                session_id=session_id, student_id=me["id"], method=method_n, status=status,
                geo_ok=geo_ok, distance_m=distance_m,
                accuracy_m=int(round(accuracy_m)) if accuracy_m is not None else None, now=now,
            )
            if inserted is None:
                existing_chk = await att_repo.fetch_checkin_detail(conn, session_id, me["id"])
                return AttendanceCheckinResultGql(
                    status=existing_chk["status"] if existing_chk else status,
                    message="Anda sudah check-in", student_id=gid(me["id"]),
                    student_name=me["full_name"],
                    checked_in_at=(_iso(existing_chk["checked_in_at"]) or now.isoformat()) if existing_chk else now.isoformat(),
                    distance_m=existing_chk["distance_m"] if existing_chk else distance_m,
                    already_checked_in=True,
                )
            await att_repo.upsert_checkin_record(
                conn, record_id=uuid.uuid4(), session_id=session_id, student_id=me["id"],
                status=status, source=method_n,
                arrived_at=now if status in ("hadir", "terlambat") else None,
            )
            checked_iso = _iso(inserted[1]) or now.isoformat()
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(
            action="attendance.checkin.apply", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=uuid.UUID(str(raw["school_id"])),
            entity_type="attendance_checkins", entity_id=cid,
            after={"session_id": str(session_id), "method": method_n, "status": status},
        )
        from app.services.product_events import emit as _emit_event
        await _emit_event(
            "attendance.checkin.apply",
            organization_id=access.organization_id, user_id=access.user_id,
            actor_role="student",
            properties={"method": method_n, "status": status, "already_checked_in": False,
                        "distance_m": distance_m},
        )
        return AttendanceCheckinResultGql(
            status=status,
            message="Hadir — tercatat" if status == "hadir" else "Terlambat — tercatat",
            student_id=gid(me["id"]), student_name=me["full_name"],
            checked_in_at=checked_iso, distance_m=distance_m, already_checked_in=False,
        )
