from __future__ import annotations

import uuid
from collections.abc import Awaitable, Callable
from datetime import datetime, timezone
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
    ChatMessageGql,
    ChatRoomGql,
    DashboardSummaryType,
    NotificationType,
    SearchHitType,
)
from app.features.communications.infrastructure import repository
from app.services.push import schedule_push
from app.shared.context import TenantContext


@strawberry.type
class CommunicationsQuery:
    @strawberry.field
    async def notifications(
        self, info: strawberry.Info, unread_only: bool = False
    ) -> list[NotificationType]:
        ctx = info.context
        access = await ctx.authenticate()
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
    async def teacher_dashboard(self, info: "strawberry.Info") -> str:
        """US-60 teacher: today's classes, unsubmitted attendance, pending grading. JSON."""
        import json as _json
        from datetime import date as _date

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        engine = ctx.db
        today = _date.today()
        # Python weekday (Mon=0) → timetable day_of_week (Mon=0..Sun=6 assumed)
        dow = today.weekday()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            classes_today = await repository.fetch_teacher_today_classes(conn, str(access.user_id), dow)
            open_sessions = await repository.fetch_teacher_open_sessions(conn, str(access.user_id))
            pending = await repository.fetch_teacher_pending_grading(conn, str(access.user_id))
        return _json.dumps({
            "today_classes": [{"class_id": str(r[0]), "class": r[1], "subject_id": str(r[2]) if r[2] else None,
                               "start": str(r[3]), "end": str(r[4]), "room": r[5]} for r in classes_today],
            "draft_sessions": [{"id": str(r[0]), "class_id": str(r[1]), "class": r[2], "date": str(r[3])} for r in open_sessions],
            "pending_grading": [{"id": str(r[0]), "title": r[1], "class": r[2],
                                 "students": int(r[3] or 0), "graded": int(r[4] or 0)} for r in pending],
        }, ensure_ascii=False)
    @strawberry.field
    async def student_dashboard(self, info: "strawberry.Info") -> str:
        """US-60 student: today's schedule, recent grades, unpaid bills. JSON."""
        import json as _json
        from datetime import date as _date

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        engine = ctx.db
        today = _date.today()
        dow = today.weekday()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            me = await repository.fetch_student_id_by_user_id(conn, str(access.user_id))
            if me is None:
                return _json.dumps({"schedule_today": [], "recent_grades": [], "unpaid_bills": []})
            sched = await repository.fetch_student_schedule_today(conn, str(me), dow)
            grades = await repository.fetch_student_recent_grades(conn, str(me))
            bills = await repository.fetch_student_unpaid_bills(conn, str(me))
        return _json.dumps({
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
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repository.mark_notification_read(conn, str(notification_id), str(access.user_id))
            await conn.commit()
        return True
    @strawberry.mutation
    async def mark_all_notifications_read(self, info: strawberry.Info) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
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
