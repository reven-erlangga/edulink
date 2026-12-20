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
    "s.geo_lat, s.geo_lng, s.geo_radius_m, s.qr_rotation_seconds, s.recorded_by"
)


_ATT_SESSION_SELECT = (
    f"SELECT {_ATT_SESSION_COLS}, "
    "(SELECT count(*) FROM attendance_checkins ac WHERE ac.session_id = s.id) AS checkin_count "
    "FROM attendance_sessions s "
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


async def fetch_attendance_records(conn: AsyncConnection, session_id: str | UUID) -> Sequence[Any]:
    return (await conn.execute(
        sa_text("SELECT id, session_id, student_id, status, note, source FROM attendance_records WHERE session_id = :s"),
        {"s": str(session_id)},
    )).all()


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
            "INSERT INTO attendance_records (id, session_id, student_id, status, notes) "
            "VALUES (:id, :sid, :st, :status, :notes) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET status = EXCLUDED.status, notes = EXCLUDED.notes"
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


async def fetch_existing_session(conn: AsyncConnection, class_id: str | UUID, session_date: str, subject_id: str | UUID | None) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, status FROM attendance_sessions WHERE class_id = :c AND session_date = :d "
                "AND COALESCE(subject_id::text,'') = COALESCE(:s,'') LIMIT 1"),
        {"c": str(class_id), "d": session_date, "s": str(subject_id) if subject_id else None},
    )).first()


async def insert_attendance_session(conn: AsyncConnection, *, session_pk: str | UUID, class_id: str | UUID, subject_id: str | UUID | None, session_date: str, recorded_by: str | UUID) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_sessions (id, school_id, class_id, subject_id, session_date, recorded_by, status) "
            "VALUES (:id, (SELECT school_id FROM classes WHERE id = :c), :c, :s, :d, :by, 'draft')"
        ),
        {"id": session_pk, "c": str(class_id), "s": str(subject_id) if subject_id else None,
         "d": session_date, "by": str(recorded_by)},
    )


async def fetch_session_for_submit(conn: AsyncConnection, session_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, class_id, status, submitted_at FROM attendance_sessions WHERE id = :s"),
        {"s": str(session_id)},
    )).first()


async def upsert_submit_record(conn: AsyncConnection, *, record_id: str | UUID, session_id: str | UUID, student_id: str | UUID, status: str, note: str | None, source: str) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note, source, updated_at) "
            "VALUES (:id, :sid, :stu, :st, :note, :src, now()) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET "
            "status = EXCLUDED.status, note = EXCLUDED.note, updated_at = now(), "
            "source = CASE "
            "  WHEN attendance_records.status = EXCLUDED.status "
            "   AND COALESCE(attendance_records.note, '') = COALESCE(EXCLUDED.note, '') "
            "   AND attendance_records.source IN ('qr','push','system','voice') "
            "  THEN attendance_records.source ELSE EXCLUDED.source END"
        ),
        {"id": record_id, "sid": str(session_id), "stu": str(student_id),
         "st": status, "note": note, "src": source},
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


async def upsert_record(conn: AsyncConnection, *, record_id: str | UUID, session_id: str | UUID, student_id: str | UUID, status: str, note: str | None) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note) "
            "VALUES (:id, :sid, :stu, :st, :note) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET status = EXCLUDED.status, note = EXCLUDED.note"
        ),
        {"id": record_id, "sid": str(session_id), "stu": str(student_id),
         "st": status, "note": note},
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


async def upsert_checkin_record(conn: AsyncConnection, *, record_id: str | UUID, session_id: str | UUID, student_id: str | UUID, status: str, source: str) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO attendance_records (id, session_id, student_id, status, note, source, updated_at) "
            "VALUES (:id, :ses, :stu, :st, NULL, :src, now()) "
            "ON CONFLICT (session_id, student_id) DO UPDATE SET status = EXCLUDED.status, "
            "source = EXCLUDED.source, updated_at = now()"
        ),
        {"id": str(record_id), "ses": str(session_id), "stu": str(student_id), "st": status, "src": source},
    )
