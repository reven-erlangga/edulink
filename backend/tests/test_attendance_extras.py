"""Coverage extras: attendance check-in (QR token, info, live, record tunggal)."""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings

ph = PasswordHasher()
PWD = "att-extras-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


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
async def test_attendance_checkin_extras():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "cs", "stu", "u_owner", "u_teacher", "u_student")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"AE School {m}", "c": f"A{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A AE')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Matematika')"),
                         {"i": ids["subject"], "o": org_id, "c": f"A{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", f"ae-{m}@test.local", "owner", None),
                ("u_teacher", f"aet-{m}@test.local", "teacher", ids["school"]),
                ("u_student", f"aes-{m}@test.local", "student", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, user_id) VALUES (:i,:o,:s,:n,'Siswa AE','L',:u)"),
                         {"i": ids["stu"], "o": org_id, "s": ids["school"], "n": f"AE{m}1", "u": ids["u_student"]})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) VALUES (:i,:s,:c,:sub,:t)"),
                         {"i": ids["cs"], "s": ids["school"], "c": ids["class"], "sub": ids["subject"], "t": ids["u_teacher"]})
        tok = await _login(subdomain, f"ae-{m}@test.local")
        guru_tok = await _login(subdomain, f"aet-{m}@test.local")
        siswa_tok = await _login(subdomain, f"aes-{m}@test.local")
        C, STU = str(ids["class"]), str(ids["stu"])

        cfg = await _gql("mutation($s:ID!){ setConfigSetting(key:\"attendance.checkin_enabled\",valueJson:\"true\",scopeType:\"school\",schoolId:$s){ key } }", tok, {"s": str(ids["school"])})
        assert "errors" not in cfg, cfg
        geo = await _gql("mutation($s:ID!){ setSchoolGeofence(schoolId:$s,latitude:-6.2,longitude:106.8,radiusM:500){ schoolName } }", tok, {"s": str(ids["school"])})
        assert "errors" not in geo, geo
        ses = await _gql("mutation($c:ID!){ createAttendanceSession(classId:$c,sessionDate:\"2026-12-22\",checkinEnabled:true){ id } }", guru_tok, {"c": C})
        assert "errors" not in ses, ses
        ses_id = ses["data"]["createAttendanceSession"]["id"]
        started = await _gql("mutation($s:ID!){ startAttendanceCheckin(sessionId:$s,mode:\"qr\"){ id } }", guru_tok, {"s": ses_id})
        assert "errors" not in started, started
        qr = await _gql("query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token } }", guru_tok, {"s": ses_id})
        assert "errors" not in qr, qr
        info = await _gql("query($s:ID!){ attendanceCheckinInfo(sessionId:$s){ sessionId } }", siswa_tok, {"s": ses_id})
        assert "errors" not in info, info
        live = await _gql("query($s:ID!){ attendanceLive(sessionId:$s){ checkinCount } }", guru_tok, {"s": ses_id})
        assert "errors" not in live, live
        token_qr = qr["data"]["attendanceSessionQrToken"]["token"]
        chk = await _gql("mutation($s:ID!,$t:String!){ checkInAttendance(sessionId:$s,method:\"qr\",token:$t,latitude:-6.2005,longitude:106.8005,accuracyM:10){ status } }", siswa_tok, {"s": ses_id, "t": token_qr})
        assert "errors" not in chk, chk
        rec = await _gql("mutation($s:ID!,$st:ID!){ recordAttendance(sessionId:$s,studentId:$st,status:\"hadir\") }", guru_tok, {"s": ses_id, "st": STU})
        assert rec["data"]["recordAttendance"] is True, rec
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM attendance_checkins WHERE session_id IN (SELECT id FROM attendance_sessions WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM attendance_records WHERE session_id IN (SELECT id FROM attendance_sessions WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM attendance_sessions WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM config_overrides WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
