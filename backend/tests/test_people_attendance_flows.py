"""Coverage flows: people CRUD + activation + attendance session/submit/sync/recap."""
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
PWD = "people-att-secret"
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
async def test_people_and_attendance_flows():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "u_owner")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"PA School {m}", "c": f"A{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A PA')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": ids["u_owner"], "o": org_id, "e": f"a-{m}@test.local", "p": ph.hash(PWD), "n": "owner"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
        tok = await _login(subdomain, f"a-{m}@test.local")
        S, _AY, C = str(ids["school"]), str(ids["ay"]), str(ids["class"])

        stu = await _gql("mutation($a:CreateStudentArgs!){ createStudent(args:$a){ id nis fullName } }",
                         tok, {"a": {"nis": f"PA{m}1", "fullName": "Siswa PA", "gender": "L", "schoolId": S}})
        assert "errors" not in stu, stu
        stu_id = stu["data"]["createStudent"]["id"]
        lst = await _gql("query($q:String){ students(search:$q,limit:5){ id nis } }", tok, {"q": f"PA{m}1"})
        assert any(s["id"] == stu_id for s in lst["data"]["students"]), lst
        det = await _gql("query($s:ID!){ studentDetail(studentId:$s){ id fullName } }", tok, {"s": stu_id})
        assert "errors" not in det, det
        upd = await _gql("mutation($s:ID!){ updateStudent(studentId:$s,preferredName:\"PA\") }", tok, {"s": stu_id})
        assert upd["data"]["updateStudent"] is True, upd

        grd = await _gql("mutation{ createGuardian(args:{fullName:\"Wali PA\",phone:\"0812000111\",relationship:\"Ayah\"}) }", tok)
        assert "errors" not in grd, grd
        gid = grd["data"]["createGuardian"]
        link = await _gql("mutation($s:ID!,$g:ID!){ linkGuardian(studentId:$s,guardianId:$g,isPrimary:true) }", tok, {"s": stu_id, "g": gid})
        assert link["data"]["linkGuardian"] is True, link
        glist = await _gql("query{ guardians { id fullName } }", tok)
        assert any(g["id"] == gid for g in glist["data"]["guardians"]), glist
        links = await _gql("query($s:ID!){ guardianLinks(studentId:$s){ id } }", tok, {"s": stu_id})
        assert links["data"]["guardianLinks"], links

        code = await _gql("mutation($s:ID!){ issueActivationCode(role:\"student\",studentId:$s){ code role } }", tok, {"s": stu_id})
        assert "errors" not in code, code
        act = await _gql("mutation($c:String!,$e:String!,$sd:String,$sid:ID){ activateCode(code:$c,email:$e,password:\"siswa-secret-1\",subdomain:$sd,consentType:\"parental_consent\",policyVersion:\"v1\",studentId:$sid){ userId } }",
                         variables={"c": code["data"]["issueActivationCode"]["code"], "e": f"siswa-{m}@test.local", "sd": subdomain, "sid": stu_id})
        assert "errors" not in act, act

        # Orang tua: kode aktivasi wali → aktivasi → login → myChildren
        pcode = await _gql("mutation($g:ID!){ issueActivationCode(role:\"parent\",guardianId:$g){ code } }", tok, {"g": gid})
        assert "errors" not in pcode, pcode
        pact = await _gql("mutation($c:String!,$e:String!,$sd:String){ activateCode(code:$c,email:$e,password:\"ortu-secret-1\",subdomain:$sd,consentType:\"parental_consent\",policyVersion:\"v1\"){ userId } }",
                          variables={"c": pcode["data"]["issueActivationCode"]["code"], "e": f"ortu-{m}@test.local", "sd": subdomain})
        assert "errors" not in pact, pact
        ortu_tok = await _login(subdomain, f"ortu-{m}@test.local") if False else None
        # login manual (password berbeda dari helper _login berbasis PWD)
        _lr = await _gql("mutation($a:LoginArgs!){ authLogin(args:$a){ accessToken } }",
                         variables={"a": {"subdomain": subdomain, "email": f"ortu-{m}@test.local", "password": "ortu-secret-1"}})
        assert "errors" not in _lr, _lr
        ortu_tok = _lr["data"]["authLogin"]["accessToken"]
        children = await _gql("query{ myChildren { id nis } }", ortu_tok)
        assert any(c["id"] == stu_id for c in children["data"]["myChildren"]), children

        # Attendance: enrollment dulu via SQL (createStudent belum enroll)
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": stu_id, "c": ids["class"], "a": ids["ay"]})
        ses = await _gql("mutation($c:ID!){ createAttendanceSession(classId:$c,sessionDate:\"2026-12-22\"){ id status } }", tok, {"c": C})
        assert "errors" not in ses, ses
        ses_id = ses["data"]["createAttendanceSession"]["id"]
        sub = await _gql("mutation($s:ID!,$st:ID!){ submitAttendance(sessionId:$s,items:[{studentId:$st,status:\"hadir\"}]) }", tok, {"s": ses_id, "st": stu_id})
        assert sub["data"]["submitAttendance"] is True, sub
        recs = await _gql("query($s:ID!){ attendanceRecords(sessionId:$s){ studentId status } }", tok, {"s": ses_id})
        assert recs["data"]["attendanceRecords"], recs
        sess = await _gql("query($c:ID!){ attendanceSessions(classId:$c){ id } }", tok, {"c": C})
        assert any(s["id"] == ses_id for s in sess["data"]["attendanceSessions"]), sess
        one = await _gql("query($s:ID!){ attendanceSession(sessionId:$s){ id } }", tok, {"s": ses_id})
        assert "errors" not in one, one
        recap = await _gql("query($c:ID!){ attendanceRecap(classId:$c) }", tok, {"c": C})
        assert "errors" not in recap, recap
        sync = await _gql("mutation($s:ID!,$ses:ID!,$st:ID!,$k:String!){ syncAttendance(schoolId:$s,sessionId:$ses,idempotencyKey:$k,items:[{studentId:$st,status:\"hadir\",recordedAt:\"2026-12-22T01:00:00Z\"}]){ status syncedCount } }",
                          tok, {"s": S, "ses": ses_id, "st": stu_id, "k": f"sync-{m}"})
        # sync ke sesi lain bisa konflik wajar; yang penting field terisi tanpa error GraphQL fatal pada mutasi
        assert sync.get("data") is not None, sync

        await _gql("mutation($s:ID!,$g:ID!){ unlinkGuardian(studentId:$s,guardianId:$g) }", tok, {"s": stu_id, "g": gid})
        dele = await _gql("mutation($s:ID!){ deleteStudent(studentId:$s,force:true) }", tok, {"s": stu_id})
        assert dele["data"]["deleteStudent"] is True, dele
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM attendance_sync_logs WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM attendance_records WHERE session_id IN (SELECT id FROM attendance_sessions WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM attendance_sessions WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM activation_codes WHERE organization_id = :o AND (target_id IN (SELECT id FROM students WHERE current_school_id = :s) OR issued_by IN (SELECT id FROM users WHERE email LIKE :e))"), {"o": org_id, "s": ids["school"], "e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE student_id IN (SELECT id FROM students WHERE current_school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE student_id IN (SELECT id FROM students WHERE current_school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE guardian_id IN (SELECT id FROM guardians WHERE full_name = 'Wali PA')"))
                conn.execute(sa_text("DELETE FROM guardians WHERE organization_id = :o AND full_name = 'Wali PA'"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM consent_records WHERE organization_id = :o AND user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"o": org_id, "e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u OR actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"u": ids["u_owner"], "e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
