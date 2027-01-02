from __future__ import annotations

import asyncio
import re
import uuid
from collections.abc import Mapping
from datetime import datetime, timezone
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.scope import Access, pinned_session
from app.domains.tenant.services.videos import serialize_video_row
from app.features.assignments.api.types import (  # noqa: F401
    AssignmentGql,
    LearningVideoGql,
    MaterialAttachmentGql,
    MaterialAttachmentInput,
    MaterialGql,
    StudentAssignmentGql,
    SubmissionGql,
    VideoRenditionGql,
)
from app.features.assignments.infrastructure import repository as repo
from app.gateway.adapters import AcademicServiceGateway
from app.gateway.config import domain_enabled
from app.services.push import schedule_push
from app.services.storage import get_storage
from app.shared.context import TenantContext
from app.shared.errors import AppError


def _api_base_from_ctx(ctx: TenantContext) -> str:
    from app.core.config import settings as _settings

    cfg = _settings()
    if cfg.public_base_url:
        return cfg.public_base_url.rstrip("/")
    try:
        return str(ctx.request.base_url).rstrip("/")
    except Exception:  # noqa: BLE001
        return "http://localhost:8100"


async def _subdomain_for(access: Access) -> str:
    from app.db.tenant_router import router as _tenant_router

    try:
        row = await _tenant_router.catalog.get_by_id(access.organization_id)
        return row.subdomain
    except Exception:  # noqa: BLE001
        return "demo"


def _video_gql(payload: dict[str, Any]) -> LearningVideoGql:
    return LearningVideoGql(
        id=strawberry.ID(payload["id"]),
        class_id=strawberry.ID(payload["class_id"]),
        subject_id=strawberry.ID(payload["subject_id"]) if payload.get("subject_id") else None,
        teacher_id=strawberry.ID(payload["teacher_id"]),
        title=payload["title"],
        description=payload.get("description"),
        status=payload["status"],
        error_message=payload.get("error_message"),
        original_filename=payload.get("original_filename"),
        source_mime=payload.get("source_mime"),
        size_bytes=int(payload.get("size_bytes") or 0),
        duration_seconds=payload.get("duration_seconds"),
        width=payload.get("width"),
        height=payload.get("height"),
        segment_seconds=int(payload.get("segment_seconds") or 6),
        segments_count=int(payload.get("segments_count") or 0),
        processing_ms=payload.get("processing_ms"),
        hls_url=payload.get("hls_url"),
        master_playlist_url=payload.get("master_playlist_url"),
        mp4_url=payload.get("mp4_url"),
        thumbnail_url=payload.get("thumbnail_url"),
        embed_url=payload["embed_url"],
        watch_url=payload["watch_url"],
        embed_code=payload["embed_code"],
        renditions=[
            VideoRenditionGql(
                name=r["name"],
                width=int(r["width"]),
                height=int(r["height"]),
                bandwidth=int(r["bandwidth"]),
                playlist_url=r["playlist_url"],
            )
            for r in payload.get("renditions") or []
        ],
        created_at=payload.get("created_at") or "",
        updated_at=payload.get("updated_at") or "",
    )


def _material_attachment_gql(row: Mapping[str, Any], base_url: str) -> MaterialAttachmentGql:
    return MaterialAttachmentGql(
        id=strawberry.ID(str(row["id"])),
        key=str(row["key"]),
        name=str(row["name"]),
        mime=str(row["mime"]),
        size_bytes=int(row["size_bytes"] or 0),
        url=f"{base_url}/media/object/{row['key']}",
    )


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_opt_id(value: Any) -> strawberry.ID | None:
    return strawberry.ID(str(value)) if value else None


def _gw_assignment(r: dict[str, Any]) -> AssignmentGql:
    return AssignmentGql(
        id=strawberry.ID(str(r["id"])),
        class_id=strawberry.ID(str(r["class_id"])),
        subject_id=_gw_opt_id(r.get("subject_id")),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        due_at=r.get("due_at") or None,
        max_score=float(r.get("max_score") or 100.0),
        status=str(r.get("status") or "published"),
        attachment_url=r.get("attachment_url") or None,
    )


def _gw_student_assignment(r: dict[str, Any]) -> StudentAssignmentGql:
    return StudentAssignmentGql(
        id=strawberry.ID(str(r["id"])),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        due_at=r.get("due_at") or None,
        max_score=float(r.get("max_score") or 100.0),
        status=str(r.get("status") or ""),
        submitted=bool(r.get("submitted")),
        score=float(r["score"]) if r.get("score") is not None else None,
        feedback=r.get("feedback") or None,
        submitted_at=r.get("submitted_at") or None,
    )


def _gw_submission(r: dict[str, Any]) -> SubmissionGql:
    return SubmissionGql(
        id=strawberry.ID(str(r["id"])),
        assignment_id=strawberry.ID(str(r["assignment_id"])),
        student_id=strawberry.ID(str(r["student_id"])),
        student_name=r.get("student_name") or None,
        content=r.get("content") or None,
        attachment_url=r.get("attachment_url") or None,
        score=float(r["score"]) if r.get("score") is not None else None,
        feedback=r.get("feedback") or None,
        late=bool(r.get("late")),
        submitted_at=str(r.get("submitted_at") or ""),
        graded_at=r.get("graded_at") or None,
    )


def _gw_material(r: dict[str, Any], base: str) -> MaterialGql:
    return MaterialGql(
        id=strawberry.ID(str(r["id"])),
        class_id=strawberry.ID(str(r["class_id"])),
        subject_id=_gw_opt_id(r.get("subject_id")),
        teacher_id=strawberry.ID(str(r.get("teacher_id") or "")),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        url=r.get("url") or None,
        created_at=str(r.get("created_at") or ""),
        video_id=_gw_opt_id(r.get("video_id")),
        attachments=[
            _material_attachment_gql(a, base) for a in (r.get("attachments") or [])
        ],
    )


def _gw_video(r: dict[str, Any]) -> LearningVideoGql:
    payload: dict[str, Any] = {
        "id": r.get("id", ""),
        "class_id": r.get("class_id", ""),
        "subject_id": r.get("subject_id") or None,
        "teacher_id": r.get("teacher_id", ""),
        "title": str(r.get("title") or ""),
        "description": r.get("description") or None,
        "status": str(r.get("status") or ""),
        "error_message": r.get("error_message") or None,
        "original_filename": r.get("original_filename") or None,
        "source_mime": r.get("source_mime") or None,
        "size_bytes": int(r.get("size_bytes") or 0),
        "duration_seconds": r.get("duration_seconds"),
        "width": r.get("width"),
        "height": r.get("height"),
        "segment_seconds": int(r.get("segment_seconds") or 6),
        "segments_count": int(r.get("segments_count") or 0),
        "processing_ms": r.get("processing_ms"),
        "hls_url": r.get("hls_url") or None,
        "master_playlist_url": r.get("master_playlist_url") or None,
        "mp4_url": r.get("mp4_url") or None,
        "thumbnail_url": r.get("thumbnail_url") or None,
        "embed_url": str(r.get("embed_url") or ""),
        "watch_url": str(r.get("watch_url") or ""),
        "embed_code": str(r.get("embed_code") or ""),
        "renditions": r.get("renditions") or [],
        "created_at": str(r.get("created_at") or ""),
        "updated_at": str(r.get("updated_at") or ""),
    }
    return _video_gql(payload)


@strawberry.type
class AssignmentsQuery:
    @strawberry.field
    async def assignments(
        self, info: strawberry.Info, class_id: strawberry.ID | None = None,
        limit: int = 100, offset: int = 0,
    ) -> list[AssignmentGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().assignments(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    limit=limit, offset=offset, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_assignment(r) for r in rows_gw]
        where = "TRUE"
        params: dict[str, object] = {"lim": max(1, min(limit, 500)), "off": max(0, offset)}
        if class_id:
            where = "class_id = :cid"
            params["cid"] = str(class_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_assignments(conn, where, params)
        return [
            AssignmentGql(
                id=strawberry.ID(str(r[0])),
                class_id=strawberry.ID(str(r[1])),
                subject_id=strawberry.ID(str(r[2])) if r[2] else None,
                title=r[3],
                description=r[4],
                due_at=r[5].isoformat() if r[5] else None,
                max_score=float(r[6]),
                status=r[7],
                attachment_url=r[8],
            )
            for r in rows
        ]
    @strawberry.field
    async def student_assignments(
        self, info: strawberry.Info, student_id: strawberry.ID
    ) -> list[StudentAssignmentGql]:
        """Daftar tugas satu siswa + status kumpulnya.

        Wali hanya anaknya sendiri; siswa hanya dirinya; staf sekolah
        (dalam cakupan sekolah yang ter-pin RLS) bebas melihat.
        """
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().student_assignments(
                    token=ctx._token() or "", student_id=str(student_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_student_assignment(r) for r in rows_gw]
        roles = set(access.roles)
        engine = ctx.db
        if "parent" in roles and not (access.has_org_role or roles & {"principal", "teacher", "staff", "it"}):
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                child_ids = {str(r[0]) for r in await repo.fetch_child_student_ids(_c, str(access.user_id))}
            if str(student_id) not in child_ids:
                raise GraphQLError("student not linked to this guardian", extensions={"code": "FORBIDDEN"})
        elif "student" in roles and not (access.has_org_role or roles & {"principal", "teacher", "staff", "it"}):
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                mine = await repo.fetch_student_id_by_user_id(_c, str(access.user_id))
            if mine is None or str(mine) != str(student_id):
                raise GraphQLError("student can only view own assignments", extensions={"code": "FORBIDDEN"})
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_student_assignments(conn, str(student_id))
        return [
            StudentAssignmentGql(
                id=strawberry.ID(str(r[0])), title=r[1], description=r[2],
                due_at=r[3].isoformat() if r[3] else None, max_score=float(r[4]), status=r[5],
                submitted=r[6] is not None,
                score=float(r[7]) if r[7] is not None else None, feedback=r[8],
                submitted_at=r[9].isoformat() if r[9] else None,
            )
            for r in rows
        ]

    @strawberry.field
    async def assignment_submissions(
        self, info: strawberry.Info, assignment_id: strawberry.ID
    ) -> list[SubmissionGql]:
        """Teacher view: all submissions for one assignment (US-34 grading queue).
        Students calling this see only their own row (US-35 privacy)."""
        from datetime import timezone as _tz

        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().assignment_submissions(
                    token=ctx._token() or "", assignment_id=str(assignment_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_submission(r) for r in rows_gw]
        engine = ctx.db
        roles = set(access.roles)
        staffish = {"principal", "teacher", "finance", "librarian", "staff", "it"}
        allowed_ids: list[str] | None = None
        if not (access.has_org_role or roles & staffish):
            if "student" in roles:
                async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                    mine_only = await repo.fetch_student_id_by_user_id(_c, str(access.user_id))
                    allowed_ids = [str(mine_only)] if mine_only else ["__none__"]
            elif "parent" in roles:
                # Parent hanya melihat submission anak-anaknya sendiri.
                async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                    child_ids = await repo.fetch_child_student_ids(_c, str(access.user_id))
                    allowed_ids = [str(r[0]) for r in child_ids] or ["__none__"]
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            a = await repo.fetch_assignment_school_and_due(conn, str(assignment_id))
            if a is None or uuid.UUID(str(a[0])) not in access.accessible_schools:
                raise GraphQLError("assignment not found/out of scope", extensions={"code": "NOT_FOUND"})
            if allowed_ids is None:
                rows = await repo.list_assignment_submissions(conn, str(assignment_id), None)
            else:
                rows = []
                for sid in allowed_ids:
                    rows.extend(await repo.list_assignment_submissions(conn, str(assignment_id), sid))
            due = a[1]
        out: list[SubmissionGql] = []
        for r in rows:
            sub_at = r[7]
            late = bool(due and sub_at and (
                (due.replace(tzinfo=_tz.utc) if due.tzinfo is None else due) <
                (sub_at.replace(tzinfo=_tz.utc) if sub_at.tzinfo is None else sub_at)))
            out.append(SubmissionGql(
                id=strawberry.ID(str(r[0])), assignment_id=assignment_id,
                student_id=strawberry.ID(str(r[1])), student_name=r[2],
                content=r[3], attachment_url=r[4],
                score=float(r[5]) if r[5] is not None else None, feedback=r[6],
                late=late, submitted_at=sub_at.isoformat() if sub_at else "",
                graded_at=r[8].isoformat() if r[8] else None,
            ))
        return out
    @strawberry.field
    async def my_submissions(
        self, info: strawberry.Info, assignment_id: strawberry.ID | None = None
    ) -> list[SubmissionGql]:
        """Student view: own submissions only (US-35)."""
        from datetime import timezone as _tz

        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().my_submissions(
                    token=ctx._token() or "",
                    assignment_id=str(assignment_id) if assignment_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_submission(r) for r in rows_gw]
        engine = ctx.db
        params: dict[str, Any] = {"u": str(access.user_id)}
        where = "st.user_id = :u"
        if assignment_id:
            where += " AND s.assignment_id = :a"
            params["a"] = str(assignment_id)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_my_submissions(conn, where, params)
        out: list[SubmissionGql] = []
        for r in rows:
            due, sub_at = r[10], r[8]
            late = bool(due and sub_at and (
                (due.replace(tzinfo=_tz.utc) if due.tzinfo is None else due) <
                (sub_at.replace(tzinfo=_tz.utc) if sub_at.tzinfo is None else sub_at)))
            out.append(SubmissionGql(
                id=strawberry.ID(str(r[0])), assignment_id=strawberry.ID(str(r[1])),
                student_id=strawberry.ID(str(r[2])), student_name=r[3],
                content=r[4], attachment_url=r[5],
                score=float(r[6]) if r[6] is not None else None, feedback=r[7],
                late=late, submitted_at=sub_at.isoformat() if sub_at else "",
                graded_at=r[9].isoformat() if r[9] else None,
            ))
        return out
    @strawberry.field
    async def materials(self, info: strawberry.Info, class_id: strawberry.ID | None = None) -> list[MaterialGql]:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().materials(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            base_gw = _api_base_from_ctx(ctx)
            return [_gw_material(r, base_gw) for r in rows_gw]
        where = "TRUE"
        params: dict[str, str] = {}
        if class_id:
            where = "class_id = :cid"
            params["cid"] = str(class_id)
        base = _api_base_from_ctx(ctx)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_materials(conn, where, params)
            att_by: dict[str, list[dict[str, Any]]] = {}
            mids = [str(r["id"]) for r in rows]
            if mids:
                for a in await repo.list_material_attachments(conn, mids):
                    att_by.setdefault(str(a["material_id"]), []).append(a)
        return [
            MaterialGql(
                id=strawberry.ID(str(r["id"])), class_id=strawberry.ID(str(r["class_id"])),
                subject_id=strawberry.ID(str(r["subject_id"])) if r["subject_id"] else None,
                teacher_id=strawberry.ID(str(r["teacher_id"])), title=r["title"],
                description=r["description"], url=r["url"],
                created_at=r["created_at"].isoformat() if r["created_at"] else "",
                video_id=strawberry.ID(str(r["video_id"])) if r.get("video_id") else None,
                attachments=[_material_attachment_gql(a, base) for a in att_by.get(str(r["id"]), [])],
            )
            for r in rows
        ]
    @strawberry.field
    async def learning_videos(
        self, info: strawberry.Info, class_id: strawberry.ID | None = None,
        status: str | None = None,
    ) -> list[LearningVideoGql]:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().learning_videos(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    status=status,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_video(r) for r in rows_gw]
        clauses = ["TRUE"]
        params: dict[str, str] = {}
        if class_id:
            clauses.append("class_id = :cid")
            params["cid"] = str(class_id)
        if status:
            clauses.append("status = :st")
            params["st"] = status.strip().lower()
        where = " AND ".join(clauses)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_learning_videos(conn, where, params)
        base = _api_base_from_ctx(ctx)
        subdomain = await _subdomain_for(access)
        return [
            _video_gql(serialize_video_row(r, base_url=base, subdomain=subdomain))
            for r in rows
        ]
    @strawberry.field
    async def learning_video(self, info: strawberry.Info, id: strawberry.ID) -> LearningVideoGql | None:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                row_gw = await AcademicServiceGateway().learning_video(
                    token=ctx._token() or "", video_id=str(id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                if exc.code == "NOT_FOUND":
                    return None
                raise _gw_error(exc) from exc
            if not row_gw:
                return None
            return _gw_video(row_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_learning_video(conn, str(id))
        if row is None:
            return None
        base = _api_base_from_ctx(ctx)
        subdomain = await _subdomain_for(access)
        return _video_gql(serialize_video_row(row, base_url=base, subdomain=subdomain))


@strawberry.type
class AssignmentsMutation:
    @strawberry.mutation
    async def create_assignment(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID | None,
        class_id: strawberry.ID,
        title: str,
        description: str | None = None,
        subject_id: strawberry.ID | None = None,
        due_at: str | None = None,
        max_score: float = 100.0,
        attachment_url: str | None = None,
    ) -> AssignmentGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if attachment_url and (".." in attachment_url or "/materials/" not in attachment_url):
            raise GraphQLError("Lampiran tugas tidak valid", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_assignment(
                    token=ctx._token() or "", class_id=str(class_id), title=title,
                    school_id=str(school_id) if school_id else None,
                    description=description,
                    subject_id=str(subject_id) if subject_id else None,
                    due_at=due_at, max_score=max_score, attachment_url=attachment_url,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_assignment(created_gw)
        aid = uuid.uuid4()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cls = await repo.fetch_class_school_id(conn, str(class_id))
            if cls is None or uuid.UUID(str(cls[0])) not in access.accessible_schools:
                raise GraphQLError("class not found/out of scope", extensions={"code": "NOT_FOUND"})
            sc = str(school_id) if school_id else str(cls[0])
            if uuid.UUID(sc) not in access.accessible_schools:
                raise GraphQLError("school out of scope", extensions={"code": "PERMISSION_DENIED"})
            await repo.insert_assignment(
                conn, str(aid), sc, str(class_id),
                str(subject_id) if subject_id else None, str(access.user_id),
                title, description,
                datetime.fromisoformat(due_at) if due_at else None, max_score,
                attachment_url,
            )
            # Notifikasi nyata ke siswa kelas yang punya akun.
            push_subs: list[dict[str, Any]] = []
            try:
                await repo.insert_assignment_notifications(
                    conn, str(access.organization_id), sc, f"Tugas baru: {title}",
                    f"{description or 'Ada tugas baru untuk kelas Anda.'}",
                    f"/assignments/{aid}", str(class_id),
                )
                push_subs = await repo.fetch_assignment_push_subscriptions(conn, str(class_id))
                await conn.commit()
            except Exception:
                pass
        schedule_push(push_subs, f"Tugas baru: {title}", description or "Ada tugas baru untuk kelas Anda.", f"/assignments/{aid}")
        return AssignmentGql(
            id=strawberry.ID(str(aid)),
            class_id=class_id,
            subject_id=subject_id,
            title=title,
            description=description,
            due_at=due_at,
            max_score=max_score,
            status="published",
            attachment_url=attachment_url,
        )
    @strawberry.mutation
    async def submit_assignment(
        self, info: strawberry.Info, assignment_id: strawberry.ID,
        content: str | None = None, attachment_url: str | None = None,
    ) -> SubmissionGql:
        """US-35: student submits (text and/or attachment URL). Late flag is
        automatic; graded submissions are read-only (US-35 AC4)."""
        from datetime import datetime as _dt
        from datetime import timezone as _tz

        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token():
            try:
                submitted_gw = await AcademicServiceGateway().submit_assignment(
                    token=ctx._token() or "", assignment_id=str(assignment_id),
                    content=content, attachment_url=attachment_url,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_submission(submitted_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            me = await repo.fetch_student_by_user_id(conn, str(access.user_id))
            if me is None:
                raise GraphQLError(
                    "only enrolled students can submit", extensions={"code": "PERMISSION_DENIED"})
            a = await repo.fetch_assignment_for_submission(conn, str(assignment_id))
            if a is None or uuid.UUID(str(a[0])) not in access.accessible_schools:
                raise GraphQLError("assignment not found/out of scope", extensions={"code": "NOT_FOUND"})
            enr = await repo.fetch_enrollment_active(conn, str(me[0]), str(a[1]))
            if not enr:
                raise GraphQLError(
                    "not enrolled in this assignment's class", extensions={"code": "PERMISSION_DENIED"})
            if not (content or "").strip() and not (attachment_url or "").strip():
                raise GraphQLError("content or attachment required", extensions={"code": "BAD_REQUEST"})
            prev = await repo.fetch_previous_submission(conn, str(assignment_id), str(me[0]))
            if prev is not None and prev[1] is not None:
                raise GraphQLError(
                    "already graded — read-only", extensions={"code": "CONFLICT"})
            now = _dt.now(_tz.utc)
            late = bool(a[2] and (a[2].replace(tzinfo=_tz.utc) if a[2].tzinfo is None else a[2]) < now)
            if prev is None:
                sid = uuid.uuid4()
                await repo.insert_assignment_submission(
                    conn, str(sid), str(a[0]), str(assignment_id), str(me[0]),
                    (content or None), (attachment_url or None), now,
                )
            else:
                sid = prev[0]
                await repo.update_assignment_submission(
                    conn, str(sid), (content or None), (attachment_url or None), now,
                )
            await conn.commit()
        return SubmissionGql(
            id=strawberry.ID(str(sid)), assignment_id=assignment_id,
            student_id=strawberry.ID(str(me[0])), student_name=str(me[1]),
            content=content or None, attachment_url=attachment_url or None,
            score=None, feedback=None, late=late, submitted_at=now.isoformat(), graded_at=None,
        )
    @strawberry.mutation
    async def grade_submission(
        self, info: strawberry.Info, submission_id: strawberry.ID,
        score: float, feedback: str | None = None,
    ) -> SubmissionGql:
        """Teacher grades a submission (US-34/35, E4). Capped at assignment max_score."""
        from datetime import datetime as _dt
        from datetime import timezone as _tz
        from decimal import ROUND_HALF_UP as _RH
        from decimal import Decimal as _Dec

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                graded_gw = await AcademicServiceGateway().grade_submission(
                    token=ctx._token() or "", submission_id=str(submission_id),
                    score=score, feedback=feedback,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_submission(graded_gw)
        engine = ctx.db
        now = _dt.now(_tz.utc)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_submission_for_grading(conn, str(submission_id))
            if row is None or uuid.UUID(str(row[0])) not in access.accessible_schools:
                raise GraphQLError("submission not found/out of scope", extensions={"code": "NOT_FOUND"})
            cap = float(row[6] or 100.0)
            if score < 0 or score > cap:
                raise GraphQLError(
                    f"score out of range 0–{cap:g}", extensions={"code": "BAD_REQUEST"})
            rounded = float((_Dec(str(score)).quantize(_Dec("0.1"), rounding=_RH)))
            await repo.update_submission_grade(
                conn, str(submission_id), rounded, feedback, now, str(access.user_id),
            )
            await conn.commit()
            due = row[7]
            late = bool(due and (due.replace(tzinfo=_tz.utc) if due.tzinfo is None else due) < (row[5].replace(tzinfo=_tz.utc) if row[5] and row[5].tzinfo is None else row[5] or now))
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="submission.grade", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(row[0])),
                     entity_type="assignment_submissions", entity_id=uuid.UUID(str(submission_id)),
                     after={"score": rounded})
        return SubmissionGql(
            id=submission_id, assignment_id=strawberry.ID(str(row[1])),
            student_id=strawberry.ID(str(row[2])), student_name=str(row[8]),
            content=row[3], attachment_url=row[4], score=rounded, feedback=feedback,
            late=late, submitted_at=row[5].isoformat() if row[5] else now.isoformat(),
            graded_at=now.isoformat(),
        )
    @strawberry.mutation
    async def create_material(
        self, info: strawberry.Info, class_id: strawberry.ID, title: str,
        description: str | None = None, url: str | None = None, subject_id: strawberry.ID | None = None,
        video_id: strawberry.ID | None = None,
        attachments: list[MaterialAttachmentInput] | None = None,
    ) -> MaterialGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_material(
                    token=ctx._token() or "", class_id=str(class_id), title=title,
                    description=description, url=url,
                    subject_id=str(subject_id) if subject_id else None,
                    video_id=str(video_id) if video_id else None,
                    attachments=[
                        {
                            "key": a.key, "name": a.name, "mime": a.mime, "size": a.size,
                        }
                        for a in (attachments or [])
                    ],
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_material(created_gw, _api_base_from_ctx(ctx))
        if not title.strip():
            raise GraphQLError("Judul materi wajib diisi", extensions={"code": "BAD_REQUEST"})
        mid = uuid.uuid4()
        now = datetime.now(timezone.utc)
        # Validasi lampiran ke MinIO (file harus benar-benar ada di prefix materials/).
        validated_atts: list[MaterialAttachmentInput] = []
        key_re = re.compile(r"^materials/[a-f0-9]{32}\.[a-z0-9]{1,8}$")
        from app.core.config import settings as _settings
        max_att = _settings().material_max_upload_mb * 1024 * 1024
        for att in attachments or []:
            key = (att.key or "").strip()
            if not key_re.match(key) or ".." in key:
                raise GraphQLError("Lampiran materi tidak valid", extensions={"code": "BAD_REQUEST"})
            try:
                exists = await asyncio.to_thread(get_storage().exists, key)
            except Exception:  # noqa: BLE001
                exists = False
            if not exists:
                raise GraphQLError("File lampiran materi tidak ditemukan", extensions={"code": "BAD_REQUEST"})
            validated_atts.append(MaterialAttachmentInput(
                key=key,
                name=(att.name or "lampiran").strip()[:255] or "lampiran",
                mime=(att.mime or "application/octet-stream").strip().lower()[:120] or "application/octet-stream",
                size=max(0, min(int(att.size or 0), max_att)),
            ))
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cls = await repo.fetch_class_school_id(conn, str(class_id))
            if cls is None or uuid.UUID(str(cls[0])) not in access.accessible_schools:
                raise GraphQLError("class not found/out of scope", extensions={"code": "NOT_FOUND"})
            if video_id:
                vrow = await repo.fetch_learning_video_school_id(conn, str(video_id))
                if vrow is None or str(vrow[1]) != str(cls[0]):
                    raise GraphQLError("video tidak ditemukan di sekolah ini", extensions={"code": "NOT_FOUND"})
            await repo.insert_material(
                conn, str(mid), str(cls[0]), str(class_id), str(subject_id) if subject_id else None,
                str(access.user_id), title.strip(), (description or "").strip() or None,
                (url or "").strip() or None, now,
                str(video_id) if video_id else None,
            )
            att_gql_rows: list[dict[str, Any]] = []
            for vatt in validated_atts:
                aid = uuid.uuid4()
                await repo.insert_material_attachment(
                    conn, str(aid), str(cls[0]), str(mid), vatt.key,
                    vatt.name, vatt.mime, vatt.size,
                )
                att_gql_rows.append({
                    "id": aid, "key": vatt.key, "name": vatt.name,
                    "mime": vatt.mime, "size_bytes": vatt.size,
                })
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="material.create", actor_user_id=access.user_id, organization_id=access.organization_id,
                     entity_type="class_materials", entity_id=mid, after={"title": title.strip()})
        base = _api_base_from_ctx(ctx)
        return MaterialGql(
            id=strawberry.ID(str(mid)), class_id=class_id,
            subject_id=subject_id, teacher_id=strawberry.ID(str(access.user_id)),
            title=title.strip(), description=(description or "").strip() or None,
            url=(url or "").strip() or None, created_at=now.isoformat(),
            video_id=video_id,
            attachments=[_material_attachment_gql(a, base) for a in att_gql_rows],
        )
    @strawberry.mutation
    async def delete_material(self, info: strawberry.Info, material_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().delete_material(
                    token=ctx._token() or "", material_id=str(material_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        keys: list[str] = []
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.list_material_attachment_keys(conn, str(material_id))
            keys = [str(r[0]) for r in rows]
            await repo.delete_material_attachments(conn, str(material_id))
            await repo.delete_material(conn, str(material_id))
            await conn.commit()
        for key in keys:
            if key.startswith("materials/"):
                try:
                    await asyncio.to_thread(get_storage().delete, key)
                except Exception:  # noqa: BLE001
                    pass
        return True
    @strawberry.mutation
    async def update_learning_video(
        self, info: strawberry.Info, id: strawberry.ID, title: str | None = None,
        description: str | None = None,
    ) -> LearningVideoGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                updated_gw = await AcademicServiceGateway().update_learning_video(
                    token=ctx._token() or "", video_id=str(id),
                    title=title, description=description,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_video(updated_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_learning_video(conn, str(id))
            if row is None:
                raise GraphQLError("Video tidak ditemukan", extensions={"code": "NOT_FOUND"})
            new_title = title.strip() if title is not None and title.strip() else row["title"]
            if len(new_title) > 200:
                raise GraphQLError("Judul video maksimal 200 karakter", extensions={"code": "BAD_REQUEST"})
            new_desc = description.strip() if description is not None else row["description"]
            await repo.update_learning_video(
                conn, str(id), new_title, (new_desc or "").strip() or None,
            )
            await conn.commit()
            updated = await repo.fetch_learning_video(conn, str(id))
        base = _api_base_from_ctx(ctx)
        subdomain = await _subdomain_for(access)
        return _video_gql(serialize_video_row(updated, base_url=base, subdomain=subdomain))
    @strawberry.mutation
    async def delete_learning_video(self, info: strawberry.Info, id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().delete_learning_video(
                    token=ctx._token() or "", video_id=str(id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_learning_video_id(conn, str(id))
            if row is None:
                return False
            await repo.clear_material_video(conn, str(id))
            await repo.delete_learning_video(conn, str(id))
            await conn.commit()
        try:
            await asyncio.to_thread(
                get_storage().delete_prefix, f"videos/{access.organization_id}/{id}/"
            )
        except Exception:  # noqa: BLE001
            pass
        return True
