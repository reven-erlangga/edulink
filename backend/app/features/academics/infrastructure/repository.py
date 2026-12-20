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
        sa_text("SELECT id, academic_year_id, name, is_active FROM semesters "
                "WHERE academic_year_id = :a ORDER BY name"),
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


async def fetch_academic_years(conn: AsyncConnection) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, name, is_active FROM academic_years ORDER BY name")
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_timetable_slots(
    conn: AsyncConnection, class_id: str | None = None
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    where = "TRUE"
    if class_id:
        where = "class_id = :c"
        params["c"] = str(class_id)
    rows = (await conn.execute(
        sa_text(f"SELECT id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room FROM timetable_slots WHERE {where} ORDER BY day_of_week, start_time"),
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
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO timetable_slots (id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room) "
            "VALUES (:id, (SELECT school_id FROM classes WHERE id = :c), :c, :s, :t, :d, :st, :en, :r)"
        ),
        {"id": slot_id, "c": str(class_id), "s": str(subject_id) if subject_id else None,
         "t": str(teacher_id) if teacher_id else None, "d": day_of_week,
         "st": start_time, "en": end_time, "r": room},
    )


async def delete_timetable_slot(conn: AsyncConnection, slot_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM timetable_slots WHERE id = :i"), {"i": str(slot_id)})
