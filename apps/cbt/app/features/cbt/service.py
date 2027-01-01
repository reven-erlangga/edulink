"""CBT application service — logic mirrored from backend/app/features/cbt."""
from __future__ import annotations

import json
import logging
import math
import uuid
from datetime import datetime, timedelta, timezone
from typing import Any, Iterable

from app.auth import AuthUser
from app.config import Config
from app.errors import bad_request, forbidden, not_found, precondition, validation
from app.features.cbt.domain import rules as cbt_rules
from app.features.cbt.repository import CbtRepository

log = logging.getLogger("cbt")


class ExamNotifier:
    def notify_exam_published(self, *, token: str, org_id: str, school_id: str, title: str, body: str,
                              link: str, recipients: list[dict[str, Any]]) -> None:
        raise NotImplementedError


class CbtService:
    def __init__(self, repo: CbtRepository, cfg: Config, notifier: ExamNotifier | None = None) -> None:
        self.repo = repo
        self.cfg = cfg
        self.notifier = notifier
        self.now_fn = lambda: datetime.now(timezone.utc)

    # ----- helpers -----
    def now(self) -> datetime:
        return cbt_rules.ensure_utc(self.now_fn()) or datetime.now(timezone.utc)

    def _require_manager(self, user: AuthUser, *, write: bool = True) -> None:
        if write:
            if not user.can_write_assessment():
                raise forbidden("Tidak boleh mengelola ujian")
        elif not user.can_read_management():
            raise forbidden("Tidak boleh mengelola ujian")

    def _is_all_classes(self, user: AuthUser) -> bool:
        return user.has_org_role() or user.has_role("principal")

    def _class_access(self, user: AuthUser, class_id: str) -> dict[str, Any]:
        try:
            uuid.UUID(class_id)
        except Exception:
            raise not_found("Kelas tidak ditemukan / di luar scope")
        cls = self.repo.get_class(class_id)
        if not cls or cls.get("org_id") != user.org_id or not user.can_access_school(cls.get("school_id")):
            raise not_found("Kelas tidak ditemukan / di luar scope")
        if not self._is_all_classes(user):
            if not self.repo.teacher_assigned(class_id, user.user_id):
                raise forbidden("Bukan guru kelas ini")
        return cls

    def _student_row(self, user: AuthUser) -> dict[str, Any]:
        row = self.repo.get_student_by_user(user.org_id, user.user_id)
        if not row:
            raise precondition("Akun ini tidak terhubung ke data siswa")
        return row

    def _view_student(self, user: AuthUser, student_id: str | None) -> tuple[dict[str, Any], bool]:
        if user.has_role("parent") and not user.has_role("student"):
            if not student_id:
                raise bad_request("student_id wajib disertakan untuk orang tua")
            try:
                uuid.UUID(student_id)
            except Exception:
                raise not_found("Siswa tidak ditemukan")
            stu = self.repo.student_for_parent(user.org_id, student_id, user.user_id)
            if not stu:
                raise not_found("Siswa tidak ditemukan")
            return stu, True
        return self._student_row(user), False

    def _fetch_exam(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        row = self.repo.fetch_exam(user.org_id, exam_id)
        if not row:
            raise not_found("Ujian tidak ditemukan")
        return row

    def _effective_max_violations(self, exam: dict[str, Any]) -> int:
        raw = exam.get("max_violations")
        return int(raw) if raw is not None else int(self.cfg.max_violations)

    def _exam_obj(self, row: dict[str, Any], *, questions: list[dict[str, Any]] | None = None,
                  stats: dict[str, Any] | None = None) -> dict[str, Any]:
        st = stats or {}
        qs = questions or []
        return {
            "id": str(row["id"]),
            "school_id": str(row["school_id"]),
            "class_id": str(row["class_id"]),
            "class_name": row.get("class_name") or "",
            "subject_id": str(row["subject_id"]) if row.get("subject_id") else None,
            "subject_name": row.get("subject_name"),
            "title": row["title"],
            "description": row.get("description"),
            "start_at": cbt_rules.iso(row["start_at"]) or "",
            "end_at": cbt_rules.iso(row["end_at"]) or "",
            "duration_minutes": int(row["duration_minutes"]),
            "shuffle_questions": bool(row["shuffle_questions"]),
            "shuffle_options": bool(row["shuffle_options"]),
            "show_result": bool(row["show_result"]),
            "proctoring_enabled": bool(row["proctoring_enabled"]),
            "tab_switch_detection": bool(row["tab_switch_detection"]),
            "fullscreen_required": bool(row["fullscreen_required"]),
            "block_copy_paste": bool(row["block_copy_paste"]),
            "max_violations": self._effective_max_violations(row),
            "status": row["status"],
            "question_count": int(st.get("question_count", len(qs))),
            "total_points": round(float(st.get("total_points", sum(float(q["points"]) for q in qs))), 2),
            "attempt_count": int(st.get("attempt_count", 0)),
            "submitted_count": int(st.get("submitted_count", 0)),
            "created_at": cbt_rules.iso(row.get("created_at")) or "",
            "questions": [self._question_obj(q) for q in qs],
        }

    def _question_obj(self, q: dict[str, Any]) -> dict[str, Any]:
        return {
            "id": str(q["id"]),
            "question_type": q.get("question_type", "multiple_choice"),
            "prompt": q["prompt"],
            "points": float(q.get("points") or 0),
            "position": int(q.get("position") or 0),
            "options": [
                {
                    "id": str(o["id"]),
                    "label": o["label"],
                    "is_correct": bool(o.get("is_correct")),
                    "position": int(o.get("position") or 0),
                }
                for o in (q.get("options") or [])
            ],
        }

    def _grade_input_questions(self, exam_questions: list[dict[str, Any]]) -> list[dict[str, Any]]:
        out = []
        for q in exam_questions:
            correct = next((str(o["id"]) for o in q.get("options", []) if o.get("is_correct")), None)
            out.append({"id": str(q["id"]), "points": float(q.get("points") or 0), "correct_option_id": correct})
        return out

    def _answers_map(self, attempt_id: str) -> dict[str, str]:
        return self.repo.fetch_answers(attempt_id)

    def _finalize_attempt(self, attempt: dict[str, Any], exam: dict[str, Any],
                          exam_questions: list[dict[str, Any]], *, status: str, reason: str,
                          now: datetime) -> dict[str, Any]:
        selected = self._answers_map(str(attempt["id"]))
        graded = cbt_rules.grade_answers(self._grade_input_questions(exam_questions), selected)
        for qid, res in graded["answers"].items():
            if res["selected_option_id"] is None:
                continue
            self.repo.update_answer_grade(str(attempt["id"]), qid, res["is_correct"], res["score"])
        self.repo.finalize_attempt(str(attempt["id"]), status, now, graded["score"], graded["max_score"], reason)
        attempt.update({
            "status": status, "submitted_at": now, "score": graded["score"],
            "max_score": graded["max_score"], "submit_reason": reason,
        })
        return graded

    def _maybe_finalize_expired(self, attempt: dict[str, Any], exam: dict[str, Any],
                                exam_questions: list[dict[str, Any]], now: datetime) -> bool:
        if attempt.get("status") != "in_progress":
            return False
        expires_at = cbt_rules.ensure_utc(attempt["expires_at"])
        if expires_at is None:
            return False
        grace = max(0, int(self.cfg.submit_grace_seconds))
        if now > expires_at + timedelta(seconds=grace):
            self._finalize_attempt(attempt, exam, exam_questions, status="auto_submitted",
                                   reason="time_expired", now=now)
            return True
        return False

    def _status_obj(self, attempt: dict[str, Any], exam: dict[str, Any],
                    exam_questions: list[dict[str, Any]], now: datetime) -> dict[str, Any]:
        selected = self._answers_map(str(attempt["id"]))
        order = attempt.get("question_order") or []
        if isinstance(order, str):
            try:
                order = json.loads(order)
            except Exception:
                order = []
        q_count = len(order) or len(exam_questions)
        show_result = bool(exam["show_result"])
        score = attempt.get("score") if show_result else None
        max_score = attempt.get("max_score") if show_result else None
        answered = sum(1 for v in selected.values() if v)
        return {
            "attempt_id": str(attempt["id"]),
            "status": str(attempt["status"]),
            "remaining_seconds": cbt_rules.remaining_seconds(attempt["expires_at"], now),
            "expires_at": cbt_rules.iso(attempt["expires_at"]) or "",
            "server_time": now.isoformat(),
            "answered_count": answered,
            "question_count": int(q_count),
            "violation_count": int(attempt.get("violation_count") or 0),
            "max_violations": self._effective_max_violations(exam),
            "auto_submitted": str(attempt["status"]) == "auto_submitted",
            "submit_reason": attempt.get("submit_reason"),
            "score": float(score) if score is not None else None,
            "max_score": float(max_score) if max_score is not None else None,
        }

    def _attempt_question_rows(self, exam_questions: list[dict[str, Any]], attempt: dict[str, Any]) -> list[dict[str, Any]]:
        q_by_id = {str(q["id"]): q for q in exam_questions}
        order = attempt.get("question_order") or []
        if isinstance(order, str):
            try:
                order = json.loads(order)
            except Exception:
                order = []
        qids = [str(x) for x in order if str(x) in q_by_id]
        for q in exam_questions:
            if str(q["id"]) not in qids:
                qids.append(str(q["id"]))
        opt_orders = attempt.get("option_orders") or {}
        if isinstance(opt_orders, str):
            try:
                opt_orders = json.loads(opt_orders)
            except Exception:
                opt_orders = {}
        out = []
        for idx, qid in enumerate(qids):
            q = dict(q_by_id[qid])
            opts = {str(o["id"]): o for o in q.get("options", [])}
            order_ids = [str(x) for x in (opt_orders.get(qid) or []) if str(x) in opts]
            for oid in opts:
                if oid not in order_ids:
                    order_ids.append(oid)
            q["options"] = [opts[oid] for oid in order_ids]
            q["position"] = idx + 1
            out.append(q)
        return out

    def _attempt_full(self, attempt: dict[str, Any], exam: dict[str, Any],
                      exam_questions: list[dict[str, Any]], now: datetime) -> dict[str, Any]:
        ordered = self._attempt_question_rows(exam_questions, attempt)
        selected = self._answers_map(str(attempt["id"]))
        finished = str(attempt["status"]) != "in_progress"
        show_result = bool(exam["show_result"]) and finished
        q_objs = []
        for q in ordered:
            correct_opt = next((str(o["id"]) for o in q["options"] if o.get("is_correct")), None)
            sel = selected.get(str(q["id"]))
            opts = [
                {"id": str(o["id"]), "label": o["label"], "position": int(o.get("position") or 0)}
                for o in q["options"]
            ]
            q_objs.append({
                "id": str(q["id"]),
                "prompt": q["prompt"],
                "points": float(q.get("points") or 0),
                "position": int(q.get("position") or 0),
                "options": opts,
                "selected_option_id": str(sel) if sel else None,
                "is_correct": (sel == correct_opt) if (show_result and sel is not None) else None,
                "correct_option_id": str(correct_opt) if (show_result and correct_opt) else None,
            })
        score = attempt.get("score") if show_result else None
        max_score = attempt.get("max_score") if show_result else None
        return {
            "id": str(attempt["id"]),
            "exam_id": str(exam["id"]),
            "exam_title": str(exam["title"]),
            "class_name": str(exam.get("class_name") or ""),
            "subject_name": exam.get("subject_name"),
            "status": str(attempt["status"]),
            "started_at": cbt_rules.iso(attempt["started_at"]) or "",
            "expires_at": cbt_rules.iso(attempt["expires_at"]) or "",
            "submitted_at": cbt_rules.iso(attempt.get("submitted_at")),
            "server_time": now.isoformat(),
            "score": float(score) if score is not None else None,
            "max_score": float(max_score) if max_score is not None else None,
            "show_result": bool(exam["show_result"]),
            "proctoring_enabled": bool(exam["proctoring_enabled"]),
            "tab_switch_detection": bool(exam["tab_switch_detection"]),
            "fullscreen_required": bool(exam["fullscreen_required"]),
            "block_copy_paste": bool(exam["block_copy_paste"]),
            "max_violations": self._effective_max_violations(exam),
            "arm_delay_ms": int(self.cfg.proctor_arm_delay_ms),
            "heartbeat_seconds": int(self.cfg.heartbeat_seconds),
            "grace_seconds": int(self.cfg.submit_grace_seconds),
            "violation_count": int(attempt.get("violation_count") or 0),
            "submit_reason": attempt.get("submit_reason"),
            "questions": q_objs,
        }

    # ----- queries -----
    def exam_config_defaults(self, user: AuthUser, school_id: str | None = None) -> dict[str, Any]:
        self._require_manager(user, write=False)
        if school_id is not None:
            try:
                uuid.UUID(school_id)
            except Exception:
                raise validation("school_id tidak valid")
            if not user.can_access_school(school_id):
                raise forbidden("Sekolah di luar scope")
        return self.cfg.exam_defaults()

    def list_exams(self, user: AuthUser, class_id: str | None = None) -> list[dict[str, Any]]:
        self._require_manager(user, write=False)
        if class_id is not None:
            self._class_access(user, class_id)
        rows = self.repo.list_exams(user.org_id, class_id, user.user_id, not self._is_all_classes(user))
        out = []
        for row in rows:
            stats = self.repo.fetch_exam_stats(str(row["id"]))
            out.append(self._exam_obj(row, stats=stats))
        return out

    def exam_detail(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        self._require_manager(user, write=False)
        row = self._fetch_exam(user, exam_id)
        self._class_access(user, str(row["class_id"]))
        questions = self.repo.fetch_questions(str(exam_id))
        stats = self.repo.fetch_exam_stats(str(exam_id))
        return self._exam_obj(row, questions=questions, stats=stats)

    def exam_attempts(self, user: AuthUser, exam_id: str) -> list[dict[str, Any]]:
        self._require_manager(user, write=False)
        exam = self._fetch_exam(user, exam_id)
        self._class_access(user, str(exam["class_id"]))
        max_v = self._effective_max_violations(exam)
        rows = self.repo.fetch_monitor_attempts(user.org_id, exam_id)
        out = []
        for r in rows:
            out.append({
                "attempt_id": str(r.get("attempt_id") or r.get("id")),
                "student_id": str(r["student_id"]),
                "student_name": str(r.get("student_name") or "Siswa"),
                "nis": str(r.get("nis") or ""),
                "status": str(r["status"]),
                "started_at": cbt_rules.iso(r.get("started_at")) or "",
                "expires_at": cbt_rules.iso(r.get("expires_at")) or "",
                "submitted_at": cbt_rules.iso(r.get("submitted_at")),
                "score": float(r["score"]) if r.get("score") is not None else None,
                "max_score": float(r["max_score"]) if r.get("max_score") is not None else None,
                "violation_count": int(r.get("violation_count") or 0),
                "max_violations": max_v,
                "last_seen_at": cbt_rules.iso(r.get("last_seen_at")),
                "event_count": int(r.get("event_count") or 0),
                "counted_event_count": int(r.get("counted_count") or 0),
                "last_event_type": r.get("last_type"),
                "last_event_at": cbt_rules.iso(r.get("last_at")),
                "submit_reason": r.get("submit_reason"),
            })
        return out

    def exam_attempt_events(self, user: AuthUser, attempt_id: str) -> list[dict[str, Any]]:
        self._require_manager(user, write=False)
        attempt = self.repo.fetch_attempt(user.org_id, attempt_id)
        if not attempt:
            raise not_found("Attempt tidak ditemukan")
        exam = self._fetch_exam(user, str(attempt["exam_id"]))
        self._class_access(user, str(exam["class_id"]))
        rows = self.repo.fetch_events(attempt_id)
        return [
            {
                "id": str(r["id"]),
                "event_type": str(r["event_type"]),
                "counted": bool(r.get("counted")),
                "occurred_at": cbt_rules.iso(r.get("occurred_at")) or "",
                "client_ts": cbt_rules.iso(r.get("client_ts")),
            }
            for r in rows
        ]

    def my_exams(self, user: AuthUser, student_id: str | None = None) -> list[dict[str, Any]]:
        now = self.now()
        student, read_only = self._view_student(user, student_id)
        rows = self.repo.list_my_exams(user.org_id, str(student["id"]))
        out = []
        for row in rows:
            if not user.can_access_school(row.get("school_id")):
                continue
            att: dict[str, Any] | None = None
            if row.get("attempt_id"):
                att = self.repo.fetch_attempt(user.org_id, str(row["attempt_id"]))
                if att:
                    eq = self.repo.fetch_questions(str(row["id"]))
                    if self._maybe_finalize_expired(att, row, eq, now):
                        att = self.repo.fetch_attempt(user.org_id, str(row["id"])) or att
            start_at = cbt_rules.ensure_utc(row["start_at"])
            end_at = cbt_rules.ensure_utc(row["end_at"])
            phase = "upcoming" if now < start_at else ("open" if now <= end_at and row["status"] == "published" else "closed")
            show_result = bool(row["show_result"])
            score = att.get("score") if att else None
            max_score = att.get("max_score") if att else None
            if not show_result:
                score = None
                max_score = None
            attempt_status = att.get("status") if att else None
            can_start = (not read_only) and phase == "open" and (att is None or attempt_status == "in_progress")
            out.append({
                "id": str(row["id"]),
                "title": str(row["title"]),
                "description": row.get("description"),
                "class_name": str(row.get("class_name") or ""),
                "subject_name": row.get("subject_name"),
                "start_at": cbt_rules.iso(start_at) or "",
                "end_at": cbt_rules.iso(end_at) or "",
                "duration_minutes": int(row["duration_minutes"]),
                "show_result": show_result,
                "proctoring_enabled": bool(row["proctoring_enabled"]),
                "tab_switch_detection": bool(row["tab_switch_detection"]),
                "fullscreen_required": bool(row["fullscreen_required"]),
                "block_copy_paste": bool(row["block_copy_paste"]),
                "max_violations": self._effective_max_violations(row),
                "phase": phase,
                "can_start": can_start,
                "attempt_id": str(att["id"]) if att else None,
                "attempt_status": attempt_status,
                "score": float(score) if score is not None else None,
                "max_score": float(max_score) if max_score is not None else None,
                "submitted_at": cbt_rules.iso(att.get("submitted_at")) if att else None,
                "violation_count": int(att.get("violation_count") or 0) if att else 0,
            })
        return out

    def my_exam(self, user: AuthUser, exam_id: str, student_id: str | None = None) -> dict[str, Any]:
        now = self.now()
        student, read_only = self._view_student(user, student_id)
        row = self._fetch_exam(user, exam_id)
        if row["status"] not in ("published", "closed") or not self.repo.enrollment_active(str(student["id"]), str(row["class_id"])):
            raise not_found("Ujian tidak ditemukan")
        if not user.can_access_school(row.get("school_id")):
            raise not_found("Ujian tidak ditemukan")
        att_id = self.repo.find_attempt_by_exam_student(user.org_id, exam_id, str(student["id"]))
        att = None
        if att_id:
            att = self.repo.fetch_attempt(user.org_id, str(att_id["id"]))
            if att:
                eq = self.repo.fetch_questions(exam_id)
                if self._maybe_finalize_expired(att, row, eq, now):
                    att = self.repo.fetch_attempt(user.org_id, str(attempt_id := att["id"])) or att
        start_at = cbt_rules.ensure_utc(row["start_at"])
        end_at = cbt_rules.ensure_utc(row["end_at"])
        phase = "upcoming" if now < start_at else ("open" if now <= end_at and row["status"] == "published" else "closed")
        show_result = bool(row["show_result"])
        score = att.get("score") if att else None
        max_score = att.get("max_score") if att else None
        if not show_result:
            score = None
            max_score = None
        attempt_status = att.get("status") if att else None
        return {
            "id": str(row["id"]),
            "title": str(row["title"]),
            "description": row.get("description"),
            "class_name": str(row.get("class_name") or ""),
            "subject_name": row.get("subject_name"),
            "start_at": cbt_rules.iso(start_at) or "",
            "end_at": cbt_rules.iso(end_at) or "",
            "duration_minutes": int(row["duration_minutes"]),
            "show_result": show_result,
            "proctoring_enabled": bool(row["proctoring_enabled"]),
            "tab_switch_detection": bool(row["tab_switch_detection"]),
            "fullscreen_required": bool(row["fullscreen_required"]),
            "block_copy_paste": bool(row["block_copy_paste"]),
            "max_violations": self._effective_max_violations(row),
            "phase": phase,
            "can_start": (not read_only) and phase == "open" and (att is None or attempt_status == "in_progress"),
            "attempt_id": str(att["id"]) if att else None,
            "attempt_status": attempt_status,
            "score": float(score) if score is not None else None,
            "max_score": float(max_score) if max_score is not None else None,
            "submitted_at": cbt_rules.iso(att.get("submitted_at")) if att else None,
            "violation_count": int(att.get("violation_count") or 0) if att else 0,
        }

    # ----- attempt views -----
    def _owned_attempt(self, user: AuthUser, attempt_id: str) -> tuple[dict[str, Any], dict[str, Any]]:
        attempt = self.repo.fetch_attempt(user.org_id, attempt_id)
        if not attempt:
            raise not_found("Attempt ujian tidak ditemukan")
        if not user.can_access_school(attempt.get("school_id")):
            raise not_found("Attempt ujian tidak ditemukan")
        student = self._student_row(user)
        if str(student["id"]) != str(attempt["student_id"]):
            raise not_found("Attempt ujian tidak ditemukan")
        exam = self._fetch_exam(user, str(attempt["exam_id"]))
        return attempt, exam

    def exam_attempt(self, user: AuthUser, attempt_id: str) -> dict[str, Any]:
        now = self.now()
        attempt, exam = self._owned_attempt(user, attempt_id)
        eq = self.repo.fetch_questions(str(exam["id"]))
        if self._maybe_finalize_expired(attempt, exam, eq, now):
            attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        self.repo.touch_attempt(attempt_id, now)
        return self._attempt_full(attempt, exam, eq, now)

    def exam_attempt_status(self, user: AuthUser, attempt_id: str) -> dict[str, Any]:
        now = self.now()
        attempt, exam = self._owned_attempt(user, attempt_id)
        eq = self.repo.fetch_questions(str(exam["id"]))
        if self._maybe_finalize_expired(attempt, exam, eq, now):
            attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        self.repo.touch_attempt(attempt_id, now)
        return self._status_obj(attempt, exam, eq, now)

    # ----- mutations -----
    def create_exam(self, user: AuthUser, data: dict[str, Any]) -> dict[str, Any]:
        self._require_manager(user, write=True)
        title = str(data.get("title") or "").strip()
        if not title:
            raise bad_request("Judul ujian wajib diisi")
        if len(title) > 200:
            raise bad_request("Judul ujian maksimal 200 karakter")
        duration = data.get("duration_minutes")
        try:
            duration = int(duration)
        except Exception:
            raise bad_request("Durasi ujian harus 1–1440 menit")
        if duration < 1 or duration > 1440:
            raise bad_request("Durasi ujian harus 1–1440 menit")
        start_dt = cbt_rules.parse_iso_datetime(data.get("start_at"))
        end_dt = cbt_rules.parse_iso_datetime(data.get("end_at"))
        if start_dt is None or end_dt is None:
            raise bad_request("start_at/end_at harus ISO-8601 yang valid")
        if end_dt <= start_dt:
            raise bad_request("end_at harus setelah start_at")
        max_v = data.get("max_violations")
        if max_v is not None:
            try:
                max_v = int(max_v)
            except Exception:
                raise bad_request("max_violations harus 0–20")
            if max_v < 0 or max_v > 20:
                raise bad_request("max_violations harus 0–20")
        class_id = str(data.get("class_id") or "")
        cls = self._class_access(user, class_id)
        subject_id = data.get("subject_id") or None
        if subject_id:
            try:
                uuid.UUID(str(subject_id))
            except Exception:
                raise validation("subject_id tidak valid")
            if not self.repo.subject_exists(user.org_id, str(subject_id)):
                raise not_found("Mata pelajaran tidak ditemukan")
        defaults = self.cfg.exam_defaults()
        now = self.now()
        exam = {
            "id": str(uuid.uuid4()),
            "org_id": user.org_id,
            "school_id": cls["school_id"],
            "class_id": class_id,
            "subject_id": str(subject_id) if subject_id else None,
            "created_by": user.user_id,
            "title": title,
            "description": (str(data.get("description") or "").strip() or None),
            "start_at": start_dt,
            "end_at": end_dt,
            "duration_minutes": duration,
            "shuffle_questions": bool(data.get("shuffle_questions", False)),
            "shuffle_options": bool(data.get("shuffle_options", False)),
            "show_result": bool(data.get("show_result", True)),
            "proctoring_enabled": defaults["proctoring_enabled"] if data.get("proctoring_enabled") is None else bool(data["proctoring_enabled"]),
            "tab_switch_detection": defaults["tab_switch_detection"] if data.get("tab_switch_detection") is None else bool(data["tab_switch_detection"]),
            "fullscreen_required": defaults["fullscreen_required"] if data.get("fullscreen_required") is None else bool(data["fullscreen_required"]),
            "block_copy_paste": defaults["block_copy_paste"] if data.get("block_copy_paste") is None else bool(data["block_copy_paste"]),
            "max_violations": max_v,
            "status": "draft",
            "created_at": now,
            "updated_at": now,
        }
        self.repo.insert_exam(exam)
        row = self.repo.fetch_exam(user.org_id, exam["id"])
        return self._exam_obj(row, stats=self.repo.fetch_exam_stats(exam["id"]))

    def add_question(self, user: AuthUser, exam_id: str, data: dict[str, Any]) -> dict[str, Any]:
        self._require_manager(user, write=True)
        prompt = str(data.get("prompt") or "").strip()
        if not prompt:
            raise bad_request("Teks soal wajib diisi")
        try:
            points = float(data.get("points"))
        except Exception:
            raise bad_request("Poin soal harus lebih dari 0")
        if points <= 0 or points > 1000:
            raise bad_request("Poin soal harus lebih dari 0")
        options = data.get("options")
        if not isinstance(options, list) or len(options) < 2 or len(options) > 6:
            raise bad_request("Soal pilihan ganda wajib punya 2–6 opsi")
        cleaned = []
        for o in options:
            label = str((o or {}).get("label") or "").strip()
            if not label:
                raise bad_request("Label opsi tidak boleh kosong")
            cleaned.append({"label": label, "is_correct": bool((o or {}).get("is_correct"))})
        if sum(1 for o in cleaned if o["is_correct"]) != 1:
            raise bad_request("Tepat satu opsi harus ditandai sebagai jawaban benar")
        exam = self._fetch_exam(user, exam_id)
        self._class_access(user, str(exam["class_id"]))
        if exam["status"] != "draft":
            raise precondition("Soal hanya bisa ditambah saat ujian masih draf")
        position = self.repo.next_question_position(exam_id)
        qid = str(uuid.uuid4())
        now = self.now()
        question = {
            "id": qid, "org_id": user.org_id, "school_id": exam["school_id"], "exam_id": exam_id,
            "question_type": "multiple_choice", "prompt": prompt, "points": points,
            "position": position, "created_at": now,
        }
        opt_rows = []
        for idx, o in enumerate(cleaned, start=1):
            opt_rows.append({
                "id": str(uuid.uuid4()), "org_id": user.org_id, "school_id": exam["school_id"],
                "question_id": qid, "label": o["label"], "is_correct": o["is_correct"], "position": idx,
            })
        self.repo.insert_question(question, opt_rows)
        self.repo.touch_exam(user.org_id, exam_id)
        question["options"] = opt_rows
        return self._question_obj(question)

    def delete_question(self, user: AuthUser, question_id: str) -> dict[str, Any]:
        self._require_manager(user, write=True)
        row = self.repo.fetch_question_context(user.org_id, question_id)
        if not row:
            raise not_found("Soal tidak ditemukan")
        self._class_access(user, str(row["class_id"]))
        if row["status"] != "draft":
            raise precondition("Soal hanya bisa dihapus saat ujian masih draf")
        self.repo.delete_question(user.org_id, question_id)
        return {"ok": True}

    def publish_exam(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        self._require_manager(user, write=True)
        exam = self._fetch_exam(user, exam_id)
        self._class_access(user, str(exam["class_id"]))
        questions = self.repo.fetch_questions(exam_id)
        if exam["status"] == "published":
            stats = self.repo.fetch_exam_stats(exam_id)
            return self._exam_obj(exam, questions=questions, stats=stats)
        if exam["status"] != "draft":
            raise precondition("Ujian yang sudah ditutup tidak bisa diterbitkan ulang")
        if not questions:
            raise precondition("Tambahkan minimal 1 soal sebelum menerbitkan ujian")
        for q in questions:
            if sum(1 for o in q.get("options", []) if o.get("is_correct")) != 1:
                raise precondition("Setiap soal harus memiliki tepat satu jawaban benar")
        self.repo.update_exam_status(user.org_id, exam_id, "published")
        row = self.repo.fetch_exam(user.org_id, exam_id)
        stats = self.repo.fetch_exam_stats(exam_id)
        self._notify_exam_published(user, exam)
        return self._exam_obj(row, questions=questions, stats=stats)

    def _notify_exam_published(self, user: AuthUser, exam: dict[str, Any]) -> None:
        if not self.notifier or not user.raw_token:
            return
        try:
            recipients = self.repo.list_enrolled_students(user.org_id, str(exam["class_id"]))
            if not recipients:
                return
            self.notifier.notify_exam_published(
                token=user.raw_token, org_id=user.org_id, school_id=str(exam["school_id"]),
                title=f"Ujian baru: {exam['title']}",
                body=f"Ujian {exam['title']} dibuka mulai {cbt_rules.iso(exam['start_at'])}.",
                link=f"/exams/{exam['id']}", recipients=recipients,
            )
        except Exception as exc:  # noqa: BLE001
            log.warning("failed to notify exam published via messaging: %s", exc)

    def close_exam(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        self._require_manager(user, write=True)
        exam = self._fetch_exam(user, exam_id)
        self._class_access(user, str(exam["class_id"]))
        self.repo.update_exam_status(user.org_id, exam_id, "closed")
        row = self.repo.fetch_exam(user.org_id, exam_id)
        questions = self.repo.fetch_questions(exam_id)
        return self._exam_obj(row, questions=questions, stats=self.repo.fetch_exam_stats(exam_id))

    def delete_exam(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        self._require_manager(user, write=True)
        exam = self._fetch_exam(user, exam_id)
        self._class_access(user, str(exam["class_id"]))
        if exam["status"] != "draft":
            raise precondition("Hanya ujian draf yang bisa dihapus")
        self.repo.delete_exam(user.org_id, exam_id)
        return {"ok": True}

    def start_exam_attempt(self, user: AuthUser, exam_id: str) -> dict[str, Any]:
        now = self.now()
        student = self._student_row(user)
        exam = self._fetch_exam(user, exam_id)
        if not user.can_access_school(exam.get("school_id")):
            raise not_found("Ujian tidak ditemukan")
        if exam["status"] != "published":
            raise precondition("Ujian belum diterbitkan atau sudah ditutup")
        if not self.repo.enrollment_active(str(student["id"]), str(exam["class_id"])):
            raise forbidden("Anda tidak terdaftar di kelas ujian ini")
        questions = self.repo.fetch_questions(exam_id)
        existing_row = self.repo.find_attempt_by_exam_student(user.org_id, exam_id, str(student["id"]))
        if existing_row:
            att = self.repo.fetch_attempt(user.org_id, str(existing_row["id"])) or existing_row
            if self._maybe_finalize_expired(att, exam, questions, now):
                att = self.repo.fetch_attempt(user.org_id, str(att["id"])) or att
            self.repo.touch_attempt(str(att["id"]), now)
            return self._attempt_full(att, exam, questions, now)
        start_at = cbt_rules.ensure_utc(exam["start_at"])
        end_at = cbt_rules.ensure_utc(exam["end_at"])
        if now < start_at:
            raise precondition("Ujian belum dibuka")
        if now > end_at:
            raise precondition("Waktu ujian sudah berakhir")
        if not questions:
            raise precondition("Ujian belum memiliki soal")
        options_by_q = {q["id"]: [o["id"] for o in q["options"]] for q in questions}
        seed = uuid.UUID(str(exam_id)).int ^ uuid.UUID(str(student["id"])).int
        q_order, opt_orders = cbt_rules.build_attempt_order(
            [q["id"] for q in questions], options_by_q,
            shuffle_questions=bool(exam["shuffle_questions"]),
            shuffle_options=bool(exam["shuffle_options"]), seed=seed,
        )
        expires_at = min(now + timedelta(minutes=int(exam["duration_minutes"])), end_at)
        max_score = sum(float(q.get("points") or 0) for q in questions)
        attempt_id = str(uuid.uuid4())
        attempt = {
            "id": attempt_id, "org_id": user.org_id, "school_id": exam["school_id"],
            "exam_id": exam_id, "student_id": str(student["id"]), "status": "in_progress",
            "started_at": now, "expires_at": expires_at, "submitted_at": None,
            "score": None, "max_score": max_score, "violation_count": 0,
            "last_seen_at": now, "submit_reason": None,
            "question_order": q_order, "option_orders": opt_orders,
            "created_at": now, "updated_at": now,
        }
        self.repo.insert_attempt(attempt)
        return self._attempt_full(attempt, exam, questions, now)

    def save_answer(self, user: AuthUser, attempt_id: str, question_id: str, option_id: str | None) -> dict[str, Any]:
        now = self.now()
        attempt, exam = self._owned_attempt(user, attempt_id)
        eq = self.repo.fetch_questions(str(exam["id"]))
        if self._maybe_finalize_expired(attempt, exam, eq, now):
            attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        if attempt["status"] != "in_progress":
            return self._save_result(self._status_obj(attempt, exam, eq, now), saved=False)
        exp = cbt_rules.ensure_utc(attempt["expires_at"])
        if exp is not None and now >= exp:
            return self._save_result(self._status_obj(attempt, exam, eq, now), saved=False)
        q = next((x for x in eq if str(x["id"]) == str(question_id)), None)
        if q is None:
            raise bad_request("Soal tidak termasuk ujian ini")
        if option_id is not None:
            if not any(str(o["id"]) == str(option_id) for o in q.get("options", [])):
                raise bad_request("Opsi jawaban tidak valid")
        self.repo.upsert_answer(user.org_id, attempt_id, str(question_id), str(option_id) if option_id is not None else None, now)
        self.repo.touch_attempt(attempt_id, now)
        attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        return self._save_result(self._status_obj(attempt, exam, eq, now), saved=True)

    def _save_result(self, status: dict[str, Any], *, saved: bool) -> dict[str, Any]:
        out = dict(status)
        out["saved"] = saved
        return out

    def submit_attempt(self, user: AuthUser, attempt_id: str) -> dict[str, Any]:
        now = self.now()
        attempt, exam = self._owned_attempt(user, attempt_id)
        eq = self.repo.fetch_questions(str(exam["id"]))
        if attempt["status"] == "in_progress":
            exp = cbt_rules.ensure_utc(attempt["expires_at"])
            grace = max(0, int(self.cfg.submit_grace_seconds))
            if exp is not None and now <= exp + timedelta(seconds=grace):
                final_status, reason = "submitted", "manual"
            else:
                final_status, reason = "auto_submitted", "time_expired"
            self._finalize_attempt(attempt, exam, eq, status=final_status, reason=reason, now=now)
            self.repo.touch_attempt(attempt_id, now)
            attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        return self._status_obj(attempt, exam, eq, now)

    def record_proctor_event(self, user: AuthUser, attempt_id: str, data: dict[str, Any]) -> dict[str, Any]:
        now = self.now()
        ev = str(data.get("event_type") or "").strip().lower()
        if ev not in cbt_rules.EVENT_TYPES:
            raise bad_request("event_type proctoring tidak dikenal")
        cts = cbt_rules.parse_iso_datetime(data.get("client_ts"))
        detail = str(data.get("detail") or "").strip()[:120]
        meta = {"detail": detail} if detail else {}
        attempt, exam = self._owned_attempt(user, attempt_id)
        eq = self.repo.fetch_questions(str(exam["id"]))
        finalized = self._maybe_finalize_expired(attempt, exam, eq, now)
        if finalized:
            attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        max_v = self._effective_max_violations(exam)
        auto_submitted = bool(finalized)
        counted = False
        message = "Aktivitas dicatat."
        if attempt["status"] == "in_progress" and not finalized:
            candidate = cbt_rules.event_is_counted(ev, exam=exam, counted_events=self.cfg.counted_events)
            if candidate:
                debounce = max(0, int(self.cfg.event_debounce_seconds))
                if debounce > 0:
                    last = self.repo.fetch_last_counted_event_at(attempt_id)
                    last_dt = cbt_rules.ensure_utc(last) if last else None
                    if last_dt is not None and now - last_dt < timedelta(seconds=debounce):
                        candidate = False
                counted = candidate
            self.repo.insert_event({
                "id": str(uuid.uuid4()), "org_id": user.org_id, "school_id": attempt["school_id"],
                "attempt_id": attempt_id, "event_type": ev, "counted": counted,
                "client_ts": cts, "question_id": data.get("question_id") or None,
                "event_details": meta, "occurred_at": now,
            })
            if counted:
                new_count = int(attempt.get("violation_count") or 0) + 1
                self.repo.update_attempt_violation(attempt_id, new_count, now)
                attempt["violation_count"] = new_count
                if max_v > 0 and new_count >= max_v:
                    self._finalize_attempt(attempt, exam, eq, status="auto_submitted",
                                           reason="violation_limit", now=now)
                    auto_submitted = True
                    message = "Batas pelanggaran tercapai — ujian dikumpulkan otomatis."
                else:
                    remaining = max(0, max_v - new_count) if max_v > 0 else 0
                    message = (
                        f"Pelanggaran tercatat ({new_count}/{max_v}). Sisa peringatan {remaining}."
                        if max_v > 0 else f"Pelanggaran tercatat ({new_count})."
                    )
            else:
                self.repo.touch_attempt(attempt_id, now)
        else:
            self.repo.insert_event({
                "id": str(uuid.uuid4()), "org_id": user.org_id, "school_id": attempt["school_id"],
                "attempt_id": attempt_id, "event_type": ev, "counted": False,
                "client_ts": cts, "question_id": data.get("question_id") or None,
                "event_details": meta, "occurred_at": now,
            })
            if finalized:
                message = "Waktu ujian habis — jawaban dikumpulkan otomatis."
            else:
                message = "Ujian sudah dikirim."
        attempt = self.repo.fetch_attempt(user.org_id, attempt_id) or attempt
        status = self._status_obj(attempt, exam, eq, now)
        return {
            "attempt_id": attempt_id,
            "event_type": ev,
            "counted": counted,
            "violation_count": status["violation_count"],
            "max_violations": max_v,
            "remaining_warnings": max(0, max_v - status["violation_count"]) if max_v > 0 else 0,
            "auto_submitted": auto_submitted or status["status"] == "auto_submitted",
            "status": status["status"],
            "remaining_seconds": status["remaining_seconds"],
            "server_time": now.isoformat(),
            "message": message,
        }
