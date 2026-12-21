"""Repository feature CBT — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from datetime import datetime
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

EXAM_SELECT = (
    "SELECT e.id, e.school_id, e.class_id, e.subject_id, e.created_by, e.title, e.description, "
    "e.start_at, e.end_at, e.duration_minutes, e.shuffle_questions, e.shuffle_options, e.show_result, "
    "e.proctoring_enabled, e.tab_switch_detection, e.fullscreen_required, e.block_copy_paste, "
    "e.max_violations, e.status, e.created_at, e.updated_at, c.name AS class_name, s.name AS subject_name "
    "FROM exams e JOIN classes c ON c.id = e.class_id LEFT JOIN subjects s ON s.id = e.subject_id "
)


async def fetch_class(conn: AsyncConnection, class_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, school_id, name FROM classes WHERE id = :c"),
        {"c": str(class_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def is_class_teacher_assigned(conn: AsyncConnection, class_id: str, user_id: str) -> bool:
    row = (await conn.execute(
        sa_text(
            "SELECT 1 FROM classes c WHERE c.id = :c AND (c.homeroom_teacher_id = :u "
            "OR EXISTS (SELECT 1 FROM class_subjects cs WHERE cs.class_id = c.id AND cs.teacher_id = :u) "
            "OR EXISTS (SELECT 1 FROM timetable_slots ts WHERE ts.class_id = c.id AND ts.teacher_id = :u)) LIMIT 1"
        ),
        {"c": str(class_id), "u": str(user_id)},
    )).first()
    return row is not None


async def fetch_student_by_user_id(conn: AsyncConnection, user_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT id, full_name, nis, current_school_id FROM students "
            "WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"
        ),
        {"u": str(user_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def enrollment_active(conn: AsyncConnection, student_id: str, class_id: str) -> bool:
    row = (await conn.execute(
        sa_text(
            "SELECT 1 FROM enrollments WHERE student_id = :s AND class_id = :c AND status = 'active' LIMIT 1"
        ),
        {"s": str(student_id), "c": str(class_id)},
    )).first()
    return row is not None


async def fetch_exam(conn: AsyncConnection, exam_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(EXAM_SELECT + "WHERE e.id = :id"), {"id": str(exam_id)}
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_exam_questions(conn: AsyncConnection, exam_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, question_type, prompt, points, position FROM exam_questions "
            "WHERE exam_id = :e ORDER BY position, created_at, id"
        ),
        {"e": str(exam_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_exam_options(conn: AsyncConnection, exam_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT o.id, o.question_id, o.label, o.is_correct, o.position "
            "FROM exam_options o JOIN exam_questions q ON q.id = o.question_id "
            "WHERE q.exam_id = :e ORDER BY o.position, o.id"
        ),
        {"e": str(exam_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_exam_answers(conn: AsyncConnection, attempt_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT question_id, option_id FROM exam_answers WHERE attempt_id = :a AND option_id IS NOT NULL"),
        {"a": str(attempt_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def update_answer_grade(
    conn: AsyncConnection, attempt_id: str, question_id: str, is_correct: Any, score: Any
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE exam_answers SET is_correct = :ok, score = :sc, updated_at = now() "
            "WHERE attempt_id = :a AND question_id = :q"
        ),
        {"ok": is_correct, "sc": score, "a": str(attempt_id), "q": question_id},
    )


async def update_attempt_finalized(
    conn: AsyncConnection, attempt_id: str, status: str, now: datetime,
    score: Any, max_score: Any, reason: str,
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE exam_attempts SET status = :st, submitted_at = :now, score = :sc, max_score = :mx, "
            "submit_reason = :reason, last_seen_at = :now, updated_at = :now WHERE id = :id"
        ),
        {"st": status, "now": now, "sc": score, "mx": max_score,
         "reason": reason, "id": str(attempt_id)},
    )


async def fetch_attempt(conn: AsyncConnection, attempt_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT a.id, a.school_id, a.exam_id, a.student_id, a.status, a.started_at, a.expires_at, "
            "a.submitted_at, a.score, a.max_score, a.violation_count, a.last_seen_at, a.submit_reason, "
            "a.question_order, a.option_orders, a.created_at, a.updated_at "
            "FROM exam_attempts a WHERE a.id = :id"
        ),
        {"id": str(attempt_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_exams(
    conn: AsyncConnection, *, user_id: str, class_id: str | None, assigned_only: bool
) -> list[dict[str, Any]]:
    params: dict[str, Any] = {"u": str(user_id)}
    where = ["TRUE"]
    if class_id is not None:
        params["cid"] = str(class_id)
        where.append("e.class_id = :cid")
    if assigned_only:
        where.append(
            "(c.homeroom_teacher_id = :u OR EXISTS (SELECT 1 FROM class_subjects cs "
            "WHERE cs.class_id = c.id AND cs.teacher_id = :u) OR EXISTS (SELECT 1 FROM timetable_slots ts "
            "WHERE ts.class_id = c.id AND ts.teacher_id = :u) OR e.created_by = :u)"
        )
    rows = (await conn.execute(
        sa_text(
            EXAM_SELECT.replace("FROM exams e", "FROM exams e") +
            f"WHERE {' AND '.join(where)} AND e.school_id IN "
            "(SELECT id FROM schools WHERE organization_id = app_setting_uuid('app.current_organization')) "
            "ORDER BY e.start_at DESC, e.created_at DESC LIMIT 200"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_exam_question_and_attempt_counts(
    conn: AsyncConnection, exam_id: str
) -> tuple[Any, Any, Any, Any]:
    row = (await conn.execute(
        sa_text(
            "SELECT (SELECT count(*) FROM exam_questions q WHERE q.exam_id = :e), "
            "(SELECT COALESCE(sum(points), 0) FROM exam_questions q WHERE q.exam_id = :e), "
            "(SELECT count(*) FROM exam_attempts a WHERE a.exam_id = :e), "
            "(SELECT count(*) FROM exam_attempts a WHERE a.exam_id = :e AND a.status <> 'in_progress')"
        ),
        {"e": str(exam_id)},
    )).first()
    return (row[0], row[1], row[2], row[3]) if row is not None else (0, 0, 0, 0)


async def fetch_exam_attempt_counts(conn: AsyncConnection, exam_id: str) -> tuple[Any, Any]:
    row = (await conn.execute(
        sa_text(
            "SELECT (SELECT count(*) FROM exam_attempts a WHERE a.exam_id = :e), "
            "(SELECT count(*) FROM exam_attempts a WHERE a.exam_id = :e AND a.status <> 'in_progress')"
        ),
        {"e": str(exam_id)},
    )).first()
    return (row[0], row[1]) if row is not None else (0, 0)


async def fetch_exam_attempt_monitor_rows(
    conn: AsyncConnection, exam_id: str
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT a.id, a.student_id, s.full_name, s.nis, a.status, a.started_at, a.expires_at, "
            "a.submitted_at, a.score, a.max_score, a.violation_count, a.last_seen_at, a.submit_reason, "
            "(SELECT count(*) FROM exam_events ev WHERE ev.attempt_id = a.id) AS event_count, "
            "(SELECT count(*) FROM exam_events ev WHERE ev.attempt_id = a.id AND ev.counted) AS counted_count, "
            "(SELECT ev.event_type FROM exam_events ev WHERE ev.attempt_id = a.id ORDER BY ev.occurred_at DESC LIMIT 1) AS last_type, "
            "(SELECT ev.occurred_at FROM exam_events ev WHERE ev.attempt_id = a.id ORDER BY ev.occurred_at DESC LIMIT 1) AS last_at "
            "FROM exam_attempts a JOIN students s ON s.id = a.student_id "
            "WHERE a.exam_id = :e ORDER BY (a.status = 'in_progress') DESC, a.started_at DESC"
        ),
        {"e": str(exam_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_exam_events(conn: AsyncConnection, attempt_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, event_type, counted, occurred_at, client_ts FROM exam_events "
            "WHERE attempt_id = :a ORDER BY occurred_at DESC, id DESC LIMIT 200"
        ),
        {"a": str(attempt_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_student_for_parent(
    conn: AsyncConnection, student_id: str, parent_user_id: str
) -> dict[str, Any] | None:
    """Baris siswa bila user login adalah wali tertaut siswa tersebut (mode baca parent)."""
    row = (await conn.execute(
        sa_text(
            "SELECT s.id, s.full_name, s.nis, s.current_school_id FROM students s "
            "JOIN student_guardians sg ON sg.student_id = s.id "
            "JOIN guardians g ON g.id = sg.guardian_id "
            "WHERE s.id = :sid AND g.user_id = :u AND s.deleted_at IS NULL LIMIT 1"
        ),
        {"sid": str(student_id), "u": str(parent_user_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_my_exams(conn: AsyncConnection, student_id: str) -> list[dict[str, Any]]:
    my_exam_select = EXAM_SELECT.replace("SELECT e.id,", "SELECT a.id AS attempt_id, e.id,", 1)
    rows = (await conn.execute(
        sa_text(
            my_exam_select +
            "JOIN enrollments en ON en.class_id = e.class_id AND en.status = 'active' "
            "LEFT JOIN exam_attempts a ON a.exam_id = e.id AND a.student_id = :st "
            "WHERE en.student_id = :st2 AND e.status IN ('published','closed') "
            "ORDER BY e.start_at DESC, e.created_at DESC LIMIT 100"
        ),
        {"st": str(student_id), "st2": str(student_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_attempt_id(conn: AsyncConnection, exam_id: str, student_id: str) -> str | None:
    row = (await conn.execute(
        sa_text("SELECT id FROM exam_attempts WHERE exam_id = :e AND student_id = :st"),
        {"e": str(exam_id), "st": str(student_id)},
    )).mappings().first()
    return str(row["id"]) if row is not None else None


async def touch_attempt(conn: AsyncConnection, attempt_id: str, now: datetime) -> None:
    await conn.execute(
        sa_text("UPDATE exam_attempts SET last_seen_at = :now, updated_at = :now WHERE id = :a"),
        {"now": now, "a": str(attempt_id)},
    )


async def touch_attempt_last_seen(conn: AsyncConnection, attempt_id: str, now: datetime) -> None:
    await conn.execute(
        sa_text("UPDATE exam_attempts SET last_seen_at = :now WHERE id = :a"),
        {"now": now, "a": str(attempt_id)},
    )


async def subject_exists(conn: AsyncConnection, subject_id: str, organization_id: str) -> bool:
    row = (await conn.execute(
        sa_text("SELECT 1 FROM subjects WHERE id = :s AND organization_id = :o"),
        {"s": str(subject_id), "o": str(organization_id)},
    )).first()
    return row is not None


async def insert_exam(
    conn: AsyncConnection, *, exam_id: str, school_id: str, class_id: str,
    subject_id: str | None, created_by: str, title: str, description: str | None,
    start_at: datetime, end_at: datetime, duration_minutes: int,
    shuffle_questions: bool, shuffle_options: bool, show_result: bool,
    proctoring_enabled: bool, tab_switch_detection: bool, fullscreen_required: bool,
    block_copy_paste: bool, max_violations: int | None, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exams (id, school_id, class_id, subject_id, created_by, title, description, "
            "start_at, end_at, duration_minutes, shuffle_questions, shuffle_options, show_result, "
            "proctoring_enabled, tab_switch_detection, fullscreen_required, block_copy_paste, "
            "max_violations, status, created_at, updated_at) "
            "VALUES (:id, :sc, :c, :sub, :by, :t, :d, :sa, :ea, :dur, :sq, :so, :sr, "
            ":pe, :tsd, :fr, :bcp, :mv, 'draft', :now, :now)"
        ),
        {"id": str(exam_id), "sc": str(school_id), "c": str(class_id),
         "sub": subject_id, "by": str(created_by),
         "t": title, "d": description,
         "sa": start_at, "ea": end_at, "dur": int(duration_minutes),
         "sq": bool(shuffle_questions), "so": bool(shuffle_options), "sr": bool(show_result),
         "pe": proctoring_enabled, "tsd": tab_switch_detection,
         "fr": fullscreen_required, "bcp": block_copy_paste,
         "mv": int(max_violations) if max_violations is not None else None, "now": now},
    )


async def fetch_next_question_position(conn: AsyncConnection, exam_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT COALESCE(MAX(position), 0) + 1 FROM exam_questions WHERE exam_id = :e"),
        {"e": str(exam_id)},
    )).scalar()


async def insert_exam_question(
    conn: AsyncConnection, *, question_id: str, school_id: str, exam_id: str,
    prompt: str, points: float, position: int,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_questions (id, school_id, exam_id, question_type, prompt, points, position, created_at) "
            "VALUES (:id, :sc, :e, 'multiple_choice', :p, :pts, :pos, now())"
        ),
        {"id": str(question_id), "sc": str(school_id), "e": str(exam_id),
         "p": prompt, "pts": float(points), "pos": position},
    )


async def insert_exam_option(
    conn: AsyncConnection, *, option_id: str, school_id: str, question_id: str,
    label: str, is_correct: bool, position: int,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_options (id, school_id, question_id, label, is_correct, position) "
            "VALUES (:id, :sc, :q, :l, :ok, :pos)"
        ),
        {"id": str(option_id), "sc": str(school_id), "q": str(question_id),
         "l": label, "ok": bool(is_correct), "pos": position},
    )


async def touch_exam(conn: AsyncConnection, exam_id: str) -> None:
    await conn.execute(sa_text("UPDATE exams SET updated_at = now() WHERE id = :e"), {"e": str(exam_id)})


async def fetch_question_exam_row(conn: AsyncConnection, question_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(
            "SELECT q.id, q.exam_id, q.school_id, e.class_id, e.status FROM exam_questions q "
            "JOIN exams e ON e.id = q.exam_id WHERE q.id = :q"
        ),
        {"q": str(question_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def delete_exam_question(conn: AsyncConnection, question_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM exam_questions WHERE id = :q"), {"q": str(question_id)})


async def mark_exam_published(conn: AsyncConnection, exam_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE exams SET status = 'published', updated_at = now() WHERE id = :e"),
        {"e": str(exam_id)},
    )


async def notify_exam_students(
    conn: AsyncConnection, *, organization_id: str, school_id: str, title: str,
    body: str, link: str, class_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "SELECT gen_random_uuid(), :org, :sc, st.user_id, :title, :body, 'exam', :link "
            "FROM enrollments en JOIN students st ON st.id = en.student_id AND st.deleted_at IS NULL "
            "JOIN users u ON u.id = st.user_id AND u.is_active = true "
            "WHERE en.class_id = :c AND en.status = 'active' AND st.user_id IS NOT NULL"
        ),
        {"org": str(organization_id), "sc": str(school_id),
         "title": title, "body": body, "link": link, "c": str(class_id)},
    )


async def mark_exam_closed(conn: AsyncConnection, exam_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE exams SET status = 'closed', updated_at = now() WHERE id = :e"),
        {"e": str(exam_id)},
    )


async def delete_exam(conn: AsyncConnection, exam_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM exams WHERE id = :e"), {"e": str(exam_id)})


async def insert_exam_attempt(
    conn: AsyncConnection, *, attempt_id: str, school_id: str, exam_id: str,
    student_id: str, now: datetime, expires_at: datetime, max_score: float,
    question_order_json: str, option_orders_json: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_attempts (id, school_id, exam_id, student_id, status, started_at, expires_at, "
            "max_score, violation_count, last_seen_at, question_order, option_orders, created_at, updated_at) "
            "VALUES (:id, :sc, :e, :st, 'in_progress', :now, :exp, :mx, 0, :now, "
            "CAST(:qo AS jsonb), CAST(:oo AS jsonb), :now, :now)"
        ),
        {"id": str(attempt_id), "sc": str(school_id), "e": str(exam_id),
         "st": str(student_id), "now": now, "exp": expires_at, "mx": max_score,
         "qo": question_order_json, "oo": option_orders_json},
    )


async def upsert_exam_answer(
    conn: AsyncConnection, *, school_id: str, attempt_id: str, question_id: str,
    option_id: str | None, now: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_answers (id, school_id, attempt_id, question_id, option_id, answered_at, updated_at) "
            "VALUES (gen_random_uuid(), :sc, :a, :q, :o, :now, :now) "
            "ON CONFLICT (attempt_id, question_id) DO UPDATE SET option_id = EXCLUDED.option_id, "
            "is_correct = NULL, score = NULL, answered_at = :now, updated_at = :now"
        ),
        {"sc": str(school_id), "a": str(attempt_id), "q": str(question_id),
         "o": str(option_id) if option_id is not None else None, "now": now},
    )


async def fetch_last_counted_event_at(conn: AsyncConnection, attempt_id: str) -> Any:
    return (await conn.execute(
        sa_text(
            "SELECT occurred_at FROM exam_events WHERE attempt_id = :a AND counted = true "
            "ORDER BY occurred_at DESC LIMIT 1"
        ),
        {"a": str(attempt_id)},
    )).scalar()


async def insert_proctor_event(
    conn: AsyncConnection, *, event_id: str, school_id: str, attempt_id: str,
    event_type: str, counted: bool, client_ts: datetime | None,
    question_id: str | None, metadata_json: str, occurred_at: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_events (id, school_id, attempt_id, event_type, counted, client_ts, "
            "question_id, event_details, occurred_at) "
            "VALUES (:id, :sc, :a, :ev, :cnt, :cts, :q, CAST(:meta AS jsonb), :now)"
        ),
        {"id": str(event_id), "sc": str(school_id), "a": str(attempt_id),
         "ev": event_type, "cnt": counted, "cts": client_ts, "q": str(question_id) if question_id else None,
         "meta": metadata_json, "now": occurred_at},
    )


async def insert_proctor_event_uncounted(
    conn: AsyncConnection, *, event_id: str, school_id: str, attempt_id: str,
    event_type: str, client_ts: datetime | None,
    question_id: str | None, metadata_json: str, occurred_at: datetime,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO exam_events (id, school_id, attempt_id, event_type, counted, client_ts, "
            "question_id, event_details, occurred_at) "
            "VALUES (:id, :sc, :a, :ev, false, :cts, :q, CAST(:meta AS jsonb), :now)"
        ),
        {"id": str(event_id), "sc": str(school_id), "a": str(attempt_id),
         "ev": event_type, "cts": client_ts, "q": str(question_id) if question_id else None,
         "meta": metadata_json, "now": occurred_at},
    )


async def update_attempt_violation(
    conn: AsyncConnection, attempt_id: str, violation_count: int, now: datetime
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE exam_attempts SET violation_count = :vc, last_seen_at = :now, updated_at = :now "
            "WHERE id = :a"
        ),
        {"vc": violation_count, "now": now, "a": str(attempt_id)},
    )
