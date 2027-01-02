from __future__ import annotations

import uuid
from collections.abc import Awaitable, Callable
from datetime import date, datetime, timezone
from typing import Any, cast

import strawberry
from graphql import GraphQLError

from app.domains.tenant.services.scope import pinned_session
from app.features.communications.api.helpers import (  # noqa: F401
    _ensure_room_access,
    _is_org_admin,
    _room_member_ids,
    _room_title,
    _validate_chat_attachment,
)
from app.features.communications.api.types import (  # noqa: F401
    AnnouncementGql,
    ChatAttachmentGql,
    ChatAttachmentInput,
    ChatMemberInput,
    ChatMessageGql,
    ChatRoomGql,
    ChatRoomItemGql,
    ChatRoomMemberGql,
    ChatSearchHitGql,
    DashboardSummaryType,
    NotificationType,
    SearchHitType,
)
from app.features.communications.infrastructure import repository
from app.gateway.adapters import CommunicationServiceGateway, MessagingServiceGateway
from app.gateway.config import domain_enabled
from app.services.config import ConfigContext, make_service
from app.services.config_repo import SqlConfigRepo
from app.services.push import schedule_push
from app.shared.academic_context import (
    AcademicContextError,
    attendance_href,
    compute_next_lesson,
    context_period_bounds,
    resolve_academic_context,
    slot_row_to_lesson,
)
from app.shared.context import TenantContext
from app.shared.errors import AppError


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_notification(r: dict[str, Any]) -> NotificationType:
    return NotificationType(
        id=strawberry.ID(str(r["id"])),
        title=str(r.get("title") or ""),
        body=str(r.get("body") or ""),
        category=str(r.get("category") or "general"),
        link=r.get("link") or None,
        is_read=bool(r.get("is_read")),
        created_at=str(r.get("created_at") or ""),
    )


def _gw_announcement(r: dict[str, Any]) -> AnnouncementGql:
    return AnnouncementGql(
        id=strawberry.ID(str(r["id"])),
        title=str(r.get("title") or ""),
        body=str(r.get("body") or ""),
        audience=str(r.get("audience") or "all"),
        is_pinned=bool(r.get("is_pinned")),
        published_at=str(r.get("published_at") or ""),
        school_id=strawberry.ID(str(r["school_id"])) if r.get("school_id") else None,
        class_id=strawberry.ID(str(r["class_id"])) if r.get("class_id") else None,
    )


def _gw_member(r: dict[str, Any]) -> "ChatRoomMemberGql":
    return ChatRoomMemberGql(
        user_id=strawberry.ID(str(r.get("user_id") or "")),
        name=str(r.get("name") or ""),
        role=str(r.get("role") or ""),
        photo_url=r.get("photo_url") or None,
        joined_at=str(r.get("joined_at") or ""),
    )


def _gw_chat_room(r: dict[str, Any]) -> "ChatRoomItemGql":
    last_raw = r.get("last_message")
    last: dict[str, Any] = dict(last_raw) if isinstance(last_raw, dict) else {}
    return ChatRoomItemGql(
        id=strawberry.ID(str(r.get("id") or "")),
        room_type=str(r.get("type") or r.get("room_type") or "group"),
        name=str(r.get("name") or ""),
        title=str(r.get("title") or ""),
        members=[_gw_member(m) for m in (r.get("members") or [])],
        created_by=strawberry.ID(str(r.get("created_by") or "")),
        created_at=str(r.get("created_at") or ""),
        updated_at=str(r.get("updated_at") or ""),
        unread_count=int(r.get("unread_count") or 0),
        last_message_body=str(last.get("body") or "") or None,
        last_message_at=str(last.get("created_at") or "") or None,
    )


def _gw_chat_attachment(r: dict[str, Any]) -> ChatAttachmentGql:
    return ChatAttachmentGql(
        id=strawberry.ID(str(r.get("id") or "")),
        url=str(r.get("url") or ""),
        name=str(r.get("name") or ""),
        mime=str(r.get("mime") or ""),
        size=int(r.get("size") or 0),
    )


def _gw_chat_message(r: dict[str, Any]) -> ChatMessageGql:
    return ChatMessageGql(
        id=strawberry.ID(str(r.get("id") or "")),
        room_id=strawberry.ID(str(r.get("room_id") or "")),
        sender_user_id=strawberry.ID(str(r.get("sender_user_id") or "")),
        sender_name=str(r.get("sender_name") or "Pengguna"),
        sender_role=str(r.get("sender_role") or ""),
        sender_photo_url=r.get("sender_photo_url") or None,
        body=str(r.get("body") or ""),
        created_at=str(r.get("created_at") or ""),
        mine=bool(r.get("mine")),
        attachments=[_gw_chat_attachment(a) for a in (r.get("attachments") or [])],
    )


def _gw_chat_hit(r: dict[str, Any]) -> "ChatSearchHitGql":
    return ChatSearchHitGql(
        id=strawberry.ID(str(r.get("id") or "")),
        kind=str(r.get("kind") or ""),
        room_id=strawberry.ID(str(r.get("room_id") or "")),
        title=str(r.get("title") or ""),
        body=str(r.get("body") or ""),
        sender_id=strawberry.ID(str(r["sender_id"])) if r.get("sender_id") else None,
        sender_name=r.get("sender_name") or None,
        created_at=str(r.get("created_at") or ""),
    )


@strawberry.type
class CommunicationsQuery:
    @strawberry.field
    async def notifications(
        self, info: strawberry.Info, unread_only: bool = False
    ) -> list[NotificationType]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("messaging") and ctx._token():
            try:
                rows_gw = await MessagingServiceGateway().notifications(
                    token=ctx._token() or "", unread_only=unread_only,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_notification(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repository.fetch_notifications(conn, str(access.user_id), unread_only)
        return [
            NotificationType(
                id=strawberry.ID(str(r[0])),
                title=r[1],
                body=r[2],
                category=r[3],
                link=r[4],
                is_read=bool(r[5]),
                created_at=r[6].isoformat(),
            )
            for r in rows
        ]
    @strawberry.field
    async def dashboard_summary(self, info: strawberry.Info) -> DashboardSummaryType:
        ctx = info.context
        access = await ctx.authenticate()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            students_cnt = await repository.count_students(conn)
            teachers_cnt = await repository.count_teachers(conn)
            classes_cnt = await repository.count_classes(conn)
            schools_cnt = await repository.count_schools(conn)
            bills_row = await repository.fetch_unpaid_bills_aggregate(conn)
            unread_cnt = await repository.count_unread_notifications(conn, str(access.user_id))
        return DashboardSummaryType(
            total_students=int(students_cnt),
            total_teachers=int(teachers_cnt),
            total_classes=int(classes_cnt),
            total_schools=int(schools_cnt),
            unpaid_bills_count=int(bills_row[0]) if bills_row else 0,
            unpaid_bills_total=int(bills_row[1]) if bills_row else 0,
            unread_notifications=int(unread_cnt),
        )
    @strawberry.field
    async def global_search(self, info: strawberry.Info, q: str) -> list[SearchHitType]:
        ctx = info.context
        access = await ctx.authenticate()
        term = f"%{q.strip()}%"
        if len(q.strip()) < 2:
            return []
        hits: list[SearchHitType] = []
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            s_rows = await repository.search_students(conn, term)
            for r in s_rows:
                hits.append(SearchHitType(entity="student", id=strawberry.ID(str(r[0])), title=r[1], subtitle=r[2]))
            c_rows = await repository.search_classes(conn, term)
            for r in c_rows:
                hits.append(SearchHitType(entity="class", id=strawberry.ID(str(r[0])), title=r[1], subtitle="Kelas"))
            sub_rows = await repository.search_subjects(conn, term)
            for r in sub_rows:
                hits.append(SearchHitType(entity="subject", id=strawberry.ID(str(r[0])), title=r[1], subtitle=r[2]))
        return hits
    @strawberry.field
    async def announcements(self, info: strawberry.Info) -> list[AnnouncementGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("messaging") and ctx._token():
            try:
                rows_gw = await MessagingServiceGateway().announcements(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_announcement(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await repository.fetch_announcements(conn)
            # Audience adalah batasan privasi + hierarki: tiap level hanya
            # melihat audiensnya ke bawah (+ 'all'); org-level melihat semua.
            roles = set(access.roles)
            org_level = access.has_org_role

            teacher_classes: set[str] = set()
            student_classes: set[str] = set()
            children_classes: set[str] = set()
            if not org_level and any(r[7] is not None for r in rows):
                if "teacher" in roles:
                    teacher_classes = {
                        str(r[0]) for r in await repository.fetch_teacher_class_ids(conn, str(access.user_id))
                    }
                if "student" in roles:
                    sid = await repository.fetch_student_id_by_user_id(conn, str(access.user_id))
                    if sid:
                        student_classes = {
                            str(r[0]) for r in await repository.fetch_student_class_ids(conn, str(sid))
                        }
                if "parent" in roles:
                    children_classes = {
                        str(r[0]) for r in await repository.fetch_children_class_ids(conn, str(access.user_id))
                    }

        def _visible(r: Any) -> bool:
            aud = str(r[3]).lower()
            if not org_level:
                allowed = {"all"}
                if roles & {"principal", "admin"}:
                    allowed |= {"school_admin", "staff", "student", "parent"}
                if "teacher" in roles:
                    allowed |= {"staff", "teacher", "student", "parent"}
                if roles & {"finance", "librarian", "staff", "it"}:
                    allowed |= {"staff"}
                if "student" in roles:
                    allowed.add("student")
                if "parent" in roles:
                    allowed.add("parent")
                if aud not in allowed:
                    return False
                if r[6] is not None and uuid.UUID(str(r[6])) not in access.accessible_schools:
                    return False
                if r[7] is not None:
                    cid = str(r[7])
                    if aud == "student" and "student" in roles and cid not in student_classes:
                        return False
                    if aud == "parent" and "parent" in roles and cid not in children_classes:
                        return False
                    if aud in {"student", "parent"} and "teacher" in roles and cid not in teacher_classes:
                        return False
            return True

        rows = [r for r in rows if _visible(r)]
        return [
            AnnouncementGql(
                id=strawberry.ID(str(r[0])),
                title=r[1],
                body=r[2],
                audience=r[3],
                is_pinned=bool(r[4]),
                published_at=r[5].isoformat(),
                school_id=strawberry.ID(str(r[6])) if r[6] else None,
                class_id=strawberry.ID(str(r[7])) if r[7] else None,
            )
            for r in rows
        ]
    @strawberry.field
    async def class_chat_rooms(self, info: strawberry.Info) -> list[ChatRoomGql]:
        ctx = info.context
        access = await ctx.authenticate()
        me = str(access.user_id)
        roles = set(access.roles)
        entries: list[tuple[Any, ...]] = []  # (class_id, class_name, school_id, audience, child_name)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            if "teacher" in roles or access.has_org_role or "principal" in roles:
                rows = await repository.fetch_teacher_chat_classes(
                    conn, me, [str(s) for s in access.accessible_schools],
                    access.has_org_role or "principal" in roles,
                )
                for r in rows:
                    entries.append((str(r[0]), r[1], str(r[2]), "parent", None))
                    entries.append((str(r[0]), r[1], str(r[2]), "student", None))
            if "student" in roles:
                rows = await repository.fetch_student_chat_classes(conn, me)
                for r in rows:
                    entries.append((str(r[0]), r[1], str(r[2]), "student", None))
            if "parent" in roles:
                rows = await repository.fetch_parent_chat_classes(conn, me)
                for r in rows:
                    entries.append((str(r[0]), r[1], str(r[2]), "parent", r[3]))
            seen = set()
            out: list[ChatRoomGql] = []
            for class_id, class_name, school_id, audience, child_name in entries:
                key = (class_id, audience)
                if key in seen:
                    continue
                seen.add(key)
                room = await repository.upsert_chat_room(
                    conn, str(uuid.uuid4()), str(access.organization_id), school_id, class_id, audience,
                )
                last = await repository.fetch_room_last_message(conn, str(room))
                unread = await repository.count_room_unread(conn, str(room), me)
                label = "Orang Tua" if audience == "parent" else "Siswa"
                out.append(ChatRoomGql(
                    id=strawberry.ID(str(room)), class_id=strawberry.ID(class_id), class_name=class_name,
                    audience=audience, title=f"{class_name} · {label}", child_name=child_name,
                    unread_count=int(unread),
                    last_message=(last[0][:120] if last and last[0] else None),
                    last_message_at=last[1].isoformat() if last and last[1] else None,
                ))
            await conn.commit()
        out.sort(key=lambda r: (r.last_message_at or ""), reverse=True)
        return out
    @strawberry.field
    async def class_chat_messages(
        self, info: strawberry.Info, room_id: strawberry.ID, before: str | None = None, limit: int = 50
    ) -> list[ChatMessageGql]:
        ctx = info.context
        access = await ctx.authenticate()
        me = str(access.user_id)
        lim = max(1, min(100, int(limit or 50)))
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            room = await _ensure_room_access(conn, access, str(room_id))
            rows = await repository.fetch_class_chat_messages(conn, str(room["id"]), before, lim)
            rows = list(reversed(rows))
            att_map: dict[str, list[ChatAttachmentGql]] = {}
            if rows:
                att_rows = await repository.fetch_message_attachments(conn, [str(r[0]) for r in rows])
                for ar in att_rows:
                    att_map.setdefault(str(ar[0]), []).append(ChatAttachmentGql(
                        id=strawberry.ID(str(ar[1])), url=ar[2], name=ar[3], mime=ar[4], size=int(ar[5] or 0),
                    ))
        return [
            ChatMessageGql(
                id=strawberry.ID(str(r[0])), room_id=strawberry.ID(str(r[1])),
                sender_user_id=strawberry.ID(str(r[2])), sender_name=r[3] or "Pengguna",
                sender_role=r[6], sender_photo_url=r[7], body=r[4], created_at=r[5].isoformat(), mine=str(r[2]) == me,
                attachments=att_map.get(str(r[0]), []),
            )
            for r in rows
        ]
    @strawberry.field
    async def class_chat_unread(self, info: strawberry.Info) -> int:
        # Runtime: strawberry leaves the plain function on the class (the
        # StrawberryField lives only in __strawberry_definition__), so
        # self.class_chat_rooms is a bound method; cast restores that type.
        rooms = await cast(
            Callable[[strawberry.Info], Awaitable[list[ChatRoomGql]]],
            self.class_chat_rooms,
        )(info)
        return sum(r.unread_count for r in rooms)

    @strawberry.field
    async def rooms(self, info: strawberry.Info, limit: int | None = None) -> list[ChatRoomItemGql]:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            return []
        try:
            rows_gw = await CommunicationServiceGateway().rooms(
                token=ctx._token() or "", limit=limit, request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return [_gw_chat_room(r) for r in rows_gw]

    @strawberry.field
    async def room(self, info: strawberry.Info, room_id: strawberry.ID) -> ChatRoomItemGql:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row_gw = await CommunicationServiceGateway().room(
                token=ctx._token() or "", room_id=str(room_id), request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        if not row_gw:
            raise GraphQLError("Room tidak ditemukan", extensions={"code": "NOT_FOUND"})
        return _gw_chat_room(row_gw)

    @strawberry.field
    async def messages(
        self,
        info: strawberry.Info,
        room_id: strawberry.ID,
        before: str | None = None,
        limit: int | None = None,
    ) -> list[ChatMessageGql]:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            return []
        try:
            rows_gw = await CommunicationServiceGateway().messages(
                token=ctx._token() or "", room_id=str(room_id), before=before, limit=limit,
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return [_gw_chat_message(r) for r in rows_gw]

    @strawberry.field
    async def search_messages(
        self, info: strawberry.Info, q: str, limit: int | None = None,
    ) -> list[ChatSearchHitGql]:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            return []
        try:
            rows_gw = await CommunicationServiceGateway().search(
                token=ctx._token() or "", q=q, limit=limit, request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return [_gw_chat_hit(r) for r in rows_gw]


    @strawberry.field
    async def teacher_dashboard(
        self,
        info: "strawberry.Info",
        school_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
        semester_id: strawberry.ID | None = None,
    ) -> str:
        """US-60 teacher: kelas hari ini, presensi draf, penilaian tertunda, pelajaran
        berikutnya (time-aware) + konteks akademik efektif. JSON.

        Semua filter sekolah/tahun/semester memakai satu resolusi konteks reusable
        (`resolve_academic_context`) dan ambang waktu dari config engine.
        """
        import json as _json

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        engine = ctx.db
        if engine is None:
            raise GraphQLError("database tenant belum tersedia", extensions={"code": "INTERNAL"})
        try:
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
                context = await resolve_academic_context(
                    conn,
                    organization_id=str(access.organization_id),
                    accessible_schools=access.accessible_schools,
                    school_id=str(school_id) if school_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    semester_id=str(semester_id) if semester_id else None,
                )
                cfg_svc = make_service(SqlConfigRepo(engine))
                cfg = await cfg_svc.resolve_many(
                    ConfigContext(
                        organization_id=str(access.organization_id),
                        school_id=context["school_id"],
                        user_id=str(access.user_id),
                    ),
                    [
                        "dashboard.next_lesson_lookahead_days",
                        "dashboard.next_lesson_refresh_seconds",
                        "dashboard.lesson_lead_minutes",
                        "assessment.default_passing_grade",
                    ],
                )
                lookahead_days = int(cfg["dashboard.next_lesson_lookahead_days"])
                refresh_seconds = int(cfg["dashboard.next_lesson_refresh_seconds"])
                lead_minutes = int(cfg["dashboard.lesson_lead_minutes"])
                default_passing_grade = float(cfg["assessment.default_passing_grade"])

                school = context["school_id"]
                ay = context.get("academic_year_id")
                sem = context.get("semester_id")
                dow = int(context["weekday"])

                classes_today = await repository.fetch_teacher_today_classes(
                    conn, str(access.user_id), dow, school, ay, sem
                )
                open_sessions = await repository.fetch_teacher_open_sessions(
                    conn, str(access.user_id), school, ay
                )
                day_sessions = await repository.fetch_teacher_day_sessions(
                    conn, str(access.user_id), context["today"], school
                )
                pending = await repository.fetch_teacher_pending_grading(
                    conn, str(access.user_id), school, ay
                )
                attention_rows = await repository.fetch_teacher_attention_students(
                    conn, str(access.user_id), school, default_passing_grade, ay
                )
                unread_notifications = await repository.count_unread_notifications(
                    conn, str(access.user_id)
                )
                slot_rows = await repository.fetch_teacher_next_lesson_slots(
                    conn, str(access.user_id), school, ay, sem
                )
        except AcademicContextError as exc:
            raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc

        draft_sessions = [
            {"id": str(r[0]), "class_id": str(r[1]), "class": r[2], "date": str(r[3])}
            for r in open_sessions
        ]
        session_ids: dict[tuple[str, str], str] = {}
        for ds in draft_sessions:
            session_ids[(str(ds["class_id"]), str(ds["date"]))] = str(ds["id"])

        # Status presensi per kelas hari ini: belum ada sesi / draf / selesai.
        sessions_by_pair: dict[tuple[str, str | None], Any] = {}
        sessions_by_class: dict[str, Any] = {}
        for r in day_sessions:
            cid = str(r[1])
            sid = str(r[2]) if r[2] else None
            sessions_by_pair.setdefault((cid, sid), r)
            sessions_by_class.setdefault(cid, r)

        today_payload: list[dict[str, Any]] = []
        for r in classes_today:
            cid = str(r[0])
            subj_id = str(r[2]) if r[2] else None
            sess = sessions_by_pair.get((cid, subj_id)) if subj_id else None
            if sess is None and subj_id:
                sess = sessions_by_pair.get((cid, None))
            if sess is None and not subj_id:
                sess = sessions_by_class.get(cid)
            if sess is None:
                att_status = "no_session"
                sess_id = None
            else:
                sess_id = str(sess[0])
                att_status = "done" if str(sess[3]) == "submitted" else "draft"
            today_payload.append({
                "class_id": cid,
                "class": r[1],
                "subject_id": subj_id,
                "start": str(r[3]),
                "end": str(r[4]),
                "room": r[5],
                "attendance_status": att_status,
                "session_id": sess_id,
                "attendance_href": attendance_href(cid, str(context["today"]), sess_id),
            })

        pending_payload = []
        for r in pending:
            students = int(r[3] or 0)
            graded = int(r[4] or 0)
            remaining = max(students - graded, 0)
            pending_payload.append({
                "id": str(r[0]),
                "title": r[1],
                "class": r[2],
                "students": students,
                "graded": graded,
                "remaining": remaining,
                "percent": round(graded / students * 100) if students > 0 else 0,
                "created_at": r[5].isoformat() if r[5] is not None else None,
            })

        attention_payload = [
            {
                "assessment_id": str(r[0]),
                "assessment_title": r[1],
                "subject_id": str(r[2]) if r[2] else None,
                "subject_name": r[3],
                "class_id": str(r[4]),
                "class_name": r[5],
                "student_id": str(r[6]),
                "student_name": r[7],
                "score": float(r[8]) if r[8] is not None else 0.0,
                "max_score": float(r[9]) if r[9] is not None else None,
                "passing_grade": float(r[10]) if r[10] is not None else default_passing_grade,
            }
            for r in attention_rows
        ]

        period_start, period_end = context_period_bounds(context)
        next_lesson = compute_next_lesson(
            [slot_row_to_lesson(r) for r in slot_rows],
            today=date.fromisoformat(context["today"]),
            weekday=dow,
            now_minutes=int(context["now_minutes"]),
            lookahead_days=lookahead_days,
            lead_minutes=lead_minutes,
            period_start=period_start,
            period_end=period_end,
            session_ids=session_ids,
        )
        context_json = {k: v for k, v in context.items() if k != "tzinfo"}
        return _json.dumps({
            "context": context_json,
            "today_classes": today_payload,
            "draft_sessions": draft_sessions,
            "pending_grading": pending_payload,
            "attention_students": attention_payload,
            "unread_notifications": int(unread_notifications),
            "next_lesson": next_lesson,
            "config": {
                "refresh_seconds": refresh_seconds,
                "lead_minutes": lead_minutes,
                "lookahead_days": lookahead_days,
                "passing_grade": default_passing_grade,
            },
        }, ensure_ascii=False)

    @strawberry.field
    async def student_dashboard(
        self,
        info: "strawberry.Info",
        school_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
        semester_id: strawberry.ID | None = None,
    ) -> str:
        """US-60 student: jadwal hari ini (terfilter konteks), nilai terbaru, tagihan. JSON."""
        import json as _json

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        engine = ctx.db
        if engine is None:
            raise GraphQLError("database tenant belum tersedia", extensions={"code": "INTERNAL"})
        try:
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
                context = await resolve_academic_context(
                    conn,
                    organization_id=str(access.organization_id),
                    accessible_schools=access.accessible_schools,
                    school_id=str(school_id) if school_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    semester_id=str(semester_id) if semester_id else None,
                )
                me = await repository.fetch_student_id_by_user_id(conn, str(access.user_id))
                if me is None:
                    return _json.dumps({
                        "context": {k: v for k, v in context.items() if k != "tzinfo"},
                        "schedule_today": [], "recent_grades": [], "unpaid_bills": [],
                    })
                sched = await repository.fetch_student_schedule_today(
                    conn, str(me), int(context["weekday"]), context["school_id"],
                    context.get("academic_year_id"), context.get("semester_id"),
                )
                grades = await repository.fetch_student_recent_grades(conn, str(me))
                bills = await repository.fetch_student_unpaid_bills(conn, str(me))
        except AcademicContextError as exc:
            raise GraphQLError(str(exc), extensions={"code": exc.code}) from exc
        return _json.dumps({
            "context": {k: v for k, v in context.items() if k != "tzinfo"},
            "schedule_today": [{"subject": r[1] or "—", "start": str(r[2]), "end": str(r[3]), "room": r[4]} for r in sched],
            "recent_grades": [{"title": r[0], "score": float(r[1]), "at": r[2].isoformat() if r[2] else None} for r in grades],
            "unpaid_bills": [{"title": r[0], "due": int(r[1]), "due_date": r[2].isoformat() if r[2] else None} for r in bills],
        }, ensure_ascii=False)

@strawberry.type
class CommunicationsMutation:
    @strawberry.mutation
    async def mark_notification_read(
        self, info: strawberry.Info, notification_id: strawberry.ID
    ) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("messaging") and ctx._token():
            try:
                return await MessagingServiceGateway().mark_notification_read(
                    token=ctx._token() or "", notification_id=str(notification_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repository.mark_notification_read(conn, str(notification_id), str(access.user_id))
            await conn.commit()
        return True
    @strawberry.mutation
    async def mark_all_notifications_read(self, info: strawberry.Info) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("messaging") and ctx._token():
            try:
                return await MessagingServiceGateway().mark_all_notifications_read(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repository.mark_all_notifications_read(conn, str(access.user_id))
            await conn.commit()
        return True
    @strawberry.mutation
    async def create_announcement(
        self,
        info: strawberry.Info,
        title: str,
        body: str,
        audience: str = "all",
        school_id: strawberry.ID | None = None,
        class_id: strawberry.ID | None = None,
        is_pinned: bool = False,
    ) -> AnnouncementGql:
        """Buat pengumuman dengan hierarki audiens ke bawah:

        - Yayasan (org owner/admin/treasurer) → school_admin/staff/student/parent/all
        - Admin sekolah (principal) → staff/student/parent/all dalam sekolahnya
        - Guru → student/parent khusus kelas yang diajar (class_id wajib)
        Audiens 'foundation' hanya dibuat SaaS admin via platform mutation.
        """
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("messaging") and ctx._token():
            try:
                created_gw = await MessagingServiceGateway().create_announcement(
                    token=ctx._token() or "", title=title, body=body,
                    audience=audience, school_id=str(school_id) if school_id else None,
                    class_id=str(class_id) if class_id else None,
                    is_pinned=is_pinned, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_announcement(created_gw)
        aud = (audience or "all").strip().lower()
        known = {"foundation", "school_admin", "staff", "student", "parent", "teacher", "all"}
        if aud not in known:
            raise GraphQLError("audience tidak dikenal", extensions={"code": "BAD_REQUEST"})
        if not title.strip() or not body.strip():
            raise GraphQLError("judul dan isi wajib diisi", extensions={"code": "BAD_REQUEST"})

        roles = set(access.roles)
        org_level = access.has_org_role
        is_principal = "principal" in roles
        is_teacher = "teacher" in roles
        target_school: str | None = str(school_id) if school_id else None
        target_class: str | None = str(class_id) if class_id else None

        def _forbidden(msg: str) -> GraphQLError:
            return GraphQLError(msg, extensions={"code": "FORBIDDEN"})

        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            # Validasi kelas (bila diberikan) + turunkan sekolahnya.
            if target_class:
                class_school = await repository.fetch_class_school_id(conn, target_class)
                if class_school is None:
                    raise GraphQLError("kelas tidak ditemukan", extensions={"code": "NOT_FOUND"})
                if target_school and str(class_school) != target_school:
                    raise GraphQLError("kelas tidak berada di sekolah tersebut", extensions={"code": "BAD_REQUEST"})
                target_school = str(class_school)

            if org_level:
                if aud == "foundation":
                    raise _forbidden("audiens foundation hanya dari admin SaaS")
                if target_school and uuid.UUID(target_school) not in access.accessible_schools:
                    raise _forbidden("sekolah di luar cakupan yayasan")
            elif is_principal:
                if aud not in {"staff", "student", "parent", "all"}:
                    raise _forbidden("admin sekolah hanya mengumumkan ke staf/siswa/orang tua")
                if target_school:
                    if uuid.UUID(target_school) not in access.accessible_schools:
                        raise _forbidden("sekolah di luar cakupan Anda")
                elif len(access.accessible_schools) == 1:
                    target_school = str(next(iter(access.accessible_schools)))
                elif aud == "staff":
                    raise GraphQLError("sekolah wajib dipilih untuk audiens staff", extensions={"code": "BAD_REQUEST"})
            elif is_teacher:
                if aud not in {"student", "parent"}:
                    raise _forbidden("guru hanya mengumumkan ke siswa/orang tua kelasnya")
                if not target_class:
                    raise GraphQLError("kelas wajib dipilih untuk pengumuman guru", extensions={"code": "BAD_REQUEST"})
                if not await repository.exists_teacher_for_class(conn, str(access.user_id), target_class):
                    raise _forbidden("kelas bukan kelas yang Anda ajar")
            else:
                raise _forbidden("peran Anda tidak dapat membuat pengumuman")

            if aud == "staff" and not target_school:
                raise GraphQLError("sekolah wajib dipilih untuk audiens staff", extensions={"code": "BAD_REQUEST"})

            aid = uuid.uuid4()
            now = datetime.now(timezone.utc)
            await repository.insert_announcement(
                conn, str(aid), str(access.organization_id), target_school,
                str(access.user_id), title.strip(), body.strip(), aud, is_pinned, now,
                class_id=target_class,
            )
            push_subs: list[dict[str, Any]] = []
            try:
                recipient_ids = await repository.insert_announcement_notifications(
                    conn, str(access.organization_id), target_school,
                    title.strip(), body.strip()[:500], aud, class_id=target_class,
                )
                push_subs = await repository.fetch_push_subscriptions_for_users(conn, recipient_ids)
            except Exception:
                push_subs = []
            await conn.commit()
        schedule_push(push_subs, f"Pengumuman: {title.strip()}", body.strip(), "/notifications")
        return AnnouncementGql(
            id=strawberry.ID(str(aid)),
            title=title.strip(),
            body=body.strip(),
            audience=aud,
            is_pinned=is_pinned,
            published_at=now.isoformat(),
            school_id=strawberry.ID(target_school) if target_school else None,
            class_id=strawberry.ID(target_class) if target_class else None,
        )
    @strawberry.mutation
    async def send_class_chat_message(
        self, info: strawberry.Info, room_id: strawberry.ID, body: str = "", attachment: ChatAttachmentInput | None = None
    ) -> ChatMessageGql:
        text_body = (body or "").strip()
        att = _validate_chat_attachment(attachment)
        if not text_body and att is None:
            raise GraphQLError("Pesan tidak boleh kosong", extensions={"code": "BAD_REQUEST"})
        if len(text_body) > 2000:
            raise GraphQLError("Pesan maksimal 2000 karakter", extensions={"code": "BAD_REQUEST"})
        ctx = info.context
        access = await ctx.authenticate()
        me = str(access.user_id)
        mid = uuid.uuid4()
        now = datetime.now(timezone.utc)
        att_gql: list[ChatAttachmentGql] = []
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            room = await _ensure_room_access(conn, access, str(room_id))
            await repository.insert_chat_message(
                conn, str(mid), str(access.organization_id), room["school_id"],
                str(room["id"]), me, text_body, now,
            )
            if att is not None:
                aid = uuid.uuid4()
                await repository.insert_chat_attachment(
                    conn, str(aid), str(access.organization_id), room["school_id"],
                    str(room["id"]), str(mid), att["url"], att["name"], att["mime"], att["size"], now,
                )
                att_gql = [ChatAttachmentGql(
                    id=strawberry.ID(str(aid)), url=att["url"], name=att["name"], mime=att["mime"], size=att["size"],
                )]
            members = await _room_member_ids(conn, room)
            recipients = [u for u in members if u != me]
            title = await _room_title(conn, room)
            notif_body = text_body[:120] if text_body else f"Mengirim {'gambar' if att and att['mime'].startswith('image/') else 'lampiran'}"
            for uid in recipients:
                await repository.insert_chat_notification(
                    conn, str(uuid.uuid4()), str(access.organization_id), room["school_id"],
                    uid, f"Pesan baru · {title}", f"Pesan baru di {title}: {notif_body}", f"/groups/{room['id']}",
                )
            push_subs = []
            if recipients:
                push_subs = await repository.fetch_push_subscriptions_for_users(conn, recipients)
            sender_row = await repository.fetch_sender_info(conn, me)
            sender_name = (sender_row[0] if sender_row and sender_row[0] else "Pengguna")
            sender_role = (sender_row[1] if sender_row and sender_row[1] else "user")
            sender_photo = sender_row[2] if sender_row else None
            await conn.commit()
        from app.services.chat_broker import broker
        event_atts = [{"id": str(a.id), "url": a.url, "name": a.name, "mime": a.mime, "size": a.size} for a in att_gql]
        await broker.publish(members, {
            "type": "message.created", "room_id": str(room["id"]), "id": str(mid),
            "sender_user_id": me, "sender_name": sender_name, "sender_role": sender_role,
            "sender_photo_url": sender_photo,
            "body": text_body, "created_at": now.isoformat(), "attachments": event_atts,
        })
        if push_subs:
            schedule_push(push_subs, f"Pesan baru · {title}", f"Pesan baru di {title}: {notif_body}", f"/groups/{room['id']}")
        return ChatMessageGql(
            id=strawberry.ID(str(mid)), room_id=strawberry.ID(str(room["id"])), sender_user_id=strawberry.ID(me),
            sender_name=sender_name, sender_role=sender_role, sender_photo_url=sender_photo,
            body=text_body, created_at=now.isoformat(), mine=True, attachments=att_gql,
        )
    @strawberry.mutation
    async def mark_class_chat_read(self, info: strawberry.Info, room_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        me = str(access.user_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            room = await _ensure_room_access(conn, access, str(room_id))
            await repository.upsert_chat_read_state(conn, str(room["id"]), me, room["school_id"])
            await conn.commit()
        return True
    @strawberry.mutation
    async def delete_class_chat_message(self, info: strawberry.Info, message_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        me = str(access.user_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await repository.fetch_chat_message_sender_room(conn, str(message_id))
            if row is None:
                raise GraphQLError("pesan tidak ditemukan", extensions={"code": "NOT_FOUND"})
            room = await _ensure_room_access(conn, access, str(row[1]))
            if str(row[0]) != me and not ("teacher" in access.roles or _is_org_admin(access)):
                raise GraphQLError("tidak boleh menghapus pesan ini", extensions={"code": "PERMISSION_DENIED"})
            await repository.soft_delete_chat_message(conn, str(message_id))
            members = await _room_member_ids(conn, room)
            await conn.commit()
        from app.services.chat_broker import broker
        await broker.publish(members, {"type": "message.deleted", "room_id": str(room["id"]), "id": str(message_id)})
        return True
    @strawberry.mutation
    async def create_direct_room(
        self, info: strawberry.Info, user_id: strawberry.ID, name: str | None = None,
    ) -> ChatRoomItemGql:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row_gw = await CommunicationServiceGateway().create_direct_room(
                token=ctx._token() or "", user_id=str(user_id), name=name,
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_chat_room(row_gw)

    @strawberry.mutation
    async def create_group_room(
        self,
        info: strawberry.Info,
        name: str,
        member_ids: list[strawberry.ID] | None = None,
        members: list[ChatMemberInput] | None = None,
    ) -> ChatRoomItemGql:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row_gw = await CommunicationServiceGateway().create_group_room(
                token=ctx._token() or "", name=name,
                member_ids=[str(m) for m in (member_ids or [])],
                members=[
                    {"user_id": str(m.user_id), "name": m.name} for m in (members or [])
                ],
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_chat_room(row_gw)

    @strawberry.mutation
    async def add_room_member(
        self,
        info: strawberry.Info,
        room_id: strawberry.ID,
        user_id: strawberry.ID,
        name: str | None = None,
    ) -> ChatRoomItemGql:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row_gw = await CommunicationServiceGateway().add_room_members(
                token=ctx._token() or "", room_id=str(room_id),
                member_ids=[str(user_id)],
                members=[{"user_id": str(user_id), "name": name}],
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_chat_room(row_gw)

    @strawberry.mutation
    async def remove_room_member(
        self, info: strawberry.Info, room_id: strawberry.ID, user_id: strawberry.ID,
    ) -> bool:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            return await CommunicationServiceGateway().remove_room_member(
                token=ctx._token() or "", room_id=str(room_id), user_id=str(user_id),
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc

    @strawberry.mutation
    async def send_message(
        self,
        info: strawberry.Info,
        room_id: strawberry.ID,
        text: str,
        attachments: list[ChatAttachmentInput] | None = None,
    ) -> ChatMessageGql:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row_gw = await CommunicationServiceGateway().send_message(
                token=ctx._token() or "", room_id=str(room_id), text=text,
                attachments=[
                    {"url": a.url, "name": a.name, "mime": a.mime, "size": a.size}
                    for a in (attachments or [])
                ],
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_chat_message(row_gw)

    @strawberry.mutation
    async def delete_message(self, info: strawberry.Info, message_id: strawberry.ID) -> bool:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            return await CommunicationServiceGateway().delete_message(
                token=ctx._token() or "", message_id=str(message_id),
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc

    @strawberry.mutation
    async def mark_room_read(self, info: strawberry.Info, room_id: strawberry.ID) -> bool:
        ctx = info.context
        await ctx.authenticate()
        if not (domain_enabled("communication") and ctx._token()):
            raise GraphQLError("Fitur chat gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            return await CommunicationServiceGateway().mark_room_read(
                token=ctx._token() or "", room_id=str(room_id),
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc

    @strawberry.mutation
    async def register_push_subscription(
        self, info: strawberry.Info, endpoint: str, p256dh: str, auth: str,
        user_agent: str | None = None, platform: str | None = None,
    ) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        if not endpoint or not p256dh or not auth:
            raise GraphQLError("subscription tidak lengkap", extensions={"code": "BAD_REQUEST"})
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repository.upsert_push_subscription(
                conn, str(uuid.uuid4()), str(access.organization_id), str(access.user_id),
                endpoint[:2000], p256dh, auth,
                (user_agent or "")[:300] or None, (platform or "")[:20] or None,
            )
            await conn.commit()
        return True
    @strawberry.mutation
    async def unregister_push_subscription(self, info: strawberry.Info, endpoint: str) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repository.delete_push_subscription(conn, endpoint, str(access.user_id))
            await conn.commit()
        return True
