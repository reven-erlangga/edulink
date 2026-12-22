"""Coverage flows: academics (kelas/semester/jadwal) + operations (PPDB/HR)."""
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
PWD = "acad-ops-secret"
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
async def test_academics_and_operations_flows():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "stu", "stu2", "u_owner", "u_teacher", "u_teacher_user")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"Ops School {m}", "c": f"O{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A Ops')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'IPA')"),
                         {"i": ids["subject"], "o": org_id, "c": f"O{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", f"o-{m}@test.local", "owner", None),
                ("u_teacher", f"ot-{m}@test.local", "teacher", ids["school"]),
                ("u_teacher_user", f"ot2-{m}@test.local", "teacher", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(sa_text("INSERT INTO teachers (id, organization_id, user_id) VALUES (:i,:o,:u)"),
                         {"i": ids["u_teacher_user"], "o": org_id, "u": ids["u_teacher_user"]})
            for skey, nis, nm in [("stu", f"AO{m}1", "Siswa AO"), ("stu2", f"AO{m}2", "Siswa AO2")]:
                conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) VALUES (:i,:o,:s,:n,:nm,'L')"),
                             {"i": ids[skey], "o": org_id, "s": ids["school"], "n": nis, "nm": nm})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
        tok = await _login(subdomain, f"o-{m}@test.local")
        S, AY, C, SUB, STU, STU2 = (str(ids[k]) for k in ("school", "ay", "class", "subject", "stu", "stu2"))
        TID = str(ids["u_teacher_user"])  # teachers.id == user_id di seed ini (id==user uuid reuse)

        # Akademik: queries + semester + class_subject + timetable + enrollment kedua
        q = await _gql("query($a:ID!){ academicYears{ id name isActive } semesters(academicYearId:$a){ id name isActive } classes{ id name } subjects{ id name } curricula{ code } }", tok, {"a": AY})
        assert "errors" not in q, q
        sem = await _gql("mutation($a:ID!){ createSemester(academicYearId:$a,name:\"Ganjil\",isActive:true){ id name } }", tok, {"a": AY})
        assert "errors" not in sem, sem
        cs = await _gql("mutation($c:ID!,$s:ID!,$t:ID!){ createClassSubject(classId:$c,subjectId:$s,teacherId:$t,weeklyHours:4,passingGrade:75) }".replace("$t", "$tid"),
                        tok, {"c": C, "s": SUB, "tid": TID})
        assert cs["data"]["createClassSubject"] is True, cs
        cd = await _gql("query($c:ID!){ classDetail(classId:$c){ id name } }", tok, {"c": C})
        assert "errors" not in cd, cd
        enr = await _gql("mutation($st:ID!,$c:ID!,$a:ID!){ createEnrollment(studentId:$st,classId:$c,academicYearId:$a) }", tok, {"st": STU2, "c": C, "a": AY})
        assert enr["data"]["createEnrollment"] is True, enr
        slot = await _gql("mutation($c:ID!,$s:ID!,$t:ID!){ createTimetableSlot(classId:$c,dayOfWeek:1,startTime:\"07:00\",endTime:\"08:30\",subjectId:$s,teacherId:$t){ id } }".replace("$t", "$tid"),
                          tok, {"c": C, "s": SUB, "tid": TID})
        assert "errors" not in slot, slot
        slots = await _gql("query($c:ID!){ timetableSlots(classId:$c){ id dayOfWeek } }", tok, {"c": C})
        assert slots["data"]["timetableSlots"], slots
        enrolls = await _gql("query($c:ID!){ enrollments(classId:$c){ id } }", tok, {"c": C})
        assert "errors" not in enrolls, enrolls

        # Operations: PPDB + HR
        ppdb = await _gql("mutation($s:ID!){ submitPpdbApplication(schoolId:$s,fullName:\"Calon Siswa\",parentName:\"Ortu Calon\",parentPhone:\"0812000111\",targetGrade:\"7\"){ id status } }", tok, {"s": S})
        assert "errors" not in ppdb, ppdb
        ppdb_id = ppdb["data"]["submitPpdbApplication"]["id"]
        lst = await _gql("query{ ppdbApplications { id } }", tok)
        assert any(a["id"] == ppdb_id for a in lst["data"]["ppdbApplications"]), lst
        upd = await _gql("mutation($a:ID!){ updatePpdbStatus(applicationId:$a,status:\"verified\") }", tok, {"a": ppdb_id})
        assert "errors" not in upd, upd
        att = await _gql("mutation($s:ID!){ recordStaffAttendance(schoolId:$s,attendanceDate:\"2026-12-22\",status:\"present\"){ id } }", tok, {"s": S})
        assert "errors" not in att, att
        leave = await _gql("mutation($s:ID!){ createTeacherLeave(schoolId:$s,startDate:\"2026-12-23\",endDate:\"2026-12-24\",leaveType:\"sakit\",reason:\"sakit\"){ id } }", tok, {"s": S})
        assert "errors" not in leave, leave
        upd_leave = await _gql("mutation($i:ID!){ updateTeacherLeaveStatus(id:$i,status:\"approved\") }", tok, {"i": leave["data"]["createTeacherLeave"]["id"]})
        assert "errors" not in upd_leave, upd_leave
        extra = await _gql("mutation($s:ID!){ createExtracurricular(name:\"PMR\",schoolId:$s,schedule:\"Jumat\"){ id name } }", tok, {"s": S})
        assert "errors" not in extra, extra
        task = await _gql("mutation($u:ID!,$s:ID!){ assignStaffTask(assigneeUserId:$u,taskType:\"admin\",title:\"Arsip\",schoolId:$s){ id } }",
                          tok, {"u": str(ids["u_teacher"]), "s": S})
        assert "errors" not in task, task
        task_id = task["data"]["assignStaffTask"]["id"]
        tasks = await _gql("query{ staffTasks { id } }", tok)
        assert any(t["id"] == task_id for t in tasks["data"]["staffTasks"]), tasks
        done = await _gql("mutation($t:ID!){ updateStaffTaskStatus(taskId:$t,status:\"done\"){ id } }", tok, {"t": task_id})
        assert "errors" not in done, done
        deleted = await _gql("mutation($t:ID!){ deleteStaffTask(taskId:$t) }", tok, {"t": task_id})
        assert deleted["data"]["deleteStaffTask"] is True, deleted
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM timetable_slots WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM ppdb_applications WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM staff_attendance WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM teacher_leaves WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM extracurriculars WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM staff_tasks WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM semesters WHERE academic_year_id = :a"), {"a": ids["ay"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM teachers WHERE user_id = :u"), {"u": ids["u_teacher_user"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher_user")]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher_user")]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher_user")]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher_user")]})
                conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher_user")]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_academics_period_class_management_flows():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "ay2", "class", "subject", "stu", "u_owner")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"Per School {m}", "c": f"P{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A Per')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'IPS')"),
                         {"i": ids["subject"], "o": org_id, "c": f"P{m}"[:10]})
            conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) VALUES (:i,:o,:s,:n,'Siswa Per','P')"),
                         {"i": ids["stu"], "o": org_id, "s": ids["school"], "n": f"PR{m}1"})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": ids["u_owner"], "o": org_id, "e": f"p-{m}@test.local", "p": ph.hash(PWD), "n": "owner"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
        tok = await _login(subdomain, f"p-{m}@test.local")
        S, AY, C, SUB, STU = (str(ids[k]) for k in ("school", "ay", "class", "subject", "stu"))

        per = await _gql("mutation($s:ID!){ createAcademicYearPeriod(startDate:\"2027-07-01\",endDate:\"2028-06-30\",curriculumCode:\"MERDEKA-SMP\",schoolId:$s,autoYears:1,makeActive:false){ id name } }", tok, {"s": S})
        assert "errors" not in per, per
        ay2 = per["data"]["createAcademicYearPeriod"][0]["id"]
        ids["ay2"] = uuid.UUID(ay2)
        upd_per = await _gql("mutation($a:ID!){ updateAcademicYearPeriod(academicYearId:$a,startDate:\"2027-07-15\",endDate:\"2028-06-15\",curriculumCode:\"MERDEKA-SMP\"){ id } }", tok, {"a": ay2})
        assert "errors" not in upd_per, upd_per
        act = await _gql("mutation($a:ID!){ setActiveAcademicYear(academicYearId:$a,force:true) }", tok, {"a": ay2})
        assert act["data"]["setActiveAcademicYear"] is True, act
        back = await _gql("mutation($a:ID!){ setActiveAcademicYear(academicYearId:$a,force:true) }", tok, {"a": AY})
        assert back["data"]["setActiveAcademicYear"] is True, back

        cls2 = await _gql("mutation($a:ID!){ createClass(name:\"7B Per\",academicYearId:$a){ id name } }", tok, {"a": AY})
        assert "errors" not in cls2, cls2
        c2 = cls2["data"]["createClass"]["id"]
        upd_cls = await _gql("mutation($c:ID!){ updateClass(classId:$c,name:\"7B Perdiperbarui\",capacity:30) }", tok, {"c": c2})
        assert upd_cls["data"]["updateClass"] is True, upd_cls
        mv = await _gql("mutation($s:ID!,$c:ID!){ moveEnrollment(studentId:$s,toClassId:$c) }", tok, {"s": STU, "c": c2})
        assert mv["data"]["moveEnrollment"] is True, mv
        mv_back = await _gql("mutation($s:ID!,$c:ID!){ moveEnrollment(studentId:$s,toClassId:$c) }", tok, {"s": STU, "c": C})
        assert mv_back["data"]["moveEnrollment"] is True, mv_back
        upd_sub = await _gql("mutation($s:ID!){ updateSubject(subjectId:$s,name:\"IPS Terpadu\") }", tok, {"s": SUB})
        assert upd_sub["data"]["updateSubject"] is True, upd_sub
        copied = await _gql("mutation($s:ID!,$f:ID!,$t:ID!){ copyClassStructure(schoolId:$s,fromAcademicYearId:$f,toAcademicYearId:$t) }",
                            tok, {"s": S, "f": AY, "t": ay2})
        assert "errors" not in copied, copied
        slot = await _gql("mutation($c:ID!,$s:ID!){ createTimetableSlot(classId:$c,dayOfWeek:2,startTime:\"07:00\",endTime:\"08:00\",subjectId:$s){ id } }",
                          tok, {"c": C, "s": SUB})
        assert "errors" not in slot, slot
        del_slot = await _gql("mutation($s:ID!){ deleteTimetableSlot(slotId:$s) }", tok, {"s": slot["data"]["createTimetableSlot"]["id"]})
        assert del_slot["data"]["deleteTimetableSlot"] is True, del_slot
        del_cls = await _gql("mutation($c:ID!){ deleteClass(classId:$c) }", tok, {"c": c2})
        assert del_cls["data"]["deleteClass"] is True, del_cls
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM timetable_slots WHERE class_id IN (SELECT id FROM classes WHERE school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM semesters WHERE academic_year_id IN (SELECT id FROM academic_years WHERE school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
