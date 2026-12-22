"""Repository feature assessments — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

import uuid
from collections.abc import Sequence
from datetime import datetime
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def fetch_child_student_ids(conn: AsyncConnection, user_id: str) -> Sequence[Any]:
    """Student IDs milik wali yang login (batasan tampilan parent)."""
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT sg.student_id FROM student_guardians sg "
            "JOIN guardians g ON g.id = sg.guardian_id WHERE g.user_id = :u"
        ),
        {"u": str(user_id)},
    )).all()
    return list(rows)


async def fetch_report_cards(
    conn: AsyncConnection,
    student_id: str | None = None,
    academic_year_id: str | None = None,
) -> Sequence[Any]:
    clauses = ["TRUE"]
    params: dict[str, str] = {}
    if student_id:
        clauses.append("student_id = :sid")
        params["sid"] = str(student_id)
    if academic_year_id:
        clauses.append("academic_year_id = :ay")
        params["ay"] = str(academic_year_id)
    rows = (
        await conn.execute(
            sa_text(
                f"SELECT id, student_id, academic_year_id, status, final_average, "
                f"payload_json::text, published_at FROM report_cards "
                f"WHERE {' AND '.join(clauses)} ORDER BY created_at DESC"
            ),
            params,
        )
    ).all()
    return rows


async def fetch_student_by_id(conn: AsyncConnection, student_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, full_name, nis FROM students WHERE id = :id AND deleted_at IS NULL"),
        {"id": str(student_id)},
    )).first()


async def fetch_student_ownership(conn: AsyncConnection, student_id: str, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM students WHERE id = :id AND user_id = :u"),
        {"id": str(student_id), "u": str(user_id)},
    )).first()


async def fetch_guardian_student_link(conn: AsyncConnection, student_id: str, user_id: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT 1 FROM student_guardians sg JOIN guardians g ON g.id = sg.guardian_id "
            "WHERE sg.student_id = :id AND g.user_id = :u LIMIT 1"
        ),
        {"id": str(student_id), "u": str(user_id)},
    )).first()


async def fetch_student_by_user_id(conn: AsyncConnection, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, full_name, nis FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"),
        {"u": str(user_id)},
    )).first()


async def fetch_student_attendance_counts(conn: AsyncConnection, student_id: str) -> Sequence[Any]:
    return (await conn.execute(
        sa_text(
            "SELECT ar.status, COUNT(*) FROM attendance_records ar "
            "JOIN attendance_sessions s ON s.id = ar.session_id "
            "WHERE ar.student_id = :st AND s.session_date >= date_trunc('month', current_date) "
            "GROUP BY ar.status"
        ),
        {"st": str(student_id)},
    )).all()


async def fetch_student_grade_averages(conn: AsyncConnection, student_id: str) -> Sequence[Any]:
    return (await conn.execute(
        sa_text(
            "SELECT COALESCE(sub.name, a.title) AS label, ROUND(AVG(g.score), 1) AS val "
            "FROM grades g JOIN assessments a ON a.id = g.assessment_id "
            "LEFT JOIN subjects sub ON sub.id = a.subject_id "
            "WHERE g.student_id = :st GROUP BY COALESCE(sub.name, a.title) "
            "ORDER BY MAX(g.updated_at) DESC LIMIT 6"
        ),
        {"st": str(student_id)},
    )).all()


async def fetch_student_bills_summary(conn: AsyncConnection, student_id: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT COALESCE(SUM(CASE WHEN status IN ('unpaid','partial') THEN GREATEST(amount - discount_amount - credit_applied - paid_amount, 0) ELSE 0 END), 0), "
            "COUNT(*) FILTER (WHERE status = 'paid'), COUNT(*) FILTER (WHERE status IN ('unpaid','partial')) "
            "FROM student_bills WHERE student_id = :st"
        ),
        {"st": str(student_id)},
    )).first()


async def fetch_export_students(conn: AsyncConnection, school_id: str) -> Sequence[Any]:
    return (
        await conn.execute(
            sa_text("SELECT id::text, full_name, nisn FROM students WHERE current_school_id = :s"),
            {"s": str(school_id)},
        )
    ).mappings().all()


async def fetch_export_classes(conn: AsyncConnection, school_id: str) -> Sequence[Any]:
    return (
        await conn.execute(
            sa_text("SELECT id::text, name FROM classes WHERE school_id = :s"),
            {"s": str(school_id)},
        )
    ).mappings().all()


async def fetch_assessments(conn: AsyncConnection, class_id: str | None = None,
                            academic_year_id: str | None = None) -> Sequence[Any]:
    """Assessments ter-scope tahun ajaran lewat kelasnya (assessments.class_id → classes.academic_year_id)."""
    params: dict[str, Any] = {}
    clauses = ["TRUE"]
    if class_id:
        clauses.append("a.class_id = :c")
        params["c"] = str(class_id)
    if academic_year_id:
        clauses.append("c.academic_year_id = :ay")
        params["ay"] = str(academic_year_id)
    rows = (await conn.execute(
        sa_text(f"SELECT a.id, a.class_id, a.subject_id, a.title, a.assessment_type, a.category, a.max_score, c.academic_year_id "
                f"FROM assessments a JOIN classes c ON c.id = a.class_id "
                f"WHERE {' AND '.join(clauses)} ORDER BY a.created_at DESC LIMIT 100"),
        params,
    )).all()
    return rows


async def fetch_grades(conn: AsyncConnection, assessment_id: str) -> Sequence[Any]:
    rows = (await conn.execute(
        sa_text("SELECT id, assessment_id, student_id, score, comment FROM grades WHERE assessment_id = :a"),
        {"a": str(assessment_id)},
    )).all()
    return rows


async def fetch_student_name(conn: AsyncConnection, student_id: str) -> Any:
    return (
        await conn.execute(
            sa_text("SELECT full_name FROM students WHERE id = :s"),
            {"s": str(student_id)},
        )
    ).first()


async def fetch_academic_year_name(conn: AsyncConnection, academic_year_id: str) -> Any:
    return (
        await conn.execute(
            sa_text("SELECT name FROM academic_years WHERE id = :a"),
            {"a": str(academic_year_id)},
        )
    ).first()


async def fetch_student_grade_rows(conn: AsyncConnection, student_id: str) -> Sequence[Any]:
    return (
        await conn.execute(
            sa_text(
                "SELECT a.subject_id::text, COALESCE(s.name, 'Mapel'), COALESCE(a.category, 'daily'), g.score "
                "FROM grades g "
                "JOIN assessments a ON a.id = g.assessment_id "
                "LEFT JOIN subjects s ON s.id = a.subject_id "
                "WHERE g.student_id = :st"
            ),
            {"st": str(student_id)},
        )
    ).all()


async def fetch_subjects_total_for_student(
    conn: AsyncConnection, student_id: str, academic_year_id: str
) -> Any:
    return (
        await conn.execute(
            sa_text("SELECT COUNT(DISTINCT subject_id) FROM class_subjects cs "
                    "JOIN enrollments e ON e.class_id = cs.class_id "
                    "WHERE e.student_id = :st AND e.academic_year_id = :ay AND e.status = 'active'"),
            {"st": str(student_id), "ay": str(academic_year_id)},
        )
    ).scalar() or 0


async def fetch_student_class_id(
    conn: AsyncConnection, student_id: str, academic_year_id: str
) -> Any:
    return (await conn.execute(
        sa_text("SELECT class_id FROM enrollments WHERE student_id = :st AND academic_year_id = :ay "
                "AND status = 'active' ORDER BY enrolled_at DESC LIMIT 1"),
        {"st": str(student_id), "ay": str(academic_year_id)},
    )).scalar()


async def fetch_peer_grade_averages(conn: AsyncConnection, class_id: str) -> Sequence[Any]:
    return (await conn.execute(
        sa_text("SELECT e.student_id, AVG(g.score) FROM enrollments e "
                "JOIN assessments a ON a.class_id = e.class_id "
                "JOIN grades g ON g.assessment_id = a.id AND g.student_id = e.student_id "
                "WHERE e.class_id = :c AND e.status = 'active' GROUP BY e.student_id"),
        {"c": str(class_id)},
    )).all()


async def insert_report_card(
    conn: AsyncConnection,
    report_card_id: uuid.UUID,
    school_id: str,
    student_id: str,
    academic_year_id: str,
    status: str,
    final_average: float | None,
    payload_json: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO report_cards (id, school_id, student_id, academic_year_id, status, final_average, payload_json) "
            "VALUES (:id, :sc, :st, :ay, :stt, :avg, CAST(:p AS jsonb))"
        ),
        {
            "id": str(report_card_id),
            "sc": str(school_id),
            "st": str(student_id),
            "ay": str(academic_year_id),
            "stt": status,
            "avg": final_average,
            "p": payload_json,
        },
    )


async def fetch_report_card_full(conn: AsyncConnection, report_card_id: str) -> Any:
    return (
        await conn.execute(
            sa_text(
                "SELECT rc.id, rc.school_id, rc.status, rc.payload_json::text AS payload, "
                "st.full_name AS student_name, ay.name AS ay_name, sc.name AS school_name "
                "FROM report_cards rc "
                "JOIN students st ON st.id = rc.student_id "
                "JOIN academic_years ay ON ay.id = rc.academic_year_id "
                "JOIN schools sc ON sc.id = rc.school_id "
                "WHERE rc.id = :id"
            ),
            {"id": str(report_card_id)},
        )
    ).mappings().first()


async def fetch_report_card_status_row(conn: AsyncConnection, report_card_id: str) -> Any:
    return (
        await conn.execute(
            sa_text("SELECT status, student_id, school_id FROM report_cards WHERE id = :id"),
            {"id": str(report_card_id)},
        )
    ).first()


async def publish_report_card_row(
    conn: AsyncConnection, report_card_id: str, now: datetime, user_id: str
) -> Any:
    return (
        await conn.execute(
            sa_text(
                "UPDATE report_cards SET status = 'published', published_at = :now, published_by = :u "
                "WHERE id = :id RETURNING id, student_id, academic_year_id, status, final_average, payload_json::text, published_at"
            ),
            {"id": str(report_card_id), "now": now, "u": str(user_id)},
        )
    ).first()


async def fetch_student_user_id(conn: AsyncConnection, student_id: str) -> Sequence[Any]:
    return (await conn.execute(
        sa_text("SELECT user_id FROM students WHERE id = :s AND user_id IS NOT NULL"),
        {"s": str(student_id)},
    )).all()


async def fetch_guardian_user_ids(conn: AsyncConnection, student_id: str) -> Sequence[Any]:
    return (await conn.execute(
        sa_text("SELECT g.user_id FROM guardians g JOIN student_guardians sg ON sg.guardian_id = g.id "
                "WHERE sg.student_id = :s AND g.user_id IS NOT NULL"),
        {"s": str(student_id)},
    )).all()


async def insert_grade_notification(
    conn: AsyncConnection,
    notification_id: str,
    organization_id: str,
    school_id: str,
    user_id: Any,
    link: str,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
                "VALUES (:id, :o, :s, :u, 'Report card published', 'Your report card is now available.', 'grades', :l)"),
        {"id": str(notification_id), "o": str(organization_id), "s": str(school_id),
         "u": str(user_id), "l": link},
    )


async def fetch_class_school_id(conn: AsyncConnection, class_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM classes WHERE id = :c"), {"c": str(class_id)},
    )).first()


async def insert_assessment(
    conn: AsyncConnection,
    assessment_id: uuid.UUID,
    class_id: str,
    subject_id: str | None,
    title: str,
    assessment_type: str,
    assessment_date: str | None,
    created_by: str,
    category: str,
    max_score: float,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO assessments (id, school_id, class_id, subject_id, title, assessment_type, assessment_date, created_by, category, max_score) "
            "VALUES (:id, (SELECT school_id FROM classes WHERE id = :c), :c, :s, :t, :ty, :d, :by, :cat, :ms)"
        ),
        {"id": assessment_id, "c": str(class_id), "s": str(subject_id) if subject_id else None,
         "t": title, "ty": assessment_type, "d": assessment_date, "by": str(created_by),
         "cat": category, "ms": max_score},
    )


async def fetch_assessment_parent(conn: AsyncConnection, assessment_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, class_id, subject_id, category, max_score, title FROM assessments WHERE id = :a"),
        {"a": str(assessment_id)},
    )).first()


async def fetch_remedial_exists(conn: AsyncConnection, assessment_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM assessments WHERE parent_assessment_id = :a LIMIT 1"),
        {"a": str(assessment_id)},
    )).scalar()


async def count_subject_remedials(conn: AsyncConnection, class_id: str, subject_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT COUNT(*) FROM assessments a JOIN assessments p ON p.id = a.parent_assessment_id "
                "WHERE a.category = 'remedial' AND a.class_id = :c AND a.subject_id = :s"),
        {"c": str(class_id), "s": str(subject_id)},
    )).scalar() or 0


async def insert_remedial_assessment(
    conn: AsyncConnection,
    remedial_id: uuid.UUID,
    school_id: str,
    class_id: str,
    subject_id: str | None,
    title: str,
    created_by: str,
    max_score: Any,
    parent_assessment_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO assessments (id, school_id, class_id, subject_id, title, assessment_type, created_by, category, max_score, parent_assessment_id) "
            "VALUES (:id, :s, :c, :su, :t, 'remedial', :by, 'remedial', :ms, :p)"
        ),
        {"id": remedial_id, "s": str(school_id), "c": str(class_id), "su": str(subject_id),
         "t": title, "by": str(created_by), "ms": max_score, "p": str(parent_assessment_id)},
    )


async def fetch_assessment_school_and_max_score(conn: AsyncConnection, assessment_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, max_score FROM assessments WHERE id = :a"),
        {"a": str(assessment_id)},
    )).first()


async def upsert_grade(
    conn: AsyncConnection,
    grade_id: uuid.UUID,
    assessment_id: str,
    student_id: str,
    score: float,
    comment: str | None,
    graded_by: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO grades (id, assessment_id, student_id, score, comment, graded_by) "
            "VALUES (:id, :a, :s, :sc, :c, :by) "
            "ON CONFLICT (assessment_id, student_id) DO UPDATE "
            "SET score = EXCLUDED.score, comment = EXCLUDED.comment, graded_by = EXCLUDED.graded_by, updated_at = now()"
        ),
        {"id": grade_id, "a": str(assessment_id), "s": str(student_id),
         "sc": score, "c": comment, "by": str(graded_by)},
    )
