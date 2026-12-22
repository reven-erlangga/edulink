"""Repository feature operations — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from collections.abc import Sequence
from datetime import date, datetime
from typing import Any
from uuid import UUID

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

_TASK_SELECT = (
    "SELECT t.id, t.title, t.description, t.task_type, t.assignee_user_id, ua.full_name, "
    "t.assigned_by, ub.full_name, t.school_id, t.due_date, t.status, t.created_at, t.completed_at "
    "FROM staff_tasks t JOIN users ua ON ua.id = t.assignee_user_id "
    "LEFT JOIN users ub ON ub.id = t.assigned_by "
)


async def fetch_ppdb_applications(conn: AsyncConnection, status: str | None = None) -> Sequence[Any]:
    where = "TRUE"
    params: dict[str, str] = {}
    if status:
        where = "status = :st"
        params["st"] = status
    return (
        await conn.execute(
            sa_text(
                f"SELECT id, registration_no, full_name, nisn, parent_name, parent_phone, "
                f"previous_school, target_grade, status, created_at "
                f"FROM ppdb_applications WHERE {where} ORDER BY created_at DESC LIMIT 200"
            ),
            params,
        )
    ).all()


async def insert_ppdb_application(
    conn: AsyncConnection, *, application_id: UUID, school_id: str | UUID, registration_no: str, full_name: str,
    nisn: str | None, parent_name: str, parent_phone: str, previous_school: str | None, target_grade: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO ppdb_applications "
            "(id, school_id, registration_no, full_name, nisn, parent_name, parent_phone, previous_school, target_grade, status) "
            "VALUES (:id, :sc, :reg, :fn, :nisn, :pn, :pp, :prev, :tg, 'submitted')"
        ),
        {
            "id": str(application_id),
            "sc": str(school_id),
            "reg": registration_no,
            "fn": full_name,
            "nisn": nisn,
            "pn": parent_name,
            "pp": parent_phone,
            "prev": previous_school,
            "tg": target_grade,
        },
    )


async def fetch_class_academic_year(conn: AsyncConnection, class_id: str, school_id: str) -> Any:
    return (
        await conn.execute(
            sa_text("SELECT academic_year_id FROM classes WHERE id = :c AND school_id = :s"),
            {"c": class_id, "s": school_id},
        )
    ).first()


async def insert_enrollment_minimal(
    conn: AsyncConnection, *, school_id: str, student_id: str, class_id: str, academic_year_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
            "VALUES (gen_random_uuid(), :s, :st, :c, :a, 'active')"
        ),
        {"s": school_id, "st": student_id, "c": class_id, "a": academic_year_id},
    )


async def fetch_ppdb_application_one(conn: AsyncConnection, application_id: str | UUID) -> Any:
    return (
        await conn.execute(
            sa_text(
                "SELECT id, school_id, registration_no, full_name, nisn, gender, birth_date, "
                "parent_name, parent_phone, parent_email, previous_school, target_grade, status, converted_student_id, created_at "
                "FROM ppdb_applications WHERE id = :id"
            ),
            {"id": str(application_id)},
        )
    ).mappings().first()


async def student_exists_by_nis(conn: AsyncConnection, organization_id: str, nis: str) -> bool:
    return bool((
        await conn.execute(sa_text("SELECT 1 FROM students WHERE organization_id = :o AND nis = :n"),
                           {"o": organization_id, "n": nis})
    ).first())


async def insert_student_from_ppdb(
    conn: AsyncConnection, *, student_id: UUID, organization_id: str, school_id: str,
    nis: str, nisn: str | None, full_name: str, gender: str | None, birth_date: Any,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO students (id, organization_id, current_school_id, nis, nisn, full_name, gender, birth_date) "
            "VALUES (:id, :o, :s, :n, :nisn, :fn, :g, :bd)"
        ),
        {"id": str(student_id), "o": organization_id, "s": school_id, "n": nis, "nisn": nisn,
         "fn": full_name, "g": gender, "bd": birth_date},
    )


async def insert_guardian_and_link(
    conn: AsyncConnection, *, guardian_id: UUID, organization_id: str, student_id: UUID,
    full_name: str, phone: str | None, email: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO guardians (id, organization_id, full_name, phone, relationship) "
            "VALUES (:id, :o, :n, :p, 'Orang Tua')"
        ),
        {"id": str(guardian_id), "o": organization_id, "n": full_name, "p": phone},
    )
    await conn.execute(
        sa_text(
            "INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) "
            "VALUES (gen_random_uuid(), :o, :st, :g, true)"
        ),
        {"o": organization_id, "st": str(student_id), "g": str(guardian_id)},
    )


async def mark_ppdb_converted(
    conn: AsyncConnection, application_id: str | UUID, student_id: UUID,
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE ppdb_applications SET status = 'converted', converted_student_id = :sid, updated_at = now() "
            "WHERE id = :id"
        ),
        {"sid": str(student_id), "id": str(application_id)},
    )


async def update_ppdb_status(conn: AsyncConnection, application_id: str | UUID, status: str) -> None:
    await conn.execute(
        sa_text("UPDATE ppdb_applications SET status = :st, updated_at = now() WHERE id = :id"),
        {"st": status, "id": str(application_id)},
    )


async def fetch_staff_attendances(conn: AsyncConnection, attendance_date: str | None = None) -> Sequence[Any]:
    where = "TRUE"
    params: dict[str, str] = {}
    if attendance_date:
        where = "attendance_date = :d"
        params["d"] = attendance_date
    return (
        await conn.execute(
            sa_text(
                f"SELECT id, user_id, attendance_date, check_in_at, check_out_at, status, notes "
                f"FROM staff_attendance WHERE {where} ORDER BY attendance_date DESC LIMIT 200"
            ),
            params,
        )
    ).all()


async def checkout_staff_attendance(
    conn: AsyncConnection, *, school_id: str | UUID, user_id: UUID, attendance_date: date, now: datetime, notes: str | None,
) -> Any:
    return (
        await conn.execute(
            sa_text(
                "UPDATE staff_attendance SET check_out_at = :now, notes = COALESCE(:n, notes) "
                "WHERE school_id = :sc AND user_id = :u AND attendance_date = :d "
                "RETURNING id, user_id, attendance_date, check_in_at, check_out_at, status, notes"
            ),
            {"now": now, "n": notes, "sc": str(school_id), "u": str(user_id), "d": attendance_date},
        )
    ).first()


async def upsert_staff_attendance(
    conn: AsyncConnection, *, attendance_id: UUID, school_id: str | UUID, user_id: UUID, attendance_date: date, now: datetime, status: str, notes: str | None,
) -> Any:
    return (
        await conn.execute(
            sa_text(
                "INSERT INTO staff_attendance (id, school_id, user_id, attendance_date, check_in_at, status, notes) "
                "VALUES (:id, :sc, :u, :d, :now, :st, :n) "
                "ON CONFLICT (school_id, user_id, attendance_date) "
                "DO UPDATE SET status = EXCLUDED.status, notes = COALESCE(EXCLUDED.notes, staff_attendance.notes) "
                "RETURNING id, user_id, attendance_date, check_in_at, check_out_at, status, notes"
            ),
            {"id": str(attendance_id), "sc": str(school_id), "u": str(user_id), "d": attendance_date, "now": now, "st": status, "n": notes},
        )
    ).first()


async def fetch_teacher_directory(conn: AsyncConnection) -> Sequence[Any]:
    return (await conn.execute(
        sa_text(
            "SELECT t.id, t.user_id, u.full_name FROM teachers t "
            "JOIN users u ON u.id = t.user_id WHERE t.is_active ORDER BY u.full_name LIMIT 200"
        )
    )).all()


async def fetch_teacher_leaves(conn: AsyncConnection, *, own_only: bool = False, user_id: str | UUID | None = None) -> Sequence[Any]:
    where = "l.user_id = :u" if own_only else "TRUE"
    params: dict[str, str] = {"u": str(user_id)} if own_only else {}
    return (await conn.execute(
        sa_text(
            "SELECT l.id, l.user_id, u.full_name, l.start_date, l.end_date, l.leave_type, l.reason, "
            "l.substitute_teacher_id, su.full_name, l.status, l.created_at "
            "FROM teacher_leaves l LEFT JOIN users u ON u.id = l.user_id "
            "LEFT JOIN users su ON su.id = l.substitute_teacher_id "
            f"WHERE {where} ORDER BY l.created_at DESC LIMIT 100"
        ),
        params,
    )).all()


async def insert_teacher_leave(
    conn: AsyncConnection, *, leave_id: UUID, school_id: str | UUID, user_id: UUID, start_date: date, end_date: date,
    leave_type: str, reason: str | None, substitute_teacher_id: str | UUID | None, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO teacher_leaves (id, school_id, user_id, start_date, end_date, leave_type, reason, substitute_teacher_id, status, created_at) "
            "VALUES (:id, :sc, :u, :d1, :d2, :lt, :r, :sub, 'requested', :now)"
        ),
        {"id": str(leave_id), "sc": str(school_id), "u": str(user_id), "d1": start_date, "d2": end_date,
         "lt": leave_type, "r": reason,
         "sub": str(substitute_teacher_id) if substitute_teacher_id else None, "now": now},
    )



async def update_teacher_leave_status(
    conn: AsyncConnection, leave_id: str, status: str, school_ids: list[str]
) -> int:
    """Perbarui status izin guru (hanya dalam scope sekolah pemanggil)."""
    res = await conn.execute(
        sa_text(
            "UPDATE teacher_leaves SET status = :st "
            "WHERE id = :id AND school_id = ANY(CAST(:schools AS uuid[]))"
        ),
        {"st": status, "id": str(leave_id), "schools": school_ids},
    )
    return int(res.rowcount or 0)

async def fetch_extracurriculars(conn: AsyncConnection) -> Sequence[Any]:
    return (await conn.execute(
        sa_text(
            "SELECT id, school_id, name, coach_user_id, schedule, description, created_at "
            "FROM extracurriculars ORDER BY created_at DESC LIMIT 100"
        )
    )).all()


async def insert_extracurricular(
    conn: AsyncConnection, *, extracurricular_id: UUID, school_id: str | None, name: str, coach_user_id: str,
    schedule: str | None, description: str | None, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO extracurriculars (id, school_id, name, coach_user_id, schedule, description, created_at) "
            "VALUES (:id, :sc, :n, :u, :sch, :d, :now)"
        ),
        {"id": str(extracurricular_id), "sc": school_id, "n": name, "u": coach_user_id,
         "sch": schedule, "d": description, "now": now},
    )


async def insert_extracurricular_head_task(
    conn: AsyncConnection, *, task_id: UUID, organization_id: UUID, school_id: str | None, title: str, description: str,
    assignee_user_id: str, assigned_by: str, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO staff_tasks (id, organization_id, school_id, title, description, task_type, assignee_user_id, assigned_by, status, created_at, updated_at) "
            "VALUES (:id, :org, :sc, :t, :d, 'extracurricular_head', :a, :by, 'assigned', :now, :now)"
        ),
        {"id": str(task_id), "org": str(organization_id), "sc": school_id, "t": title,
         "d": description,
         "a": assignee_user_id, "by": assigned_by, "now": now},
    )


async def insert_staff_task(
    conn: AsyncConnection, *, task_id: UUID, organization_id: UUID, school_id: str | None, title: str, description: str | None,
    task_type: str, assignee_user_id: str | UUID, assigned_by: UUID, due_date: date | None, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO staff_tasks (id, organization_id, school_id, title, description, task_type, assignee_user_id, assigned_by, due_date, status, created_at, updated_at) "
            "VALUES (:id, :org, :sc, :t, :d, :tt, :a, :by, :due, 'assigned', :now, :now)"
        ),
        {"id": str(task_id), "org": str(organization_id), "sc": school_id, "t": title,
         "d": description, "tt": task_type, "a": str(assignee_user_id),
         "by": str(assigned_by), "due": due_date, "now": now},
    )


async def insert_task_notification(
    conn: AsyncConnection, *, notification_id: UUID, organization_id: UUID, school_id: str | None, user_id: str, title: str, body: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "VALUES (:id, :org, :sc, :u, :t, :b, 'task', '/tasks')"
        ),
        {"id": str(notification_id), "org": str(organization_id),
         "sc": school_id, "u": user_id, "t": title,
         "b": body},
    )


async def fetch_push_subscriptions(conn: AsyncConnection, user_id: str | UUID) -> list[dict[str, Any]]:
    return [dict(r) for r in (await conn.execute(
        sa_text("SELECT endpoint, p256dh, auth FROM push_subscriptions WHERE user_id = :u"),
        {"u": str(user_id)},
    )).mappings().all()]


async def fetch_staff_tasks(conn: AsyncConnection, *, manager: bool, user_id: UUID) -> Sequence[Any]:
    where = "" if manager else "WHERE t.assignee_user_id = :me "
    return (await conn.execute(
        sa_text(_TASK_SELECT + where + "ORDER BY (t.status = 'done'), t.created_at DESC LIMIT 200"),
        {} if manager else {"me": str(user_id)},
    )).all()


async def fetch_my_staff_tasks(conn: AsyncConnection, user_id: UUID) -> Sequence[Any]:
    return (await conn.execute(
        sa_text(_TASK_SELECT + "WHERE t.assignee_user_id = :me ORDER BY (t.status = 'done'), t.created_at DESC LIMIT 200"),
        {"me": str(user_id)},
    )).all()


async def fetch_staff_task_by_id(conn: AsyncConnection, task_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text(_TASK_SELECT + "WHERE t.id = :id"), {"id": str(task_id)},
    )).first()


async def fetch_task_user_in_org(conn: AsyncConnection, user_id: str | UUID, organization_id: UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT u.id, u.full_name FROM users u JOIN user_roles ur ON ur.user_id = u.id "
                "WHERE u.id = :u AND ur.organization_id = :org AND ur.is_active = true LIMIT 1"),
        {"u": str(user_id), "org": str(organization_id)},
    )).first()


async def fetch_task_for_update(conn: AsyncConnection, task_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT assignee_user_id, assigned_by, title FROM staff_tasks WHERE id = :id"),
        {"id": str(task_id)},
    )).first()


async def update_staff_task_status(conn: AsyncConnection, task_id: str | UUID, status: str) -> None:
    await conn.execute(
        sa_text(
            "UPDATE staff_tasks SET status = CAST(:st AS varchar), completed_at = CASE WHEN CAST(:st AS varchar) = 'done' THEN now() ELSE NULL END, updated_at = now() WHERE id = :id"
        ),
        {"st": status, "id": str(task_id)},
    )


async def fetch_task_for_delete(conn: AsyncConnection, task_id: str | UUID) -> Any:
    return (await conn.execute(
        sa_text("SELECT assigned_by, assignee_user_id FROM staff_tasks WHERE id = :id"), {"id": str(task_id)},
    )).first()


async def delete_staff_task(conn: AsyncConnection, task_id: str | UUID) -> None:
    await conn.execute(sa_text("DELETE FROM staff_tasks WHERE id = :id"), {"id": str(task_id)})
