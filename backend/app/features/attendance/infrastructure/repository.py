"""Repository feature attendance — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from collections.abc import Sequence
from datetime import datetime
from typing import Any
from uuid import UUID

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

_ATT_SESSION_COLS = (
    "s.id, s.class_id, s.subject_id, s.session_date, s.status, s.school_id, "
    "s.checkin_enabled, s.checkin_mode, s.checkin_deadline, s.opened_at, s.closed_at, "
    "s.geo_lat, s.geo_lng, s.geo_radius_m, s.qr_rotation_seconds, s.recorded_by, "
    "s.timetable_slot_id, s.period_start_at, s.period_end_at, s.submitted_at"
)


_ATT_SESSION_SELECT = (
    f"SELECT {_ATT_SESSION_COLS}, "
    "(SELECT count(*) FROM attendance_checkins ac WHERE ac.session_id = s.id) AS checkin_count, "
    "c.name AS class_name, sub.name AS subject_name "
    "FROM attendance_sessions s "
    "LEFT JOIN classes c ON c.id = s.class_id "
    "LEFT JOIN subjects sub ON sub.id = s.subject_id "
)


async def fetch_session_rows(conn: AsyncConnection, class_id: str | None = None) -> list[dict[str, Any]]:
    if class_id:
        rows = (await conn.execute(
            sa_text(_ATT_SESSION_SELECT + "WHERE s.class_id = :c ORDER BY s.session_date DESC LIMIT 100"),
            {"c": str(class_id)},
        )).mappings().all()
    else:
        rows = (await conn.execute(
            sa_text(_ATT_SESSION_SELECT + "ORDER BY s.session_date DESC LIMIT 100")
        )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_attendance_records(
    conn: AsyncConnection,
    session_id: str | UUID,
    allowed_student_ids: list[str] | None = None,
) -> Sequence[Any]:
    base = (
        "SELECT id, session_id, student_id, status, note, source, arrived_at, edited_at, edited_by "
        "FROM attendance_records WHERE session_id = :s"
    )
    params: dict[str, Any] = {"s": str(session_id)}
    if allowed_student_ids is not None:
        if not allowed_student_ids:
            return []
        base += " AND student_id::text = ANY(:allowed)"
        params["allowed"] = allowed_student_ids
    return (await conn.execute(sa_text(base + " ORDER BY created_at"), params)).all()


async def fetch_session_row(conn: AsyncConnection, session_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(_ATT_SESSION_SELECT + "WHERE s.id = :s"), {"s": str(session_id)}
    )).mappings().first()
    return dict(row) if row else None


async def fetch_session_raw(conn: AsyncConnection, session_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(f"SELECT {_ATT_SESSION_COLS}, s.qr_secret FROM attendance_sessions s WHERE s.id = :s"),
        {"s": str(session_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_class_row(conn: AsyncConnection, class_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, school_id, name, latitude, longitude, geofence_radius_m "
                "FROM classes WHERE id = :c"),
        {"c": str(class_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_class_assignment(conn: AsyncConnection, class_id: str | UUID, user_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM classes c WHERE c.id = :c AND (c.homeroom_teacher_id = :u "
            "OR EXISTS (SELECT 1 FROM class_subjects cs WHERE cs.class_id = c.id AND cs.teacher_id = :u) "
            "OR EXISTS (SELECT 1 FROM timetable_slots ts WHERE ts.class_id = c.id AND ts.teacher_id = :u)) LIMIT 1"
        ),
        {"c": str(class_id), "u": str(user_id)},
    )).first()


async def fetch_school_geo(conn: AsyncConnection, school_id: str | UUID) -> dict[str, Any]:
    row = (await conn.execute(
        sa_text("SELECT latitude, longitude, geofence_radius_m FROM schools WHERE id = :s"),
        {"s": str(school_id)},
    )).mappings().first()
    return dict(row) if row else {}


async def update_session_checkin(
    conn: AsyncConnection, *, now: datetime, user_id: str, deadline: datetime, secret: str, rotation: int,
    geo_lat: float | None, geo_lng: float | None, geo_radius_m: int | None, mode: str, session_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE attendance_sessions SET opened_at = :now, opened_by = :u, closed_at = NULL, "
            "checkin_enabled = true, checkin_deadline = :dl, qr_secret = :secret, "
            "qr_rotation_seconds = :rot, geo_lat = :glat, geo_lng = :glng, geo_radius_m = :grad, "
            "checkin_mode = :mode WHERE id = :id"
        ),
        {
            "now": now, "u": str(user_id), "dl": deadline, "secret": secret,
            "rot": rotation, "glat": geo_lat,
            "glng": geo_lng,
            "grad": geo_radius_m,
            "mode": mode, "id": str(session_id),
        },
    )


async def fetch_push_subscriptions(conn: AsyncConnection, class_id: str | UUID) -> list[dict[str, Any]]:
    return [
        dict(r) for r in (await conn.execute(
            sa_text(
                "SELECT DISTINCT ps.endpoint, ps.p256dh, ps.auth "
                "FROM enrollments e "
                "JOIN students st ON st.id = e.student_id AND st.deleted_at IS NULL AND st.user_id IS NOT NULL "
                "JOIN users u ON u.id = st.user_id AND u.is_active = true "
                "JOIN push_subscriptions ps ON ps.user_id = st.user_id "
                "WHERE e.class_id = :c AND e.status = 'active'"
            ),
            {"c": str(class_id)},
        )).mappings().all()
    ]


async def fetch_school_timezone_for_session(conn: AsyncConnection, session_id: str | UUID) -> str:
    return (await conn.execute(
        sa_text("SELECT timezone FROM schools WHERE id = (SELECT school_id FROM attendance_sessions WHERE id = :s)"),
        {"s": str(session_id)},
    )).scalar() or "Asia/Jakarta"


async def fetch_student_by_user_id(conn: AsyncConnection, user_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, full_name FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"),
        {"u": str(user_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_active_enrollment(conn: AsyncConnection, student_id: str | UUID, class_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM enrollments WHERE student_id = :stu AND class_id = :c AND status = 'active' LIMIT 1"),
        {"stu": str(student_id), "c": str(class_id)},
    )).first()


async def fetch_class_name(conn: AsyncConnection, class_id: str | UUID) -> str:
    return (await conn.execute(
        sa_text("SELECT name FROM classes WHERE id = :c"), {"c": str(class_id)}
    )).scalar() or ""


async def fetch_checkin(conn: AsyncConnection, session_id: str | UUID, student_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT status, checked_in_at FROM attendance_checkins "
                "WHERE session_id = :ses AND student_id = :stu"),
        {"ses": str(session_id), "stu": str(student_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_checkin_detail(conn: AsyncConnection, session_id: str | UUID, student_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, status, checked_in_at, distance_m FROM attendance_checkins "
                "WHERE session_id = :ses AND student_id = :stu"),
        {"ses": str(session_id), "stu": str(student_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_record_status(conn: AsyncConnection, session_id: str | UUID, student_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT status FROM attendance_records WHERE session_id = :ses AND student_id = :stu"),
        {"ses": str(session_id), "stu": str(student_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_record_status_source(conn: AsyncConnection, session_id: str | UUID, student_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT status, source FROM attendance_records WHERE session_id = :ses AND student_id = :stu"),
        {"ses": str(session_id), "stu": str(student_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_live_students(conn: AsyncConnection, session_id: str | UUID, class_id: str | UUID) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT s.id, s.full_name, s.nis, r.status, r.note, r.source, "
            "COALESCE(c.checked_in_at, NULL) AS checked_in_at, c.method AS checkin_method, c.status AS checkin_status "
            "FROM enrollments e JOIN students s ON s.id = e.student_id AND s.deleted_at IS NULL "
            "LEFT JOIN attendance_records r ON r.session_id = :ses AND r.student_id = s.id "
            "LEFT JOIN attendance_checkins c ON c.session_id = :ses AND c.student_id = s.id "
            "WHERE e.class_id = :c AND e.status = 'active' ORDER BY s.full_name"
        ),
        {"ses": str(session_id), "c": str(class_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_attendance_recap(conn: AsyncConnection, year: int, month: int, class_id: str | UUID | None = None) -> Sequence[Any]:
    params: dict[str, Any] = {"y": year, "m": month}
    cls_filter = "TRUE"
    if class_id:
        cls_filter = "e.class_id = :c"
        params["c"] = str(class_id)
    return (await conn.execute(
        sa_text(
            "SELECT s.nis, s.full_name, r.status, COUNT(*) FROM attendance_records r "
            "JOIN attendance_sessions se ON se.id = r.session_id "
            "JOIN students s ON s.id = r.student_id "
            "JOIN enrollments e ON e.student_id = s.id AND e.class_id = se.class_id AND e.status = 'active' "
            f"WHERE EXTRACT(YEAR FROM se.session_date) = :y AND EXTRACT(MONTH FROM se.session_date) = :m "
            f"AND {cls_filter} GROUP BY s.nis, s.full_name, r.status ORDER BY s.nis"
        ),
        params,
    )).all()


async def fetch_sync_log_by_key(conn: AsyncConnection, idempotency_key: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT status, synced_count, conflict_count FROM attendance_sync_logs "
            "WHERE idempotency_key = :k"
        ),
        {"k": idempotency_key},
    )).first()


async def fetch_existing_records_for_sync(conn: AsyncConnection, session_id: str | UUID) -> Sequence[Any]:
    return (await conn.execute(
        sa_text("SELECT student_id::text, status, created_at FROM attendance_records WHERE session_id = :s"),
        {"s": str(session_id)},
    )).all()


async def insert_synced_attendance_record(conn: AsyncConnection, *, record_id: str | UUID, session_id: str | UUID, student_id: str | UUID, status: str, notes: str | None) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note) "
            "VALUES (:id, :sid, :st, :status, :notes) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET status = EXCLUDED.status, note = EXCLUDED.note"
        ),
        {
            "id": str(record_id),
            "sid": str(session_id),
            "st": student_id,
            "status": status,
            "notes": notes,
        },
    )


async def insert_sync_log(conn: AsyncConnection, *, log_id: str | UUID, school_id: str | UUID, idempotency_key: str, user_id: str | UUID, synced_count: int, conflict_count: int) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_sync_logs (id, school_id, idempotency_key, user_id, status, synced_count, conflict_count) "
            "VALUES (:id, :sc, :k, :u, 'applied', :scnt, :ccnt)"
        ),
        {
            "id": str(log_id),
            "sc": str(school_id),
            "k": idempotency_key,
            "u": str(user_id),
            "scnt": synced_count,
            "ccnt": conflict_count,
        },
    )


async def fetch_class_school(conn: AsyncConnection, class_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM classes WHERE id = :c"), {"c": str(class_id)},
    )).first()


async def fetch_existing_session(
    conn: AsyncConnection,
    class_id: str | UUID,
    session_date: str,
    subject_id: str | UUID | None,
    timetable_slot_id: str | UUID | None = None,
) -> Any:
    if timetable_slot_id:
        return (await conn.execute(
            sa_text(
                "SELECT id, status FROM attendance_sessions WHERE class_id = :c "
                "AND session_date = :d AND timetable_slot_id = :slot LIMIT 1"
            ),
            {"c": str(class_id), "d": session_date, "slot": str(timetable_slot_id)},
        )).first()
    return (await conn.execute(
        sa_text(
            "SELECT id, status FROM attendance_sessions WHERE class_id = :c AND session_date = :d "
            "AND COALESCE(subject_id::text,'') = COALESCE(:s,'') AND timetable_slot_id IS NULL LIMIT 1"
        ),
        {"c": str(class_id), "d": session_date, "s": str(subject_id) if subject_id else None},
    )).first()


async def insert_attendance_session(
    conn: AsyncConnection,
    *,
    session_pk: str | UUID,
    class_id: str | UUID,
    subject_id: str | UUID | None,
    session_date: str,
    recorded_by: str | UUID,
    timetable_slot_id: str | UUID | None = None,
    period_start_at: datetime | None = None,
    period_end_at: datetime | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_sessions (id, school_id, class_id, subject_id, session_date, "
            "recorded_by, status, timetable_slot_id, period_start_at, period_end_at) "
            "VALUES (:id, (SELECT school_id FROM classes WHERE id = :c), :c, :s, :d, :by, 'draft', "
            ":slot, :start_at, :end_at)"
        ),
        {
            "id": session_pk,
            "c": str(class_id),
            "s": str(subject_id) if subject_id else None,
            "d": session_date,
            "by": str(recorded_by),
            "slot": str(timetable_slot_id) if timetable_slot_id else None,
            "start_at": period_start_at,
            "end_at": period_end_at,
        },
    )


async def fetch_session_for_submit(conn: AsyncConnection, session_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT school_id, class_id, status, submitted_at, period_start_at, period_end_at "
            "FROM attendance_sessions WHERE id = :s"
        ),
        {"s": str(session_id)},
    )).first()


async def upsert_submit_record(
    conn: AsyncConnection,
    *,
    record_id: str | UUID,
    session_id: str | UUID,
    student_id: str | UUID,
    status: str,
    note: str | None,
    source: str,
    arrived_at: datetime | None = None,
    edited_by: str | UUID | None = None,
    edited_at: datetime | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note, source, "
            "arrived_at, edited_by, edited_at, updated_at) "
            "VALUES (:id, :sid, :stu, :st, :note, :src, :arr, :eby, :eat, now()) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET "
            "status = EXCLUDED.status, note = EXCLUDED.note, "
            "arrived_at = EXCLUDED.arrived_at, edited_by = EXCLUDED.edited_by, "
            "edited_at = EXCLUDED.edited_at, updated_at = now(), "
            "source = CASE "
            "  WHEN attendance_records.status = EXCLUDED.status "
            "   AND COALESCE(attendance_records.note, '') = COALESCE(EXCLUDED.note, '') "
            "   AND attendance_records.source IN ('qr','push','system','voice') "
            "  THEN attendance_records.source ELSE EXCLUDED.source END"
        ),
        {
            "id": record_id, "sid": str(session_id), "stu": str(student_id),
            "st": status, "note": note, "src": source,
            "arr": arrived_at, "eby": str(edited_by) if edited_by else None, "eat": edited_at,
        },
    )


async def mark_session_submitted(conn: AsyncConnection, session_id: str | UUID) -> None:
    await conn.execute(
        sa_text("UPDATE attendance_sessions SET status = 'submitted', submitted_at = now(), "
                "closed_at = COALESCE(closed_at, now()) WHERE id = :s"),
        {"s": str(session_id)},
    )


async def fetch_session_for_record(conn: AsyncConnection, session_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, status, submitted_at FROM attendance_sessions WHERE id = :s"),
        {"s": str(session_id)},
    )).first()


async def upsert_record(
    conn: AsyncConnection,
    *,
    record_id: str | UUID,
    session_id: str | UUID,
    student_id: str | UUID,
    status: str,
    note: str | None,
    arrived_at: datetime | None = None,
    edited_by: str | UUID | None = None,
    edited_at: datetime | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note, "
            "arrived_at, edited_by, edited_at, updated_at) "
            "VALUES (:id, :sid, :stu, :st, :note, :arr, :eby, :eat, now()) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET "
            "status = EXCLUDED.status, note = EXCLUDED.note, arrived_at = EXCLUDED.arrived_at, "
            "edited_by = EXCLUDED.edited_by, edited_at = EXCLUDED.edited_at, updated_at = now()"
        ),
        {
            "id": record_id, "sid": str(session_id), "stu": str(student_id),
            "st": status, "note": note, "arr": arrived_at,
            "eby": str(edited_by) if edited_by else None, "eat": edited_at,
        },
    )


async def insert_checkin(conn: AsyncConnection, *, checkin_id: str | UUID, organization_id: str | UUID, school_id: str | UUID, session_id: str | UUID, student_id: str | UUID, method: str, status: str, geo_ok: bool, distance_m: int | None, accuracy_m: int | None, now: datetime) -> Any:
    return (await conn.execute(
        sa_text(
            "INSERT INTO attendance_checkins (id, organization_id, school_id, session_id, student_id, "
            "method, status, geo_ok, distance_m, accuracy_m, checked_in_at) "
            "VALUES (:id, :org, :sc, :ses, :stu, :method, :st, :geo, :dist, :acc, :now) "
            "ON CONFLICT (session_id, student_id) DO NOTHING "
            "RETURNING id, checked_in_at"
        ),
        {
            "id": str(checkin_id), "org": str(organization_id), "sc": str(school_id),
            "ses": str(session_id), "stu": str(student_id), "method": method, "st": status,
            "geo": geo_ok, "dist": distance_m,
            "acc": accuracy_m, "now": now,
        },
    )).first()


async def upsert_checkin_record(
    conn: AsyncConnection,
    *,
    record_id: str | UUID,
    session_id: str | UUID,
    student_id: str | UUID,
    status: str,
    source: str,
    arrived_at: datetime | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note, source, "
            "arrived_at, updated_at) "
            "VALUES (:id, :ses, :stu, :st, NULL, :src, :arr, now()) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET status = EXCLUDED.status, "
            "source = EXCLUDED.source, "
            "arrived_at = COALESCE(attendance_records.arrived_at, EXCLUDED.arrived_at), "
            "updated_at = now()"
        ),
        {
            "id": str(record_id), "ses": str(session_id), "stu": str(student_id),
            "st": status, "src": source, "arr": arrived_at,
        },
    )


# ── Schedule-based attendance: slots, period, attachments, history, parent view ──
async def fetch_timetable_slot(conn: AsyncConnection, slot_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT id, school_id, class_id, subject_id, teacher_id, day_of_week, "
            "start_time, end_time, room, semester_id FROM timetable_slots WHERE id = :i"
        ),
        {"i": str(slot_id)},
    )).mappings().first()
    return dict(row) if row else None


async def fetch_class_day_slots(
    conn: AsyncConnection, class_id: str | UUID, day_of_week: int
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, school_id, class_id, subject_id, teacher_id, day_of_week, "
            "start_time, end_time, room, semester_id FROM timetable_slots "
            "WHERE class_id = :c AND day_of_week = :d ORDER BY start_time"
        ),
        {"c": str(class_id), "d": day_of_week},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_school_timezone(conn: AsyncConnection, school_id: str | UUID) -> str:
    value = (await conn.execute(
        sa_text("SELECT timezone FROM schools WHERE id = :s"), {"s": str(school_id)}
    )).scalar()
    return str(value or "UTC")


async def update_session_schedule(
    conn: AsyncConnection,
    *,
    session_id: str | UUID,
    timetable_slot_id: str | UUID | None,
    period_start_at: datetime | None,
    period_end_at: datetime | None,
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE attendance_sessions SET timetable_slot_id = :slot, "
            "period_start_at = :start_at, period_end_at = :end_at WHERE id = :id"
        ),
        {
            "slot": str(timetable_slot_id) if timetable_slot_id else None,
            "start_at": period_start_at,
            "end_at": period_end_at,
            "id": str(session_id),
        },
    )


async def fetch_existing_records_full(conn: AsyncConnection, session_id: str | UUID) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, session_id, student_id, status, note, source, arrived_at, edited_at, edited_by "
            "FROM attendance_records WHERE session_id = :s"
        ),
        {"s": str(session_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_record_full(conn: AsyncConnection, record_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT r.id, r.session_id, r.student_id, r.status, r.note, r.source, r.arrived_at, "
            "r.edited_at, r.edited_by, s.class_id, s.school_id "
            "FROM attendance_records r JOIN attendance_sessions s ON s.id = r.session_id "
            "WHERE r.id = :i"
        ),
        {"i": str(record_id)},
    )).mappings().first()
    return dict(row) if row else None


async def insert_attachment(
    conn: AsyncConnection,
    *,
    attachment_id: str | UUID,
    organization_id: str | UUID,
    school_id: str | UUID,
    record_id: str | UUID,
    storage_key: str,
    file_name: str | None,
    mime_type: str | None,
    size_bytes: int | None,
    uploaded_by: str | UUID | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_record_attachments "
            "(id, organization_id, school_id, record_id, storage_key, file_name, mime_type, "
            "size_bytes, uploaded_by) VALUES (:id, :org, :sc, :rec, :key, :name, :mime, :size, :by)"
        ),
        {
            "id": str(attachment_id), "org": str(organization_id), "sc": str(school_id),
            "rec": str(record_id), "key": storage_key, "name": file_name, "mime": mime_type,
            "size": size_bytes, "by": str(uploaded_by) if uploaded_by else None,
        },
    )


async def fetch_attachments_for_records(
    conn: AsyncConnection, record_ids: list[str]
) -> list[dict[str, Any]]:
    if not record_ids:
        return []
    rows = (await conn.execute(
        sa_text(
            "SELECT id, record_id, storage_key, file_name, mime_type, size_bytes, created_at "
            "FROM attendance_record_attachments WHERE record_id::text = ANY(:ids) "
            "AND deleted_at IS NULL ORDER BY created_at"
        ),
        {"ids": record_ids},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_attachment(conn: AsyncConnection, attachment_id: str | UUID) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT a.id, a.record_id, a.school_id, a.storage_key, a.file_name, a.mime_type, "
            "a.size_bytes, a.created_at, r.session_id, r.student_id "
            "FROM attendance_record_attachments a "
            "JOIN attendance_records r ON r.id = a.record_id "
            "WHERE a.id = :i AND a.deleted_at IS NULL"
        ),
        {"i": str(attachment_id)},
    )).mappings().first()
    return dict(row) if row else None


async def soft_delete_attachment(conn: AsyncConnection, attachment_id: str | UUID) -> None:
    await conn.execute(
        sa_text(
            "UPDATE attendance_record_attachments SET deleted_at = now() WHERE id = :i"
        ),
        {"i": str(attachment_id)},
    )


async def fetch_histories_for_models(
    conn: AsyncConnection, model_type: str, model_ids: list[str]
) -> list[dict[str, Any]]:
    if not model_ids:
        return []
    rows = (await conn.execute(
        sa_text(
            "SELECT id, model_type, model_id, action, changes, meta, actor_user_id, created_at "
            "FROM model_histories WHERE model_type = :mt AND model_id::text = ANY(:ids) "
            "ORDER BY created_at ASC"
        ),
        {"mt": model_type, "ids": model_ids},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_scoped_student_ids(
    conn: AsyncConnection, scope_sql: str, scope_params: dict[str, Any]
) -> list[str]:
    where = scope_sql or "TRUE"
    rows = (await conn.execute(
        sa_text(f"SELECT id::text FROM students WHERE deleted_at IS NULL AND {where}"),
        scope_params,
    )).all()
    return [str(r[0]) for r in rows]


async def fetch_student_in_scope(
    conn: AsyncConnection,
    student_id: str | UUID,
    scope_sql: str,
    scope_params: dict[str, Any],
) -> Any:
    where = f"id = :sid AND ({scope_sql})" if scope_sql else "id = :sid"
    params = {**scope_params, "sid": str(student_id)}
    return (await conn.execute(
        sa_text(f"SELECT id, full_name, current_school_id FROM students WHERE {where} LIMIT 1"),
        params,
    )).mappings().first()


async def fetch_guardian_student_ids(
    conn: AsyncConnection, user_id: str | UUID
) -> list[str]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT sg.student_id::text FROM student_guardians sg "
            "JOIN guardians g ON g.id = sg.guardian_id "
            "JOIN students st ON st.id = sg.student_id AND st.deleted_at IS NULL "
            "WHERE g.user_id = :u ORDER BY sg.student_id::text"
        ),
        {"u": str(user_id)},
    )).all()
    return [str(r[0]) for r in rows]


async def fetch_student_attendance_list(
    conn: AsyncConnection,
    student_id: str | UUID,
    date_from: str | None = None,
    date_to: str | None = None,
    session_id: str | UUID | None = None,
) -> list[dict[str, Any]]:
    """Attendance sessions for a student (via class enrollment) + status/arrival/check-in."""
    clauses = ["e.student_id = :stu", "e.status = 'active'", "e.class_id = s.class_id"]
    params: dict[str, Any] = {"stu": str(student_id)}
    if session_id:
        clauses.append("s.id::text = :sid")
        params["sid"] = str(session_id)
    if date_from:
        clauses.append("s.session_date >= CAST(:df AS date)")
        params["df"] = date_from
    if date_to:
        clauses.append("s.session_date <= CAST(:dt AS date)")
        params["dt"] = date_to
    rows = (await conn.execute(
        sa_text(
            "SELECT s.id AS session_id, s.session_date, s.class_id, c.name AS class_name, "
            "s.subject_id, sub.name AS subject_name, s.status AS session_status, "
            "s.period_start_at, s.period_end_at, s.submitted_at, s.timetable_slot_id, "
            "ts.start_time, ts.end_time, ts.room, "
            "COALESCE(tt.full_name, rt.full_name) AS teacher_name, "
            "r.id AS record_id, r.status AS record_status, r.note, r.source, "
            "r.arrived_at, r.edited_at, "
            "chk.checked_in_at, chk.method AS checkin_method "
            "FROM attendance_sessions s "
            "JOIN enrollments e ON e.class_id = s.class_id AND e.student_id = :stu "
            "LEFT JOIN classes c ON c.id = s.class_id "
            "LEFT JOIN subjects sub ON sub.id = s.subject_id "
            "LEFT JOIN timetable_slots ts ON ts.id = s.timetable_slot_id "
            "LEFT JOIN users tt ON tt.id = ts.teacher_id "
            "LEFT JOIN users rt ON rt.id = s.recorded_by "
            "LEFT JOIN attendance_records r ON r.session_id = s.id AND r.student_id = :stu "
            "LEFT JOIN attendance_checkins chk ON chk.session_id = s.id AND chk.student_id = :stu "
            "WHERE " + " AND ".join(clauses[1:]) + " "
            "ORDER BY s.session_date DESC, COALESCE(ts.start_time, '00:00') ASC LIMIT 200"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]
