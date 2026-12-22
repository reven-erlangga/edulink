"""Repository feature assignments — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from datetime import datetime
from typing import Any

from sqlalchemy import bindparam
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

from app.domains.tenant.services.videos import VIDEO_COLUMNS


async def list_assignments(conn: AsyncConnection, where: str, params: dict[str, Any]) -> list[Any]:
    rows = (await conn.execute(
        sa_text(
            f"SELECT id, class_id, subject_id, title, description, due_at, max_score, status, attachment_url "
            f"FROM assignments WHERE {where} ORDER BY created_at DESC LIMIT :lim OFFSET :off"
        ),
        params,
    )).all()
    return list(rows)


async def fetch_student_id_by_user_id(conn: AsyncConnection, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"),
        {"u": str(user_id)},
    )).scalar()


async def fetch_assignment_school_and_due(conn: AsyncConnection, assignment_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, due_at FROM assignments WHERE id = :a"),
        {"a": str(assignment_id)},
    )).first()


async def fetch_child_student_ids(conn: AsyncConnection, user_id: str) -> list[Any]:
    """Student IDs milik wali yang login (untuk batasan tampilan submission parent)."""
    rows = (await conn.execute(
        sa_text(
            "SELECT DISTINCT sg.student_id FROM student_guardians sg "
            "JOIN guardians g ON g.id = sg.guardian_id WHERE g.user_id = :u"
        ),
        {"u": user_id},
    )).all()
    return list(rows)


async def list_assignment_submissions(
    conn: AsyncConnection, assignment_id: str, mine: str | None
) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT s.id, s.student_id, st.full_name, s.content, s.attachment_url, s.score, s.feedback, "
                "s.submitted_at, s.graded_at FROM assignment_submissions s "
                "JOIN students st ON st.id = s.student_id "
                "WHERE s.assignment_id = :a AND (CAST(:mine AS uuid) IS NULL OR s.student_id = CAST(:mine AS uuid)) ORDER BY s.submitted_at"),
        {"a": str(assignment_id), "mine": mine},
    )).all()
    return list(rows)


async def list_student_assignments(conn: AsyncConnection, student_id: str) -> list[Any]:
    """Tugas di kelas aktif siswa + submission siswa itu (LEFT JOIN)."""
    rows = (await conn.execute(
        sa_text(
            "SELECT a.id, a.title, a.description, a.due_at, a.max_score, a.status, "
            "s.id AS submission_id, s.score, s.feedback, s.submitted_at "
            "FROM assignments a "
            "JOIN enrollments e ON e.class_id = a.class_id AND e.status = 'active' "
            "LEFT JOIN assignment_submissions s ON s.assignment_id = a.id AND s.student_id = e.student_id "
            "WHERE e.student_id = :s "
            "ORDER BY a.due_at DESC NULLS LAST, a.created_at DESC LIMIT 100"
        ),
        {"s": str(student_id)},
    )).all()
    return list(rows)


async def list_my_submissions(conn: AsyncConnection, where: str, params: dict[str, Any]) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT s.id, s.assignment_id, s.student_id, st.full_name, s.content, s.attachment_url, "
                "s.score, s.feedback, s.submitted_at, s.graded_at, a.due_at "
                "FROM assignment_submissions s JOIN students st ON st.id = s.student_id "
                "JOIN assignments a ON a.id = s.assignment_id "
                f"WHERE {where} ORDER BY s.submitted_at DESC LIMIT 100"),
        params,
    )).all()
    return list(rows)


async def list_materials(conn: AsyncConnection, where: str, params: dict[str, Any]) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, class_id, subject_id, teacher_id, title, description, url, created_at, video_id "
            f"FROM class_materials WHERE {where} ORDER BY created_at DESC LIMIT 100"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def list_material_attachments(
    conn: AsyncConnection, material_ids: list[str]
) -> list[dict[str, Any]]:
    stmt = sa_text(
        "SELECT id, material_id, storage_key AS key, name, mime, size_bytes "
        "FROM material_attachments WHERE material_id IN :mids ORDER BY created_at"
    ).bindparams(bindparam("mids", expanding=True))
    rows = (await conn.execute(stmt, {"mids": material_ids})).mappings().all()
    return [dict(r) for r in rows]


async def list_learning_videos(
    conn: AsyncConnection, where: str, params: dict[str, Any]
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            f"SELECT {VIDEO_COLUMNS} FROM learning_videos WHERE {where} "
            "ORDER BY created_at DESC LIMIT 100"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_learning_video(conn: AsyncConnection, video_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text(f"SELECT {VIDEO_COLUMNS} FROM learning_videos WHERE id = :id"),
        {"id": str(video_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_class_school_id(conn: AsyncConnection, class_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id FROM classes WHERE id = :c"), {"c": str(class_id)},
    )).first()


async def insert_assignment(
    conn: AsyncConnection,
    assignment_id: str,
    school_id: str,
    class_id: str,
    subject_id: str | None,
    teacher_id: str,
    title: str,
    description: str | None,
    due_at: datetime | None,
    max_score: float,
    attachment_url: str | None = None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO assignments (id, school_id, class_id, subject_id, teacher_id, title, description, due_at, max_score, attachment_url) "
            "VALUES (:id, :sc, :cid, :sub, :tid, :t, :d, :due, :ms, :att)"
        ),
        {
            "id": str(assignment_id),
            "sc": school_id,
            "cid": str(class_id),
            "sub": str(subject_id) if subject_id else None,
            "tid": str(teacher_id),
            "t": title,
            "d": description,
            "due": due_at,
            "ms": max_score,
            "att": attachment_url,
        },
    )


async def insert_assignment_notifications(
    conn: AsyncConnection,
    organization_id: str,
    school_id: str,
    title: str,
    body: str,
    link: str,
    class_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
            "SELECT gen_random_uuid(), :org, :sc, st.user_id, :title, :body, 'assignment', :link "
            "FROM enrollments e JOIN students st ON st.id = e.student_id "
            "WHERE e.class_id = :cid AND e.status = 'active' AND st.user_id IS NOT NULL"
        ),
        {"org": str(organization_id), "sc": school_id, "title": title,
         "body": body, "link": link, "cid": str(class_id)},
    )


async def fetch_assignment_push_subscriptions(conn: AsyncConnection, class_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT ps.endpoint, ps.p256dh, ps.auth FROM push_subscriptions ps "
            "JOIN students st ON st.user_id = ps.user_id "
            "JOIN enrollments e ON e.student_id = st.id "
            "WHERE e.class_id = :cid AND e.status = 'active'"
        ),
        {"cid": str(class_id)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_student_by_user_id(conn: AsyncConnection, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, full_name FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"),
        {"u": str(user_id)},
    )).first()


async def fetch_assignment_for_submission(conn: AsyncConnection, assignment_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT school_id, class_id, due_at, max_score, status FROM assignments WHERE id = :a"),
        {"a": str(assignment_id)},
    )).first()


async def fetch_enrollment_active(conn: AsyncConnection, student_id: str, class_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM enrollments WHERE student_id = :s AND class_id = :c AND status = 'active'"),
        {"s": str(student_id), "c": str(class_id)},
    )).scalar()


async def fetch_previous_submission(conn: AsyncConnection, assignment_id: str, student_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, graded_at FROM assignment_submissions WHERE assignment_id = :a AND student_id = :s"),
        {"a": str(assignment_id), "s": str(student_id)},
    )).first()


async def insert_assignment_submission(
    conn: AsyncConnection,
    submission_id: str,
    school_id: str,
    assignment_id: str,
    student_id: str,
    content: str | None,
    attachment_url: str | None,
    now: datetime,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO assignment_submissions (id, school_id, assignment_id, student_id, content, attachment_url, submitted_at) "
                "VALUES (:id, :sc, :a, :st, :c, :att, :now)"),
        {"id": str(submission_id), "sc": str(school_id), "a": str(assignment_id), "st": str(student_id),
         "c": content, "att": attachment_url, "now": now},
    )


async def update_assignment_submission(
    conn: AsyncConnection,
    submission_id: str,
    content: str | None,
    attachment_url: str | None,
    now: datetime,
) -> None:
    await conn.execute(
        sa_text("UPDATE assignment_submissions SET content = :c, attachment_url = :att, submitted_at = :now "
                "WHERE id = :id"),
        {"c": content, "att": attachment_url, "now": now, "id": str(submission_id)},
    )


async def fetch_submission_for_grading(conn: AsyncConnection, submission_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT s.school_id, s.assignment_id, s.student_id, s.content, s.attachment_url, s.submitted_at, "
                "a.max_score, a.due_at, st.full_name FROM assignment_submissions s "
                "JOIN assignments a ON a.id = s.assignment_id "
                "JOIN students st ON st.id = s.student_id WHERE s.id = :id"),
        {"id": str(submission_id)},
    )).first()


async def update_submission_grade(
    conn: AsyncConnection,
    submission_id: str,
    score: float,
    feedback: str | None,
    now: datetime,
    graded_by: str,
) -> None:
    await conn.execute(
        sa_text("UPDATE assignment_submissions SET score = :sc, feedback = :fb, graded_at = :now, graded_by = :by WHERE id = :id"),
        {"sc": score, "fb": feedback, "now": now, "by": str(graded_by), "id": str(submission_id)},
    )


async def fetch_learning_video_school_id(conn: AsyncConnection, video_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id, school_id FROM learning_videos WHERE id = :v"), {"v": str(video_id)}
    )).first()


async def insert_material(
    conn: AsyncConnection,
    material_id: str,
    school_id: str,
    class_id: str,
    subject_id: str | None,
    teacher_id: str,
    title: str,
    description: str | None,
    url: str | None,
    now: datetime,
    video_id: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO class_materials (id, school_id, class_id, subject_id, teacher_id, title, description, url, created_at, video_id) "
            "VALUES (:id, :sc, :c, :sub, :tid, :t, :d, :u, :now, :vid)"
        ),
        {"id": str(material_id), "sc": str(school_id), "c": str(class_id), "sub": str(subject_id) if subject_id else None,
         "tid": str(teacher_id), "t": title, "d": description,
         "u": url, "now": now,
         "vid": str(video_id) if video_id else None},
    )


async def insert_material_attachment(
    conn: AsyncConnection,
    attachment_id: str,
    school_id: str,
    material_id: str,
    key: str,
    name: str,
    mime: str,
    size_bytes: int,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO material_attachments (id, school_id, material_id, storage_key, name, mime, size_bytes) "
            "VALUES (:id, :sc, :mid, :key, :name, :mime, :size)"
        ),
        {"id": str(attachment_id), "sc": str(school_id), "mid": str(material_id), "key": key,
         "name": name, "mime": mime, "size": size_bytes},
    )


async def list_material_attachment_keys(conn: AsyncConnection, material_id: str) -> list[Any]:
    rows = (await conn.execute(
        sa_text("SELECT storage_key FROM material_attachments WHERE material_id = :id"), {"id": str(material_id)}
    )).all()
    return list(rows)


async def delete_material_attachments(conn: AsyncConnection, material_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM material_attachments WHERE material_id = :id"), {"id": str(material_id)})


async def delete_material(conn: AsyncConnection, material_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM class_materials WHERE id = :id"), {"id": str(material_id)})


async def update_learning_video(
    conn: AsyncConnection, video_id: str, title: str, description: str | None
) -> None:
    await conn.execute(
        sa_text(
            "UPDATE learning_videos SET title = :t, description = :d, updated_at = now() WHERE id = :id"
        ),
        {"t": title, "d": description, "id": str(video_id)},
    )


async def fetch_learning_video_id(conn: AsyncConnection, video_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT id FROM learning_videos WHERE id = :id"), {"id": str(video_id)}
    )).first()


async def clear_material_video(conn: AsyncConnection, video_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE class_materials SET video_id = NULL WHERE video_id = :id"), {"id": str(video_id)}
    )


async def delete_learning_video(conn: AsyncConnection, video_id: str) -> None:
    await conn.execute(sa_text("DELETE FROM learning_videos WHERE id = :id"), {"id": str(video_id)})
