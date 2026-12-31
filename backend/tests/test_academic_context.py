"""Konteks akademik reusable + pelajaran berikutnya time-aware.

Unit test (selalu jalan) menguji fungsi murni di `app.shared.academic_context`.
DB test di-gate `EDULINK_DB_TESTS=1`: resolusi konteks via GraphQL, filter
sekolah/tahun/semester pada jadwal & dashboard guru.
"""
from __future__ import annotations

import json
import os
import uuid
from datetime import date, datetime, time, timedelta
from zoneinfo import ZoneInfo

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings
from app.shared.academic_context import (
    LessonSlot,
    attendance_href,
    compute_next_lesson,
    context_period_bounds,
    normalize_hhmm,
    parse_hhmm,
    slot_row_to_lesson,
)

ph = PasswordHasher()
PWD = "acad-context-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


def _slot(
    *,
    day: int,
    start: str,
    end: str,
    slot_id: str = "slot-1",
    class_id: str = "class-1",
    class_name: str = "7A",
    subject_id: str | None = "sub-1",
    subject_name: str | None = "Matematika",
    room: str | None = "R.7A",
) -> LessonSlot:
    return LessonSlot(
        slot_id=slot_id,
        class_id=class_id,
        class_name=class_name,
        subject_id=subject_id,
        subject_name=subject_name,
        room=room,
        day_of_week=day,
        start_time=start,
        end_time=end,
    )


# ---------------------------------------------------------------------------
# Pure unit — parsing waktu + next lesson
# ---------------------------------------------------------------------------
def test_parse_and_normalize_hhmm() -> None:
    assert parse_hhmm("07:00") == 420
    assert parse_hhmm("07:00:00") == 420
    assert parse_hhmm(time(7, 30)) == 450
    assert parse_hhmm("24:00") is None
    assert parse_hhmm("07:99") is None
    assert parse_hhmm("bukan-jam") is None
    assert parse_hhmm(None) is None
    assert normalize_hhmm("7:5") == "07:05"
    assert normalize_hhmm("07:00:00") == "07:00"
    assert normalize_hhmm(None) == ""


def test_next_lesson_prefers_ongoing_and_uses_real_end() -> None:
    today = date(2026, 12, 31)  # Kamis (weekday 3)
    slots = [
        _slot(slot_id="ongoing", day=3, start="07:00", end="08:15", class_id="c-ongoing"),
        _slot(slot_id="later", day=3, start="09:00", end="10:00", class_id="c-later"),
        _slot(slot_id="tomorrow", day=4, start="07:00", end="08:30", class_id="c-tomorrow"),
    ]
    result = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=7 * 60 + 30,
        lookahead_days=7,
        lead_minutes=5,
    )
    assert result is not None
    assert result["state"] == "ongoing"
    assert result["slot_id"] == "ongoing"
    assert result["class_id"] == "c-ongoing"
    assert result["start"] == "07:00"
    assert result["end"] == "08:15"
    assert result["minutes_left"] == 45  # end asli 08:15, bukan asumsi 90 menit
    assert result["starting_soon"] is False
    assert result["date"] == "2026-12-31"
    assert result["day_offset"] == 0
    assert result["href"] == attendance_href("c-ongoing", "2026-12-31", slot_id="ongoing")


def test_next_lesson_skips_ended_and_picks_upcoming_today() -> None:
    today = date(2026, 12, 31)
    slots = [
        _slot(slot_id="ended", day=3, start="07:00", end="08:30", class_id="c-ended"),
        _slot(slot_id="soon", day=3, start="09:30", end="09:45", class_id="c-soon"),
    ]
    result = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=9 * 60 + 20,
        lookahead_days=7,
        lead_minutes=5,
    )
    assert result is not None
    assert result["state"] == "upcoming"
    assert result["slot_id"] == "soon"
    assert result["minutes_until"] == 10
    assert result["minutes_left"] == 15  # durasi asli 15 menit
    assert result["starting_soon"] is False


def test_next_lesson_marks_starting_soon_from_config_lead() -> None:
    today = date(2026, 12, 31)
    slots = [_slot(day=3, start="07:00", end="08:30")]
    soon = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=6 * 60 + 56,
        lookahead_days=7,
        lead_minutes=5,
    )
    assert soon is not None
    assert soon["state"] == "upcoming"
    assert soon["minutes_until"] == 4
    assert soon["starting_soon"] is True
    assert soon["lead_minutes"] == 5

    not_soon = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=6 * 60 + 56,
        lookahead_days=7,
        lead_minutes=3,
    )
    assert not_soon is not None
    assert not_soon["starting_soon"] is False


def test_next_lesson_future_day_lookahead_and_period_bounds() -> None:
    today = date(2026, 12, 31)  # Kamis
    slots = [_slot(slot_id="sabtu", day=5, start="07:00", end="08:30", class_name="7B")]
    # Sabtu = +2 hari
    result = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=20 * 60,
        lookahead_days=2,
        lead_minutes=5,
    )
    assert result is not None
    assert result["date"] == (today + timedelta(days=2)).isoformat()
    assert result["day_offset"] == 2
    assert result["class_name"] == "7B"

    too_far = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=20 * 60,
        lookahead_days=1,
        lead_minutes=5,
    )
    assert too_far is None

    beyond_period = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=20 * 60,
        lookahead_days=7,
        lead_minutes=5,
        period_start=today - timedelta(days=10),
        period_end=today + timedelta(days=1),
    )
    assert beyond_period is None

    # Hari ini di luar periode (semester sudah berakhir) → tidak ada next lesson.
    ended_period = compute_next_lesson(
        [_slot(day=3, start="07:00", end="08:30")],
        today=today,
        weekday=3,
        now_minutes=7 * 60 + 30,
        lookahead_days=7,
        lead_minutes=5,
        period_start=today - timedelta(days=30),
        period_end=today - timedelta(days=1),
    )
    assert ended_period is None


def test_next_lesson_session_link_and_invalid_slots() -> None:
    today = date(2026, 12, 31)
    slots = [
        _slot(slot_id="invalid", day=3, start="10:00", end="09:00", class_id="c-invalid"),
        _slot(slot_id="valid", day=3, start="11:00", end="12:00", class_id="c-valid"),
    ]
    result = compute_next_lesson(
        slots,
        today=today,
        weekday=3,
        now_minutes=8 * 60,
        lookahead_days=7,
        lead_minutes=5,
        session_ids={("c-valid", today.isoformat()): "sess-1"},
    )
    assert result is not None
    assert result["slot_id"] == "valid"
    assert result["session_id"] == "sess-1"
    assert "sessionId=sess-1" in result["href"]
    assert result["href"].startswith("/attendance?classId=c-valid&date=2026-12-31")
    assert compute_next_lesson([], today=today, weekday=3, now_minutes=0, lookahead_days=7, lead_minutes=5) is None


def test_context_period_bounds_prefers_semester_then_year() -> None:
    ctx = {
        "semester_start": "2026-07-01",
        "semester_end": "2026-12-30",
        "academic_year_start": "2026-07-01",
        "academic_year_end": "2027-06-30",
    }
    assert context_period_bounds(ctx) == (date(2026, 7, 1), date(2026, 12, 30))
    ctx_no_sem = {"academic_year_start": "2026-07-01", "academic_year_end": "2027-06-30"}
    assert context_period_bounds(ctx_no_sem) == (date(2026, 7, 1), date(2027, 6, 30))
    assert context_period_bounds({}) == (None, None)


def test_slot_row_to_lesson_maps_optional_fields() -> None:
    lesson = slot_row_to_lesson(
        {
            "id": uuid.uuid4(),
            "class_id": uuid.uuid4(),
            "class_name": "8A",
            "subject_id": None,
            "subject_name": None,
            "room": None,
            "day_of_week": 1,
            "start_time": time(7, 0),
            "end_time": "08:30",
            "semester_id": None,
        }
    )
    assert lesson.subject_id is None
    assert lesson.start_time == "07:00:00"
    assert lesson.end_time == "08:30"
    assert lesson.semester_id is None


# ---------------------------------------------------------------------------
# DB test — GraphQL context resolution + server-side filtering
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
async def test_academic_context_and_dashboard_filters_db() -> None:
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {
        k: uuid.uuid4()
        for k in (
            "school",
            "ay",
            "sem1",
            "sem2",
            "class1",
            "class2",
            "class3",
            "subject",
            "user",
            "slot1",
            "slot2",
            "slot3",
            "assessment",
            "student1",
            "student2",
            "session1",
            "session2",
        )
    }
    org_id = None
    try:
        today_local = datetime.now(ZoneInfo("Asia/Makassar")).date()
        ay_start = today_local - timedelta(days=180)
        ay_end = today_local + timedelta(days=180)
        sem1_start = today_local - timedelta(days=180)
        sem1_end = today_local - timedelta(days=1)
        sem2_start = today_local
        sem2_end = today_local + timedelta(days=180)
        dow = today_local.weekday()
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(
                sa_text(
                    "INSERT INTO schools (id, organization_id, name, code, timezone, is_active) "
                    "VALUES (:i,:o,:n,:c,'Asia/Makassar',true)"
                ),
                {"i": ids["school"], "o": org_id, "n": f"Context School {m}", "c": f"CX{m}"[:20]},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO academic_years (id, school_id, name, start_date, end_date, is_active) "
                    "VALUES (:i,:s,'2026/2027',:st,:en,true)"
                ),
                {"i": ids["ay"], "s": ids["school"], "st": ay_start, "en": ay_end},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO semesters (id, academic_year_id, name, start_date, end_date, is_active) "
                    "VALUES (:i,:a,'Ganjil',:st,:en,true)"
                ),
                {"i": ids["sem1"], "a": ids["ay"], "st": sem1_start, "en": sem1_end},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO semesters (id, academic_year_id, name, start_date, end_date, is_active) "
                    "VALUES (:i,:a,'Genap',:st,:en,false)"
                ),
                {"i": ids["sem2"], "a": ids["ay"], "st": sem2_start, "en": sem2_end},
            )
            conn.execute(
                sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Matematika')"),
                {"i": ids["subject"], "o": org_id, "c": f"C{m}"[:10]},
            )
            for key, name in (("class1", "7A Context"), ("class2", "7B Context"), ("class3", "7C Context")):
                conn.execute(
                    sa_text(
                        "INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,:n)"
                    ),
                    {"i": ids[key], "s": ids["school"], "a": ids["ay"], "n": name},
                )
            conn.execute(
                sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                    "VALUES (:i,:o,:e,:p,'Guru Context')"
                ),
                {"i": ids["user"], "o": org_id, "e": f"ctx-{m}@test.local", "p": ph.hash(PWD)},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(),:o,:u,:s,'teacher')"
                ),
                {"o": org_id, "u": ids["user"], "s": ids["school"]},
            )
            conn.execute(
                sa_text("INSERT INTO teachers (id, organization_id, user_id) VALUES (:i,:o,:u)"),
                {"i": uuid.uuid4(), "o": org_id, "u": ids["user"]},
            )
            # Slot semester 1 (kelas 1) & semester 2 (kelas 2), masing-masing sepanjang hari
            # agar next_lesson deterministik kapan pun test dijalankan.
            for key, cls, sem in (
                ("slot1", "class1", ids["sem1"]),
                ("slot2", "class2", ids["sem2"]),
            ):
                conn.execute(
                    sa_text(
                        "INSERT INTO timetable_slots "
                        "(id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room, semester_id) "
                        "VALUES (:i,:s,:c,:sub,:t,:dow,'00:00','23:59','R.7A',:sem)"
                    ),
                    {
                        "i": ids[key],
                        "s": ids["school"],
                        "c": ids[cls],
                        "sub": ids["subject"],
                        "t": ids["user"],
                        "dow": dow,
                        "sem": sem,
                    },
                )
            # Slot tanpa semester (berlaku seluruh tahun ajaran; kompatibel data lama).
            conn.execute(
                sa_text(
                    "INSERT INTO timetable_slots "
                    "(id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room, semester_id) "
                    "VALUES (:i,:s,:c,:sub,:t,:dow,'00:00','23:59','R.7C',NULL)"
                ),
                {
                    "i": ids["slot3"],
                    "s": ids["school"],
                    "c": ids["class3"],
                    "sub": ids["subject"],
                    "t": ids["user"],
                    "dow": dow,
                },
            )
            # Presensi hari ini: kelas 2 selesai, kelas 3 masih draf.
            for key, cls, status in (
                ("session1", "class2", "submitted"),
                ("session2", "class3", "draft"),
            ):
                conn.execute(
                    sa_text(
                        "INSERT INTO attendance_sessions "
                        "(id, school_id, class_id, subject_id, session_date, recorded_by, status) "
                        "VALUES (:i,:s,:c,:sub,:d,:u,:st)"
                    ),
                    {
                        "i": ids[key],
                        "s": ids["school"],
                        "c": ids[cls],
                        "sub": ids["subject"],
                        "d": today_local,
                        "u": ids["user"],
                        "st": status,
                    },
                )
            # Dua siswa kelas 2 + satu penilaian yang baru dinilai 1/2 (50%) + nilai di bawah KKM.
            for key, name, nis in (
                ("student1", "Siswa Perhatian", f"N{m}1"),
                ("student2", "Siswa Lain", f"N{m}2"),
            ):
                conn.execute(
                    sa_text(
                        "INSERT INTO students (id, organization_id, current_school_id, nis, full_name) "
                        "VALUES (:i,:o,:s,:n,:f)"
                    ),
                    {"i": ids[key], "o": org_id, "s": ids["school"], "n": nis, "f": name},
                )
                conn.execute(
                    sa_text(
                        "INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
                        "VALUES (gen_random_uuid(),:s,:st,:c,:a,'active')"
                    ),
                    {
                        "s": ids["school"],
                        "st": ids[key],
                        "c": ids["class2"],
                        "a": ids["ay"],
                    },
                )
            conn.execute(
                sa_text(
                    "INSERT INTO assessments "
                    "(id, school_id, class_id, subject_id, title, created_by, max_score) "
                    "VALUES (:i,:s,:c,:sub,'UH Context',:u,100)"
                ),
                {
                    "i": ids["assessment"],
                    "s": ids["school"],
                    "c": ids["class2"],
                    "sub": ids["subject"],
                    "u": ids["user"],
                },
            )
            conn.execute(
                sa_text(
                    "INSERT INTO grades (id, assessment_id, student_id, score, graded_by) "
                    "VALUES (gen_random_uuid(),:a,:st,50,:u)"
                ),
                {"a": ids["assessment"], "st": ids["student1"], "u": ids["user"]},
            )

        tok = await _login(subdomain, f"ctx-{m}@test.local")
        S, AY, SEM1, SEM2 = (str(ids[k]) for k in ("school", "ay", "sem1", "sem2"))
        C1, C2, C3 = (str(ids[k]) for k in ("class1", "class2", "class3"))

        # 1) Resolve konteks eksplisit + timezone sekolah (bukan hardcode Jakarta).
        res = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ academicContext(schoolId:$s,academicYearId:$ay,semesterId:$m)"
            "{ schoolId schoolName timezone academicYearId academicYearName semesterId semesterName today weekday nowMinutes } }",
            tok,
            {"s": S, "ay": AY, "m": SEM1},
        )
        assert "errors" not in res, res
        ctx = res["data"]["academicContext"]
        assert ctx["schoolId"] == S
        assert ctx["timezone"] == "Asia/Makassar"
        assert ctx["academicYearName"] == "2026/2027"
        assert ctx["semesterId"] == SEM1
        assert ctx["semesterName"] == "Ganjil"

        # 2) Default semester memilih yang memuat hari ini (Genap), bukan hanya aktif.
        default_res = await _gql(
            "query($s:ID!,$ay:ID!){ academicContext(schoolId:$s,academicYearId:$ay){ semesterId semesterName } }",
            tok,
            {"s": S, "ay": AY},
        )
        assert "errors" not in default_res, default_res
        assert default_res["data"]["academicContext"]["semesterId"] == SEM2

        # 3) Filter jadwal per semester: slot semester lain tidak bocor, slot NULL ikut.
        slots1 = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ timetableSlots(schoolId:$s,academicYearId:$ay,semesterId:$m)"
            "{ id classId semesterId } }",
            tok,
            {"s": S, "ay": AY, "m": SEM1},
        )
        assert "errors" not in slots1, slots1
        rows1 = slots1["data"]["timetableSlots"]
        assert {r["classId"] for r in rows1} == {C1, C3}
        assert all(r["semesterId"] in (str(ids["sem1"]), None) for r in rows1)

        slots2 = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ timetableSlots(schoolId:$s,academicYearId:$ay,semesterId:$m)"
            "{ id classId semesterId } }",
            tok,
            {"s": S, "ay": AY, "m": SEM2},
        )
        assert "errors" not in slots2, slots2
        assert {r["classId"] for r in slots2["data"]["timetableSlots"]} == {C2, C3}

        # 4) Dashboard guru memakai filter konteks yang sama + next_lesson time-aware.
        dash1 = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ teacherDashboard(schoolId:$s,academicYearId:$ay,semesterId:$m) }",
            tok,
            {"s": S, "ay": AY, "m": SEM1},
        )
        assert "errors" not in dash1, dash1
        payload1 = json.loads(dash1["data"]["teacherDashboard"])
        assert payload1["context"]["school_id"] == S
        assert payload1["context"]["semester_id"] == SEM1
        assert payload1["config"]["refresh_seconds"] >= 15
        assert payload1["config"]["lead_minutes"] >= 0
        # Semester 1 sudah berakhir kemarin → tidak ada pelajaran berikutnya.
        assert payload1["next_lesson"] is None

        dash2 = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ teacherDashboard(schoolId:$s,academicYearId:$ay,semesterId:$m) }",
            tok,
            {"s": S, "ay": AY, "m": SEM2},
        )
        assert "errors" not in dash2, dash2
        payload2 = json.loads(dash2["data"]["teacherDashboard"])
        assert payload2["context"]["semester_id"] == SEM2
        assert payload2["next_lesson"] is not None
        assert payload2["next_lesson"]["class_id"] in (C2, C3)
        assert payload2["next_lesson"]["href"].startswith("/attendance?classId=")
        # Status presensi per kelas hari ini + href satu ketuk.
        by_class = {c["class_id"]: c for c in payload2["today_classes"]}
        assert by_class[C2]["attendance_status"] == "done"
        assert by_class[C3]["attendance_status"] == "draft"
        for c in payload2["today_classes"]:
            assert c["attendance_href"].startswith(f"/attendance?classId={c['class_id']}")
        # Draf kelas 3 muncul di draft_sessions, kelas 2 yang sudah selesai tidak.
        draft_class_ids = {d["class_id"] for d in payload2["draft_sessions"]}
        assert C3 in draft_class_ids and C2 not in draft_class_ids
        # Penilaian pending memuat progres + urutan urgensi; siswa di bawah KKM dari config.
        assert payload2["pending_grading"], payload2
        p0 = payload2["pending_grading"][0]
        assert p0["students"] == 2 and p0["graded"] == 1
        assert p0["remaining"] == 1 and p0["percent"] == 50
        assert p0["created_at"]
        assert payload2["attention_students"], payload2
        att = payload2["attention_students"][0]
        assert att["student_name"] == "Siswa Perhatian"
        assert att["score"] == 50
        assert att["passing_grade"] > att["score"]
        assert payload2["config"]["passing_grade"] > 0
        assert payload2["unread_notifications"] == 0

        # 5) Semester di luar tahun ajaran → error validasi, bukan data bocor.
        bad = await _gql(
            "query($s:ID!,$ay:ID!,$m:ID!){ academicContext(schoolId:$s,academicYearId:$ay,semesterId:$m){ semesterId } }",
            tok,
            {"s": S, "ay": AY, "m": str(uuid.uuid4())},
        )
        assert bad.get("errors"), bad
        assert bad["errors"][0]["extensions"]["code"] == "NOT_FOUND"
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM grades WHERE assessment_id = :a"), {"a": ids["assessment"]})
                conn.execute(sa_text("DELETE FROM assessments WHERE id = :a"), {"a": ids["assessment"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE class_id = ANY(:c)"), {"c": [ids["class2"], ids["class3"]]})
                conn.execute(sa_text("DELETE FROM students WHERE id = ANY(:s)"), {"s": [ids["student1"], ids["student2"]]})
                conn.execute(sa_text("DELETE FROM attendance_sessions WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM timetable_slots WHERE class_id = ANY(:c)"), {"c": [ids[k] for k in ("class1", "class2", "class3")]})
                conn.execute(sa_text("DELETE FROM teachers WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM semesters WHERE academic_year_id = :a"), {"a": ids["ay"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
