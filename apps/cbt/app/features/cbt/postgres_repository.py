"""PostgreSQL CBT repository using psycopg (sync, dict rows)."""
from __future__ import annotations

import copy
import json
import threading
from datetime import datetime
from pathlib import Path
from typing import Any

import psycopg
from psycopg.rows import dict_row
from psycopg.types.json import Jsonb

from app.features.cbt.repository import CbtRepository

SCHEMA_PATH = Path(__file__).resolve().parents[3] / "migrations" / "0001_init.sql"

EXAM_COLS = (
    "e.id::text, e.org_id::text, e.school_id::text, e.class_id::text, e.subject_id::text, "
    "e.created_by::text, e.title, e.description, e.start_at, e.end_at, e.duration_minutes, "
    "e.shuffle_questions, e.shuffle_options, e.show_result, e.proctoring_enabled, "
    "e.tab_switch_detection, e.fullscreen_required, e.block_copy_paste, e.max_violations, "
    "e.status, e.created_at, e.updated_at"
)
EXAM_SELECT = (
    f"SELECT {EXAM_COLS}, c.name AS class_name, s.name AS subject_name "
    "FROM exam e JOIN class_ref c ON c.id = e.class_id "
    "LEFT JOIN subject_ref s ON s.id = e.subject_id "
)
ATTEMPT_COLS = (
    "a.id::text, a.org_id::text, a.school_id::text, a.exam_id::text, a.student_id::text, "
    "a.status, a.started_at, a.expires_at, a.submitted_at, a.score, a.max_score, "
    "a.violation_count, a.last_seen_at, a.submit_reason, a.question_order, a.option_orders, "
    "a.created_at, a.updated_at"
)


def _as_list(value: Any) -> list[Any]:
    if isinstance(value, str):
        try:
            return json.loads(value)
        except Exception:
            return []
    return list(value or [])


def _as_dict(value: Any) -> dict[str, Any]:
    if isinstance(value, str):
        try:
            return json.loads(value)
        except Exception:
            return {}
    return dict(value or {})


class PostgresCbtRepository:
    def __init__(self, dsn: str, apply_schema: bool = True) -> None:
        self._lock = threading.RLock()
        self._conn = psycopg.connect(dsn, row_factory=dict_row)
        if apply_schema:
            self.ensure_schema()

    def ensure_schema(self) -> None:
        sql = SCHEMA_PATH.read_text()
        with self._lock:
            with self._conn.cursor() as cur:
                for stmt in sql.split(";"):
                    stmt = stmt.strip()
                    if stmt:
                        cur.execute(stmt)
            self._conn.commit()

    def close(self) -> None:
        with self._lock:
            self._conn.close()

    def _one(self, sql: str, params: tuple[Any, ...] = ()) -> dict[str, Any] | None:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
                row = cur.fetchone()
            self._conn.commit()
        return dict(row) if row is not None else None

    def _all(self, sql: str, params: tuple[Any, ...] = ()) -> list[dict[str, Any]]:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
                rows = cur.fetchall()
            self._conn.commit()
        return [dict(r) for r in rows]

    def _exec(self, sql: str, params: tuple[Any, ...] = ()) -> None:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
            self._conn.commit()

    def ping(self) -> None:
        self._one("SELECT 1 AS ok")

    # --- read-model projections ---
    def upsert_class(self, org_id: str, class_id: str, school_id: str, name: str) -> None:
        self._exec(
            "INSERT INTO class_ref (id, org_id, school_id, name) VALUES (%s::uuid,%s::uuid,%s::uuid,%s) "
            "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, school_id=EXCLUDED.school_id, name=EXCLUDED.name",
            (class_id, org_id, school_id, name),
        )

    def upsert_subject(self, org_id: str, subject_id: str, name: str) -> None:
        self._exec(
            "INSERT INTO subject_ref (id, org_id, name) VALUES (%s::uuid,%s::uuid,%s) "
            "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, name=EXCLUDED.name",
            (subject_id, org_id, name),
        )

    def upsert_teach(self, class_id: str, teacher_id: str) -> None:
        self._exec(
            "INSERT INTO teach_ref (class_id, teacher_id) VALUES (%s::uuid,%s::uuid) ON CONFLICT DO NOTHING",
            (class_id, teacher_id),
        )

    def upsert_student(self, org_id: str, student_id: str, school_id: str, user_id: str | None,
                       full_name: str, nis: str) -> None:
        self._exec(
            "INSERT INTO student_ref (id, org_id, school_id, user_id, full_name, nis) "
            "VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s,%s) "
            "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, school_id=EXCLUDED.school_id, "
            "user_id=EXCLUDED.user_id, full_name=EXCLUDED.full_name, nis=EXCLUDED.nis",
            (student_id, org_id, school_id, user_id, full_name, nis),
        )

    def upsert_enroll(self, org_id: str, enroll_id: str, class_id: str, student_id: str, status: str) -> None:
        self._exec(
            "INSERT INTO enroll_ref (id, org_id, class_id, student_id, status) VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s) "
            "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, class_id=EXCLUDED.class_id, "
            "student_id=EXCLUDED.student_id, status=EXCLUDED.status",
            (enroll_id, org_id, class_id, student_id, status),
        )

    def upsert_guard(self, org_id: str, student_id: str, user_id: str) -> None:
        self._exec(
            "INSERT INTO guard_ref (org_id, student_id, user_id) VALUES (%s::uuid,%s::uuid,%s::uuid) ON CONFLICT DO NOTHING",
            (org_id, student_id, user_id),
        )

    def get_class(self, class_id: str) -> dict[str, Any] | None:
        return self._one(
            "SELECT id::text, org_id::text, school_id::text, name FROM class_ref WHERE id=%s::uuid",
            (class_id,),
        )

    def teacher_assigned(self, class_id: str, user_id: str) -> bool:
        row = self._one(
            "SELECT 1 AS ok FROM teach_ref WHERE class_id=%s::uuid AND teacher_id=%s::uuid",
            (class_id, user_id),
        )
        return row is not None

    def subject_exists(self, org_id: str, subject_id: str) -> bool:
        row = self._one(
            "SELECT 1 AS ok FROM subject_ref WHERE id=%s::uuid AND org_id=%s::uuid",
            (subject_id, org_id),
        )
        return row is not None

    def get_student_by_user(self, org_id: str, user_id: str) -> dict[str, Any] | None:
        return self._one(
            "SELECT id::text, org_id::text, school_id::text, user_id::text, full_name, nis "
            "FROM student_ref WHERE org_id=%s::uuid AND user_id=%s::uuid LIMIT 1",
            (org_id, user_id),
        )

    def student_for_parent(self, org_id: str, student_id: str, parent_user_id: str) -> dict[str, Any] | None:
        return self._one(
            "SELECT s.id::text, s.org_id::text, s.school_id::text, s.user_id::text, s.full_name, s.nis "
            "FROM student_ref s JOIN guard_ref g ON g.student_id=s.id AND g.org_id=s.org_id "
            "WHERE s.org_id=%s::uuid AND s.id=%s::uuid AND g.user_id=%s::uuid LIMIT 1",
            (org_id, student_id, parent_user_id),
        )

    def enrollment_active(self, student_id: str, class_id: str) -> bool:
        row = self._one(
            "SELECT 1 AS ok FROM enroll_ref WHERE student_id=%s::uuid AND class_id=%s::uuid AND status='active' LIMIT 1",
            (student_id, class_id),
        )
        return row is not None

    def list_enrolled_students(self, org_id: str, class_id: str) -> list[dict[str, Any]]:
        return self._all(
            "SELECT DISTINCT s.id::text, s.org_id::text, s.school_id::text, s.user_id::text, s.full_name, s.nis "
            "FROM enroll_ref e JOIN student_ref s ON s.id=e.student_id AND s.org_id=e.org_id "
            "WHERE e.org_id=%s::uuid AND e.class_id=%s::uuid AND e.status='active' AND s.user_id IS NOT NULL",
            (org_id, class_id),
        )

    # --- exams ---
    def insert_exam(self, exam: dict[str, Any]) -> None:
        self._exec(
            "INSERT INTO exam (id, org_id, school_id, class_id, subject_id, created_by, title, description, "
            "start_at, end_at, duration_minutes, shuffle_questions, shuffle_options, show_result, "
            "proctoring_enabled, tab_switch_detection, fullscreen_required, block_copy_paste, max_violations, "
            "status, created_at, updated_at) VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s::uuid,"
            "%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",
            (
                exam["id"], exam["org_id"], exam["school_id"], exam["class_id"], exam.get("subject_id"),
                exam["created_by"], exam["title"], exam.get("description"), exam["start_at"], exam["end_at"],
                exam["duration_minutes"], exam["shuffle_questions"], exam["shuffle_options"], exam["show_result"],
                exam["proctoring_enabled"], exam["tab_switch_detection"], exam["fullscreen_required"],
                exam["block_copy_paste"], exam.get("max_violations"), exam["status"], exam["created_at"], exam["updated_at"],
            ),
        )

    def fetch_exam(self, org_id: str, exam_id: str) -> dict[str, Any] | None:
        return self._one(EXAM_SELECT + "WHERE e.org_id=%s::uuid AND e.id=%s::uuid", (org_id, exam_id))

    def list_exams(self, org_id: str, class_id: str | None, user_id: str, assigned_only: bool) -> list[dict[str, Any]]:
        sql = EXAM_SELECT + "WHERE e.org_id=%s::uuid"
        params: list[Any] = [org_id]
        if class_id is not None:
            sql += " AND e.class_id=%s::uuid"
            params.append(class_id)
        if assigned_only:
            sql += (
                " AND (e.created_by=%s::uuid OR EXISTS (SELECT 1 FROM teach_ref t "
                "WHERE t.class_id=e.class_id AND t.teacher_id=%s::uuid))"
            )
            params.extend([user_id, user_id])
        sql += " ORDER BY e.start_at DESC, e.created_at DESC LIMIT 200"
        return self._all(sql, tuple(params))

    def update_exam_status(self, org_id: str, exam_id: str, status: str) -> None:
        self._exec(
            "UPDATE exam SET status=%s, updated_at=now() WHERE org_id=%s::uuid AND id=%s::uuid",
            (status, org_id, exam_id),
        )

    def delete_exam(self, org_id: str, exam_id: str) -> None:
        self._exec("DELETE FROM exam WHERE org_id=%s::uuid AND id=%s::uuid", (org_id, exam_id))

    def touch_exam(self, org_id: str, exam_id: str) -> None:
        self._exec("UPDATE exam SET updated_at=now() WHERE org_id=%s::uuid AND id=%s::uuid", (org_id, exam_id))

    def fetch_exam_stats(self, exam_id: str) -> dict[str, Any]:
        row = self._one(
            "SELECT (SELECT count(*) FROM ques q WHERE q.exam_id=%s::uuid) AS question_count, "
            "(SELECT COALESCE(SUM(points),0) FROM ques q WHERE q.exam_id=%s::uuid) AS total_points, "
            "(SELECT count(*) FROM att a WHERE a.exam_id=%s::uuid) AS attempt_count, "
            "(SELECT count(*) FROM att a WHERE a.exam_id=%s::uuid AND a.status<>'in_progress') AS submitted_count",
            (exam_id, exam_id, exam_id, exam_id),
        ) or {}
        return {
            "question_count": int(row.get("question_count") or 0),
            "total_points": float(row.get("total_points") or 0),
            "attempt_count": int(row.get("attempt_count") or 0),
            "submitted_count": int(row.get("submitted_count") or 0),
        }

    # --- questions ---
    def next_question_position(self, exam_id: str) -> int:
        row = self._one(
            "SELECT COALESCE(MAX(position),0)+1 AS pos FROM ques WHERE exam_id=%s::uuid", (exam_id,)
        ) or {}
        return int(row.get("pos") or 1)

    def insert_question(self, question: dict[str, Any], options: list[dict[str, Any]]) -> None:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(
                    "INSERT INTO ques (id, org_id, school_id, exam_id, question_type, prompt, points, position, created_at) "
                    "VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s,%s,%s,%s,%s)",
                    (
                        question["id"], question["org_id"], question["school_id"], question["exam_id"],
                        question.get("question_type", "multiple_choice"), question["prompt"],
                        float(question["points"]), int(question["position"]), question["created_at"],
                    ),
                )
                for o in options:
                    cur.execute(
                        "INSERT INTO opt (id, org_id, school_id, question_id, label, is_correct, position) "
                        "VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s,%s,%s)",
                        (o["id"], o["org_id"], o["school_id"], question["id"], o["label"], o["is_correct"], o["position"]),
                    )
            self._conn.commit()

    def fetch_questions(self, exam_id: str) -> list[dict[str, Any]]:
        qrows = self._all(
            "SELECT id::text, exam_id::text, question_type, prompt, points, position, created_at "
            "FROM ques WHERE exam_id=%s::uuid ORDER BY position, created_at, id",
            (exam_id,),
        )
        orows = self._all(
            "SELECT o.id::text, o.question_id::text, o.label, o.is_correct, o.position "
            "FROM opt o JOIN ques q ON q.id=o.question_id WHERE q.exam_id=%s::uuid "
            "ORDER BY o.position, o.id",
            (exam_id,),
        )
        by_q: dict[str, list[dict[str, Any]]] = {}
        for o in orows:
            by_q.setdefault(o["question_id"], []).append({
                "id": o["id"], "question_id": o["question_id"], "label": o["label"],
                "is_correct": bool(o["is_correct"]), "position": int(o["position"] or 0),
            })
        out = []
        for q in qrows:
            item = dict(q)
            item["points"] = float(q["points"] or 0)
            item["position"] = int(q["position"] or 0)
            item["options"] = by_q.get(q["id"], [])
            out.append(item)
        return out

    def fetch_question_context(self, org_id: str, question_id: str) -> dict[str, Any] | None:
        return self._one(
            "SELECT q.id::text, q.exam_id::text, e.class_id::text, e.status "
            "FROM ques q JOIN exam e ON e.id=q.exam_id WHERE q.org_id=%s::uuid AND q.id=%s::uuid",
            (org_id, question_id),
        )

    def delete_question(self, org_id: str, question_id: str) -> None:
        self._exec("DELETE FROM ques WHERE org_id=%s::uuid AND id=%s::uuid", (org_id, question_id))

    # --- attempts ---
    def _attempt_row(self, row: dict[str, Any] | None) -> dict[str, Any] | None:
        if row is None:
            return None
        item = dict(row)
        item["question_order"] = _as_list(item.get("question_order"))
        item["option_orders"] = _as_dict(item.get("option_orders"))
        if item.get("score") is not None:
            item["score"] = float(item["score"])
        if item.get("max_score") is not None:
            item["max_score"] = float(item["max_score"])
        return item

    def insert_attempt(self, attempt: dict[str, Any]) -> None:
        self._exec(
            "INSERT INTO att (id, org_id, school_id, exam_id, student_id, status, started_at, expires_at, "
            "max_score, violation_count, last_seen_at, question_order, option_orders, created_at, updated_at) "
            "VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",
            (
                attempt["id"], attempt["org_id"], attempt["school_id"], attempt["exam_id"], attempt["student_id"],
                attempt["status"], attempt["started_at"], attempt["expires_at"], attempt.get("max_score"),
                int(attempt.get("violation_count") or 0), attempt.get("last_seen_at"),
                Jsonb(attempt.get("question_order") or []), Jsonb(attempt.get("option_orders") or {}),
                attempt["created_at"], attempt["updated_at"],
            ),
        )

    def fetch_attempt(self, org_id: str, attempt_id: str) -> dict[str, Any] | None:
        return self._attempt_row(self._one(
            f"SELECT {ATTEMPT_COLS} FROM att a WHERE a.org_id=%s::uuid AND a.id=%s::uuid", (org_id, attempt_id)
        ))

    def find_attempt_by_exam_student(self, org_id: str, exam_id: str, student_id: str) -> dict[str, Any] | None:
        return self._attempt_row(self._one(
            f"SELECT {ATTEMPT_COLS} FROM att a WHERE a.org_id=%s::uuid AND a.exam_id=%s::uuid AND a.student_id=%s::uuid",
            (org_id, exam_id, student_id),
        ))

    def touch_attempt(self, attempt_id: str, now: datetime) -> None:
        self._exec("UPDATE att SET last_seen_at=%s, updated_at=%s WHERE id=%s::uuid", (now, now, attempt_id))

    def update_attempt_violation(self, attempt_id: str, count: int, now: datetime) -> None:
        self._exec(
            "UPDATE att SET violation_count=%s, last_seen_at=%s, updated_at=%s WHERE id=%s::uuid",
            (count, now, now, attempt_id),
        )

    def finalize_attempt(self, attempt_id: str, status: str, now: datetime, score: float,
                         max_score: float, reason: str) -> None:
        self._exec(
            "UPDATE att SET status=%s, submitted_at=%s, score=%s, max_score=%s, submit_reason=%s, "
            "last_seen_at=%s, updated_at=%s WHERE id=%s::uuid",
            (status, now, score, max_score, reason, now, now, attempt_id),
        )

    def fetch_answers(self, attempt_id: str) -> dict[str, str]:
        rows = self._all(
            "SELECT question_id::text, option_id::text FROM ans WHERE attempt_id=%s::uuid AND option_id IS NOT NULL",
            (attempt_id,),
        )
        return {r["question_id"]: r["option_id"] for r in rows}

    def upsert_answer(self, org_id: str, attempt_id: str, question_id: str, option_id: str | None,
                      now: datetime) -> None:
        self._exec(
            "INSERT INTO ans (id, org_id, school_id, attempt_id, question_id, option_id, answered_at, updated_at) "
            "SELECT gen_random_uuid(), a.org_id, a.school_id, a.id, %s::uuid, %s::uuid, %s, %s "
            "FROM att a WHERE a.id=%s::uuid AND a.org_id=%s::uuid "
            "ON CONFLICT (attempt_id, question_id) DO UPDATE SET option_id=EXCLUDED.option_id, "
            "is_correct=NULL, score=NULL, answered_at=EXCLUDED.answered_at, updated_at=EXCLUDED.updated_at",
            (question_id, option_id, now, now, attempt_id, org_id),
        )

    def update_answer_grade(self, attempt_id: str, question_id: str, is_correct: bool, score: float) -> None:
        self._exec(
            "UPDATE ans SET is_correct=%s, score=%s, updated_at=now() WHERE attempt_id=%s::uuid AND question_id=%s::uuid",
            (is_correct, score, attempt_id, question_id),
        )

    def fetch_last_counted_event_at(self, attempt_id: str) -> datetime | None:
        row = self._one(
            "SELECT occurred_at FROM evt WHERE attempt_id=%s::uuid AND counted=true ORDER BY occurred_at DESC LIMIT 1",
            (attempt_id,),
        )
        return row["occurred_at"] if row else None

    def insert_event(self, event: dict[str, Any]) -> None:
        self._exec(
            "INSERT INTO evt (id, org_id, school_id, attempt_id, event_type, counted, client_ts, question_id, "
            "event_details, occurred_at) VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,%s,%s,%s,%s::uuid,%s,%s)",
            (
                event["id"], event["org_id"], event["school_id"], event["attempt_id"], event["event_type"],
                event["counted"], event.get("client_ts"), event.get("question_id"),
                Jsonb(event.get("event_details") or {}), event["occurred_at"],
            ),
        )

    def fetch_events(self, attempt_id: str) -> list[dict[str, Any]]:
        rows = self._all(
            "SELECT id::text, org_id::text, school_id::text, attempt_id::text, event_type, counted, "
            "client_ts, question_id::text, event_details, occurred_at FROM evt "
            "WHERE attempt_id=%s::uuid ORDER BY occurred_at DESC, id DESC LIMIT 200",
            (attempt_id,),
        )
        for r in rows:
            r["event_details"] = _as_dict(r.get("event_details"))
        return rows

    def fetch_monitor_attempts(self, org_id: str, exam_id: str) -> list[dict[str, Any]]:
        rows = self._all(
            "SELECT a.id::text AS attempt_id, a.student_id::text, "
            "s.full_name AS student_name, s.nis, a.status, a.started_at, a.expires_at, a.submitted_at, "
            "a.score, a.max_score, a.violation_count, a.last_seen_at, a.submit_reason, "
            "(SELECT count(*) FROM evt ev WHERE ev.attempt_id=a.id) AS event_count, "
            "(SELECT count(*) FROM evt ev WHERE ev.attempt_id=a.id AND ev.counted) AS counted_count, "
            "(SELECT ev.event_type FROM evt ev WHERE ev.attempt_id=a.id ORDER BY ev.occurred_at DESC, ev.id DESC LIMIT 1) AS last_type, "
            "(SELECT ev.occurred_at FROM evt ev WHERE ev.attempt_id=a.id ORDER BY ev.occurred_at DESC, ev.id DESC LIMIT 1) AS last_at "
            "FROM att a JOIN student_ref s ON s.id=a.student_id AND s.org_id=a.org_id "
            "WHERE a.org_id=%s::uuid AND a.exam_id=%s::uuid "
            "ORDER BY (a.status='in_progress') DESC, a.started_at DESC",
            (org_id, exam_id),
        )
        out = []
        for r in rows:
            item = dict(r)
            item["id"] = item["attempt_id"]
            if item.get("score") is not None:
                item["score"] = float(item["score"])
            if item.get("max_score") is not None:
                item["max_score"] = float(item["max_score"])
            item["event_count"] = int(item.get("event_count") or 0)
            item["counted_count"] = int(item.get("counted_count") or 0)
            item["violation_count"] = int(item.get("violation_count") or 0)
            out.append(item)
        return out

    def list_my_exams(self, org_id: str, student_id: str) -> list[dict[str, Any]]:
        rows = self._all(
            f"SELECT {EXAM_COLS}, c.name AS class_name, s.name AS subject_name, a.id::text AS attempt_id "
            "FROM exam e JOIN class_ref c ON c.id=e.class_id LEFT JOIN subject_ref s ON s.id=e.subject_id "
            "JOIN enroll_ref en ON en.class_id=e.class_id AND en.org_id=e.org_id AND en.status='active' "
            "AND en.student_id=%s::uuid "
            "LEFT JOIN att a ON a.exam_id=e.id AND a.student_id=%s::uuid AND a.org_id=e.org_id "
            "WHERE e.org_id=%s::uuid AND e.status IN ('published','closed') "
            "ORDER BY e.start_at DESC, e.created_at DESC LIMIT 100",
            (student_id, student_id, org_id),
        )
        return rows
