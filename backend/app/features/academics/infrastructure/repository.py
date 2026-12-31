"""Repository feature academics — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

import uuid
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def fetch_classes(
    conn: AsyncConnection,
    academic_year_id: str | None = None,
    school_id: str | None = None,
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    clauses = ["TRUE"]
    if academic_year_id:
        clauses.append("academic_year_id = :a")
        params["a"] = str(academic_year_id)
    if school_id:
        clauses.append("school_id = :s")
        params["s"] = str(school_id)
    rows = (await conn.execute(
        sa_text(f"SELECT id, name, school_id, academic_year_id, capacity FROM classes "
                f"WHERE {' AND '.join(clauses)} ORDER BY name"),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_class_detail_row(conn: AsyncConnection, class_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT c.id, c.name, c.school_id, c.academic_year_id, c.capacity, u.full_name "
                "FROM classes c LEFT JOIN users u ON u.id = c.homeroom_teacher_id WHERE c.id = :c"),
        {"c": str(class_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_active_enrollment_count(conn: AsyncConnection, class_id: str) -> int:
    n = (await conn.execute(
        sa_text("SELECT COUNT(*) FROM enrollments WHERE class_id = :c AND status = 'active'"),
        {"c": str(class_id)},
    )).scalar() or 0
    return int(n)


async def fetch_semesters(conn: AsyncConnection, academic_year_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, academic_year_id, name, is_active, start_date, end_date FROM semesters "
                "WHERE academic_year_id = :a ORDER BY start_date NULLS LAST, name"),
        {"a": str(academic_year_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_enrollments(
    conn: AsyncConnection,
    class_id: str | None = None,
    academic_year_id: str | None = None,
    limit: int = 500,
    offset: int = 0,
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    clauses = ["e.status = 'active'"]
    if class_id:
        clauses.append("e.class_id = :c")
        params["c"] = str(class_id)
    if academic_year_id:
        clauses.append("e.academic_year_id = :a")
        params["a"] = str(academic_year_id)
    rows = (await conn.execute(
        sa_text(f"SELECT e.id, e.student_id, s.nis, s.full_name, e.class_id, c.name, "
                f"e.academic_year_id, e.status FROM enrollments e "
                f"JOIN students s ON s.id = e.student_id JOIN classes c ON c.id = e.class_id "
                f"WHERE {' AND '.join(clauses)} ORDER BY s.nis LIMIT :lim OFFSET :off"),
        {**params, "lim": max(1, min(limit, 1000)), "off": max(0, offset)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_subjects(conn: AsyncConnection, organization_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, code, name, is_active FROM subjects WHERE organization_id = :o ORDER BY name"),
        {"o": str(organization_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_academic_years(
    conn: AsyncConnection, school_id: str | None = None
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    where = "TRUE"
    if school_id:
        where = "school_id = :s"
        params["s"] = str(school_id)
    rows = (await conn.execute(
        sa_text(f"SELECT id, name, is_active, start_date, end_date, curriculum_code FROM academic_years WHERE {where} ORDER BY name"),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_timetable_slots(
    conn: AsyncConnection,
    class_id: str | None = None,
    school_id: str | None = None,
    academic_year_id: str | None = None,
    semester_id: str | None = None,
    teacher_id: str | None = None,
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    clauses = ["TRUE"]
    if class_id:
        clauses.append("t.class_id = :c")
        params["c"] = str(class_id)
    if school_id:
        clauses.append("t.school_id = :s")
        params["s"] = str(school_id)
    if teacher_id:
        clauses.append("t.teacher_id = :t")
        params["t"] = str(teacher_id)
    if academic_year_id:
        clauses.append("c.academic_year_id = :ay")
        params["ay"] = str(academic_year_id)
    if semester_id:
        # Slot semester kosong berlaku untuk seluruh tahun ajaran (kompatibel data lama).
        clauses.append("(t.semester_id = :sem OR t.semester_id IS NULL)")
        params["sem"] = str(semester_id)
    rows = (await conn.execute(
        sa_text(
            "SELECT t.id, t.class_id, t.subject_id, t.teacher_id, t.day_of_week, t.start_time, "
            "t.end_time, t.room, t.semester_id, t.school_id "
            "FROM timetable_slots t JOIN classes c ON c.id = t.class_id "
            f"WHERE {' AND '.join(clauses)} ORDER BY t.day_of_week, t.start_time"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_class_school_id(conn: AsyncConnection, class_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM classes WHERE id = :c"),
        {"c": str(class_id)},
    )).scalar()


async def fetch_student_org_and_school(conn: AsyncConnection, student_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT organization_id, current_school_id FROM students WHERE id = :s"),
        {"s": str(student_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def insert_enrollment_upsert(
    conn: AsyncConnection,
    enrollment_id: uuid.UUID,
    school_id: Any,
    student_id: str,
    class_id: str,
    academic_year_id: str,
) -> None:
    await conn.execute(
        sa_text(
            """
            INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id)
            VALUES (:id, :school, :student, :class, :ay)
            ON CONFLICT (student_id, academic_year_id, school_id)
            DO UPDATE SET class_id = EXCLUDED.class_id, status = 'active'
            """
        ),
        {"id": enrollment_id, "school": school_id, "student": str(student_id),
         "class": str(class_id), "ay": str(academic_year_id)},
    )


async def update_student_current_school(
    conn: AsyncConnection, school_id: Any, student_id: str
) -> None:
    await conn.execute(
        sa_text("UPDATE students SET current_school_id = :s WHERE id = :id"),
        {"s": school_id, "id": str(student_id)},
    )


async def fetch_subject_organization_id(conn: AsyncConnection, subject_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT organization_id FROM subjects WHERE id = :s"),
        {"s": str(subject_id)},
    )).scalar()


async def fetch_teacher_role_scalar(
    conn: AsyncConnection, teacher_id: str, school_id: Any
) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM user_roles "
            "WHERE user_id = :u AND school_id = :s AND role = 'teacher' AND is_active"
        ),
        {"u": str(teacher_id), "s": school_id},
    )).scalar()


async def insert_class_subject_upsert(
    conn: AsyncConnection,
    class_subject_id: uuid.UUID,
    school_id: Any,
    class_id: str,
    subject_id: str,
    teacher_id: str | None,
    weekly_hours: int,
    passing_grade: Any,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id, weekly_hours, passing_grade) "
            "VALUES (:id, :s, :c, :su, :t, :wh, :pg) "
            "ON CONFLICT (class_id, subject_id) DO UPDATE "
            "SET teacher_id = EXCLUDED.teacher_id, weekly_hours = EXCLUDED.weekly_hours, "
            "passing_grade = EXCLUDED.passing_grade"
        ),
        {"id": class_subject_id, "s": school_id, "c": str(class_id),
         "su": str(subject_id), "t": str(teacher_id) if teacher_id else None,
         "wh": weekly_hours, "pg": passing_grade},
    )


async def insert_class(
    conn: AsyncConnection,
    class_id: uuid.UUID,
    school_id: Any,
    academic_year_id: str,
    name: str,
    grade_level_id: str | None,
    homeroom_teacher_id: str | None,
    capacity: int,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id, homeroom_teacher_id, capacity) "
            "VALUES (:id, :s, :ay, :n, :gl, :ht, :cap)"
        ),
        {"id": class_id, "s": str(school_id), "ay": str(academic_year_id),
         "n": name, "gl": str(grade_level_id) if grade_level_id else None,
         "ht": str(homeroom_teacher_id) if homeroom_teacher_id else None,
         "cap": capacity},
    )


async def insert_subject(
    conn: AsyncConnection,
    subject_id: uuid.UUID,
    organization_id: str,
    code: str,
    name: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO subjects (id, organization_id, code, name) VALUES (:id, :o, :c, :n)"
        ),
        {"id": subject_id, "o": str(organization_id), "c": code, "n": name},
    )


async def deactivate_academic_years_for_school(conn: AsyncConnection, school_id: Any) -> None:
    await conn.execute(
        sa_text("UPDATE academic_years SET is_active = false WHERE school_id = :s"),
        {"s": str(school_id)},
    )


async def insert_academic_year(
    conn: AsyncConnection,
    academic_year_id: uuid.UUID,
    school_id: Any,
    name: str,
    is_active: bool,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:id, :s, :n, :a)"
        ),
        {"id": academic_year_id, "s": str(school_id), "n": name, "a": is_active},
    )


async def fetch_academic_year_school_id(conn: AsyncConnection, academic_year_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM academic_years WHERE id = :a"),
        {"a": str(academic_year_id)},
    )).scalar()


async def activate_academic_year(conn: AsyncConnection, academic_year_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE academic_years SET is_active = true WHERE id = :a"),
        {"a": str(academic_year_id)},
    )


async def fetch_semester_duplicate(
    conn: AsyncConnection, academic_year_id: str, name_lower: str
) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM semesters WHERE academic_year_id = :a AND lower(name) = :n"),
        {"a": str(academic_year_id), "n": name_lower},
    )).scalar()


async def deactivate_semesters_for_year(conn: AsyncConnection, academic_year_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE semesters SET is_active = false WHERE academic_year_id = :a"),
        {"a": str(academic_year_id)},
    )


async def insert_semester(
    conn: AsyncConnection,
    semester_id: uuid.UUID,
    academic_year_id: str,
    name: str,
    is_active: bool,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO semesters (id, academic_year_id, name, is_active) VALUES (:id, :a, :n, :ac)"),
        {"id": semester_id, "a": str(academic_year_id), "n": name, "ac": is_active},
    )


async def fetch_duplicate_class_name_scalar(
    conn: AsyncConnection, school_id: str, class_id: str, name_lower: str
) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM classes WHERE school_id = :s AND academic_year_id = "
                "(SELECT academic_year_id FROM classes WHERE id = :c) AND lower(name) = :n AND id <> :c"),
        {"s": str(school_id), "c": str(class_id), "n": name_lower},
    )).scalar()


async def update_class(conn: AsyncConnection, sets: list[str], params: dict[str, Any]) -> None:
    await conn.execute(
        sa_text(f"UPDATE classes SET {', '.join(sets)}, updated_at = now() WHERE id = :c"), params)


async def delete_class_subjects(conn: AsyncConnection, class_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM class_subjects WHERE class_id = :c"), {"c": str(class_id)})


async def delete_class_row(conn: AsyncConnection, class_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM classes WHERE id = :c"), {"c": str(class_id)})


async def update_subject(
    conn: AsyncConnection, sets: list[str], params: dict[str, Any]
) -> int:
    res = await conn.execute(
        sa_text(f"UPDATE subjects SET {', '.join(sets)}, updated_at = now() WHERE id = :s AND organization_id = :o"),
        params,
    )
    return res.rowcount or 0


async def fetch_target_class_for_move(conn: AsyncConnection, class_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT school_id, academic_year_id FROM classes WHERE id = :c"),
        {"c": str(class_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_current_enrollment_for_move(
    conn: AsyncConnection, student_id: str
) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT class_id, academic_year_id, school_id FROM enrollments "
                "WHERE student_id = :s AND status = 'active' ORDER BY enrolled_at DESC LIMIT 1"),
        {"s": str(student_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def update_enrollment_class_and_school(
    conn: AsyncConnection, class_id: str, school_id: Any, student_id: str
) -> None:
    await conn.execute(
        sa_text("UPDATE enrollments SET class_id = :c, school_id = :s WHERE student_id = :st AND status = 'active'"),
        {"c": str(class_id), "s": str(school_id), "st": str(student_id)},
    )


async def update_student_current_school_for_move(
    conn: AsyncConnection, school_id: Any, student_id: str
) -> None:
    await conn.execute(
        sa_text("UPDATE students SET current_school_id = :s WHERE id = :st"),
        {"s": str(school_id), "st": str(student_id)},
    )


async def fetch_classes_for_copy(
    conn: AsyncConnection, school_id: str, from_academic_year_id: str
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, name, grade_level_id, major_id, homeroom_teacher_id, capacity "
                "FROM classes WHERE school_id = :s AND academic_year_id = :a"),
        {"s": str(school_id), "a": str(from_academic_year_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_existing_class_id_for_copy(
    conn: AsyncConnection, school_id: str, to_academic_year_id: str, name_lower: str
) -> Any:
    return (await conn.execute(
        sa_text("SELECT id FROM classes WHERE school_id = :s AND academic_year_id = :a AND lower(name) = :n"),
        {"s": str(school_id), "a": str(to_academic_year_id), "n": name_lower},
    )).scalar()


async def insert_copied_class(
    conn: AsyncConnection,
    class_id: uuid.UUID,
    school_id: str,
    to_academic_year_id: str,
    name: Any,
    grade_level_id: Any,
    major_id: Any,
    homeroom_teacher_id: Any,
    capacity: Any,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id, "
                "major_id, homeroom_teacher_id, capacity) "
                "VALUES (:id, :s, :a, :n, :gl, :mj, :ht, :cap)"),
        {"id": class_id, "s": str(school_id), "a": str(to_academic_year_id),
         "n": name, "gl": grade_level_id, "mj": major_id, "ht": homeroom_teacher_id, "cap": capacity},
    )


async def fetch_class_subjects_for_copy(
    conn: AsyncConnection, class_id: str
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT subject_id, teacher_id, weekly_hours, passing_grade "
                "FROM class_subjects WHERE class_id = :c"),
        {"c": str(class_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def insert_copied_class_subject(
    conn: AsyncConnection,
    class_subject_id: uuid.UUID,
    school_id: str,
    class_id: Any,
    subject_id: str,
    teacher_id: str | None,
    weekly_hours: Any,
    passing_grade: Any,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id, weekly_hours, passing_grade) "
                "VALUES (:id, :s, :c, :su, :t, :wh, :pg) "
                "ON CONFLICT (class_id, subject_id) DO NOTHING"),
        {"id": class_subject_id, "s": str(school_id), "c": str(class_id),
         "su": str(subject_id), "t": str(teacher_id) if teacher_id else None, "wh": weekly_hours, "pg": passing_grade},
    )


async def update_class_subject(
    conn: AsyncConnection, sets: list[str], params: dict[str, Any]
) -> int:
    res = await conn.execute(
        sa_text(f"UPDATE class_subjects SET {', '.join(sets)} WHERE class_id = :c AND subject_id = :su"),
        params,
    )
    return res.rowcount or 0


async def fetch_timetable_conflict(
    conn: AsyncConnection,
    day_of_week: int,
    class_id: str,
    teacher_id: str | None,
    start_time: str,
    end_time: str,
    room: str | None,
) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT 'kelas' AS kind FROM timetable_slots "
            "WHERE day_of_week = :d AND class_id = :c "
            "AND NOT (end_time <= :s OR start_time >= :e) "
            "UNION ALL SELECT 'guru' FROM timetable_slots "
            "WHERE day_of_week = :d AND CAST(:t AS uuid) IS NOT NULL AND teacher_id = CAST(:t AS uuid) "
            "AND NOT (end_time <= :s OR start_time >= :e) "
            "UNION ALL SELECT 'ruang' FROM timetable_slots "
            "WHERE day_of_week = :d AND CAST(:r AS text) IS NOT NULL AND :r <> '' "
            "AND room = :r AND NOT (end_time <= :s OR start_time >= :e) "
            "LIMIT 1"
        ),
        {"d": day_of_week, "c": str(class_id), "t": str(teacher_id) if teacher_id else None,
         "s": start_time, "e": end_time, "r": room},
    )).scalar()


async def fetch_teacher_timetable_count(conn: AsyncConnection, teacher_id: str) -> int:
    cnt = (await conn.execute(
        sa_text("SELECT COUNT(*) FROM timetable_slots WHERE teacher_id = CAST(:t AS uuid)"),
        {"t": str(teacher_id)},
    )).scalar() or 0
    return int(cnt)


async def insert_timetable_slot(
    conn: AsyncConnection,
    slot_id: uuid.UUID,
    class_id: str,
    subject_id: str | None,
    teacher_id: str | None,
    day_of_week: int,
    start_time: str,
    end_time: str,
    room: str | None,
    semester_id: str | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO timetable_slots (id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room, semester_id) "
            "VALUES (:id, (SELECT school_id FROM classes WHERE id = :c), :c, :s, :t, :d, :st, :en, :r, :sem)"
        ),
        {"id": slot_id, "c": str(class_id), "s": str(subject_id) if subject_id else None,
         "t": str(teacher_id) if teacher_id else None, "d": day_of_week,
         "st": start_time, "en": end_time, "r": room,
         "sem": str(semester_id) if semester_id else None},
    )


async def fetch_semester_year_and_school(
    conn: AsyncConnection, semester_id: str
) -> dict[str, Any] | None:
    """Validasi semester milik tahun ajaran kelas: kembalikan academic_year_id + school_id."""
    row = (await conn.execute(
        sa_text(
            "SELECT s.academic_year_id, ay.school_id FROM semesters s "
            "JOIN academic_years ay ON ay.id = s.academic_year_id WHERE s.id = :m"
        ),
        {"m": str(semester_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def delete_timetable_slot(conn: AsyncConnection, slot_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM timetable_slots WHERE id = :i"), {"i": str(slot_id)})


# ---------------------------------------------------------------- kurikulum & periode
async def seed_curricula(conn: AsyncConnection, rows: list[dict[str, str]]) -> None:
    """Owner seed idempoten — dipanggil saat kurikulum dibaca (DB lama pra-migrasi 0030 tetap terisi)."""
    for r in rows:
        await conn.execute(
            sa_text("INSERT INTO curricula (code, name, description, is_active) VALUES (:c,:n,:d,true) "
                    "ON CONFLICT (code) DO NOTHING"),
            {"c": r["code"], "n": r["name"], "d": r["description"]},
        )


async def fetch_curricula(conn: AsyncConnection) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT code, name, description, is_active FROM curricula ORDER BY code")
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_curriculum_active(conn: AsyncConnection, code: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM curricula WHERE code = :c AND is_active"), {"c": code})).scalar()


async def fetch_academic_year_row(conn: AsyncConnection, ay_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, school_id, name, start_date, end_date, is_active, curriculum_code "
                "FROM academic_years WHERE id = :a"), {"a": str(ay_id)})).mappings().first()
    return dict(row) if row is not None else None


async def fetch_overlapping_ay_name(conn: AsyncConnection, school_id: str, start: Any, end: Any,
                                   exclude_id: str | None = None) -> Any:
    # Jangan pola `(:x IS NULL OR id <> :x)` — asyncpg tak bisa menentukan tipe param nullable seperti itu.
    sql = ("SELECT name FROM academic_years WHERE school_id = :s "
           "AND start_date IS NOT NULL AND end_date IS NOT NULL "
           "AND start_date <= :e AND end_date >= :st")
    params: dict[str, Any] = {"s": str(school_id), "st": start, "e": end}
    if exclude_id:
        sql += " AND id <> :x"
        params["x"] = str(exclude_id)
    return (await conn.execute(sa_text(sql + " LIMIT 1"), params)).scalar()


async def fetch_ay_name_exists(conn: AsyncConnection, school_id: str, name: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM academic_years WHERE school_id = :s AND name = :n"),
        {"s": str(school_id), "n": name})).scalar()


async def insert_academic_year_period(conn: AsyncConnection, ay_id: uuid.UUID, school_id: Any, name: str,
                                      start: Any, end: Any, curriculum_code: str, is_active: bool) -> None:
    await conn.execute(
        sa_text("INSERT INTO academic_years (id, school_id, name, start_date, end_date, curriculum_code, is_active) "
                "VALUES (:id, :s, :n, :st, :en, :cc, :a)"),
        {"id": ay_id, "s": str(school_id), "n": name, "st": start, "en": end, "cc": curriculum_code, "a": is_active})


async def insert_semester_period(conn: AsyncConnection, semester_id: uuid.UUID, ay_id: str, name: str,
                                 start: Any, end: Any, is_active: bool) -> None:
    await conn.execute(
        sa_text("INSERT INTO semesters (id, academic_year_id, name, start_date, end_date, is_active) "
                "VALUES (:id, :a, :n, :st, :en, :ac)"),
        {"id": semester_id, "a": str(ay_id), "n": name, "st": start, "en": end, "ac": is_active})


async def fetch_active_ay_for_school(conn: AsyncConnection, school_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, name FROM academic_years WHERE school_id = :s AND is_active LIMIT 1"),
        {"s": str(school_id)})).mappings().first()
    return dict(row) if row is not None else None


async def fetch_period_impact(conn: AsyncConnection, ay_id: str) -> dict[str, int]:
    """Dampak ganti periode/aktivasi: enrollment aktif + total kelas di tahun itu."""
    enr = (await conn.execute(
        sa_text("SELECT COUNT(*) FROM enrollments WHERE academic_year_id = :a AND status = 'active'"),
        {"a": str(ay_id)})).scalar() or 0
    cls = (await conn.execute(
        sa_text("SELECT COUNT(*) FROM classes WHERE academic_year_id = :a"),
        {"a": str(ay_id)})).scalar() or 0
    return {"enrollments": int(enr), "classes": int(cls)}


async def update_academic_year_period(conn: AsyncConnection, ay_id: str, start: Any, end: Any,
                                      curriculum_code: str | None) -> None:
    await conn.execute(
        sa_text("UPDATE academic_years SET start_date = :st, end_date = :en, "
                "curriculum_code = COALESCE(:cc, curriculum_code) WHERE id = :a"),
        {"a": str(ay_id), "st": start, "en": end, "cc": curriculum_code})


async def fetch_period_recipient_user_ids(conn: AsyncConnection, ay_ids: list[str]) -> list[str]:
    """User penerima notif perubahan periode: siswa terdaftar + orang tua/wali mereka."""
    if not ay_ids:
        return []
    ay_uuids = [uuid.UUID(str(a)) for a in ay_ids]
    rows = (await conn.execute(
        sa_text("SELECT DISTINCT uid FROM ("
                "SELECT s.user_id AS uid FROM enrollments e JOIN students s ON s.id = e.student_id "
                "WHERE e.academic_year_id = ANY(CAST(:ays AS uuid[])) AND s.user_id IS NOT NULL "
                "UNION ALL "
                "SELECT g.user_id FROM enrollments e JOIN student_guardians sg ON sg.student_id = e.student_id "
                "JOIN guardians g ON g.id = sg.guardian_id "
                "WHERE e.academic_year_id = ANY(CAST(:ays AS uuid[])) AND g.user_id IS NOT NULL"
                ") x"),
        {"ays": ay_uuids})).scalars().all()
    return [str(r) for r in rows]


async def insert_period_notifications(conn: AsyncConnection, user_ids: list[str], organization_id: str,
                                      school_id: str, title: str, body: str) -> None:
    for uid in user_ids:
        await conn.execute(
            sa_text("INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
                    "VALUES (:id, :o, :s, :u, :t, :b, 'academic_period', '/notifications')"),
            {"id": uuid.uuid4(), "o": str(organization_id), "s": str(school_id), "u": uid, "t": title, "b": body})


async def update_semester_bounds(conn: AsyncConnection, ay_id: str, name: str, start: Any, end: Any) -> None:
    await conn.execute(
        sa_text("UPDATE semesters SET start_date = :st, end_date = :en WHERE academic_year_id = :a AND name = :n"),
        {"a": str(ay_id), "n": name, "st": start, "en": end})
