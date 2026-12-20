"""Academic business-rule services: report card computation & offline attendance sync.

All thresholds (KKM, weights, edit window) are passed in from the config engine —
zero hardcoded business constants in this module (see plans/07 & plans/17).
"""
from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
from decimal import Decimal, ROUND_HALF_UP
from typing import Any


@dataclass(frozen=True)
class GradeEntry:
    subject_id: str
    subject_name: str
    category: str  # e.g. "daily", "midterm", "final"
    score: Decimal


@dataclass(frozen=True)
class SubjectReport:
    subject_id: str
    subject_name: str
    final_score: Decimal
    passing_grade: Decimal
    passed: bool
    predicate: str


def compute_predicate(score: Decimal, passing_grade: Decimal) -> str:
    """Compute Indonesian report card predicate (A/B/C/D) relative to KKM."""
    if score < passing_grade:
        return "D"
    span = (Decimal("100") - passing_grade) / Decimal("3")
    if score >= passing_grade + span * Decimal("2"):
        return "A"
    if score >= passing_grade + span:
        return "B"
    return "C"


def build_report_card_payload(
    *,
    student_id: str,
    student_name: str,
    academic_year_label: str,
    grades: list[GradeEntry],
    weights: dict[str, Decimal],
    default_passing_grade: Decimal,
    subject_passing_grades: dict[str, Decimal] | None = None,
) -> tuple[Decimal, dict[str, Any]]:
    """Build an immutable report-card snapshot payload and overall average.

    `weights` maps assessment category (e.g. {"daily": 0.4, "midterm": 0.3, "final": 0.3}).
    """
    subject_passing_grades = subject_passing_grades or {}
    grouped: dict[str, dict[str, Any]] = {}
    for g in grades:
        bucket = grouped.setdefault(
            g.subject_id,
            {"name": g.subject_name, "by_cat": {}},
        )
        bucket["by_cat"].setdefault(g.category, []).append(g.score)

    subjects_out: list[dict[str, Any]] = []
    totals: list[Decimal] = []

    for sid, data in grouped.items():
        weighted_sum = Decimal("0")
        weight_used = Decimal("0")
        for cat, scores in data["by_cat"].items():
            avg_cat = sum(scores, Decimal("0")) / Decimal(len(scores))
            w = Decimal(str(weights.get(cat, Decimal("1"))))
            weighted_sum += avg_cat * w
            weight_used += w

        final_score = (
            (weighted_sum / weight_used).quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)
            if weight_used > 0
            else Decimal("0.00")
        )
        kkm = subject_passing_grades.get(sid, default_passing_grade)
        passed = final_score >= kkm
        predicate = compute_predicate(final_score, kkm)

        totals.append(final_score)
        subjects_out.append(
            {
                "subject_id": sid,
                "subject_name": data["name"],
                "final_score": float(final_score),
                "passing_grade": float(kkm),
                "passed": passed,
                "predicate": predicate,
            }
        )

    overall = (
        (sum(totals, Decimal("0")) / Decimal(len(totals))).quantize(
            Decimal("0.01"), rounding=ROUND_HALF_UP
        )
        if totals
        else Decimal("0.00")
    )

    payload = {
        "schema_version": 1,
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "student_id": student_id,
        "student_name": student_name,
        "academic_year": academic_year_label,
        "overall_average": float(overall),
        "subjects": subjects_out,
    }
    return overall, payload


@dataclass(frozen=True)
class OfflineAttendanceItem:
    student_id: str
    status: str  # present | sick | permit | absent | late
    recorded_at: datetime
    notes: str | None = None


@dataclass(frozen=True)
class SyncReconciliation:
    applied: list[OfflineAttendanceItem]
    conflicts: list[dict[str, Any]]


def reconcile_offline_attendance(
    *,
    incoming: list[OfflineAttendanceItem],
    existing_by_student: dict[str, tuple[str, datetime]],
) -> SyncReconciliation:
    """Last-write-wins reconciliation with explicit conflict reporting (plans/12).

    `existing_by_student` maps student_id -> (current_status, updated_at).
    """
    applied: list[OfflineAttendanceItem] = []
    conflicts: list[dict[str, Any]] = []

    for item in incoming:
        existing = existing_by_student.get(item.student_id)
        if existing is None:
            applied.append(item)
            continue
        cur_status, cur_ts = existing
        if cur_status == item.status:
            continue
        if item.recorded_at >= cur_ts:
            applied.append(item)
        else:
            conflicts.append(
                {
                    "student_id": item.student_id,
                    "incoming_status": item.status,
                    "server_status": cur_status,
                    "reason": "server_newer",
                }
            )

    return SyncReconciliation(applied=applied, conflicts=conflicts)
