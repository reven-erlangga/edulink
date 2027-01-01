"""Pure CBT rules adapted from backend/app/features/cbt/domain/rules.py."""
from __future__ import annotations

import json
import random
from datetime import datetime, timedelta, timezone
from typing import Any, Iterable

EVENT_TYPES: tuple[str, ...] = (
    "tab_hidden", "tab_visible", "window_blur", "focus_return",
    "fullscreen_enter", "fullscreen_exit", "copy", "cut", "paste",
    "context_menu", "pagehide", "print_attempt", "heartbeat",
)

COUNTED_EVENT_TYPES: tuple[str, ...] = (
    "tab_hidden", "window_blur", "fullscreen_exit", "copy", "cut", "paste",
)

_TAB_EVENTS = {"tab_hidden", "window_blur"}
_COPY_EVENTS = {"copy", "cut", "paste"}


def parse_iso_datetime(value: str | None) -> datetime | None:
    raw = str(value or "").strip()
    if not raw:
        return None
    try:
        if raw.endswith("Z"):
            raw = raw[:-1] + "+00:00"
        dt = datetime.fromisoformat(raw)
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=timezone.utc)
        return dt.astimezone(timezone.utc)
    except ValueError:
        return None


def ensure_utc(dt: datetime | None) -> datetime | None:
    if dt is None:
        return None
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def iso(dt: datetime | None) -> str | None:
    value = ensure_utc(dt)
    return value.isoformat() if value is not None else None


def remaining_seconds(expires_at: datetime | None, now: datetime | None = None) -> int:
    exp = ensure_utc(expires_at)
    if exp is None:
        return 0
    cur = ensure_utc(now) or datetime.now(timezone.utc)
    return max(0, int((exp - cur).total_seconds()))


def build_attempt_order(
    question_ids: Iterable[Any],
    options_by_question: dict[Any, Iterable[Any]],
    *,
    shuffle_questions: bool,
    shuffle_options: bool,
    seed: Any = None,
) -> tuple[list[str], dict[str, list[str]]]:
    rng = random.Random(seed)
    q_order = [str(q) for q in question_ids]
    if shuffle_questions:
        rng.shuffle(q_order)
    opt_orders: dict[str, list[str]] = {}
    for qid in q_order:
        oids = [str(o) for o in options_by_question.get(qid, [])]
        if shuffle_options:
            rng.shuffle(oids)
        opt_orders[qid] = oids
    return q_order, opt_orders


def grade_answers(
    questions: list[dict[str, Any]],
    selected_by_question: dict[str, str | None],
) -> dict[str, Any]:
    total = 0.0
    max_score = 0.0
    per: dict[str, dict[str, Any]] = {}
    for q in questions:
        qid = str(q["id"])
        points = float(q.get("points") or 0)
        max_score += points
        selected = selected_by_question.get(qid)
        correct = q.get("correct_option_id")
        is_correct = bool(selected is not None and correct is not None and str(selected) == str(correct))
        score = points if is_correct else 0.0
        total += score
        per[qid] = {
            "selected_option_id": str(selected) if selected is not None else None,
            "is_correct": is_correct,
            "score": round(score, 2),
        }
    return {"score": round(total, 2), "max_score": round(max_score, 2), "answers": per}


def normalize_counted_events(raw: Any) -> set[str]:
    if isinstance(raw, (list, tuple, set)):
        return {str(x).strip().lower() for x in raw if str(x).strip()}
    if isinstance(raw, str):
        try:
            data = json.loads(raw)
        except Exception:
            return set(COUNTED_EVENT_TYPES)
        if isinstance(data, list):
            return {str(x).strip().lower() for x in data if str(x).strip()}
    return set(COUNTED_EVENT_TYPES)


def event_is_counted(event_type: str, *, exam: dict[str, Any], counted_events: Any) -> bool:
    ev = str(event_type or "").strip().lower()
    if ev not in normalize_counted_events(counted_events):
        return False
    if not bool(exam.get("proctoring_enabled", True)):
        return False
    if ev in _TAB_EVENTS and not bool(exam.get("tab_switch_detection", True)):
        return False
    if ev == "fullscreen_exit" and not bool(exam.get("fullscreen_required", False)):
        return False
    if ev in _COPY_EVENTS and not bool(exam.get("block_copy_paste", True)):
        return False
    return True


def deadline_expired(expires_at: datetime | None, now: datetime, grace_seconds: int) -> bool:
    exp = ensure_utc(expires_at)
    if exp is None:
        return False
    return ensure_utc(now) > exp + timedelta(seconds=max(0, grace_seconds))
