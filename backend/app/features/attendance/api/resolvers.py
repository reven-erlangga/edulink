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
    AttendanceCheckinInfoGql,
    AttendanceCheckinResultGql,
    AttendanceItemInput,
    AttendanceLiveGql,
    AttendanceLiveStudentGql,
    AttendanceQrTokenGql,
    AttendanceRecordType,
    AttendanceSessionType,
    OfflineAttendanceItemInput,
    SyncAttendanceResultType,
)
from app.features.attendance.infrastructure import repository as att_repo
from app.features.attendance.infrastructure.helpers import (  # noqa: F401
    _att_activate_checkin,
    _att_cfg,
    _att_class_access,
    _att_session_obj,
    _iso,
    _notify_attendance_push,
)
from app.shared.context import TenantContext
from app.shared.graphql_ids import gid


async def _fetch_session_obj(conn: AsyncConnection, session_id: str | uuid.UUID) -> AttendanceSessionType | None:
    row = await att_repo.fetch_session_row(conn, session_id)
    return _att_session_obj(row) if row else None



@strawberry.type
class AttendanceQuery:
    @strawberry.field
    async def attendance_sessions(self, info: "strawberry.Info", class_id: strawberry.ID | None = None) -> list[AttendanceSessionType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await att_repo.fetch_session_rows(conn, str(class_id) if class_id else None)
        return [_att_session_obj(r) for r in rows]
    @strawberry.field
    async def attendance_records(self, info: "strawberry.Info", session_id: strawberry.ID) -> list[AttendanceRecordType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await att_repo.fetch_attendance_records(conn, session_id)
        return [AttendanceRecordType(id=gid(r[0]), session_id=gid(r[1]),
                student_id=gid(r[2]), status=r[3], note=r[4], source=str(r[5] or "manual")) for r in rows]
    @strawberry.field
    async def attendance_session(self, info: "strawberry.Info", session_id: strawberry.ID) -> AttendanceSessionType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_READ)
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
    ) -> AttendanceSessionType:
        """US-20: get-or-create daily session (idempotent per class+date+subject)."""
        from datetime import date as _date

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        try:
            _date.fromisoformat(session_date)
        except ValueError:
            raise GraphQLError("session_date must be YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls = await att_repo.fetch_class_school(conn, class_id)
            if cls is None or uuid.UUID(str(cls[0])) not in access.accessible_schools:
                raise GraphQLError("class not found/out of scope", extensions={"code": "NOT_FOUND"})
            existing = await att_repo.fetch_existing_session(conn, class_id, session_date, subject_id)
            if existing is not None:
                sid = existing[0]
            else:
                sid = uuid.uuid4()
                await att_repo.insert_attendance_session(
                    conn, session_pk=sid, class_id=class_id, subject_id=subject_id,
                    session_date=session_date, recorded_by=access.user_id,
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
    ) -> bool:
        """US-20: bulk submit one screen (defaults handled client-side).
        Rules: note required for izin/alpa; empty submit allowed only if
        attendance.allow_empty_submit; re-submit within edit window; locked after
        (banner + ask admin, US-20 AC8) unless ATTENDANCE_OVERRIDE."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        from datetime import datetime as _dt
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
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            sess = await att_repo.fetch_session_for_submit(conn, session_id)
            if sess is None or uuid.UUID(str(sess[0])) not in access.accessible_schools:
                raise GraphQLError("session not found/out of scope", extensions={"code": "NOT_FOUND"})
            if sess[2] == "submitted" and sess[3] is not None:
                # US-20 AC4/AC8: re-submit allowed within edit window only
                try:
                    from app.services.config import ConfigContext as _CCtx
                    from app.services.config import make_service as _mk
                    from app.services.config_repo import SqlConfigRepo as _Repo

                    _svc = _mk(_Repo(engine))
                    window_h = int(await _svc.resolve(
                        _CCtx(organization_id=str(access.organization_id)), "attendance.edit_window_hours"))
                except Exception:
                    window_h = 24
                sub = sess[3]
                age_h = (_dt.now(_tz.utc) - sub).total_seconds() / 3600 if sub.tzinfo else 9999
                if age_h > window_h and Permission.ATTENDANCE_OVERRIDE not in access.permissions:
                    raise GraphQLError(
                        "session locked — ask an admin (override required)", extensions={"code": "PRECONDITION_FAILED"})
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
            for it in items:
                await att_repo.upsert_submit_record(
                    conn, record_id=uuid.uuid4(), session_id=session_id, student_id=it.student_id,
                    status=it.status, note=(it.note or None),
                    source=(it.source or src).strip().lower() if it.source else src,
                )
            await att_repo.mark_session_submitted(conn, session_id)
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
    ) -> bool:
        """Single-record path (kept for compat) — same rules as bulk submit."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ATTENDANCE_WRITE)
        if status not in ("hadir", "terlambat", "sakit", "izin", "alpa"):
            raise GraphQLError("invalid status", extensions={"code": "BAD_REQUEST"})
        if status in ("izin", "alpa") and not (note or "").strip():
            raise GraphQLError("note required for izin/alpa", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            sess = await att_repo.fetch_session_for_record(conn, session_id)
            if sess is None or uuid.UUID(str(sess[0])) not in access.accessible_schools:
                raise GraphQLError("session not found/out of scope", extensions={"code": "NOT_FOUND"})
            if sess[1] == "submitted" and Permission.ATTENDANCE_OVERRIDE not in access.permissions:
                try:
                    from app.services.config import ConfigContext as _CCtx
                    from app.services.config import make_service as _mk
                    from app.services.config_repo import SqlConfigRepo as _Repo

                    _svc = _mk(_Repo(engine))
                    window_h = int(await _svc.resolve(
                        _CCtx(organization_id=str(access.organization_id)), "attendance.edit_window_hours"))
                except Exception:
                    window_h = 24
                from datetime import datetime as _dt
                from datetime import timezone as _tz

                sub = sess[2]
                age_h = (_dt.now(_tz.utc) - sub).total_seconds() / 3600 if sub and sub.tzinfo else 9999
                if age_h > window_h:
                    raise GraphQLError(
                        "session locked — ask an admin (override required)", extensions={"code": "PRECONDITION_FAILED"})
            await att_repo.upsert_record(
                conn, record_id=uuid.uuid4(), session_id=session_id, student_id=student_id,
                status=status, note=note,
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
                conn, record_id=uuid.uuid4(), session_id=session_id, student_id=me["id"], status=status, source=method_n,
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
