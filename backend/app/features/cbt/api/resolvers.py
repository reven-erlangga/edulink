"""CBT / ujian daring + proctoring browser (plans/32).

Modul GraphQL terpisah (di-merge ke schema tenant) — mengikuti pola
tenant_extensions: guard permission, RLS via pinned_session, config engine untuk
semua ambang (pelanggaran, debounce, arm delay, heartbeat, grace).
"""
from __future__ import annotations

import json
import uuid
from collections.abc import Iterable
from datetime import datetime, timedelta, timezone
from typing import Any, cast

import strawberry
from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncConnection

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.scope import Access, pinned_session
from app.features.cbt.domain import rules as cbt_service
from app.features.cbt.infrastructure import repository as repo
from app.gateway.adapters import CbtServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError

# ── Helpers ──────────────────────────────────────────────────────────────────
_EXAM_CFG_KEYS = (
    "exam.proctoring_enabled",
    "exam.tab_switch_detection",
    "exam.require_fullscreen",
    "exam.block_copy_paste",
    "exam.max_violations",
    "exam.event_debounce_seconds",
    "exam.proctor_arm_delay_ms",
    "exam.heartbeat_seconds",
    "exam.submit_grace_seconds",
    "exam.counted_events",
)

_DEFAULT_CFG = {
    "exam.proctoring_enabled": True,
    "exam.tab_switch_detection": True,
    "exam.require_fullscreen": False,
    "exam.block_copy_paste": True,
    "exam.max_violations": 3,
    "exam.event_debounce_seconds": 3,
    "exam.proctor_arm_delay_ms": 1200,
    "exam.heartbeat_seconds": 15,
    "exam.submit_grace_seconds": 20,
    "exam.counted_events": list[Any](cbt_service.COUNTED_EVENT_TYPES),
}


def _iso(v: datetime | None) -> str | None:
    utc_v = cbt_service.ensure_utc(v)
    return utc_v.isoformat() if utc_v is not None else None


def _now() -> datetime:
    return datetime.now(timezone.utc)


def _deny(msg: str, code: str = "PERMISSION_DENIED") -> GraphQLError:
    return GraphQLError(msg, extensions={"code": code})


async def _resolve_cfg(ctx: TenantContext, access: Access, school_id: str | None) -> dict[str, Any]:
    from app.services.config import ConfigContext, make_service
    from app.services.config_repo import SqlConfigRepo

    svc = make_service(SqlConfigRepo(ctx.db))
    c = ConfigContext(
        organization_id=str(access.organization_id),
        school_id=str(school_id) if school_id else None,
    )
    out: dict[str, Any] = {}
    for key in _EXAM_CFG_KEYS:
        try:
            out[key] = await svc.resolve(c, key)
        except Exception:  # noqa: BLE001 — registry mungkin belum di-seed di DB lama
            out[key] = _DEFAULT_CFG[key]
    return out


def _defaults_obj(cfg: dict[str, Any]) -> "ExamDefaultsGql":
    return ExamDefaultsGql(
        proctoring_enabled=bool(cfg["exam.proctoring_enabled"]),
        tab_switch_detection=bool(cfg["exam.tab_switch_detection"]),
        fullscreen_required=bool(cfg["exam.require_fullscreen"]),
        block_copy_paste=bool(cfg["exam.block_copy_paste"]),
        max_violations=int(cfg["exam.max_violations"]),
        debounce_seconds=int(cfg["exam.event_debounce_seconds"]),
        arm_delay_ms=int(cfg["exam.proctor_arm_delay_ms"]),
        heartbeat_seconds=int(cfg["exam.heartbeat_seconds"]),
        grace_seconds=int(cfg["exam.submit_grace_seconds"]),
        counted_events=[str(x) for x in cbt_service.normalize_counted_events(cfg["exam.counted_events"])],
    )


def _require_manager(access: Access, *, write: bool = True) -> None:
    if write:
        require_permission(access, Permission.ASSESSMENT_WRITE)
        return
    if Permission.ASSESSMENT_WRITE not in access.permissions and "principal" not in set(access.roles):
        raise _deny("Tidak boleh mengelola ujian")


def _is_all_classes(access: Access) -> bool:
    return access.has_org_role or "principal" in set(access.roles)


async def _class_access(conn: AsyncConnection, access: Access, class_id: str) -> dict[str, Any]:
    cls = await repo.fetch_class(conn, str(class_id))
    if cls is None or uuid.UUID(str(cls["school_id"])) not in access.accessible_schools:
        raise _deny("Kelas tidak ditemukan / di luar scope", "NOT_FOUND")
    if not _is_all_classes(access):
        if not await repo.is_class_teacher_assigned(conn, str(class_id), str(access.user_id)):
            raise _deny("Bukan guru kelas ini")
    return cls


async def _student_row(conn: AsyncConnection, access: Access) -> dict[str, Any]:
    row = await repo.fetch_student_by_user_id(conn, str(access.user_id))
    if row is None:
        raise _deny("Akun ini tidak terhubung ke data siswa", "PRECONDITION_FAILED")
    return row


async def _view_student(
    conn: AsyncConnection, access: Access, student_id: str | None
) -> tuple[dict[str, Any], bool]:
    """Siswa yang sedang dilihat: diri sendiri, atau anak tertaut untuk parent (read-only)."""
    roles = set(access.roles)
    if "parent" in roles and "student" not in roles:
        if not student_id:
            raise _deny("studentId wajib disertakan untuk orang tua", "BAD_REQUEST")
        stu = await repo.fetch_student_for_parent(conn, str(student_id), str(access.user_id))
        if stu is None:
            raise _deny("Siswa tidak ditemukan", "NOT_FOUND")
        return stu, True
    return await _student_row(conn, access), False


async def _enrollment_active(conn: AsyncConnection, student_id: str, class_id: str) -> bool:
    return await repo.enrollment_active(conn, str(student_id), str(class_id))


async def _fetch_exam(conn: AsyncConnection, exam_id: str) -> dict[str, Any]:
    row = await repo.fetch_exam(conn, str(exam_id))
    if row is None:
        raise _deny("Ujian tidak ditemukan", "NOT_FOUND")
    return row


async def _exam_questions_rows(conn: AsyncConnection, exam_id: str) -> list[dict[str, Any]]:
    qrows = await repo.fetch_exam_questions(conn, str(exam_id))
    if not qrows:
        return []
    orows = await repo.fetch_exam_options(conn, str(exam_id))
    opts_by_q: dict[str, list[dict[str, Any]]] = {}
    for o in orows:
        opts_by_q.setdefault(str(o["question_id"]), []).append({
            "id": str(o["id"]), "label": o["label"],
            "is_correct": bool(o["is_correct"]), "position": int(o["position"] or 0),
        })
    out: list[dict[str, Any]] = []
    for q in qrows:
        qid = str(q["id"])
        out.append({
            "id": qid, "question_type": q["question_type"], "prompt": q["prompt"],
            "points": float(q["points"] or 0), "position": int(q["position"] or 0),
            "options": opts_by_q.get(qid, []),
        })
    return out


def _exam_obj(row: dict[str, Any], *, cfg: dict[str, Any], questions: list[dict[str, Any]] | None = None,
              question_count: int = 0, total_points: float = 0.0,
              attempt_count: int = 0, submitted_count: int = 0) -> "ExamGql":
    eff_max = row.get("max_violations")
    if eff_max is None:
        eff_max = int(cfg["exam.max_violations"])
    q_objs = [
        ExamTeacherQuestionGql(
            id=strawberry.ID(q["id"]), question_type=q["question_type"], prompt=q["prompt"],
            points=float(q["points"]), position=int(q["position"]),
            options=[
                ExamTeacherOptionGql(
                    id=strawberry.ID(o["id"]), label=o["label"],
                    is_correct=bool(o["is_correct"]), position=int(o["position"]),
                ) for o in q["options"]
            ],
        ) for q in (questions or [])
    ]
    return ExamGql(
        id=strawberry.ID(str(row["id"])),
        school_id=strawberry.ID(str(row["school_id"])),
        class_id=strawberry.ID(str(row["class_id"])),
        class_name=str(row.get("class_name") or ""),
        subject_id=strawberry.ID(str(row["subject_id"])) if row.get("subject_id") else None,
        subject_name=row.get("subject_name"),
        title=str(row["title"]),
        description=row.get("description"),
        start_at=_iso(row["start_at"]) or "",
        end_at=_iso(row["end_at"]) or "",
        duration_minutes=int(row["duration_minutes"]),
        shuffle_questions=bool(row["shuffle_questions"]),
        shuffle_options=bool(row["shuffle_options"]),
        show_result=bool(row["show_result"]),
        proctoring_enabled=bool(row["proctoring_enabled"]),
        tab_switch_detection=bool(row["tab_switch_detection"]),
        fullscreen_required=bool(row["fullscreen_required"]),
        block_copy_paste=bool(row["block_copy_paste"]),
        max_violations=int(eff_max),
        status=str(row["status"]),
        question_count=int(question_count),
        total_points=round(float(total_points), 2),
        attempt_count=int(attempt_count),
        submitted_count=int(submitted_count),
        created_at=_iso(row["created_at"]) or "",
        questions=q_objs,
    )


def _effective_max_violations(exam: dict[str, Any], cfg: dict[str, Any]) -> int:
    raw = exam.get("max_violations")
    return int(raw) if raw is not None else int(cfg["exam.max_violations"])


def _attempt_question_rows(exam_questions: list[dict[str, Any]], attempt: dict[str, Any]) -> list[dict[str, Any]]:
    """Urutkan soal & opsi sesuai snapshot attempt (shuffle stabil)."""
    q_by_id = {str(q["id"]): q for q in exam_questions}
    order = attempt.get("question_order") or []
    if isinstance(order, str):
        try:
            order = json.loads(order)
        except Exception:  # noqa: BLE001
            order = []
    qids = [str(x) for x in order if str(x) in q_by_id]
    for q in exam_questions:  # fallback bila snapshot kosong
        if str(q["id"]) not in qids:
            qids.append(str(q["id"]))
    opt_orders = attempt.get("option_orders") or {}
    if isinstance(opt_orders, str):
        try:
            opt_orders = json.loads(opt_orders)
        except Exception:  # noqa: BLE001
            opt_orders = {}
    out: list[dict[str, Any]] = []
    for idx, qid in enumerate(qids):
        q = dict(q_by_id[qid])
        opts = {str(o["id"]): o for o in q["options"]}
        order_ids = [str(x) for x in (opt_orders.get(qid) or []) if str(x) in opts]
        for oid in opts:
            if oid not in order_ids:
                order_ids.append(oid)
        q["options"] = [opts[oid] for oid in order_ids]
        q["position"] = idx + 1
        out.append(q)
    return out


async def _answers_map(conn: AsyncConnection, attempt_id: str) -> dict[str, str]:
    rows = await repo.fetch_exam_answers(conn, str(attempt_id))
    return {str(r["question_id"]): str(r["option_id"]) for r in rows}


def _grade_input_questions(exam_questions: list[dict[str, Any]]) -> list[dict[str, Any]]:
    out: list[dict[str, Any]] = []
    for q in exam_questions:
        correct = next((str(o["id"]) for o in q["options"] if o.get("is_correct")), None)
        out.append({"id": str(q["id"]), "points": float(q["points"]), "correct_option_id": correct})
    return out


async def _finalize_attempt(
    conn: AsyncConnection, attempt: dict[str, Any], exam: dict[str, Any], exam_questions: list[dict[str, Any]], *, status: str, reason: str, now: datetime
) -> dict[str, Any]:
    """Hitung skor MCQ lalu finalisasi attempt (idempotent)."""
    selected: dict[str, str | None] = cast(
        "dict[str, str | None]", await _answers_map(conn, str(attempt["id"]))
    )
    graded = cbt_service.grade_answers(_grade_input_questions(exam_questions), selected)
    for qid, res in graded["answers"].items():
        if res["selected_option_id"] is None:
            continue
        await repo.update_answer_grade(conn, str(attempt["id"]), qid, res["is_correct"], res["score"])
    await repo.update_attempt_finalized(
        conn, str(attempt["id"]), status, now, graded["score"], graded["max_score"], reason
    )
    attempt["status"] = status
    attempt["submitted_at"] = now
    attempt["score"] = graded["score"]
    attempt["max_score"] = graded["max_score"]
    attempt["submit_reason"] = reason
    return graded


async def _attempt_row(conn: AsyncConnection, attempt_id: str) -> dict[str, Any]:
    row = await repo.fetch_attempt(conn, str(attempt_id))
    if row is None:
        raise _deny("Attempt ujian tidak ditemukan", "NOT_FOUND")
    return row


async def _owned_attempt(conn: AsyncConnection, access: Access, attempt_id: str) -> tuple[dict[str, Any], dict[str, Any], dict[str, Any]]:
    attempt = await _attempt_row(conn, attempt_id)
    if uuid.UUID(str(attempt["school_id"])) not in access.accessible_schools:
        raise _deny("Attempt ujian tidak ditemukan", "NOT_FOUND")
    student = await _student_row(conn, access)
    if str(student["id"]) != str(attempt["student_id"]):
        raise _deny("Attempt ujian tidak ditemukan", "NOT_FOUND")
    exam = await _fetch_exam(conn, str(attempt["exam_id"]))
    return attempt, exam, student


async def _maybe_finalize_expired(
    conn: AsyncConnection, attempt: dict[str, Any], exam: dict[str, Any], exam_questions: list[dict[str, Any]], cfg: dict[str, Any], now: datetime
) -> bool:
    if attempt.get("status") != "in_progress":
        return False
    exp = cbt_service.ensure_utc(attempt["expires_at"])
    assert exp is not None
    grace = max(0, int(cfg["exam.submit_grace_seconds"]))
    if now > exp + timedelta(seconds=grace):
        await _finalize_attempt(conn, attempt, exam, exam_questions, status="auto_submitted",
                                reason="time_expired", now=now)
        return True
    return False


def _answered_count(conn_answers: dict[str, str]) -> int:
    return sum(1 for v in conn_answers.values() if v)


def _save_result(status: "ExamAttemptStatusGql", *, saved: bool) -> "ExamSaveAnswerResultGql":
    return ExamSaveAnswerResultGql(
        saved=saved, attempt_id=status.attempt_id, status=status.status,
        remaining_seconds=status.remaining_seconds,
        expires_at=status.expires_at, server_time=status.server_time,
        answered_count=status.answered_count, question_count=status.question_count,
        violation_count=status.violation_count, max_violations=status.max_violations,
        auto_submitted=status.auto_submitted, submit_reason=status.submit_reason,
        score=status.score, max_score=status.max_score,
    )


async def _status_obj(conn: AsyncConnection, access: Access, attempt: dict[str, Any], exam: dict[str, Any], exam_questions: list[dict[str, Any]],
                      cfg: dict[str, Any], now: datetime) -> "ExamAttemptStatusGql":
    selected = await _answers_map(conn, str(attempt["id"]))
    order = attempt.get("question_order") or []
    if isinstance(order, str):
        try:
            order = json.loads(order)
        except Exception:  # noqa: BLE001
            order = []
    q_count = len(order) or len(exam_questions)
    show_result = bool(exam["show_result"])
    score = attempt.get("score")
    max_score = attempt.get("max_score")
    if not show_result:
        score = None
        max_score = None
    return ExamAttemptStatusGql(
        attempt_id=strawberry.ID(str(attempt["id"])),
        status=str(attempt["status"]),
        remaining_seconds=cbt_service.remaining_seconds(attempt["expires_at"], now),
        expires_at=_iso(attempt["expires_at"]) or "",
        server_time=now.isoformat(),
        answered_count=_answered_count(selected),
        question_count=int(q_count),
        violation_count=int(attempt.get("violation_count") or 0),
        max_violations=_effective_max_violations(exam, cfg),
        auto_submitted=str(attempt["status"]) == "auto_submitted",
        submit_reason=attempt.get("submit_reason"),
        score=float(score) if score is not None else None,
        max_score=float(max_score) if max_score is not None else None,
    )


async def _attempt_full(conn: AsyncConnection, access: Access, attempt: dict[str, Any], exam: dict[str, Any], exam_questions: list[dict[str, Any]],
                        cfg: dict[str, Any], now: datetime) -> "ExamAttemptGql":
    ordered = _attempt_question_rows(exam_questions, attempt)
    selected = await _answers_map(conn, str(attempt["id"]))
    finished = str(attempt["status"]) != "in_progress"
    show_result = bool(exam["show_result"]) and finished
    q_objs: list[ExamAttemptQuestionGql] = []
    for q in ordered:
        correct_opt = next((str(o["id"]) for o in q["options"] if o.get("is_correct")), None)
        sel = selected.get(str(q["id"]))
        opts = [
            ExamAttemptOptionGql(id=strawberry.ID(o["id"]), label=o["label"], position=int(o["position"]))
            for o in q["options"]
        ]
        q_objs.append(ExamAttemptQuestionGql(
            id=strawberry.ID(q["id"]), prompt=q["prompt"], points=float(q["points"]),
            position=int(q["position"]), options=opts,
            selected_option_id=strawberry.ID(sel) if sel else None,
            is_correct=(sel == correct_opt) if (show_result and sel is not None) else None,
            correct_option_id=strawberry.ID(correct_opt) if (show_result and correct_opt) else None,
        ))
    score = attempt.get("score")
    max_score = attempt.get("max_score")
    if not show_result:
        score = None
        max_score = None
    return ExamAttemptGql(
        id=strawberry.ID(str(attempt["id"])),
        exam_id=strawberry.ID(str(exam["id"])),
        exam_title=str(exam["title"]),
        class_name=str(exam.get("class_name") or ""),
        subject_name=exam.get("subject_name"),
        status=str(attempt["status"]),
        started_at=_iso(attempt["started_at"]) or "",
        expires_at=_iso(attempt["expires_at"]) or "",
        submitted_at=_iso(attempt.get("submitted_at")),
        server_time=now.isoformat(),
        score=float(score) if score is not None else None,
        max_score=float(max_score) if max_score is not None else None,
        show_result=bool(exam["show_result"]),
        proctoring_enabled=bool(exam["proctoring_enabled"]),
        tab_switch_detection=bool(exam["tab_switch_detection"]),
        fullscreen_required=bool(exam["fullscreen_required"]),
        block_copy_paste=bool(exam["block_copy_paste"]),
        max_violations=_effective_max_violations(exam, cfg),
        arm_delay_ms=int(cfg["exam.proctor_arm_delay_ms"]),
        heartbeat_seconds=int(cfg["exam.heartbeat_seconds"]),
        grace_seconds=int(cfg["exam.submit_grace_seconds"]),
        violation_count=int(attempt.get("violation_count") or 0),
        submit_reason=attempt.get("submit_reason"),
        questions=q_objs,
    )


# ── GraphQL types ────────────────────────────────────────────────────────────
@strawberry.input
class ExamOptionInput:
    label: str
    is_correct: bool = False


@strawberry.type
class ExamTeacherOptionGql:
    id: strawberry.ID
    label: str
    is_correct: bool
    position: int


@strawberry.type
class ExamTeacherQuestionGql:
    id: strawberry.ID
    question_type: str
    prompt: str
    points: float
    position: int
    options: list[ExamTeacherOptionGql]


@strawberry.type
class ExamGql:
    id: strawberry.ID
    school_id: strawberry.ID
    class_id: strawberry.ID
    class_name: str
    subject_id: strawberry.ID | None
    subject_name: str | None
    title: str
    description: str | None
    start_at: str
    end_at: str
    duration_minutes: int
    shuffle_questions: bool
    shuffle_options: bool
    show_result: bool
    proctoring_enabled: bool
    tab_switch_detection: bool
    fullscreen_required: bool
    block_copy_paste: bool
    max_violations: int
    status: str
    question_count: int
    total_points: float
    attempt_count: int
    submitted_count: int
    created_at: str
    questions: list[ExamTeacherQuestionGql]


@strawberry.type
class ExamDefaultsGql:
    proctoring_enabled: bool
    tab_switch_detection: bool
    fullscreen_required: bool
    block_copy_paste: bool
    max_violations: int
    debounce_seconds: int
    arm_delay_ms: int
    heartbeat_seconds: int
    grace_seconds: int
    counted_events: list[str]


@strawberry.type
class ExamMonitorAttemptGql:
    attempt_id: strawberry.ID
    student_id: strawberry.ID
    student_name: str
    nis: str
    status: str
    started_at: str
    expires_at: str
    submitted_at: str | None
    score: float | None
    max_score: float | None
    violation_count: int
    max_violations: int
    last_seen_at: str | None
    event_count: int
    counted_event_count: int
    last_event_type: str | None
    last_event_at: str | None
    submit_reason: str | None


@strawberry.type
class ExamProctorEventGql:
    id: strawberry.ID
    event_type: str
    counted: bool
    occurred_at: str
    client_ts: str | None


@strawberry.type
class MyExamGql:
    id: strawberry.ID
    title: str
    description: str | None
    class_name: str
    subject_name: str | None
    start_at: str
    end_at: str
    duration_minutes: int
    show_result: bool
    proctoring_enabled: bool
    tab_switch_detection: bool
    fullscreen_required: bool
    block_copy_paste: bool
    max_violations: int
    phase: str
    can_start: bool
    attempt_id: strawberry.ID | None
    attempt_status: str | None
    score: float | None
    max_score: float | None
    submitted_at: str | None
    violation_count: int


@strawberry.type
class ExamAttemptOptionGql:
    id: strawberry.ID
    label: str
    position: int


@strawberry.type
class ExamAttemptQuestionGql:
    id: strawberry.ID
    prompt: str
    points: float
    position: int
    options: list[ExamAttemptOptionGql]
    selected_option_id: strawberry.ID | None
    is_correct: bool | None
    correct_option_id: strawberry.ID | None


@strawberry.type
class ExamAttemptGql:
    id: strawberry.ID
    exam_id: strawberry.ID
    exam_title: str
    class_name: str
    subject_name: str | None
    status: str
    started_at: str
    expires_at: str
    submitted_at: str | None
    server_time: str
    score: float | None
    max_score: float | None
    show_result: bool
    proctoring_enabled: bool
    tab_switch_detection: bool
    fullscreen_required: bool
    block_copy_paste: bool
    max_violations: int
    arm_delay_ms: int
    heartbeat_seconds: int
    grace_seconds: int
    violation_count: int
    submit_reason: str | None
    questions: list[ExamAttemptQuestionGql]


@strawberry.type
class ExamAttemptStatusGql:
    attempt_id: strawberry.ID
    status: str
    remaining_seconds: int
    expires_at: str
    server_time: str
    answered_count: int
    question_count: int
    violation_count: int
    max_violations: int
    auto_submitted: bool
    submit_reason: str | None
    score: float | None
    max_score: float | None


@strawberry.type
class ExamSaveAnswerResultGql:
    saved: bool
    attempt_id: strawberry.ID
    status: str
    remaining_seconds: int
    expires_at: str
    server_time: str
    answered_count: int
    question_count: int
    violation_count: int
    max_violations: int
    auto_submitted: bool
    submit_reason: str | None
    score: float | None
    max_score: float | None


@strawberry.type
class ExamProctorResultGql:
    attempt_id: strawberry.ID
    event_type: str
    counted: bool
    violation_count: int
    max_violations: int
    remaining_warnings: int
    auto_submitted: bool
    status: str
    remaining_seconds: int
    server_time: str
    message: str


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gid_opt(value: Any) -> strawberry.ID | None:
    return strawberry.ID(str(value)) if value else None


def _gw_exam_defaults(r: dict[str, Any]) -> ExamDefaultsGql:
    return ExamDefaultsGql(
        proctoring_enabled=bool(r.get("proctoring_enabled")),
        tab_switch_detection=bool(r.get("tab_switch_detection")),
        fullscreen_required=bool(r.get("fullscreen_required")),
        block_copy_paste=bool(r.get("block_copy_paste")),
        max_violations=int(r.get("max_violations") or 0),
        debounce_seconds=int(r.get("debounce_seconds") or 0),
        arm_delay_ms=int(r.get("arm_delay_ms") or 0),
        heartbeat_seconds=int(r.get("heartbeat_seconds") or 0),
        grace_seconds=int(r.get("grace_seconds") or 0),
        counted_events=[str(x) for x in (r.get("counted_events") or [])],
    )


def _gw_teacher_option(r: dict[str, Any]) -> ExamTeacherOptionGql:
    return ExamTeacherOptionGql(
        id=strawberry.ID(str(r.get("id") or "")),
        label=str(r.get("label") or ""),
        is_correct=bool(r.get("is_correct")),
        position=int(r.get("position") or 0),
    )


def _gw_teacher_question(r: dict[str, Any]) -> ExamTeacherQuestionGql:
    return ExamTeacherQuestionGql(
        id=strawberry.ID(str(r.get("id") or "")),
        question_type=str(r.get("question_type") or "multiple_choice"),
        prompt=str(r.get("prompt") or ""),
        points=float(r.get("points") or 0.0),
        position=int(r.get("position") or 0),
        options=[_gw_teacher_option(o) for o in (r.get("options") or [])],
    )


def _gw_exam(r: dict[str, Any]) -> ExamGql:
    return ExamGql(
        id=strawberry.ID(str(r.get("id") or "")),
        school_id=strawberry.ID(str(r.get("school_id") or "")),
        class_id=strawberry.ID(str(r.get("class_id") or "")),
        class_name=str(r.get("class_name") or ""),
        subject_id=_gid_opt(r.get("subject_id")),
        subject_name=r.get("subject_name") or None,
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        start_at=str(r.get("start_at") or ""),
        end_at=str(r.get("end_at") or ""),
        duration_minutes=int(r.get("duration_minutes") or 0),
        shuffle_questions=bool(r.get("shuffle_questions")),
        shuffle_options=bool(r.get("shuffle_options")),
        show_result=bool(r.get("show_result")),
        proctoring_enabled=bool(r.get("proctoring_enabled")),
        tab_switch_detection=bool(r.get("tab_switch_detection")),
        fullscreen_required=bool(r.get("fullscreen_required")),
        block_copy_paste=bool(r.get("block_copy_paste")),
        max_violations=int(r.get("max_violations") or 0),
        status=str(r.get("status") or "draft"),
        question_count=int(r.get("question_count") or 0),
        total_points=float(r.get("total_points") or 0.0),
        attempt_count=int(r.get("attempt_count") or 0),
        submitted_count=int(r.get("submitted_count") or 0),
        created_at=str(r.get("created_at") or ""),
        questions=[_gw_teacher_question(q) for q in (r.get("questions") or [])],
    )


def _gw_monitor_attempt(r: dict[str, Any]) -> ExamMonitorAttemptGql:
    return ExamMonitorAttemptGql(
        attempt_id=strawberry.ID(str(r.get("attempt_id") or "")),
        student_id=strawberry.ID(str(r.get("student_id") or "")),
        student_name=str(r.get("student_name") or "Siswa"),
        nis=str(r.get("nis") or ""),
        status=str(r.get("status") or ""),
        started_at=str(r.get("started_at") or ""),
        expires_at=str(r.get("expires_at") or ""),
        submitted_at=r.get("submitted_at") or None,
        score=float(r["score"]) if r.get("score") is not None else None,
        max_score=float(r["max_score"]) if r.get("max_score") is not None else None,
        violation_count=int(r.get("violation_count") or 0),
        max_violations=int(r.get("max_violations") or 0),
        last_seen_at=r.get("last_seen_at") or None,
        event_count=int(r.get("event_count") or 0),
        counted_event_count=int(r.get("counted_event_count") or 0),
        last_event_type=r.get("last_event_type") or None,
        last_event_at=r.get("last_event_at") or None,
        submit_reason=r.get("submit_reason") or None,
    )


def _gw_proctor_event(r: dict[str, Any]) -> ExamProctorEventGql:
    return ExamProctorEventGql(
        id=strawberry.ID(str(r.get("id") or "")),
        event_type=str(r.get("event_type") or ""),
        counted=bool(r.get("counted")),
        occurred_at=str(r.get("occurred_at") or ""),
        client_ts=r.get("client_ts") or None,
    )


def _gw_my_exam(r: dict[str, Any]) -> MyExamGql:
    return MyExamGql(
        id=strawberry.ID(str(r.get("id") or "")),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        class_name=str(r.get("class_name") or ""),
        subject_name=r.get("subject_name") or None,
        start_at=str(r.get("start_at") or ""),
        end_at=str(r.get("end_at") or ""),
        duration_minutes=int(r.get("duration_minutes") or 0),
        show_result=bool(r.get("show_result")),
        proctoring_enabled=bool(r.get("proctoring_enabled")),
        tab_switch_detection=bool(r.get("tab_switch_detection")),
        fullscreen_required=bool(r.get("fullscreen_required")),
        block_copy_paste=bool(r.get("block_copy_paste")),
        max_violations=int(r.get("max_violations") or 0),
        phase=str(r.get("phase") or "upcoming"),
        can_start=bool(r.get("can_start")),
        attempt_id=_gid_opt(r.get("attempt_id")),
        attempt_status=r.get("attempt_status") or None,
        score=float(r["score"]) if r.get("score") is not None else None,
        max_score=float(r["max_score"]) if r.get("max_score") is not None else None,
        submitted_at=r.get("submitted_at") or None,
        violation_count=int(r.get("violation_count") or 0),
    )


def _gw_attempt_option(r: dict[str, Any]) -> ExamAttemptOptionGql:
    return ExamAttemptOptionGql(
        id=strawberry.ID(str(r.get("id") or "")),
        label=str(r.get("label") or ""),
        position=int(r.get("position") or 0),
    )


def _gw_attempt_question(r: dict[str, Any]) -> ExamAttemptQuestionGql:
    return ExamAttemptQuestionGql(
        id=strawberry.ID(str(r.get("id") or "")),
        prompt=str(r.get("prompt") or ""),
        points=float(r.get("points") or 0.0),
        position=int(r.get("position") or 0),
        options=[_gw_attempt_option(o) for o in (r.get("options") or [])],
        selected_option_id=_gid_opt(r.get("selected_option_id")),
        is_correct=r.get("is_correct") if r.get("is_correct") is not None else None,
        correct_option_id=_gid_opt(r.get("correct_option_id")),
    )


def _gw_attempt(r: dict[str, Any]) -> ExamAttemptGql:
    return ExamAttemptGql(
        id=strawberry.ID(str(r.get("id") or "")),
        exam_id=strawberry.ID(str(r.get("exam_id") or "")),
        exam_title=str(r.get("exam_title") or ""),
        class_name=str(r.get("class_name") or ""),
        subject_name=r.get("subject_name") or None,
        status=str(r.get("status") or ""),
        started_at=str(r.get("started_at") or ""),
        expires_at=str(r.get("expires_at") or ""),
        submitted_at=r.get("submitted_at") or None,
        server_time=str(r.get("server_time") or ""),
        score=float(r["score"]) if r.get("score") is not None else None,
        max_score=float(r["max_score"]) if r.get("max_score") is not None else None,
        show_result=bool(r.get("show_result")),
        proctoring_enabled=bool(r.get("proctoring_enabled")),
        tab_switch_detection=bool(r.get("tab_switch_detection")),
        fullscreen_required=bool(r.get("fullscreen_required")),
        block_copy_paste=bool(r.get("block_copy_paste")),
        max_violations=int(r.get("max_violations") or 0),
        arm_delay_ms=int(r.get("arm_delay_ms") or 0),
        heartbeat_seconds=int(r.get("heartbeat_seconds") or 0),
        grace_seconds=int(r.get("grace_seconds") or 0),
        violation_count=int(r.get("violation_count") or 0),
        submit_reason=r.get("submit_reason") or None,
        questions=[_gw_attempt_question(q) for q in (r.get("questions") or [])],
    )


def _gw_attempt_status(r: dict[str, Any]) -> ExamAttemptStatusGql:
    return ExamAttemptStatusGql(
        attempt_id=strawberry.ID(str(r.get("attempt_id") or "")),
        status=str(r.get("status") or ""),
        remaining_seconds=int(r.get("remaining_seconds") or 0),
        expires_at=str(r.get("expires_at") or ""),
        server_time=str(r.get("server_time") or ""),
        answered_count=int(r.get("answered_count") or 0),
        question_count=int(r.get("question_count") or 0),
        violation_count=int(r.get("violation_count") or 0),
        max_violations=int(r.get("max_violations") or 0),
        auto_submitted=bool(r.get("auto_submitted")),
        submit_reason=r.get("submit_reason") or None,
        score=float(r["score"]) if r.get("score") is not None else None,
        max_score=float(r["max_score"]) if r.get("max_score") is not None else None,
    )


def _gw_save_result(r: dict[str, Any]) -> ExamSaveAnswerResultGql:
    return ExamSaveAnswerResultGql(
        saved=bool(r.get("saved")),
        attempt_id=strawberry.ID(str(r.get("attempt_id") or "")),
        status=str(r.get("status") or ""),
        remaining_seconds=int(r.get("remaining_seconds") or 0),
        expires_at=str(r.get("expires_at") or ""),
        server_time=str(r.get("server_time") or ""),
        answered_count=int(r.get("answered_count") or 0),
        question_count=int(r.get("question_count") or 0),
        violation_count=int(r.get("violation_count") or 0),
        max_violations=int(r.get("max_violations") or 0),
        auto_submitted=bool(r.get("auto_submitted")),
        submit_reason=r.get("submit_reason") or None,
        score=float(r["score"]) if r.get("score") is not None else None,
        max_score=float(r["max_score"]) if r.get("max_score") is not None else None,
    )


def _gw_proctor_result(r: dict[str, Any]) -> ExamProctorResultGql:
    return ExamProctorResultGql(
        attempt_id=strawberry.ID(str(r.get("attempt_id") or "")),
        event_type=str(r.get("event_type") or ""),
        counted=bool(r.get("counted")),
        violation_count=int(r.get("violation_count") or 0),
        max_violations=int(r.get("max_violations") or 0),
        remaining_warnings=int(r.get("remaining_warnings") or 0),
        auto_submitted=bool(r.get("auto_submitted")),
        status=str(r.get("status") or ""),
        remaining_seconds=int(r.get("remaining_seconds") or 0),
        server_time=str(r.get("server_time") or ""),
        message=str(r.get("message") or ""),
    )


# ── Query ────────────────────────────────────────────────────────────────────
@strawberry.type
class CbtQuery:
    @strawberry.field
    async def exam_config_defaults(self, info: strawberry.Info, school_id: strawberry.ID | None = None) -> ExamDefaultsGql:
        ctx = info.context
        access = await ctx.authenticate()
        _require_manager(access, write=False)
        if domain_enabled("cbt") and ctx._token():
            try:
                defaults_gw = await CbtServiceGateway().exam_config_defaults(
                    token=ctx._token() or "",
                    school_id=str(school_id) if school_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_exam_defaults(defaults_gw)
        if school_id is not None:
            try:
                sid = uuid.UUID(str(school_id))
            except ValueError as exc:
                raise _deny("school_id tidak valid", "BAD_REQUEST") from exc
            if sid not in access.accessible_schools:
                raise _deny("Sekolah di luar scope")
        cfg = await _resolve_cfg(ctx, access, str(school_id) if school_id else None)
        return _defaults_obj(cfg)

    @strawberry.field
    async def exams(self, info: strawberry.Info, class_id: strawberry.ID | None = None) -> list[ExamGql]:
        ctx = info.context
        access = await ctx.authenticate()
        _require_manager(access, write=False)
        if domain_enabled("cbt") and ctx._token():
            try:
                rows_gw = await CbtServiceGateway().exams(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id is not None else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_exam(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            if class_id is not None:
                await _class_access(conn, access, str(class_id))
            rows = await repo.fetch_exams(
                conn, user_id=str(access.user_id),
                class_id=str(class_id) if class_id is not None else None,
                assigned_only=not _is_all_classes(access),
            )
            school_ids = {str(r["school_id"]) for r in rows}
            cfg_by_school: dict[str, dict[str, Any]] = {}
            for sid in school_ids:
                cfg_by_school[sid] = await _resolve_cfg(ctx, access, sid)
            out: list[ExamGql] = []
            for r in rows:
                row = dict(r)
                eid = str(row["id"])
                counts = await repo.fetch_exam_question_and_attempt_counts(conn, eid)
                out.append(_exam_obj(
                    row, cfg=cfg_by_school[str(row["school_id"])],
                    question_count=int(counts[0] or 0), total_points=float(counts[1] or 0),
                    attempt_count=int(counts[2] or 0), submitted_count=int(counts[3] or 0),
                ))
            return out

    @strawberry.field
    async def exam_detail(self, info: strawberry.Info, exam_id: strawberry.ID) -> ExamGql:
        ctx = info.context
        access = await ctx.authenticate()
        _require_manager(access, write=False)
        if domain_enabled("cbt") and ctx._token():
            try:
                exam_gw = await CbtServiceGateway().exam_detail(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_exam(exam_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(row["class_id"]))
            cfg = await _resolve_cfg(ctx, access, str(row["school_id"]))
            questions = await _exam_questions_rows(conn, str(exam_id))
            counts = await repo.fetch_exam_attempt_counts(conn, str(exam_id))
            return _exam_obj(
                row, cfg=cfg, questions=questions,
                question_count=len(questions),
                total_points=sum(float(q["points"]) for q in questions),
                attempt_count=int(counts[0] or 0), submitted_count=int(counts[1] or 0),
            )

    @strawberry.field
    async def exam_attempts(self, info: strawberry.Info, exam_id: strawberry.ID) -> list[ExamMonitorAttemptGql]:
        ctx = info.context
        access = await ctx.authenticate()
        _require_manager(access, write=False)
        if domain_enabled("cbt") and ctx._token():
            try:
                rows_gw = await CbtServiceGateway().exam_attempts(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_monitor_attempt(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exam = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(exam["class_id"]))
            cfg = await _resolve_cfg(ctx, access, str(exam["school_id"]))
            max_v = _effective_max_violations(exam, cfg)
            rows = await repo.fetch_exam_attempt_monitor_rows(conn, str(exam_id))
            return [
                ExamMonitorAttemptGql(
                    attempt_id=strawberry.ID(str(r["id"])), student_id=strawberry.ID(str(r["student_id"])),
                    student_name=str(r["full_name"]), nis=str(r["nis"]), status=str(r["status"]),
                    started_at=_iso(r["started_at"]) or "", expires_at=_iso(r["expires_at"]) or "",
                    submitted_at=_iso(r["submitted_at"]),
                    score=float(r["score"]) if r["score"] is not None else None,
                    max_score=float(r["max_score"]) if r["max_score"] is not None else None,
                    violation_count=int(r["violation_count"] or 0), max_violations=max_v,
                    last_seen_at=_iso(r["last_seen_at"]), event_count=int(r["event_count"] or 0),
                    counted_event_count=int(r["counted_count"] or 0),
                    last_event_type=r["last_type"], last_event_at=_iso(r["last_at"]),
                    submit_reason=r["submit_reason"],
                ) for r in rows
            ]

    @strawberry.field
    async def exam_attempt_events(self, info: strawberry.Info, attempt_id: strawberry.ID) -> list[ExamProctorEventGql]:
        ctx = info.context
        access = await ctx.authenticate()
        _require_manager(access, write=False)
        if domain_enabled("cbt") and ctx._token():
            try:
                rows_gw = await CbtServiceGateway().exam_attempt_events(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_proctor_event(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt = await _attempt_row(conn, str(attempt_id))
            if uuid.UUID(str(attempt["school_id"])) not in access.accessible_schools:
                raise _deny("Attempt tidak ditemukan", "NOT_FOUND")
            exam = await _fetch_exam(conn, str(attempt["exam_id"]))
            await _class_access(conn, access, str(exam["class_id"]))
            rows = await repo.fetch_exam_events(conn, str(attempt_id))
            return [
                ExamProctorEventGql(
                    id=strawberry.ID(str(r["id"])), event_type=str(r["event_type"]),
                    counted=bool(r["counted"]), occurred_at=_iso(r["occurred_at"]) or "",
                    client_ts=_iso(r["client_ts"]),
                ) for r in rows
            ]

    @strawberry.field
    async def my_exams(self, info: strawberry.Info, student_id: strawberry.ID | None = None) -> list[MyExamGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                rows_gw = await CbtServiceGateway().my_exams(
                    token=ctx._token() or "",
                    student_id=str(student_id) if student_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_my_exam(r) for r in rows_gw]
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            student, read_only = await _view_student(conn, access, str(student_id) if student_id else None)
            rows = await repo.fetch_my_exams(conn, str(student["id"]))
            out: list[MyExamGql] = []
            for r in rows:
                row = dict(r)
                if uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
                    continue
                cfg = await _resolve_cfg(ctx, access, str(row["school_id"]))
                att = None
                if row.get("attempt_id"):
                    att = await _attempt_row(conn, str(row["attempt_id"]))
                    eq = await _exam_questions_rows(conn, str(row["id"]))
                    await _maybe_finalize_expired(conn, att, row, eq, cfg, now)
                    await conn.commit()
                start_at = cbt_service.ensure_utc(row["start_at"])
                end_at = cbt_service.ensure_utc(row["end_at"])
                assert start_at and end_at
                phase = "upcoming" if now < start_at else ("open" if now <= end_at and row["status"] == "published" else "closed")
                show_result = bool(row["show_result"])
                score = att.get("score") if att else None
                max_score = att.get("max_score") if att else None
                if not show_result:
                    score = None
                    max_score = None
                attempt_status = att.get("status") if att else None
                can_start = (not read_only) and phase == "open" and (att is None or attempt_status == "in_progress")
                out.append(MyExamGql(
                    id=strawberry.ID(str(row["id"])), title=str(row["title"]),
                    description=row.get("description"), class_name=str(row.get("class_name") or ""),
                    subject_name=row.get("subject_name"), start_at=_iso(start_at) or "",
                    end_at=_iso(end_at) or "", duration_minutes=int(row["duration_minutes"]),
                    show_result=show_result, proctoring_enabled=bool(row["proctoring_enabled"]),
                    tab_switch_detection=bool(row["tab_switch_detection"]),
                    fullscreen_required=bool(row["fullscreen_required"]),
                    block_copy_paste=bool(row["block_copy_paste"]),
                    max_violations=_effective_max_violations(row, cfg), phase=phase, can_start=can_start,
                    attempt_id=strawberry.ID(str(att["id"])) if att else None,
                    attempt_status=attempt_status,
                    score=float(score) if score is not None else None,
                    max_score=float(max_score) if max_score is not None else None,
                    submitted_at=_iso(att.get("submitted_at")) if att else None,
                    violation_count=int(att.get("violation_count") or 0) if att else 0,
                ))
            return out

    @strawberry.field
    async def my_exam(self, info: strawberry.Info, exam_id: strawberry.ID, student_id: strawberry.ID | None = None) -> MyExamGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                row_gw = await CbtServiceGateway().my_exam(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    student_id=str(student_id) if student_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_my_exam(row_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            student, read_only = await _view_student(conn, access, str(student_id) if student_id else None)
            row = await _fetch_exam(conn, str(exam_id))
            if row["status"] not in ("published", "closed") or not await _enrollment_active(conn, str(student["id"]), str(row["class_id"])):
                raise _deny("Ujian tidak ditemukan", "NOT_FOUND")
            if uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
                raise _deny("Ujian tidak ditemukan", "NOT_FOUND")
            cfg = await _resolve_cfg(ctx, access, str(row["school_id"]))
            att_id = await repo.fetch_attempt_id(conn, str(exam_id), str(student["id"]))
            att = None
            if att_id is not None:
                att = await _attempt_row(conn, att_id)
                eq = await _exam_questions_rows(conn, str(exam_id))
                if await _maybe_finalize_expired(conn, att, row, eq, cfg, now):
                    await conn.commit()
            start_at = cbt_service.ensure_utc(row["start_at"])
            end_at = cbt_service.ensure_utc(row["end_at"])
            assert start_at and end_at
            phase = "upcoming" if now < start_at else ("open" if now <= end_at and row["status"] == "published" else "closed")
            show_result = bool(row["show_result"])
            score = att.get("score") if att else None
            max_score = att.get("max_score") if att else None
            if not show_result:
                score = None
                max_score = None
            attempt_status = att.get("status") if att else None
            return MyExamGql(
                id=strawberry.ID(str(row["id"])), title=str(row["title"]),
                description=row.get("description"), class_name=str(row.get("class_name") or ""),
                subject_name=row.get("subject_name"), start_at=_iso(start_at) or "",
                end_at=_iso(end_at) or "", duration_minutes=int(row["duration_minutes"]),
                show_result=show_result, proctoring_enabled=bool(row["proctoring_enabled"]),
                tab_switch_detection=bool(row["tab_switch_detection"]),
                fullscreen_required=bool(row["fullscreen_required"]),
                block_copy_paste=bool(row["block_copy_paste"]),
                max_violations=_effective_max_violations(row, cfg), phase=phase,
                can_start=(not read_only) and phase == "open" and (att is None or attempt_status == "in_progress"),
                attempt_id=strawberry.ID(str(att["id"])) if att else None,
                attempt_status=attempt_status,
                score=float(score) if score is not None else None,
                max_score=float(max_score) if max_score is not None else None,
                submitted_at=_iso(att.get("submitted_at")) if att else None,
                violation_count=int(att.get("violation_count") or 0) if att else 0,
            )

    @strawberry.field
    async def exam_attempt(self, info: strawberry.Info, attempt_id: strawberry.ID) -> ExamAttemptGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                attempt_gw = await CbtServiceGateway().exam_attempt(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_attempt(attempt_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt, exam, _student = await _owned_attempt(conn, access, str(attempt_id))
            cfg = await _resolve_cfg(ctx, access, str(attempt["school_id"]))
            eq = await _exam_questions_rows(conn, str(exam["id"]))
            if await _maybe_finalize_expired(conn, attempt, exam, eq, cfg, now):
                await conn.commit()
            await repo.touch_attempt(conn, str(attempt_id), now)
            await conn.commit()
            return await _attempt_full(conn, access, attempt, exam, eq, cfg, now)

    @strawberry.field
    async def exam_attempt_status(self, info: strawberry.Info, attempt_id: strawberry.ID) -> ExamAttemptStatusGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                status_gw = await CbtServiceGateway().exam_attempt_status(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_attempt_status(status_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt, exam, _student = await _owned_attempt(conn, access, str(attempt_id))
            cfg = await _resolve_cfg(ctx, access, str(attempt["school_id"]))
            eq = await _exam_questions_rows(conn, str(exam["id"]))
            await _maybe_finalize_expired(conn, attempt, exam, eq, cfg, now)
            await repo.touch_attempt(conn, str(attempt_id), now)
            await conn.commit()
            return await _status_obj(conn, access, attempt, exam, eq, cfg, now)


# ── Mutation ─────────────────────────────────────────────────────────────────
@strawberry.type
class CbtMutation:
    @strawberry.mutation
    async def create_exam(
        self, info: strawberry.Info, class_id: strawberry.ID, title: str,
        start_at: str, end_at: str, duration_minutes: int,
        description: str | None = None, subject_id: strawberry.ID | None = None,
        shuffle_questions: bool = False, shuffle_options: bool = False,
        show_result: bool = True,
        proctoring_enabled: bool | None = None,
        tab_switch_detection: bool | None = None,
        fullscreen_required: bool | None = None,
        block_copy_paste: bool | None = None,
        max_violations: int | None = None,
    ) -> ExamGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                created_gw = await CbtServiceGateway().create_exam(
                    token=ctx._token() or "",
                    body={
                        "class_id": str(class_id),
                        "title": title,
                        "start_at": start_at,
                        "end_at": end_at,
                        "duration_minutes": duration_minutes,
                        "description": description,
                        "subject_id": str(subject_id) if subject_id else None,
                        "shuffle_questions": shuffle_questions,
                        "shuffle_options": shuffle_options,
                        "show_result": show_result,
                        "proctoring_enabled": proctoring_enabled,
                        "tab_switch_detection": tab_switch_detection,
                        "fullscreen_required": fullscreen_required,
                        "block_copy_paste": block_copy_paste,
                        "max_violations": max_violations,
                    },
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_exam(created_gw)
        title_n = (title or "").strip()
        if not title_n:
            raise _deny("Judul ujian wajib diisi", "BAD_REQUEST")
        if len(title_n) > 200:
            raise _deny("Judul ujian maksimal 200 karakter", "BAD_REQUEST")
        if duration_minutes < 1 or duration_minutes > 1440:
            raise _deny("Durasi ujian harus 1–1440 menit", "BAD_REQUEST")
        start_dt = cbt_service.parse_iso_datetime(start_at)
        end_dt = cbt_service.parse_iso_datetime(end_at)
        if start_dt is None or end_dt is None:
            raise _deny("startAt/endAt harus ISO-8601 yang valid", "BAD_REQUEST")
        if end_dt <= start_dt:
            raise _deny("endAt harus setelah startAt", "BAD_REQUEST")
        if max_violations is not None and (max_violations < 0 or max_violations > 20):
            raise _deny("maxViolations harus 0–20", "BAD_REQUEST")
        exam_id = uuid.uuid4()
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cls = await _class_access(conn, access, str(class_id))
            if subject_id is not None:
                if not await repo.subject_exists(conn, str(subject_id), str(access.organization_id)):
                    raise _deny("Mata pelajaran tidak ditemukan", "NOT_FOUND")
            cfg = await _resolve_cfg(ctx, access, str(cls["school_id"]))
            vals = {
                "proctoring_enabled": bool(cfg["exam.proctoring_enabled"]) if proctoring_enabled is None else bool(proctoring_enabled),
                "tab_switch_detection": bool(cfg["exam.tab_switch_detection"]) if tab_switch_detection is None else bool(tab_switch_detection),
                "fullscreen_required": bool(cfg["exam.require_fullscreen"]) if fullscreen_required is None else bool(fullscreen_required),
                "block_copy_paste": bool(cfg["exam.block_copy_paste"]) if block_copy_paste is None else bool(block_copy_paste),
            }
            await repo.insert_exam(
                conn, exam_id=str(exam_id), school_id=str(cls["school_id"]), class_id=str(class_id),
                subject_id=str(subject_id) if subject_id else None, created_by=str(access.user_id),
                title=title_n, description=(description or "").strip() or None,
                start_at=start_dt, end_at=end_dt, duration_minutes=int(duration_minutes),
                shuffle_questions=bool(shuffle_questions), shuffle_options=bool(shuffle_options),
                show_result=bool(show_result),
                proctoring_enabled=vals["proctoring_enabled"], tab_switch_detection=vals["tab_switch_detection"],
                fullscreen_required=vals["fullscreen_required"], block_copy_paste=vals["block_copy_paste"],
                max_violations=int(max_violations) if max_violations is not None else None, now=now,
            )
            await conn.commit()
            row = await _fetch_exam(conn, str(exam_id))
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.create", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(cls["school_id"])),
                     entity_type="exams", entity_id=exam_id,
                     after={"title": title_n, "class_id": str(class_id), "proctoring": vals["proctoring_enabled"]})
        return _exam_obj(row, cfg=cfg)

    @strawberry.mutation
    async def add_exam_question(
        self, info: strawberry.Info, exam_id: strawberry.ID, prompt: str, points: float,
        options: list[ExamOptionInput],
    ) -> ExamTeacherQuestionGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                question_gw = await CbtServiceGateway().add_exam_question(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    prompt=prompt, points=points,
                    options=[
                        {"label": o.label, "is_correct": o.is_correct} for o in options
                    ],
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_teacher_question(question_gw)
        prompt_n = (prompt or "").strip()
        if not prompt_n:
            raise _deny("Teks soal wajib diisi", "BAD_REQUEST")
        if points <= 0 or points > 1000:
            raise _deny("Poin soal harus lebih dari 0", "BAD_REQUEST")
        if len(options) < 2 or len(options) > 6:
            raise _deny("Soal pilihan ganda wajib punya 2–6 opsi", "BAD_REQUEST")
        cleaned = [(o.label or "").strip() for o in options]
        if any(not x for x in cleaned):
            raise _deny("Label opsi tidak boleh kosong", "BAD_REQUEST")
        correct_count = sum(1 for o in options if o.is_correct)
        if correct_count != 1:
            raise _deny("Tepat satu opsi harus ditandai sebagai jawaban benar", "BAD_REQUEST")
        qid = uuid.uuid4()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exam = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(exam["class_id"]))
            if exam["status"] != "draft":
                raise _deny("Soal hanya bisa ditambah saat ujian masih draf", "PRECONDITION_FAILED")
            pos_row = await repo.fetch_next_question_position(conn, str(exam_id))
            position = int(pos_row or 1)
            await repo.insert_exam_question(
                conn, question_id=str(qid), school_id=str(exam["school_id"]), exam_id=str(exam_id),
                prompt=prompt_n, points=float(points), position=position,
            )
            opt_objs: list[ExamTeacherOptionGql] = []
            for idx, o in enumerate(options, start=1):
                oid = uuid.uuid4()
                await repo.insert_exam_option(
                    conn, option_id=str(oid), school_id=str(exam["school_id"]), question_id=str(qid),
                    label=cleaned[idx - 1], is_correct=bool(o.is_correct), position=idx,
                )
                opt_objs.append(ExamTeacherOptionGql(
                    id=strawberry.ID(str(oid)), label=cleaned[idx - 1],
                    is_correct=bool(o.is_correct), position=idx,
                ))
            await repo.touch_exam(conn, str(exam_id))
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.question.create", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(exam["school_id"])),
                     entity_type="exam_questions", entity_id=qid,
                     after={"exam_id": str(exam_id), "points": float(points), "options": len(options)})
        return ExamTeacherQuestionGql(
            id=strawberry.ID(str(qid)), question_type="multiple_choice", prompt=prompt_n,
            points=float(points), position=position, options=opt_objs,
        )

    @strawberry.mutation
    async def delete_exam_question(self, info: strawberry.Info, question_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                return await CbtServiceGateway().delete_exam_question(
                    token=ctx._token() or "", question_id=str(question_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_question_exam_row(conn, str(question_id))
            if row is None:
                raise _deny("Soal tidak ditemukan", "NOT_FOUND")
            if uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
                raise _deny("Soal tidak ditemukan", "NOT_FOUND")
            await _class_access(conn, access, str(row["class_id"]))
            if row["status"] != "draft":
                raise _deny("Soal hanya bisa dihapus saat ujian masih draf", "PRECONDITION_FAILED")
            await repo.delete_exam_question(conn, str(question_id))
            await conn.commit()
        return True

    @strawberry.mutation
    async def publish_exam(self, info: strawberry.Info, exam_id: strawberry.ID) -> ExamGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                published_gw = await CbtServiceGateway().publish_exam(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_exam(published_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exam = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(exam["class_id"]))
            if exam["status"] == "published":
                cfg = await _resolve_cfg(ctx, access, str(exam["school_id"]))
                questions = await _exam_questions_rows(conn, str(exam_id))
                return _exam_obj(exam, cfg=cfg, questions=questions, question_count=len(questions),
                                 total_points=sum(float(q["points"]) for q in questions))
            if exam["status"] != "draft":
                raise _deny("Ujian yang sudah ditutup tidak bisa diterbitkan ulang", "PRECONDITION_FAILED")
            questions = await _exam_questions_rows(conn, str(exam_id))
            if not questions:
                raise _deny("Tambahkan minimal 1 soal sebelum menerbitkan ujian", "PRECONDITION_FAILED")
            for q in questions:
                if sum(1 for o in q["options"] if o["is_correct"]) != 1:
                    raise _deny("Setiap soal harus memiliki tepat satu jawaban benar", "PRECONDITION_FAILED")
            await repo.mark_exam_published(conn, str(exam_id))
            # Notifikasi in-app ke siswa kelas (link deep link ke halaman ujian).
            await repo.notify_exam_students(
                conn, organization_id=str(access.organization_id), school_id=str(exam["school_id"]),
                title=f"Ujian baru: {exam['title']}",
                body=f"Ujian {exam['title']} dibuka mulai {_iso(exam['start_at'])}.",
                link=f"/exams/{exam_id}", class_id=str(exam["class_id"]),
            )
            await conn.commit()
            row = await _fetch_exam(conn, str(exam_id))
            cfg = await _resolve_cfg(ctx, access, str(row["school_id"]))
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.publish", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(exam["school_id"])),
                     entity_type="exams", entity_id=uuid.UUID(str(exam_id)),
                     after={"title": exam["title"], "questions": len(questions)})
        return _exam_obj(row, cfg=cfg, questions=questions, question_count=len(questions),
                         total_points=sum(float(q["points"]) for q in questions))

    @strawberry.mutation
    async def close_exam(self, info: strawberry.Info, exam_id: strawberry.ID) -> ExamGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                closed_gw = await CbtServiceGateway().close_exam(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_exam(closed_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exam = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(exam["class_id"]))
            await repo.mark_exam_closed(conn, str(exam_id))
            await conn.commit()
            row = await _fetch_exam(conn, str(exam_id))
            cfg = await _resolve_cfg(ctx, access, str(row["school_id"]))
            questions = await _exam_questions_rows(conn, str(exam_id))
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.close", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(exam["school_id"])),
                     entity_type="exams", entity_id=uuid.UUID(str(exam_id)))
        return _exam_obj(row, cfg=cfg, questions=questions, question_count=len(questions),
                         total_points=sum(float(q["points"]) for q in questions))

    @strawberry.mutation
    async def delete_exam(self, info: strawberry.Info, exam_id: strawberry.ID) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("cbt") and ctx._token():
            try:
                return await CbtServiceGateway().delete_exam(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exam = await _fetch_exam(conn, str(exam_id))
            await _class_access(conn, access, str(exam["class_id"]))
            if exam["status"] != "draft":
                raise _deny("Hanya ujian draf yang bisa dihapus", "PRECONDITION_FAILED")
            await repo.delete_exam(conn, str(exam_id))
            await conn.commit()
        return True

    @strawberry.mutation
    async def start_exam_attempt(self, info: strawberry.Info, exam_id: strawberry.ID) -> ExamAttemptGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                started_gw = await CbtServiceGateway().start_exam_attempt(
                    token=ctx._token() or "", exam_id=str(exam_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_attempt(started_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            student = await _student_row(conn, access)
            exam = await _fetch_exam(conn, str(exam_id))
            if uuid.UUID(str(exam["school_id"])) not in access.accessible_schools:
                raise _deny("Ujian tidak ditemukan", "NOT_FOUND")
            if exam["status"] != "published":
                raise _deny("Ujian belum diterbitkan atau sudah ditutup", "PRECONDITION_FAILED")
            if not await _enrollment_active(conn, str(student["id"]), str(exam["class_id"])):
                raise _deny("Anda tidak terdaftar di kelas ujian ini", "PERMISSION_DENIED")
            cfg = await _resolve_cfg(ctx, access, str(exam["school_id"]))
            questions = await _exam_questions_rows(conn, str(exam_id))
            existing_id = await repo.fetch_attempt_id(conn, str(exam_id), str(student["id"]))
            if existing_id is not None:
                att = await _attempt_row(conn, existing_id)
                if await _maybe_finalize_expired(conn, att, exam, questions, cfg, now):
                    await conn.commit()
                await repo.touch_attempt(conn, str(att["id"]), now)
                await conn.commit()
                return await _attempt_full(conn, access, att, exam, questions, cfg, now)
            start_at = cbt_service.ensure_utc(exam["start_at"])
            end_at = cbt_service.ensure_utc(exam["end_at"])
            assert start_at and end_at
            if now < start_at:
                raise _deny("Ujian belum dibuka", "NOT_OPEN")
            if now > end_at:
                raise _deny("Waktu ujian sudah berakhir", "CLOSED")
            if not questions:
                raise _deny("Ujian belum memiliki soal", "PRECONDITION_FAILED")
            options_by_q: dict[Any, Iterable[Any]] = {q["id"]: [o["id"] for o in q["options"]] for q in questions}
            seed = uuid.UUID(str(exam_id)).int ^ uuid.UUID(str(student["id"])).int
            q_order, opt_orders = cbt_service.build_attempt_order(
                [q["id"] for q in questions], options_by_q,
                shuffle_questions=bool(exam["shuffle_questions"]),
                shuffle_options=bool(exam["shuffle_options"]), seed=seed,
            )
            expires_at = min(now + timedelta(minutes=int(exam["duration_minutes"])), end_at)
            max_score = sum(float(q["points"]) for q in questions)
            attempt_id = uuid.uuid4()
            await repo.insert_exam_attempt(
                conn, attempt_id=str(attempt_id), school_id=str(exam["school_id"]), exam_id=str(exam_id),
                student_id=str(student["id"]), now=now, expires_at=expires_at, max_score=max_score,
                question_order_json=json.dumps(q_order), option_orders_json=json.dumps(opt_orders),
            )
            await conn.commit()
            att = await _attempt_row(conn, str(attempt_id))
            attempt_obj = await _attempt_full(conn, access, att, exam, questions, cfg, now)
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.attempt.start", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(exam["school_id"])),
                     entity_type="exam_attempts", entity_id=attempt_id,
                     after={"exam_id": str(exam_id), "student_id": str(student["id"])})
        return attempt_obj

    @strawberry.mutation
    async def save_exam_answer(
        self, info: strawberry.Info, attempt_id: strawberry.ID, question_id: strawberry.ID,
        option_id: strawberry.ID | None = None,
    ) -> ExamSaveAnswerResultGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                saved_gw = await CbtServiceGateway().save_exam_answer(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    question_id=str(question_id),
                    option_id=str(option_id) if option_id is not None else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_save_result(saved_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt, exam, _student = await _owned_attempt(conn, access, str(attempt_id))
            cfg = await _resolve_cfg(ctx, access, str(attempt["school_id"]))
            eq = await _exam_questions_rows(conn, str(exam["id"]))
            await _maybe_finalize_expired(conn, attempt, exam, eq, cfg, now)
            if attempt["status"] != "in_progress":
                await conn.commit()
                status = await _status_obj(conn, access, attempt, exam, eq, cfg, now)
                return _save_result(status, saved=False)
            exp = cbt_service.ensure_utc(attempt["expires_at"])
            assert exp is not None
            if now >= exp:
                await conn.commit()
                status = await _status_obj(conn, access, attempt, exam, eq, cfg, now)
                return _save_result(status, saved=False)
            q = next((x for x in eq if str(x["id"]) == str(question_id)), None)
            if q is None:
                raise _deny("Soal tidak termasuk ujian ini", "BAD_REQUEST")
            if option_id is not None:
                if not any(str(o["id"]) == str(option_id) for o in q["options"]):
                    raise _deny("Opsi jawaban tidak valid", "BAD_REQUEST")
            if str(question_id) not in [str(x) for x in (attempt.get("question_order") or [])]:
                # snapshot mungkin belum mengisi (attempt lama) — tetap izinkan bila soal milik exam
                pass
            await repo.upsert_exam_answer(
                conn, school_id=str(attempt["school_id"]), attempt_id=str(attempt_id),
                question_id=str(question_id),
                option_id=str(option_id) if option_id is not None else None, now=now,
            )
            await repo.touch_attempt(conn, str(attempt_id), now)
            await conn.commit()
            status = await _status_obj(conn, access, attempt, exam, eq, cfg, now)
            return _save_result(status, saved=True)

    @strawberry.mutation
    async def submit_exam_attempt(self, info: strawberry.Info, attempt_id: strawberry.ID) -> ExamAttemptStatusGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                status_gw = await CbtServiceGateway().submit_exam_attempt(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_attempt_status(status_gw)
        now = _now()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt, exam, _student = await _owned_attempt(conn, access, str(attempt_id))
            cfg = await _resolve_cfg(ctx, access, str(attempt["school_id"]))
            eq = await _exam_questions_rows(conn, str(exam["id"]))
            if attempt["status"] == "in_progress":
                exp = cbt_service.ensure_utc(attempt["expires_at"])
                assert exp is not None
                grace = max(0, int(cfg["exam.submit_grace_seconds"]))
                if now <= exp + timedelta(seconds=grace):
                    status_final, reason = "submitted", "manual"
                else:
                    status_final, reason = "auto_submitted", "time_expired"
                await _finalize_attempt(conn, attempt, exam, eq, status=status_final, reason=reason, now=now)
                await repo.touch_attempt_last_seen(conn, str(attempt_id), now)
                await conn.commit()
                final_status: str = status_final
                final_reason: str | None = reason
            else:
                final_status = str(attempt["status"])
                final_reason = cast("str | None", attempt.get("submit_reason"))
            status = await _status_obj(conn, access, attempt, exam, eq, cfg, now)
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="exam.attempt.submit", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(exam["school_id"])),
                     entity_type="exam_attempts", entity_id=uuid.UUID(str(attempt_id)),
                     after={"exam_id": str(exam["id"]), "status": final_status, "reason": final_reason})
        return status

    @strawberry.mutation
    async def record_exam_proctor_event(
        self, info: strawberry.Info, attempt_id: strawberry.ID, event_type: str,
        question_id: strawberry.ID | None = None, client_ts: str | None = None,
        detail: str | None = None,
    ) -> ExamProctorResultGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("cbt") and ctx._token():
            try:
                result_gw = await CbtServiceGateway().record_exam_proctor_event(
                    token=ctx._token() or "", attempt_id=str(attempt_id),
                    event_type=event_type,
                    question_id=str(question_id) if question_id else None,
                    client_ts=client_ts, detail=detail,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_proctor_result(result_gw)
        now = _now()
        ev = (event_type or "").strip().lower()
        if ev not in cbt_service.EVENT_TYPES:
            raise _deny("eventType proctoring tidak dikenal", "BAD_REQUEST")
        cts = cbt_service.parse_iso_datetime(client_ts)
        meta = {}
        if detail:
            meta["detail"] = str(detail).strip()[:120]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            attempt, exam, _student = await _owned_attempt(conn, access, str(attempt_id))
            cfg = await _resolve_cfg(ctx, access, str(attempt["school_id"]))
            eq = await _exam_questions_rows(conn, str(exam["id"]))
            finalized = await _maybe_finalize_expired(conn, attempt, exam, eq, cfg, now)
            max_v = _effective_max_violations(exam, cfg)
            auto_submitted = bool(finalized)
            counted = False
            message = "Aktivitas dicatat."
            if attempt["status"] == "in_progress" and not finalized:
                candidate_counted = cbt_service.event_is_counted(ev, exam=exam, counted_events=cfg["exam.counted_events"])
                if candidate_counted:
                    debounce = max(0, int(cfg["exam.event_debounce_seconds"]))
                    if debounce > 0:
                        last = await repo.fetch_last_counted_event_at(conn, str(attempt_id))
                        last_dt = cbt_service.ensure_utc(last) if last is not None else None
                        if last_dt is not None and now - last_dt < timedelta(seconds=debounce):
                            candidate_counted = False
                    counted = candidate_counted
                await repo.insert_proctor_event(
                    conn, event_id=str(uuid.uuid4()), school_id=str(attempt["school_id"]),
                    attempt_id=str(attempt_id), event_type=ev, counted=counted, client_ts=cts,
                    question_id=str(question_id) if question_id else None,
                    metadata_json=json.dumps(meta), occurred_at=now,
                )
                if counted:
                    new_count = int(attempt.get("violation_count") or 0) + 1
                    await repo.update_attempt_violation(conn, str(attempt_id), new_count, now)
                    attempt["violation_count"] = new_count
                    if max_v > 0 and new_count >= max_v:
                        await _finalize_attempt(conn, attempt, exam, eq, status="auto_submitted",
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
                    await repo.touch_attempt(conn, str(attempt_id), now)
                await conn.commit()
            else:
                # Attempt sudah selesai: catat event sebagai audit non-counted.
                await repo.insert_proctor_event_uncounted(
                    conn, event_id=str(uuid.uuid4()), school_id=str(attempt["school_id"]),
                    attempt_id=str(attempt_id), event_type=ev, client_ts=cts,
                    question_id=str(question_id) if question_id else None,
                    metadata_json=json.dumps(meta), occurred_at=now,
                )
                await conn.commit()
                if finalized:
                    message = "Waktu ujian habis — jawaban dikumpulkan otomatis."
                else:
                    message = "Ujian sudah dikirim."
            status = await _status_obj(conn, access, attempt, exam, eq, cfg, now)
        return ExamProctorResultGql(
            attempt_id=strawberry.ID(str(attempt_id)), event_type=ev, counted=counted,
            violation_count=status.violation_count, max_violations=max_v,
            remaining_warnings=max(0, max_v - status.violation_count) if max_v > 0 else 0,
            auto_submitted=auto_submitted or status.status == "auto_submitted",
            status=status.status, remaining_seconds=status.remaining_seconds,
            server_time=now.isoformat(), message=message,
        )
