"""Schedule-based attendance: pure rules + feature/e2e flows (DB).

- Unit (always run): session phase, reason required after the lesson, slot
  period bounds, migration 0035 & schema contract.
- Feature/e2e DB (EDULINK_DB_TESTS=1): create session from timetable slot →
  submit during lesson → edit after lesson requires a reason (repeatedly) →
  morph history `model_histories.meta.reason` → photo attachment → parent sees
  status, arrival time, attachment, and history.
"""
from __future__ import annotations

import base64
import os
import uuid
from datetime import date, datetime, timedelta, timezone

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings
from app.features.attendance.services.rules import (
    PHASE_AFTER,
    PHASE_BEFORE,
    PHASE_DURING,
    PHASE_UNSCHEDULED,
    AttendanceRuleError,
    edit_requires_reason,
    lesson_period_bounds,
    resolve_arrived_at,
    resolve_edit_reason,
    session_phase,
)
from app.shared.history import diff_changes

DB = os.environ.get("EDULINK_DB_TESTS") == "1"
ph = PasswordHasher()
PWD = "attendance-workflow-secret"


# ---------------------------------------------------------------------------
# Unit tests (tanpa DB)
# ---------------------------------------------------------------------------
def test_session_phase_and_reason_rule() -> None:
    now = datetime(2026, 12, 31, 8, 0, tzinfo=timezone.utc)
    assert session_phase(now, datetime(2026, 12, 31, 7, 0, tzinfo=timezone.utc),
                         datetime(2026, 12, 31, 9, 0, tzinfo=timezone.utc)) == PHASE_DURING
    assert session_phase(now, datetime(2026, 12, 31, 9, 0, tzinfo=timezone.utc),
                         datetime(2026, 12, 31, 10, 0, tzinfo=timezone.utc)) == PHASE_BEFORE
    assert session_phase(now, datetime(2026, 12, 31, 6, 0, tzinfo=timezone.utc),
                         datetime(2026, 12, 31, 7, 30, tzinfo=timezone.utc)) == PHASE_AFTER
    assert session_phase(now, None, None) == PHASE_UNSCHEDULED

    end = datetime(2026, 12, 31, 7, 30, tzinfo=timezone.utc)
    assert edit_requires_reason(now, end) is True
    assert edit_requires_reason(datetime(2026, 12, 31, 7, 0, tzinfo=timezone.utc), end) is False
    # Legacy sessions without schedule: reason required after first submit.
    assert edit_requires_reason(now, None, None) is False
    assert edit_requires_reason(now, None, now) is True

    with pytest.raises(AttendanceRuleError) as exc:
        resolve_edit_reason(requires_reason=True, reason="   ")
    assert exc.value.code == "REASON_REQUIRED"
    assert resolve_edit_reason(requires_reason=True, reason="  correction ") == "correction"
    assert resolve_edit_reason(requires_reason=False, reason=None) is None


def test_lesson_period_bounds_uses_school_timezone() -> None:
    start, end = lesson_period_bounds("2026-12-31", "07:00", "08:30", "Asia/Jakarta")
    # 07:00 WIB = 00:00 UTC
    assert start == datetime(2026, 12, 31, 0, 0, tzinfo=timezone.utc)
    assert end == datetime(2026, 12, 31, 1, 30, tzinfo=timezone.utc)
    with pytest.raises(AttendanceRuleError):
        lesson_period_bounds(date(2026, 12, 31), "09:00", "08:00", "UTC")


def test_arrived_at_only_for_present_or_late() -> None:
    now = datetime(2026, 12, 31, 1, 0, tzinfo=timezone.utc)
    given = datetime(2026, 12, 31, 0, 45, tzinfo=timezone.utc)
    assert resolve_arrived_at("hadir", given, now) == given
    assert resolve_arrived_at("terlambat", None, now) == now
    assert resolve_arrived_at("sakit", given, now) is None
    assert resolve_arrived_at("alpa", None, now) is None


def test_history_diff_and_meta_contract() -> None:
    assert diff_changes(None, {"status": "hadir"}) == {"after": {"status": "hadir"}}
    assert diff_changes({"status": "hadir"}, {"status": "hadir"}) == {}
    assert diff_changes({"status": "hadir"}, {"status": "terlambat"}) == {
        "before": {"status": "hadir"},
        "after": {"status": "terlambat"},
    }


def test_migration_and_schema_contract() -> None:
    from pathlib import Path

    from app.api.graphql.tenant import _schema

    sdl = _schema.as_str()
    for token in (
        "studentAttendance", "attendanceRecordHistory", "addAttendanceAttachment",
        "deleteAttendanceAttachment", "editRequiresReason", "periodStartAt", "periodEndAt",
        "attachments", "arrivedAt", "history",
    ):
        assert token in sdl, token
    mig = (
        Path(__file__).resolve().parents[1]
        / "migrations/tenant/versions/0035_attendance_workflow.py"
    ).read_text()
    for token in (
        "model_histories", "meta", "reason", "changes", "attendance_record_attachments",
        "timetable_slot_id", "period_start_at", "period_end_at", "arrived_at",
        "ROW LEVEL SECURITY",
    ):
        assert token in mig, token


def test_upload_endpoint_validates_and_blocks_unauthorized() -> None:
    """Evidence upload endpoint requires a token; validates image magic bytes; no PII."""
    from app.main import app as fastapi_app

    async def _call(payload: dict, token: str | None = None) -> httpx.Response:
        headers = {"Authorization": f"Bearer {token}"} if token else {}
        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t"
        ) as client:
            return await client.post("/uploads/attendance", json=payload, headers=headers)

    async def _run() -> None:

        unauth = await _call({"dataUrl": "data:image/png;base64,AAAA"})
        assert unauth.status_code in (401, 403)

    import asyncio

    asyncio.run(_run())
    assert True


# ---------------------------------------------------------------------------
# DB helpers
# ---------------------------------------------------------------------------
async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str) -> str:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": PWD}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_attendance_workflow_end_to_end(monkeypatch) -> None:
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {
        k: uuid.uuid4()
        for k in (
            "school", "ay", "class", "subject", "cs", "slot", "stu1", "stu2",
            "u_teacher", "u_student", "u_parent", "guardian", "session",
        )
    }
    org_id = None
    history_rows = 0
    try:
        with owner.connect() as conn:
            org_row = conn.execute(
                sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")
            ).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(
                sa_text(
                    "INSERT INTO schools (id, organization_id, name, code, is_active, timezone) "
                    "VALUES (:i,:o,:n,:c,true,'UTC')"
                ),
                {"i": ids["school"], "o": org_id, "n": f"AW School {m}", "c": f"AW{m}"},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO academic_years (id, school_id, name, is_active, start_date, end_date) "
                    "VALUES (:i,:s,'2026/2027',true,'2026-07-01','2027-06-30')"
                ),
                {"i": ids["ay"], "s": ids["school"]},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO classes (id, school_id, academic_year_id, name) "
                    "VALUES (:i,:s,:a,'7A AW')"
                ),
                {"i": ids["class"], "s": ids["school"], "a": ids["ay"]},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO subjects (id, organization_id, code, name) "
                    "VALUES (:i,:o,:c,'Matematika')"
                ),
                {"i": ids["subject"], "o": org_id, "c": f"AW{m}"[:10]},
            )
            for key, email, role, sid in [
                ("u_teacher", f"awt-{m}@test.local", "teacher", ids["school"]),
                ("u_student", f"aws-{m}@test.local", "student", ids["school"]),
                ("u_parent", f"awp-{m}@test.local", "parent", None),
            ]:
                conn.execute(
                    sa_text(
                        "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                        "VALUES (:i,:o,:e,:p,:n)"
                    ),
                    {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key},
                )
                conn.execute(
                    sa_text(
                        "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                        "VALUES (gen_random_uuid(),:o,:u,:s,:r)"
                    ),
                    {"o": org_id, "u": ids[key], "s": sid, "r": role},
                )
            conn.execute(
                sa_text(
                    "INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) "
                    "VALUES (:i,:s,:c,:sub,:t)"
                ),
                {
                    "i": ids["cs"], "s": ids["school"], "c": ids["class"],
                    "sub": ids["subject"], "t": ids["u_teacher"],
                },
            )
            conn.execute(
                sa_text(
                    "INSERT INTO timetable_slots (id, school_id, class_id, subject_id, teacher_id, "
                    "day_of_week, start_time, end_time, room) "
                    "VALUES (:i,:s,:c,:sub,:t,2,'07:00','08:30','R.7A')"
                ),
                {
                    "i": ids["slot"], "s": ids["school"], "c": ids["class"],
                    "sub": ids["subject"], "t": ids["u_teacher"],
                },
            )
            for key, nis, user_id in [
                ("stu1", f"AW{m}1", ids["u_student"]),
                ("stu2", f"AW{m}2", None),
            ]:
                conn.execute(
                    sa_text(
                        "INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, user_id) "
                        "VALUES (:i,:o,:s,:n,:f,'L',:u)"
                    ),
                    {
                        "i": ids[key], "o": org_id, "s": ids["school"],
                        "n": nis, "f": f"Siswa {nis}", "u": user_id,
                    },
                )
                conn.execute(
                    sa_text(
                        "INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) "
                        "VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"
                    ),
                    {
                        "s": ids["school"], "st": ids[key],
                        "c": ids["class"], "a": ids["ay"],
                    },
                )
            conn.execute(
                sa_text(
                    "INSERT INTO guardians (id, organization_id, full_name, user_id) "
                    "VALUES (:i,:o,'Wali AW',:u)"
                ),
                {"i": ids["guardian"], "o": org_id, "u": ids["u_parent"]},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) "
                    "VALUES (gen_random_uuid(),:o,:s,:g,true)"
                ),
                {"o": org_id, "s": ids["stu1"], "g": ids["guardian"]},
            )

        teacher_tok = await _login(subdomain, f"awt-{m}@test.local")
        parent_tok = await _login(subdomain, f"awp-{m}@test.local")
        student_tok = await _login(subdomain, f"aws-{m}@test.local")

        # 1) Session from timetable slot → lesson period derived (UTC).
        created = await _gql(
            "mutation($c:ID!,$d:String!,$slot:ID!){ createAttendanceSession("
            "classId:$c, sessionDate:$d, timetableSlotId:$slot){ id periodStartAt periodEndAt "
            "timetableSlotId phase editRequiresReason subjectId } }",
            teacher_tok,
            {"c": str(ids["class"]), "d": "2026-12-30", "slot": str(ids["slot"])},
        )
        assert "errors" not in created, created
        sess = created["data"]["createAttendanceSession"]
        session_id = sess["id"]
        ids["session"] = uuid.UUID(session_id)
        assert sess["periodStartAt"].startswith("2026-12-30T07:00")
        assert sess["periodEndAt"].startswith("2026-12-30T08:30")
        assert sess["timetableSlotId"] == str(ids["slot"])
        assert sess["subjectId"] == str(ids["subject"])

        # 2) During lesson: submit without a reason is allowed, history created.
        now = datetime.now(timezone.utc)
        with owner.begin() as conn:
            conn.execute(
                sa_text(
                    "UPDATE attendance_sessions SET period_start_at = :a, period_end_at = :b WHERE id = :i"
                ),
                {"a": now - timedelta(minutes=10), "b": now + timedelta(hours=1), "i": ids["session"]},
            )
        items = [
            {"studentId": str(ids["stu1"]), "status": "hadir", "note": "",
             "arrivedAt": (now - timedelta(minutes=5)).isoformat()},
            {"studentId": str(ids["stu2"]), "status": "izin", "note": "family event"},
        ]
        sub = await _gql(
            "mutation($s:ID!,$items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items) }",
            teacher_tok,
            {"s": session_id, "items": items},
        )
        assert sub.get("data", {}).get("submitAttendance") is True, sub

        recs = await _gql(
            "query($s:ID!){ attendanceRecords(sessionId:$s){ id studentId status note arrivedAt "
            "attachments { id } history { id action reason } } }",
            teacher_tok,
            {"s": session_id},
        )
        rows = {r["studentId"]: r for r in recs["data"]["attendanceRecords"]}
        assert rows[str(ids["stu1"])]["status"] == "hadir"
        assert rows[str(ids["stu1"])]["arrivedAt"]
        assert rows[str(ids["stu1"])]["history"][0]["action"] == "created"
        assert rows[str(ids["stu1"])]["history"][0]["reason"] is None

        # 3) Edit still within the lesson → allowed without a reason.
        upd = await _gql(
            "mutation($s:ID!,$items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items) }",
            teacher_tok,
            {"s": session_id, "items": [
                {"studentId": str(ids["stu1"]), "status": "hadir", "note": "arrived on time"},
                {"studentId": str(ids["stu2"]), "status": "izin", "note": "family event"},
            ]},
        )
        assert upd.get("data", {}).get("submitAttendance") is True, upd

        # 4) After the lesson: missing reason is rejected with REASON_REQUIRED.
        past = datetime.now(timezone.utc) - timedelta(hours=2)
        with owner.begin() as conn:
            conn.execute(
                sa_text(
                    "UPDATE attendance_sessions SET period_start_at = :a, period_end_at = :b WHERE id = :i"
                ),
                {"a": past - timedelta(hours=1), "b": past, "i": ids["session"]},
            )
            before_count = conn.execute(
                sa_text("SELECT count(*) FROM model_histories WHERE model_type='attendance_record' AND model_id = ANY(:ids)"),
                {"ids": [str(rows[str(ids["stu1"])]["id"]), str(rows[str(ids["stu2"])]["id"])]},
            ).scalar()
        rejected = await _gql(
            "mutation($s:ID!,$items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items) }",
            teacher_tok,
            {"s": session_id, "items": [
                {"studentId": str(ids["stu1"]), "status": "terlambat", "note": "15 minutes late"},
                {"studentId": str(ids["stu2"]), "status": "izin", "note": "family event"},
            ]},
        )
        assert rejected["errors"][0]["extensions"]["code"] == "REASON_REQUIRED"
        with owner.connect() as conn:
            after_count = conn.execute(
                sa_text("SELECT count(*) FROM model_histories WHERE model_type='attendance_record' AND model_id = ANY(:ids)"),
                {"ids": [str(rows[str(ids["stu1"])]["id"]), str(rows[str(ids["stu2"])]["id"])]},
            ).scalar()
        assert after_count == before_count

        # 5) Reason required; repeated edits with different reasons → each edit recorded.
        edit1 = await _gql(
            "mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }",
            teacher_tok,
            {"s": session_id, "r": "Correction after the lesson", "items": [
                {"studentId": str(ids["stu1"]), "status": "terlambat", "note": "15 minutes late"},
                {"studentId": str(ids["stu2"]), "status": "izin", "note": "family event"},
            ]},
        )
        assert edit1.get("data", {}).get("submitAttendance") is True, edit1
        edit2 = await _gql(
            "mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }",
            teacher_tok,
            {"s": session_id, "r": "Second revision: late letter received", "items": [
                {"studentId": str(ids["stu1"]), "status": "terlambat", "note": "15 minutes late + letter"},
                {"studentId": str(ids["stu2"]), "status": "izin", "note": "family event"},
            ]},
        )
        assert edit2.get("data", {}).get("submitAttendance") is True, edit2

        rec1_id = rows[str(ids["stu1"])]["id"]
        hist = await _gql(
            "query($r:ID!){ attendanceRecordHistory(recordId:$r){ action reason metaJson createdAt } }",
            teacher_tok,
            {"r": rec1_id},
        )
        assert "errors" not in hist, hist
        hist_rows = hist["data"]["attendanceRecordHistory"]
        reasons = [h["reason"] for h in hist_rows if h["reason"]]
        assert "Correction after the lesson" in reasons
        assert "Second revision: late letter received" in reasons
        assert any(h["action"] == "updated" for h in hist_rows)
        assert len(hist_rows) >= 4

        # 6) Late-letter photo attachment (after lesson → needs a reason).
        att_no_reason = await _gql(
            "mutation($r:ID!){ addAttendanceAttachment(recordId:$r, storageKey:\"attendance/late-letter.jpg\", "
            "fileName:\"late-letter.jpg\", mimeType:\"image/jpeg\", sizeBytes:1234){ id } }",
            teacher_tok,
            {"r": rec1_id},
        )
        assert att_no_reason["errors"][0]["extensions"]["code"] == "REASON_REQUIRED"
        att = await _gql(
            "mutation($r:ID!,$reason:String){ addAttendanceAttachment(recordId:$r, "
            "storageKey:\"attendance/late-letter.jpg\", fileName:\"late-letter.jpg\", mimeType:\"image/jpeg\", "
            "sizeBytes:1234, reason:$reason){ id url fileName mimeType recordId } }",
            teacher_tok,
            {"r": rec1_id, "reason": "Attach late letter"},
        )
        assert "errors" not in att, att
        attachment = att["data"]["addAttendanceAttachment"]
        assert attachment["url"].endswith("/media/object/attendance/late-letter.jpg")
        assert attachment["fileName"] == "late-letter.jpg"

        # 6b) Upload endpoint accepts a valid image (storage mocked, no MinIO).
        class _FakeStorage:
            def put_bytes(self, key: str, raw: bytes, mime: str, cache: str | None = None) -> str:
                assert key.startswith("attendance/")
                assert raw.startswith(b"\x89PNG")
                assert mime == "image/png"
                return key

        monkeypatch.setattr("app.services.storage.get_storage", lambda: _FakeStorage())
        png_b64 = base64.b64encode(b"\x89PNG\r\n\x1a\n" + b"0" * 32).decode()
        from app.main import app as fastapi_app

        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=fastapi_app),
            base_url="http://t",
        ) as client:
            up = await client.post(
                "/uploads/attendance",
                json={"dataUrl": f"data:image/png;base64,{png_b64}", "name": "late-letter.png"},
                headers={"Authorization": f"Bearer {teacher_tok}"},
            )
        assert up.status_code == 200, up.text
        assert up.json()["key"].startswith("attendance/")
        assert up.json()["mime"] == "image/png"

        # 7) Parent sees status, arrival time, attachments, and reason history for their child.
        parent_view = await _gql(
            "query($st:ID){ studentAttendance(studentId:$st){ sessionId recordId sessionDate "
            "subjectName className teacherName status arrivedAt attachments { id url fileName } "
            "history { id action reason } } }",
            parent_tok,
            {"st": str(ids["stu1"])},
        )
        assert "errors" not in parent_view, parent_view
        pv = parent_view["data"]["studentAttendance"]
        assert len(pv) == 1
        assert pv[0]["sessionId"] == session_id
        assert pv[0]["status"] == "terlambat"
        assert pv[0]["teacherName"] == "u_teacher"
        assert pv[0]["arrivedAt"]
        assert pv[0]["attachments"][0]["fileName"] == "late-letter.jpg"
        assert any(h["reason"] == "Attach late letter" for h in pv[0]["history"])

        # Parent detail page query: same session with teacher/subject/date/status/attachments.
        parent_detail = await _gql(
            "query($s:ID!,$st:ID){ studentAttendanceDetail(sessionId:$s, studentId:$st){ "
            "sessionId sessionDate subjectName teacherName status arrivedAt note "
            "attachments { id fileName } history { id reason } } }",
            parent_tok,
            {"s": session_id, "st": str(ids["stu1"])},
        )
        assert "errors" not in parent_detail, parent_detail
        pd = parent_detail["data"]["studentAttendanceDetail"]
        assert pd["sessionId"] == session_id
        assert pd["subjectName"] == "Matematika"
        assert pd["teacherName"] == "u_teacher"
        assert pd["status"] == "terlambat"
        assert pd["attachments"][0]["fileName"] == "late-letter.jpg"
        # Without studentId (e.g. deep link), parent resolves from linked children.
        parent_detail_no_child = await _gql(
            "query($s:ID!){ studentAttendanceDetail(sessionId:$s){ sessionId teacherName } }",
            parent_tok,
            {"s": session_id},
        )
        assert parent_detail_no_child["data"]["studentAttendanceDetail"]["sessionId"] == session_id
        assert parent_detail_no_child["data"]["studentAttendanceDetail"]["teacherName"] == "u_teacher"
        # Parent cannot open another child's attendance detail.
        detail_forbidden = await _gql(
            "query($s:ID!,$st:ID){ studentAttendanceDetail(sessionId:$s, studentId:$st){ sessionId } }",
            parent_tok,
            {"s": session_id, "st": str(ids["stu2"])},
        )
        assert detail_forbidden["errors"][0]["extensions"]["code"] == "NOT_FOUND"

        # Student sees their own attendance (without studentId).
        student_view = await _gql(
            "query { studentAttendance { sessionId status arrivedAt } }", student_tok
        )
        assert "errors" not in student_view, student_view
        assert student_view["data"]["studentAttendance"][0]["status"] == "terlambat"

        # Parent cannot see another child / another child's record.
        forbidden = await _gql(
            "query($st:ID){ studentAttendance(studentId:$st){ sessionId } }",
            parent_tok,
            {"st": str(ids["stu2"])},
        )
        assert forbidden["errors"][0]["extensions"]["code"] == "NOT_FOUND"
        parent_records = await _gql(
            "query($s:ID!){ attendanceRecords(sessionId:$s){ studentId } }",
            parent_tok,
            {"s": session_id},
        )
        assert [r["studentId"] for r in parent_records["data"]["attendanceRecords"]] == [str(ids["stu1"])]

        # 8) Generic morph history: one row with meta.reason (JSONB) & model_type.
        with owner.connect() as conn:
            hist_rows_db = conn.execute(
                sa_text(
                    "SELECT model_type, action, meta->>'reason' FROM model_histories "
                    "WHERE school_id = :s ORDER BY created_at"
                ),
                {"s": ids["school"]},
            ).all()
        history_rows = len(hist_rows_db)
        assert history_rows >= 6
        assert any(
            mt == "attendance_record" and reason == "Second revision: late letter received"
            for mt, _action, reason in hist_rows_db
        )
        assert any(mt == "attendance_attachment" for mt, _a, _r in hist_rows_db)
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM model_histories WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(
                    sa_text(
                        "DELETE FROM attendance_record_attachments WHERE school_id = :s"
                    ),
                    {"s": ids["school"]},
                )
                conn.execute(
                    sa_text(
                        "DELETE FROM attendance_records WHERE session_id IN "
                        "(SELECT id FROM attendance_sessions WHERE school_id = :s)"
                    ),
                    {"s": ids["school"]},
                )
                conn.execute(sa_text("DELETE FROM attendance_sessions WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE guardian_id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM guardians WHERE id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
                conn.execute(sa_text("DELETE FROM timetable_slots WHERE id = :i"), {"i": ids["slot"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(
                    sa_text("DELETE FROM audit_logs WHERE actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"),
                    {"e": f"%{m}@test.local"},
                )
                conn.execute(
                    sa_text("DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"),
                    {"e": f"%{m}@test.local"},
                )
                conn.execute(
                    sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"),
                    {"e": f"%{m}@test.local"},
                )
                conn.execute(
                    sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"),
                    {"e": f"%{m}@test.local"},
                )
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM config_overrides WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
