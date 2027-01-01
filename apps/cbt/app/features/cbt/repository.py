"""CBT repository port and in-memory adapter for unit/feature tests."""
from __future__ import annotations

import copy
import threading
import uuid
from datetime import datetime, timezone
from typing import Any, Protocol


class CbtRepository(Protocol):
    def ping(self) -> None: ...

    # Read-model projections (class/subject/teacher/student/enrollment/guardian).
    def upsert_class(self, org_id: str, class_id: str, school_id: str, name: str) -> None: ...
    def upsert_subject(self, org_id: str, subject_id: str, name: str) -> None: ...
    def upsert_teach(self, class_id: str, teacher_id: str) -> None: ...
    def upsert_student(self, org_id: str, student_id: str, school_id: str, user_id: str | None,
                       full_name: str, nis: str) -> None: ...
    def upsert_enroll(self, org_id: str, enroll_id: str, class_id: str, student_id: str, status: str) -> None: ...
    def upsert_guard(self, org_id: str, student_id: str, user_id: str) -> None: ...

    def get_class(self, class_id: str) -> dict[str, Any] | None: ...
    def teacher_assigned(self, class_id: str, user_id: str) -> bool: ...
    def subject_exists(self, org_id: str, subject_id: str) -> bool: ...
    def get_student_by_user(self, org_id: str, user_id: str) -> dict[str, Any] | None: ...
    def student_for_parent(self, org_id: str, student_id: str, parent_user_id: str) -> dict[str, Any] | None: ...
    def enrollment_active(self, student_id: str, class_id: str) -> bool: ...
    def list_enrolled_students(self, org_id: str, class_id: str) -> list[dict[str, Any]]: ...

    def insert_exam(self, exam: dict[str, Any]) -> None: ...
    def fetch_exam(self, org_id: str, exam_id: str) -> dict[str, Any] | None: ...
    def list_exams(self, org_id: str, class_id: str | None, user_id: str, assigned_only: bool) -> list[dict[str, Any]]: ...
    def update_exam_status(self, org_id: str, exam_id: str, status: str) -> None: ...
    def delete_exam(self, org_id: str, exam_id: str) -> None: ...
    def touch_exam(self, org_id: str, exam_id: str) -> None: ...
    def fetch_exam_stats(self, exam_id: str) -> dict[str, Any]: ...

    def next_question_position(self, exam_id: str) -> int: ...
    def insert_question(self, question: dict[str, Any], options: list[dict[str, Any]]) -> None: ...
    def fetch_questions(self, exam_id: str) -> list[dict[str, Any]]: ...
    def fetch_question_context(self, org_id: str, question_id: str) -> dict[str, Any] | None: ...
    def delete_question(self, org_id: str, question_id: str) -> None: ...

    def insert_attempt(self, attempt: dict[str, Any]) -> None: ...
    def fetch_attempt(self, org_id: str, attempt_id: str) -> dict[str, Any] | None: ...
    def find_attempt_by_exam_student(self, org_id: str, exam_id: str, student_id: str) -> dict[str, Any] | None: ...
    def touch_attempt(self, attempt_id: str, now: datetime) -> None: ...
    def update_attempt_violation(self, attempt_id: str, count: int, now: datetime) -> None: ...
    def finalize_attempt(self, attempt_id: str, status: str, now: datetime, score: float,
                         max_score: float, reason: str) -> None: ...
    def fetch_answers(self, attempt_id: str) -> dict[str, str]: ...
    def upsert_answer(self, org_id: str, attempt_id: str, question_id: str, option_id: str | None,
                      now: datetime) -> None: ...
    def update_answer_grade(self, attempt_id: str, question_id: str, is_correct: bool, score: float) -> None: ...
    def fetch_last_counted_event_at(self, attempt_id: str) -> datetime | None: ...
    def insert_event(self, event: dict[str, Any]) -> None: ...
    def fetch_events(self, attempt_id: str) -> list[dict[str, Any]]: ...
    def fetch_monitor_attempts(self, org_id: str, exam_id: str) -> list[dict[str, Any]]: ...
    def list_my_exams(self, org_id: str, student_id: str) -> list[dict[str, Any]]: ...


def _iso_now() -> datetime:
    return datetime.now(timezone.utc)


class MemoryCbtRepository:
    def __init__(self) -> None:
        self._lock = threading.RLock()
        self.classes: dict[str, dict[str, Any]] = {}
        self.subjects: dict[str, dict[str, Any]] = {}
        self.teaches: set[tuple[str, str]] = set()
        self.students: dict[str, dict[str, Any]] = {}
        self.enrolls: dict[str, dict[str, Any]] = {}
        self.guards: set[tuple[str, str, str]] = set()
        self.exams: dict[str, dict[str, Any]] = {}
        self.questions: dict[str, dict[str, Any]] = {}
        self.attempts: dict[str, dict[str, Any]] = {}
        self.answers: dict[tuple[str, str], dict[str, Any]] = {}
        self.events: list[dict[str, Any]] = []

    def ping(self) -> None:
        return None

    def upsert_class(self, org_id: str, class_id: str, school_id: str, name: str) -> None:
        with self._lock:
            self.classes[class_id] = {"id": class_id, "org_id": org_id, "school_id": school_id, "name": name}

    def upsert_subject(self, org_id: str, subject_id: str, name: str) -> None:
        with self._lock:
            self.subjects[subject_id] = {"id": subject_id, "org_id": org_id, "name": name}

    def upsert_teach(self, class_id: str, teacher_id: str) -> None:
        with self._lock:
            self.teaches.add((class_id, teacher_id))

    def upsert_student(self, org_id: str, student_id: str, school_id: str, user_id: str | None,
                       full_name: str, nis: str) -> None:
        with self._lock:
            self.students[student_id] = {
                "id": student_id, "org_id": org_id, "school_id": school_id, "user_id": user_id,
                "full_name": full_name, "nis": nis,
            }

    def upsert_enroll(self, org_id: str, enroll_id: str, class_id: str, student_id: str, status: str) -> None:
        with self._lock:
            self.enrolls[enroll_id] = {
                "id": enroll_id, "org_id": org_id, "class_id": class_id,
                "student_id": student_id, "status": status,
            }

    def upsert_guard(self, org_id: str, student_id: str, user_id: str) -> None:
        with self._lock:
            self.guards.add((org_id, student_id, user_id))

    def get_class(self, class_id: str) -> dict[str, Any] | None:
        with self._lock:
            row = self.classes.get(class_id)
            return copy.deepcopy(row) if row else None

    def teacher_assigned(self, class_id: str, user_id: str) -> bool:
        with self._lock:
            return (class_id, user_id) in self.teaches

    def subject_exists(self, org_id: str, subject_id: str) -> bool:
        with self._lock:
            row = self.subjects.get(subject_id)
            return bool(row and row["org_id"] == org_id)

    def get_student_by_user(self, org_id: str, user_id: str) -> dict[str, Any] | None:
        with self._lock:
            for row in self.students.values():
                if row["org_id"] == org_id and row["user_id"] == user_id:
                    return copy.deepcopy(row)
            return None

    def student_for_parent(self, org_id: str, student_id: str, parent_user_id: str) -> dict[str, Any] | None:
        with self._lock:
            if (org_id, student_id, parent_user_id) not in self.guards:
                return None
            row = self.students.get(student_id)
            return copy.deepcopy(row) if row and row["org_id"] == org_id else None

    def enrollment_active(self, student_id: str, class_id: str) -> bool:
        with self._lock:
            return any(e["student_id"] == student_id and e["class_id"] == class_id and e["status"] == "active"
                       for e in self.enrolls.values())

    def list_enrolled_students(self, org_id: str, class_id: str) -> list[dict[str, Any]]:
        with self._lock:
            out = []
            for e in self.enrolls.values():
                if e["org_id"] != org_id or e["class_id"] != class_id or e["status"] != "active":
                    continue
                stu = self.students.get(e["student_id"])
                if stu and stu.get("user_id"):
                    out.append(copy.deepcopy(stu))
            return out

    def _exam_row(self, exam: dict[str, Any]) -> dict[str, Any]:
        row = copy.deepcopy(exam)
        cls = self.classes.get(row["class_id"])
        subj = self.subjects.get(row.get("subject_id") or "")
        row["class_name"] = cls["name"] if cls else ""
        row["subject_name"] = subj["name"] if subj else None
        return row

    def insert_exam(self, exam: dict[str, Any]) -> None:
        with self._lock:
            self.exams[exam["id"]] = copy.deepcopy(exam)

    def fetch_exam(self, org_id: str, exam_id: str) -> dict[str, Any] | None:
        with self._lock:
            row = self.exams.get(exam_id)
            return self._exam_row(row) if row and row["org_id"] == org_id else None

    def list_exams(self, org_id: str, class_id: str | None, user_id: str, assigned_only: bool) -> list[dict[str, Any]]:
        with self._lock:
            rows = []
            for row in self.exams.values():
                if row["org_id"] != org_id:
                    continue
                if class_id is not None and row["class_id"] != class_id:
                    continue
                if assigned_only and not (
                    (row["class_id"], user_id) in self.teaches or row["created_by"] == user_id
                ):
                    continue
                rows.append(self._exam_row(row))
            rows.sort(key=lambda r: (r["start_at"], r["created_at"]), reverse=True)
            return rows[:200]

    def update_exam_status(self, org_id: str, exam_id: str, status: str) -> None:
        with self._lock:
            row = self.exams.get(exam_id)
            if row and row["org_id"] == org_id:
                row["status"] = status
                row["updated_at"] = _iso_now()

    def delete_exam(self, org_id: str, exam_id: str) -> None:
        with self._lock:
            row = self.exams.get(exam_id)
            if row and row["org_id"] == org_id:
                del self.exams[exam_id]
                for qid in [q["id"] for q in self.questions.values() if q["exam_id"] == exam_id]:
                    self.questions.pop(qid, None)
                aids = [a["id"] for a in self.attempts.values() if a["exam_id"] == exam_id]
                for aid in aids:
                    self.attempts.pop(aid, None)
                self.answers = {k: v for k, v in self.answers.items() if k[0] not in aids}
                self.events = [e for e in self.events if e["attempt_id"] not in aids]

    def touch_exam(self, org_id: str, exam_id: str) -> None:
        with self._lock:
            row = self.exams.get(exam_id)
            if row and row["org_id"] == org_id:
                row["updated_at"] = _iso_now()

    def fetch_exam_stats(self, exam_id: str) -> dict[str, Any]:
        with self._lock:
            qs = [q for q in self.questions.values() if q["exam_id"] == exam_id]
            attempts = [a for a in self.attempts.values() if a["exam_id"] == exam_id]
            return {
                "question_count": len(qs),
                "total_points": round(sum(float(q["points"]) for q in qs), 2),
                "attempt_count": len(attempts),
                "submitted_count": sum(1 for a in attempts if a["status"] != "in_progress"),
            }

    def next_question_position(self, exam_id: str) -> int:
        with self._lock:
            positions = [int(q.get("position") or 0) for q in self.questions.values() if q["exam_id"] == exam_id]
            return max(positions, default=0) + 1

    def insert_question(self, question: dict[str, Any], options: list[dict[str, Any]]) -> None:
        with self._lock:
            row = copy.deepcopy(question)
            row["options"] = copy.deepcopy(options)
            self.questions[question["id"]] = row

    def fetch_questions(self, exam_id: str) -> list[dict[str, Any]]:
        with self._lock:
            rows = [copy.deepcopy(q) for q in self.questions.values() if q["exam_id"] == exam_id]
            rows.sort(key=lambda q: (int(q.get("position") or 0), q["id"]))
            for row in rows:
                row["options"].sort(key=lambda o: (int(o.get("position") or 0), o["id"]))
            return rows

    def fetch_question_context(self, org_id: str, question_id: str) -> dict[str, Any] | None:
        with self._lock:
            q = self.questions.get(question_id)
            if not q or q["org_id"] != org_id:
                return None
            exam = self.exams.get(q["exam_id"])
            if not exam:
                return None
            return {"id": q["id"], "exam_id": q["exam_id"], "class_id": exam["class_id"], "status": exam["status"]}

    def delete_question(self, org_id: str, question_id: str) -> None:
        with self._lock:
            q = self.questions.get(question_id)
            if q and q["org_id"] == org_id:
                del self.questions[question_id]
                self.answers = {k: v for k, v in self.answers.items() if k[1] != question_id}

    def insert_attempt(self, attempt: dict[str, Any]) -> None:
        with self._lock:
            if any(a["exam_id"] == attempt["exam_id"] and a["student_id"] == attempt["student_id"]
                   for a in self.attempts.values()):
                raise ValueError("duplicate attempt")
            self.attempts[attempt["id"]] = copy.deepcopy(attempt)

    def fetch_attempt(self, org_id: str, attempt_id: str) -> dict[str, Any] | None:
        with self._lock:
            row = self.attempts.get(attempt_id)
            return copy.deepcopy(row) if row and row["org_id"] == org_id else None

    def find_attempt_by_exam_student(self, org_id: str, exam_id: str, student_id: str) -> dict[str, Any] | None:
        with self._lock:
            for row in self.attempts.values():
                if row["org_id"] == org_id and row["exam_id"] == exam_id and row["student_id"] == student_id:
                    return copy.deepcopy(row)
            return None

    def touch_attempt(self, attempt_id: str, now: datetime) -> None:
        with self._lock:
            row = self.attempts.get(attempt_id)
            if row:
                row["last_seen_at"] = now
                row["updated_at"] = now

    def update_attempt_violation(self, attempt_id: str, count: int, now: datetime) -> None:
        with self._lock:
            row = self.attempts.get(attempt_id)
            if row:
                row["violation_count"] = count
                row["last_seen_at"] = now
                row["updated_at"] = now

    def finalize_attempt(self, attempt_id: str, status: str, now: datetime, score: float,
                         max_score: float, reason: str) -> None:
        with self._lock:
            row = self.attempts.get(attempt_id)
            if row:
                row.update({
                    "status": status, "submitted_at": now, "score": score, "max_score": max_score,
                    "submit_reason": reason, "last_seen_at": now, "updated_at": now,
                })

    def fetch_answers(self, attempt_id: str) -> dict[str, str]:
        with self._lock:
            return {
                qid: str(ans["option_id"])
                for (aid, qid), ans in self.answers.items()
                if aid == attempt_id and ans.get("option_id") is not None
            }

    def upsert_answer(self, org_id: str, attempt_id: str, question_id: str, option_id: str | None,
                      now: datetime) -> None:
        with self._lock:
            self.answers[(attempt_id, question_id)] = {
                "id": str(uuid.uuid4()), "org_id": org_id, "attempt_id": attempt_id,
                "question_id": question_id, "option_id": option_id,
                "is_correct": None, "score": None, "answered_at": now, "updated_at": now,
            }

    def update_answer_grade(self, attempt_id: str, question_id: str, is_correct: bool, score: float) -> None:
        with self._lock:
            ans = self.answers.get((attempt_id, question_id))
            if ans:
                ans["is_correct"] = is_correct
                ans["score"] = score

    def fetch_last_counted_event_at(self, attempt_id: str) -> datetime | None:
        with self._lock:
            times = [e["occurred_at"] for e in self.events if e["attempt_id"] == attempt_id and e["counted"]]
            return max(times) if times else None

    def insert_event(self, event: dict[str, Any]) -> None:
        with self._lock:
            self.events.append(copy.deepcopy(event))

    def fetch_events(self, attempt_id: str) -> list[dict[str, Any]]:
        with self._lock:
            rows = [copy.deepcopy(e) for e in self.events if e["attempt_id"] == attempt_id]
            rows.sort(key=lambda e: (e["occurred_at"], e["id"]), reverse=True)
            return rows[:200]

    def fetch_monitor_attempts(self, org_id: str, exam_id: str) -> list[dict[str, Any]]:
        with self._lock:
            out = []
            for a in self.attempts.values():
                if a["org_id"] != org_id or a["exam_id"] != exam_id:
                    continue
                stu = self.students.get(a["student_id"], {})
                evs = [e for e in self.events if e["attempt_id"] == a["id"]]
                evs.sort(key=lambda e: (e["occurred_at"], e["id"]), reverse=True)
                row = copy.deepcopy(a)
                row.update({
                    "student_name": stu.get("full_name", "Siswa"),
                    "nis": stu.get("nis", ""),
                    "event_count": len(evs),
                    "counted_count": sum(1 for e in evs if e["counted"]),
                    "last_type": evs[0]["event_type"] if evs else None,
                    "last_at": evs[0]["occurred_at"] if evs else None,
                })
                out.append(row)
            out.sort(key=lambda r: (r["status"] == "in_progress", r.get("started_at")), reverse=True)
            return out

    def list_my_exams(self, org_id: str, student_id: str) -> list[dict[str, Any]]:
        with self._lock:
            class_ids = {
                e["class_id"] for e in self.enrolls.values()
                if e["org_id"] == org_id and e["student_id"] == student_id and e["status"] == "active"
            }
            rows = []
            for exam in self.exams.values():
                if exam["org_id"] != org_id or exam["status"] not in ("published", "closed"):
                    continue
                if exam["class_id"] not in class_ids:
                    continue
                row = self._exam_row(exam)
                attempt = next((a for a in self.attempts.values()
                                if a["exam_id"] == exam["id"] and a["student_id"] == student_id), None)
                row["attempt_id"] = attempt["id"] if attempt else None
                rows.append(row)
            rows.sort(key=lambda r: (r["start_at"], r["created_at"]), reverse=True)
            return rows[:100]
