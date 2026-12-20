"""Unit tests for Phase 2/3/5/6 services, PII masking, and extended GraphQL schema."""
from __future__ import annotations

from datetime import date, datetime, timedelta, timezone
from decimal import Decimal

import pytest

from app.api.graphql.tenant import _schema
from app.core.pii import mask_payload, mask_text
from app.domains.tenant.services.academics import (
    GradeEntry,
    OfflineAttendanceItem,
    build_report_card_payload,
    compute_predicate,
    reconcile_offline_attendance,
)
from app.domains.tenant.services.finance import (
    allocate_payment,
    compute_bill_status,
    compute_prorated_amount,
)


def test_extended_graphql_schema_builds_with_all_fields() -> None:
    sdl = _schema.as_str()
    for field in [
        "configSettings",
        "reportCards",
        "notifications",
        "dashboardSummary",
        "globalSearch",
        "billTypes",
        "studentBills",
        "financeSummary",
        "exportSchoolData",
        "assignments",
        "announcements",
        "ppdbApplications",
        "staffAttendances",
        "syncAttendance",
        "generateReportCard",
        "publishReportCard",
        "recordPayment",
        "voidBill",
        "submitPpdbApplication",
        "recordStaffAttendance",
    ]:
        assert field in sdl, f"Missing GraphQL field: {field}"


def test_report_card_weighted_average_and_predicate() -> None:
    entries = [
        GradeEntry("s1", "Matematika", "daily", Decimal("80")),
        GradeEntry("s1", "Matematika", "midterm", Decimal("90")),
        GradeEntry("s1", "Matematika", "final", Decimal("100")),
        GradeEntry("s2", "Fisika", "daily", Decimal("60")),
    ]
    overall, payload = build_report_card_payload(
        student_id="stu-1",
        student_name="Budi Santoso",
        academic_year_label="2026/2027",
        grades=entries,
        weights={"daily": Decimal("0.4"), "midterm": Decimal("0.3"), "final": Decimal("0.3")},
        default_passing_grade=Decimal("75"),
    )
    # Math: 80*0.4 + 90*0.3 + 100*0.3 = 32 + 27 + 30 = 89.00
    # Physics: 60.00
    # Overall: (89 + 60) / 2 = 74.50
    assert overall == Decimal("74.50")
    by_id = {s["subject_id"]: s for s in payload["subjects"]}
    assert by_id["s1"]["final_score"] == 89.0
    assert by_id["s1"]["passed"] is True
    assert by_id["s1"]["predicate"] == "B"
    assert by_id["s2"]["passed"] is False
    assert by_id["s2"]["predicate"] == "D"
    assert compute_predicate(Decimal("95"), Decimal("75")) == "A"


def test_offline_attendance_reconciliation() -> None:
    t0 = datetime(2026, 12, 1, 7, 30, tzinfo=timezone.utc)
    t_old = t0 - timedelta(minutes=10)
    t_new = t0 + timedelta(minutes=10)
    rec = reconcile_offline_attendance(
        incoming=[
            OfflineAttendanceItem("stu-new", "present", t0),
            OfflineAttendanceItem("stu-win", "sick", t_new),
            OfflineAttendanceItem("stu-conflict", "absent", t_old),
        ],
        existing_by_student={
            "stu-win": ("present", t0),
            "stu-conflict": ("present", t0),
        },
    )
    assert [i.student_id for i in rec.applied] == ["stu-new", "stu-win"]
    assert len(rec.conflicts) == 1
    assert rec.conflicts[0]["student_id"] == "stu-conflict"
    assert rec.conflicts[0]["reason"] == "server_newer"


def test_finance_prorate_and_payment_allocation() -> None:
    # 30-day month (November), enrolled on day 16 -> 15/30 = 50%
    assert compute_prorated_amount(monthly_amount=300_000, enrollment_date=date(2026, 11, 16)) == 150_000

    partial = allocate_payment(
        amount=500_000, discount_amount=50_000, credit_applied=0, current_paid=0, payment_amount=200_000
    )
    assert partial.applied_to_bill == 200_000
    assert partial.excess_credit == 0
    assert partial.new_status == "partial"

    over = allocate_payment(
        amount=500_000, discount_amount=50_000, credit_applied=0, current_paid=200_000, payment_amount=300_000
    )
    assert over.applied_to_bill == 250_000
    assert over.excess_credit == 50_000
    assert over.new_status == "paid"

    assert compute_bill_status(amount=500_000, discount_amount=0, credit_applied=0, paid_amount=0, is_void=True) == "void"


def test_pii_masking() -> None:
    text = "Email budi@sekolah.sch.id NIK 3201012345678901 HP 081234567890"
    masked = mask_text(text)
    assert "budi@sekolah.sch.id" not in masked
    assert "3201012345678901" not in masked
    assert "081234567890" not in masked
    assert "bu***@sekolah.sch.id" in masked
    assert "3201********8901" in masked

    payload = mask_payload({"student": {"name": "Budi", "nik": "3201012345678901", "email": "b@s.id"}})
    assert payload["student"]["name"] == "Budi"
    assert payload["student"]["nik"] == "[REDACTED]"
    assert payload["student"]["email"] == "[REDACTED]"
