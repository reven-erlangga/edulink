"""Attendance domain rules (pure) — testable without a DB.

Business flow:
1. Teacher opens a session from the timetable (slot → lesson period in UTC).
2. During the lesson (`now <= period_end_at`) attendance can be edited freely.
3. After the lesson, edits remain allowed but MUST include `reason`; every
   edit writes one `model_histories` row with `meta.reason`.
4. Every record change (created/updated/deleted) is also recorded in history.
"""
from __future__ import annotations

from datetime import date, datetime, time, timezone
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from app.shared.academic_context import parse_hhmm


class AttendanceRuleError(Exception):
    def __init__(self, message: str, code: str = "BAD_REQUEST") -> None:
        super().__init__(message)
        self.code = code


PHASE_BEFORE = "before"
PHASE_DURING = "during"
PHASE_AFTER = "after"
PHASE_UNSCHEDULED = "unscheduled"


def _aware(value: datetime | None) -> datetime | None:
    if value is None:
        return None
    if value.tzinfo is None:
        return value.replace(tzinfo=timezone.utc)
    return value.astimezone(timezone.utc)


def lesson_period_bounds(
    session_date: str | date,
    start_hhmm: str | None,
    end_hhmm: str | None,
    tz_name: str | None,
) -> tuple[datetime, datetime]:
    """Lesson period (UTC) derived from date + timetable times + school timezone.

    Raises AttendanceRuleError when the timetable times are invalid.
    """
    d = date.fromisoformat(str(session_date)[:10]) if not isinstance(session_date, date) else session_date
    start_min = parse_hhmm(start_hhmm)
    end_min = parse_hhmm(end_hhmm)
    if start_min is None or end_min is None or end_min <= start_min:
        raise AttendanceRuleError("jam jadwal pelajaran tidak valid", "PRECONDITION_FAILED")
    try:
        tz = ZoneInfo(tz_name or "UTC")
    except (ZoneInfoNotFoundError, ValueError):
        tz = ZoneInfo("UTC")
    start_local = datetime.combine(d, time(hour=start_min // 60, minute=start_min % 60), tzinfo=tz)
    end_local = datetime.combine(d, time(hour=end_min // 60, minute=end_min % 60), tzinfo=tz)
    return start_local.astimezone(timezone.utc), end_local.astimezone(timezone.utc)


def session_phase(
    now: datetime,
    period_start_at: datetime | None,
    period_end_at: datetime | None,
) -> str:
    """Session phase relative to now: before/during/after, or unscheduled."""
    n = _aware(now)
    assert n is not None
    start = _aware(period_start_at)
    end = _aware(period_end_at)
    if end is None:
        return PHASE_UNSCHEDULED
    if start is not None and n < start:
        return PHASE_BEFORE
    if n <= end:
        return PHASE_DURING
    return PHASE_AFTER


def edit_requires_reason(
    now: datetime,
    period_end_at: datetime | None,
    submitted_at: datetime | None = None,
) -> bool:
    """Whether the current edit requires a reason.

    - Scheduled sessions: required once `period_end_at` has passed.
    - Legacy sessions without a schedule: required after first submit (`submitted_at`).
    """
    end = _aware(period_end_at)
    if end is not None:
        n = _aware(now)
        assert n is not None
        return n > end
    return submitted_at is not None


def normalize_reason_value(value: str | None) -> str | None:
    cleaned = (value or "").strip()
    return cleaned or None


def resolve_edit_reason(
    *,
    requires_reason: bool,
    reason: str | None,
) -> str | None:
    """Validate the edit reason. Raises REASON_REQUIRED when required but empty."""
    cleaned = normalize_reason_value(reason)
    if requires_reason and cleaned is None:
        raise AttendanceRuleError(
            "Alasan wajib diisi untuk mengubah presensi di luar jam pelajaran",
            "REASON_REQUIRED",
        )
    return cleaned


def parse_arrived_at(value: str | None) -> datetime | None:
    if not value:
        return None
    try:
        parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError as exc:
        raise AttendanceRuleError("arrivedAt harus ISO-8601", "BAD_REQUEST") from exc
    return _aware(parsed)


def resolve_arrived_at(
    status: str,
    provided: datetime | None,
    now: datetime,
) -> datetime | None:
    """Arrival time: present/late uses the given time or now; other statuses None."""
    if status not in ("hadir", "terlambat"):
        return None
    return _aware(provided) or _aware(now)
