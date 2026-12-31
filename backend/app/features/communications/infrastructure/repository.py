"""Repository feature communications — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from datetime import datetime
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


def _recipient_ids_sql(audience: str) -> str:
    """Query penerima notifikasi per audiens hierarki (satu kolom: user_id).

    foundation    → owner/admin/treasurer yayasan (level org)
    school_admin  → principal + admin per-sekolah
    staff         → guru/staf sekolah terkait
    student       → siswa sekolah/kelas terkait (punya akun)
    parent        → wali dari siswa tsb
    teacher       → guru sekolah terkait (legacy)
    all           → semua pengguna aktif dalam cakupan sekolah (atau org)
    Parameter: :org, :sc (school_id nullable), :cid (class_id nullable).
    """
    aud = (audience or "all").strip().lower()
    school_of_student = (
        "(CAST(:sc AS uuid) IS NULL OR st.current_school_id = CAST(:sc AS uuid))"
    )
    class_of_student = (
        "(CAST(:cid AS uuid) IS NULL OR EXISTS (SELECT 1 FROM enrollments e "
        "WHERE e.student_id = st.id AND e.class_id = CAST(:cid AS uuid) AND e.status = 'active'))"
    )
    if aud == "foundation":
        return (
            "SELECT DISTINCT ur.user_id AS user_id FROM user_roles ur "
            "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
            "AND ur.role IN ('owner','admin','treasurer')"
        )
    if aud == "school_admin":
        return (
            "SELECT DISTINCT ur.user_id AS user_id FROM user_roles ur "
            "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
            "AND (ur.role = 'principal' OR (ur.role = 'admin' AND ur.school_id IS NOT NULL)) "
            "AND (CAST(:sc AS uuid) IS NULL OR ur.school_id = CAST(:sc AS uuid))"
        )
    if aud == "staff":
        return (
            "SELECT DISTINCT ur.user_id AS user_id FROM user_roles ur "
            "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
            "AND CAST(:sc AS uuid) IS NOT NULL AND ur.school_id = CAST(:sc AS uuid) "
            "AND ur.role IN ('teacher','staff','finance','librarian','it','principal')"
        )
    if aud == "student":
        return (
            "SELECT DISTINCT st.user_id AS user_id FROM students st "
            f"WHERE st.organization_id = CAST(:org AS uuid) AND st.deleted_at IS NULL "
            f"AND st.user_id IS NOT NULL AND {school_of_student} AND {class_of_student}"
        )
    if aud == "parent":
        return (
            "SELECT DISTINCT g.user_id AS user_id FROM guardians g "
            "JOIN student_guardians sg ON sg.guardian_id = g.id "
            "JOIN students st ON st.id = sg.student_id "
            f"WHERE g.organization_id = CAST(:org AS uuid) AND g.user_id IS NOT NULL "
            f"AND {school_of_student} AND {class_of_student}"
        )
    if aud == "teacher":
        return (
            "SELECT DISTINCT ur.user_id AS user_id FROM user_roles ur "
            "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true AND ur.role = 'teacher' "
            "AND (CAST(:sc AS uuid) IS NULL OR ur.school_id = CAST(:sc AS uuid))"
        )
    return (
        "SELECT DISTINCT ur.user_id AS user_id FROM user_roles ur "
        "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
        "AND (CAST(:sc AS uuid) IS NULL OR ur.school_id IS NULL OR ur.school_id = CAST(:sc AS uuid))"
    )


async def fetch_notifications(conn: AsyncConnection, user_id: str, unread_only: bool = False) -> list[Any]:
    where = "user_id = :uid"
    if unread_only:
        where += " AND is_read = false"
    rows = (await conn.execute(
        sa_text(
            f"SELECT id, title, body, category, link, is_read, created_at "
            f"FROM notifications WHERE {where} ORDER BY created_at DESC LIMIT 50"
        ),
        {"uid": str(user_id)},
    )).all()
    return list(rows)


async def count_students(conn: AsyncConnection) -> int:
    return (await conn.execute(sa_text("SELECT COUNT(*) FROM students"))).scalar() or 0


async def count_teachers(conn: AsyncConnection) -> int:
    return (await conn.execute(sa_text("SELECT COUNT(*) FROM teachers"))).scalar() or 0


async def count_classes(conn: AsyncConnection) -> int:
    return (await conn.execute(sa_text("SELECT COUNT(*) FROM classes"))).scalar() or 0


async def count_schools(conn: AsyncConnection) -> int:
    return (await conn.execute(sa_text("SELECT COUNT(*) FROM schools"))).scalar() or 0


async def fetch_unpaid_bills_aggregate(conn: AsyncConnection) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT COUNT(*), COALESCE(SUM(amount - discount_amount - credit_applied - paid_amount), 0) "
            "FROM student_bills WHERE status IN ('unpaid', 'partial')"
        )
    )).first()


async def count_unread_notifications(conn: AsyncConnection, user_id: str) -> int:
    return (await conn.execute(
        sa_text("SELECT COUNT(*) FROM notifications WHERE user_id = :u AND is_read = false"),
        {"u": str(user_id)},
    )).scalar() or 0


async def search_students(conn: AsyncConnection, term: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT id, full_name, nisn FROM students WHERE full_name ILIKE :q OR nisn ILIKE :q LIMIT 10"),
        {"q": term},
    )).all()
    return list(rows)


async def search_classes(conn: AsyncConnection, term: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT id, name FROM classes WHERE name ILIKE :q LIMIT 10"),
        {"q": term},
    )).all()
    return list(rows)


async def search_subjects(conn: AsyncConnection, term: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT id, name, code FROM subjects WHERE name ILIKE :q OR code ILIKE :q LIMIT 10"),
        {"q": term},
    )).all()
    return list(rows)


async def fetch_announcements(conn: AsyncConnection) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, title, body, audience, is_pinned, published_at, school_id, class_id "
            "FROM announcements ORDER BY is_pinned DESC, published_at DESC LIMIT 50"
        )
    )).all()
    return list(rows)


async def fetch_teacher_chat_classes(
    conn: AsyncConnection, user_id: str, school_ids: list[str], org_admin: bool
) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT c.id, c.name, c.school_id FROM classes c "
            "LEFT JOIN class_subjects cs ON cs.class_id = c.id "
            "LEFT JOIN timetable_slots ts ON ts.class_id = c.id "
            "WHERE c.school_id = ANY(CAST(:schools AS uuid[])) "
            "AND (cs.teacher_id = :u OR ts.teacher_id = :u OR c.homeroom_teacher_id = :u OR :org_admin = true) "
            "ORDER BY c.name"
        ),
        {"u": str(user_id), "schools": [str(s) for s in school_ids], "org_admin": org_admin},
    )).all()
    return list(rows)


async def fetch_student_chat_classes(conn: AsyncConnection, user_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT c.id, c.name, c.school_id FROM students st "
            "JOIN enrollments e ON e.student_id = st.id AND e.status = 'active' "
            "JOIN classes c ON c.id = e.class_id WHERE st.user_id = :u AND st.deleted_at IS NULL"
        ),
        {"u": str(user_id)},
    )).all()
    return list(rows)


async def fetch_parent_chat_classes(conn: AsyncConnection, user_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT c.id, c.name, c.school_id, st.full_name FROM guardians g "
            "JOIN student_guardians sg ON sg.guardian_id = g.id "
            "JOIN students st ON st.id = sg.student_id AND st.deleted_at IS NULL "
            "JOIN enrollments e ON e.student_id = st.id AND e.status = 'active' "
            "JOIN classes c ON c.id = e.class_id WHERE g.user_id = :u"
        ),
        {"u": str(user_id)},
    )).all()
    return list(rows)


async def upsert_chat_room(
    conn: AsyncConnection, room_id: str, organization_id: str, school_id: str, class_id: str, audience: str
) -> Any:
    return (await conn.execute(
        sa_text(
            "INSERT INTO chat_rooms (id, organization_id, school_id, class_id, audience) "
            "VALUES (:id, :org, :sc, :cid, :aud) "
            "ON CONFLICT (class_id, audience) DO UPDATE SET school_id = EXCLUDED.school_id "
            "RETURNING id"
        ),
        {"id": str(room_id), "org": str(organization_id), "sc": school_id,
         "cid": class_id, "aud": audience},
    )).scalar()


async def fetch_room_last_message(conn: AsyncConnection, room_id: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT CASE WHEN COALESCE(btrim(m.body), '') = '' THEN "
            "CASE WHEN EXISTS (SELECT 1 FROM chat_attachments a WHERE a.message_id = m.id AND a.mime LIKE 'image/%') "
            "THEN '[Gambar]' ELSE '[Lampiran]' END ELSE m.body END, m.created_at "
            "FROM chat_messages m WHERE m.room_id = :r AND m.deleted_at IS NULL "
            "ORDER BY m.created_at DESC LIMIT 1"
        ),
        {"r": str(room_id)},
    )).first()


async def count_room_unread(conn: AsyncConnection, room_id: str, user_id: str) -> int:
    return (await conn.execute(
        sa_text(
            "SELECT COUNT(*) FROM chat_messages m WHERE m.room_id = :r AND m.sender_user_id <> :u AND m.deleted_at IS NULL "
            "AND m.created_at > COALESCE((SELECT rs.last_read_at FROM chat_read_state rs WHERE rs.room_id = :r AND rs.user_id = :u), to_timestamp(0))"
        ),
        {"r": str(room_id), "u": str(user_id)},
    )).scalar() or 0


async def fetch_class_chat_messages(
    conn: AsyncConnection, room_id: str, before: str | None, limit: int
) -> list[Any]:
    params: dict[str, Any] = {"r": str(room_id), "lim": limit}
    where = "m.room_id = :r AND m.deleted_at IS NULL"
    if before:
        where += " AND m.created_at < CAST(:before AS timestamptz)"
        params["before"] = before
    rows = (await conn.execute(
        sa_text(
            "SELECT m.id, m.room_id, m.sender_user_id, u.full_name, m.body, m.created_at, "
            "COALESCE((SELECT ur.role FROM user_roles ur WHERE ur.user_id = m.sender_user_id AND ur.is_active "
            "ORDER BY CASE ur.role WHEN 'teacher' THEN 1 WHEN 'parent' THEN 2 WHEN 'student' THEN 3 ELSE 4 END LIMIT 1), 'user'), "
            "u.photo_url "
            f"FROM chat_messages m JOIN users u ON u.id = m.sender_user_id WHERE {where} "
            "ORDER BY m.created_at DESC LIMIT :lim"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_message_attachments(conn: AsyncConnection, message_ids: list[str]) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT message_id, id, url, name, mime, size_bytes FROM chat_attachments "
            "WHERE message_id = ANY(CAST(:ids AS uuid[])) ORDER BY created_at"
        ),
        {"ids": [str(i) for i in message_ids]},
    )).all()
    return list(rows)


def _slot_context_clauses(
    school_id: str,
    academic_year_id: str | None,
    semester_id: str | None,
    params: dict[str, Any],
    *,
    school_column: str = "t.school_id",
) -> list[str]:
    clauses = [f"{school_column} = :school"]
    params["school"] = str(school_id)
    if academic_year_id:
        clauses.append("c.academic_year_id = CAST(:ay AS uuid)")
        params["ay"] = str(academic_year_id)
    if semester_id:
        clauses.append("(t.semester_id = CAST(:sem AS uuid) OR t.semester_id IS NULL)")
        params["sem"] = str(semester_id)
    return clauses


async def fetch_teacher_today_classes(
    conn: AsyncConnection,
    user_id: str,
    day_of_week: int,
    school_id: str,
    academic_year_id: str | None = None,
    semester_id: str | None = None,
) -> list[Any]:
    params: dict[str, Any] = {"u": str(user_id), "d": day_of_week}
    clauses = ["t.teacher_id = :u", "t.day_of_week = :d", *_slot_context_clauses(
        school_id, academic_year_id, semester_id, params)]
    rows = (await conn.execute(
        sa_text(
            "SELECT t.class_id, c.name, t.subject_id, t.start_time, t.end_time, t.room "
            "FROM timetable_slots t JOIN classes c ON c.id = t.class_id "
            f"WHERE {' AND '.join(clauses)} ORDER BY t.start_time"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_teacher_next_lesson_slots(
    conn: AsyncConnection,
    user_id: str,
    school_id: str,
    academic_year_id: str | None = None,
    semester_id: str | None = None,
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {"u": str(user_id)}
    clauses = ["t.teacher_id = :u", *_slot_context_clauses(
        school_id, academic_year_id, semester_id, params)]
    rows = (await conn.execute(
        sa_text(
            "SELECT t.id, t.class_id, c.name AS class_name, t.subject_id, s.name AS subject_name, "
            "t.room, t.day_of_week, t.start_time, t.end_time, t.semester_id "
            "FROM timetable_slots t JOIN classes c ON c.id = t.class_id "
            "LEFT JOIN subjects s ON s.id = t.subject_id "
            f"WHERE {' AND '.join(clauses)} ORDER BY t.day_of_week, t.start_time"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_teacher_open_sessions(
    conn: AsyncConnection,
    user_id: str,
    school_id: str,
    academic_year_id: str | None = None,
) -> list[Any]:
    params: dict[str, Any] = {"u": str(user_id), "school": str(school_id)}
    clauses = [
        "s.status = 'draft'",
        "(s.recorded_by = :u OR s.class_id IN "
        "(SELECT class_id FROM class_subjects WHERE teacher_id = :u))",
        "c.school_id = CAST(:school AS uuid)",
    ]
    if academic_year_id:
        clauses.append("c.academic_year_id = CAST(:ay AS uuid)")
        params["ay"] = str(academic_year_id)
    rows = (await conn.execute(
        sa_text(
            "SELECT s.id, s.class_id, c.name, s.session_date FROM attendance_sessions s "
            "JOIN classes c ON c.id = s.class_id "
            f"WHERE {' AND '.join(clauses)} "
            "ORDER BY s.session_date DESC LIMIT 20"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_teacher_day_sessions(
    conn: AsyncConnection,
    user_id: str,
    session_date: str,
    school_id: str,
) -> list[Any]:
    """Sesi presensi hari ini pada kelas yang diajar/direkam guru (terbaru dulu)."""
    rows = (await conn.execute(
        sa_text(
            "SELECT s.id, s.class_id, s.subject_id, s.status, s.session_date "
            "FROM attendance_sessions s "
            "WHERE s.school_id = CAST(:school AS uuid) "
            "AND s.session_date = CAST(:day AS date) "
            "AND (s.recorded_by = :u OR s.class_id IN "
            "(SELECT class_id FROM class_subjects WHERE teacher_id = :u)) "
            "ORDER BY s.created_at DESC"
        ),
        {"u": str(user_id), "day": session_date, "school": str(school_id)},
    )).all()
    return list(rows)


async def fetch_teacher_pending_grading(
    conn: AsyncConnection,
    user_id: str,
    school_id: str,
    academic_year_id: str | None = None,
) -> list[Any]:
    params: dict[str, Any] = {"u": str(user_id), "school": str(school_id)}
    clauses = ["a.created_by = :u", "c.school_id = CAST(:school AS uuid)"]
    if academic_year_id:
        clauses.append("c.academic_year_id = CAST(:ay AS uuid)")
        params["ay"] = str(academic_year_id)
    rows = (await conn.execute(
        sa_text(
            "SELECT a.id, a.title, c.name, COUNT(DISTINCT e.student_id) AS students, "
            "COUNT(DISTINCT g.student_id) AS graded, a.created_at FROM assessments a "
            "JOIN classes c ON c.id = a.class_id "
            "LEFT JOIN enrollments e ON e.class_id = a.class_id AND e.status = 'active' "
            "LEFT JOIN grades g ON g.assessment_id = a.id "
            f"WHERE {' AND '.join(clauses)} GROUP BY a.id, a.title, c.name, a.created_at "
            "HAVING COUNT(DISTINCT e.student_id) > COUNT(DISTINCT g.student_id) "
            "ORDER BY (COUNT(DISTINCT g.student_id)::numeric / NULLIF(COUNT(DISTINCT e.student_id), 0)) ASC NULLS FIRST, "
            "a.created_at ASC LIMIT 20"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_teacher_attention_students(
    conn: AsyncConnection,
    user_id: str,
    school_id: str,
    default_passing_grade: float,
    academic_year_id: str | None = None,
) -> list[Any]:
    """Siswa dengan nilai di bawah KKM mata pelajaran (fallback config engine)."""
    params: dict[str, Any] = {
        "u": str(user_id),
        "school": str(school_id),
        "kkm": float(default_passing_grade),
    }
    clauses = [
        "c.school_id = CAST(:school AS uuid)",
        "st.deleted_at IS NULL",
        "g.score IS NOT NULL",
        "(a.created_by = :u OR cs.teacher_id = :u)",
        "g.score < COALESCE(cs.passing_grade, CAST(:kkm AS numeric))",
    ]
    if academic_year_id:
        clauses.append("c.academic_year_id = CAST(:ay AS uuid)")
        params["ay"] = str(academic_year_id)
    rows = (await conn.execute(
        sa_text(
            "SELECT a.id, a.title, a.subject_id, sub.name, c.id, c.name, "
            "st.id, st.full_name, g.score, a.max_score, "
            "COALESCE(cs.passing_grade, CAST(:kkm AS numeric)) AS passing_grade "
            "FROM grades g "
            "JOIN assessments a ON a.id = g.assessment_id "
            "JOIN classes c ON c.id = a.class_id "
            "JOIN students st ON st.id = g.student_id "
            "LEFT JOIN subjects sub ON sub.id = a.subject_id "
            "LEFT JOIN class_subjects cs ON cs.class_id = a.class_id AND cs.subject_id = a.subject_id "
            f"WHERE {' AND '.join(clauses)} "
            "ORDER BY g.score ASC, g.updated_at DESC LIMIT 20"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_student_id_by_user_id(conn: AsyncConnection, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"),
        {"u": str(user_id)},
    )).scalar()


async def fetch_student_schedule_today(
    conn: AsyncConnection,
    student_id: str,
    day_of_week: int,
    school_id: str,
    academic_year_id: str | None = None,
    semester_id: str | None = None,
) -> list[Any]:
    params: dict[str, Any] = {"st": str(student_id), "d": day_of_week}
    clauses = ["e.student_id = :st", "t.day_of_week = :d", *_slot_context_clauses(
        school_id, academic_year_id, semester_id, params)]
    rows = (await conn.execute(
        sa_text(
            "SELECT t.subject_id, s.name, t.start_time, t.end_time, t.room FROM timetable_slots t "
            "LEFT JOIN subjects s ON s.id = t.subject_id "
            "JOIN enrollments e ON e.class_id = t.class_id AND e.status = 'active' "
            "JOIN classes c ON c.id = t.class_id "
            f"WHERE {' AND '.join(clauses)} ORDER BY t.start_time"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_student_recent_grades(conn: AsyncConnection, student_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT a.title, g.score, g.created_at FROM grades g "
                "JOIN assessments a ON a.id = g.assessment_id "
                "WHERE g.student_id = :st ORDER BY g.updated_at DESC LIMIT 10"),
        {"st": str(student_id)},
    )).all()
    return list(rows)


async def fetch_student_unpaid_bills(conn: AsyncConnection, student_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT title, (amount - discount_amount - credit_applied - paid_amount) AS due, due_date "
                "FROM student_bills WHERE student_id = :st AND status IN ('unpaid','partial') "
                "ORDER BY due_date LIMIT 10"),
        {"st": str(student_id)},
    )).all()
    return list(rows)


async def mark_notification_read(conn: AsyncConnection, notification_id: str, user_id: str) -> None:
    await conn.execute(
        sa_text(
            "UPDATE notifications SET is_read = true, read_at = now() "
            "WHERE id = :id AND user_id = :u"
        ),
        {"id": str(notification_id), "u": str(user_id)},
    )


async def mark_all_notifications_read(conn: AsyncConnection, user_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE notifications SET is_read = true, read_at = now() WHERE user_id = :u AND is_read = false"),
        {"u": str(user_id)},
    )


async def insert_announcement(
    conn: AsyncConnection, announcement_id: str, organization_id: str, school_id: str | None,
    user_id: str, title: str, body: str, audience: str, is_pinned: bool, now: datetime,
    class_id: str | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO announcements (id, organization_id, school_id, class_id, author_id, title, body, audience, is_pinned, published_at) "
            "VALUES (:id, :org, :sc, :cid, :u, :t, :b, :aud, :pin, :now)"
        ),
        {
            "id": str(announcement_id),
            "org": str(organization_id),
            "sc": str(school_id) if school_id else None,
            "cid": str(class_id) if class_id else None,
            "u": str(user_id),
            "t": title,
            "b": body,
            "aud": audience,
            "pin": is_pinned,
            "now": now,
        },
    )


async def insert_announcement_notifications(
    conn: AsyncConnection, organization_id: str, school_id: str | None, title: str, body: str, audience: str,
    class_id: str | None = None,
) -> list[str]:
    """Buat notifikasi untuk semua penerima audiens; kembalikan user_id penerima."""
    recip_sql = _recipient_ids_sql(audience)
    rows = (await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "SELECT gen_random_uuid(), CAST(:org AS uuid), CAST(:sc AS uuid), user_id, CAST(:t AS text), CAST(:b AS text), 'announcement', '/announcements' "
            f"FROM ({recip_sql}) AS rcpts RETURNING user_id"
        ),
        {"org": str(organization_id), "sc": str(school_id) if school_id else None,
         "cid": str(class_id) if class_id else None, "t": title, "b": body},
    )).all()
    return [str(r[0]) for r in rows if r[0]]


async def fetch_class_school_id(conn: AsyncConnection, class_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM classes WHERE id = :c"), {"c": str(class_id)},
    )).scalar()


async def fetch_teacher_class_ids(conn: AsyncConnection, user_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT c.id FROM classes c "
            "LEFT JOIN class_subjects cs ON cs.class_id = c.id "
            "WHERE c.homeroom_teacher_id = :u OR cs.teacher_id = :u"
        ),
        {"u": str(user_id)},
    )).all()
    return list(rows)


async def fetch_student_class_ids(conn: AsyncConnection, student_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT class_id FROM enrollments WHERE student_id = :s AND status = 'active'"),
        {"s": str(student_id)},
    )).all()
    return list(rows)


async def fetch_children_class_ids(conn: AsyncConnection, user_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT e.class_id FROM guardians g "
            "JOIN student_guardians sg ON sg.guardian_id = g.id "
            "JOIN enrollments e ON e.student_id = sg.student_id AND e.status = 'active' "
            "WHERE g.user_id = :u"
        ),
        {"u": str(user_id)},
    )).all()
    return list(rows)


async def insert_chat_message(
    conn: AsyncConnection, message_id: str, organization_id: str, school_id: Any,
    room_id: str, user_id: str, body: str, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO chat_messages (id, organization_id, school_id, room_id, sender_user_id, body, created_at) "
            "VALUES (:id, :org, :sc, :r, :u, :b, :now)"
        ),
        {"id": str(message_id), "org": str(organization_id), "sc": school_id,
         "r": str(room_id), "u": user_id, "b": body, "now": now},
    )


async def insert_chat_attachment(
    conn: AsyncConnection, attachment_id: str, organization_id: str, school_id: Any,
    room_id: str, message_id: str, url: str, name: str, mime: str, size: int, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO chat_attachments (id, organization_id, school_id, room_id, message_id, url, name, mime, size_bytes, created_at) "
            "VALUES (:id, :org, :sc, :r, :m, :url, :name, :mime, :size, :now)"
        ),
        {"id": str(attachment_id), "org": str(organization_id), "sc": school_id,
         "r": str(room_id), "m": str(message_id), "url": url, "name": name,
         "mime": mime, "size": size, "now": now},
    )


async def insert_chat_notification(
    conn: AsyncConnection, notification_id: str, organization_id: str, school_id: Any,
    user_id: str, title: str, body: str, link: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "VALUES (:id, :org, :sc, :u, :t, :b, 'chat', :l)"
        ),
        {"id": str(notification_id), "org": str(organization_id), "sc": school_id,
         "u": user_id, "t": title, "b": body, "l": link},
    )


async def fetch_push_subscriptions_for_users(conn: AsyncConnection, user_ids: list[str]) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT endpoint, p256dh, auth FROM push_subscriptions WHERE user_id = ANY(CAST(:ids AS uuid[]))"),
        {"ids": user_ids},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_sender_info(conn: AsyncConnection, user_id: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT u.full_name, COALESCE((SELECT ur.role FROM user_roles ur WHERE ur.user_id = :u AND ur.is_active "
            "ORDER BY CASE ur.role WHEN 'teacher' THEN 1 WHEN 'parent' THEN 2 WHEN 'student' THEN 3 ELSE 4 END LIMIT 1), 'user'), "
            "u.photo_url "
            "FROM users u WHERE u.id = :u"
        ),
        {"u": str(user_id)},
    )).first()


async def upsert_chat_read_state(conn: AsyncConnection, room_id: str, user_id: str, school_id: Any) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO chat_read_state (room_id, user_id, school_id, last_read_at) VALUES (:r, :u, :sc, now()) "
            "ON CONFLICT (room_id, user_id) DO UPDATE SET last_read_at = now()"
        ),
        {"r": str(room_id), "u": user_id, "sc": school_id},
    )


async def fetch_chat_message_sender_room(conn: AsyncConnection, message_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT sender_user_id, room_id FROM chat_messages WHERE id = :id AND deleted_at IS NULL"),
        {"id": str(message_id)},
    )).first()


async def soft_delete_chat_message(conn: AsyncConnection, message_id: str) -> None:
    await conn.execute(sa_text("UPDATE chat_messages SET deleted_at = now() WHERE id = :id"), {"id": str(message_id)})


async def upsert_push_subscription(
    conn: AsyncConnection, subscription_id: str, organization_id: str, user_id: str,
    endpoint: str, p256dh: str, auth: str, user_agent: str | None, platform: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO push_subscriptions (id, organization_id, user_id, endpoint, p256dh, auth, user_agent, platform, created_at, updated_at) "
            "VALUES (:id, :org, :u, :e, :p, :a, :ua, :pl, now(), now()) "
            "ON CONFLICT (endpoint) DO UPDATE SET organization_id = EXCLUDED.organization_id, "
            "user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, "
            "user_agent = EXCLUDED.user_agent, platform = EXCLUDED.platform, updated_at = now()"
        ),
        {"id": str(subscription_id), "org": str(organization_id), "u": str(user_id),
         "e": endpoint, "p": p256dh, "a": auth, "ua": user_agent, "pl": platform},
    )


async def delete_push_subscription(conn: AsyncConnection, endpoint: str, user_id: str) -> None:
    await conn.execute(
        sa_text("DELETE FROM push_subscriptions WHERE endpoint = :e AND user_id = :u"),
        {"e": endpoint, "u": str(user_id)},
    )


async def fetch_chat_room(conn: AsyncConnection, room_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, class_id, audience, school_id FROM chat_rooms WHERE id = :id"),
        {"id": room_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def exists_parent_guardian_for_class(conn: AsyncConnection, user_id: str, class_id: str) -> bool:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM guardians g JOIN student_guardians sg ON sg.guardian_id = g.id "
            "JOIN students st ON st.id = sg.student_id JOIN enrollments e ON e.student_id = st.id AND e.status = 'active' "
            "WHERE g.user_id = :u AND e.class_id = :cid LIMIT 1"
        ),
        {"u": user_id, "cid": class_id},
    )).first() is not None


async def exists_student_for_class(conn: AsyncConnection, user_id: str, class_id: str) -> bool:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM students st JOIN enrollments e ON e.student_id = st.id AND e.status = 'active' "
            "WHERE st.user_id = :u AND e.class_id = :cid AND st.deleted_at IS NULL LIMIT 1"
        ),
        {"u": user_id, "cid": class_id},
    )).first() is not None


async def exists_teacher_for_class(conn: AsyncConnection, user_id: str, class_id: str) -> bool:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM classes c WHERE c.id = :cid AND (c.homeroom_teacher_id = :u "
            "OR EXISTS (SELECT 1 FROM class_subjects cs WHERE cs.class_id = c.id AND cs.teacher_id = :u) "
            "OR EXISTS (SELECT 1 FROM timetable_slots ts WHERE ts.class_id = c.id AND ts.teacher_id = :u)) LIMIT 1"
        ),
        {"u": user_id, "cid": class_id},
    )).first() is not None


async def fetch_room_member_ids(conn: AsyncConnection, class_id: str, audience: str) -> list[str]:
    ids: set[str] = set()
    if audience == "parent":
        rows = (await conn.execute(
            sa_text(
                "SELECT DISTINCT g.user_id FROM enrollments e JOIN student_guardians sg ON sg.student_id = e.student_id "
                "JOIN guardians g ON g.id = sg.guardian_id WHERE e.class_id = :cid AND e.status = 'active' AND g.user_id IS NOT NULL"
            ),
            {"cid": class_id},
        )).all()
    else:
        rows = (await conn.execute(
            sa_text(
                "SELECT DISTINCT st.user_id FROM enrollments e JOIN students st ON st.id = e.student_id "
                "WHERE e.class_id = :cid AND e.status = 'active' AND st.user_id IS NOT NULL AND st.deleted_at IS NULL"
            ),
            {"cid": class_id},
        )).all()
    ids.update(str(r[0]) for r in rows if r[0])
    trows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT uid FROM ("
            "SELECT cs.teacher_id AS uid FROM class_subjects cs WHERE cs.class_id = :cid "
            "UNION SELECT ts.teacher_id FROM timetable_slots ts WHERE ts.class_id = :cid "
            "UNION SELECT c.homeroom_teacher_id FROM classes c WHERE c.id = :cid"
            ") t WHERE uid IS NOT NULL"
        ),
        {"cid": class_id},
    )).all()
    ids.update(str(r[0]) for r in trows if r[0])
    return list(ids)


async def fetch_class_name(conn: AsyncConnection, class_id: str) -> Any:
    return (await conn.execute(sa_text("SELECT name FROM classes WHERE id = :c"), {"c": str(class_id)})).scalar()
