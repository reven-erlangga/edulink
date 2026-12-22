"""Coverage flows: CBT extras (detail/list/close/delete) + assignments (create/submit/grade)."""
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
PWD = "cbt-asg-secret"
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
async def test_cbt_extras_and_assignments_flow():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "cs", "stu", "u_owner", "u_teacher", "u_student", "u_parent", "guardian")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"CBT School {m}", "c": f"C{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A CBT')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'IPA')"),
                         {"i": ids["subject"], "o": org_id, "c": f"C{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", f"c-{m}@test.local", "owner", None),
                ("u_teacher", f"ct-{m}@test.local", "teacher", ids["school"]),
                ("u_student", f"cs-{m}@test.local", "student", ids["school"]),
                ("u_parent", f"cp-{m}@test.local", "parent", None),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, user_id) VALUES (:i,:o,:s,:n,'Siswa CBT','L',:u)"),
                         {"i": ids["stu"], "o": org_id, "s": ids["school"], "n": f"CB{m}1", "u": ids["u_student"]})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) VALUES (:i,:s,:c,:sub,:t)"),
                         {"i": ids["cs"], "s": ids["school"], "c": ids["class"], "sub": ids["subject"], "t": ids["u_teacher"]})
            conn.execute(sa_text("INSERT INTO guardians (id, organization_id, full_name, user_id) VALUES (:i,:o,:n,:u)"),
                         {"i": ids["guardian"], "o": org_id, "n": "Wali CBT", "u": ids["u_parent"]})
            conn.execute(sa_text("INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) VALUES (gen_random_uuid(),:o,:s,:g,true)"),
                         {"o": org_id, "s": ids["stu"], "g": ids["guardian"]})
        await _login(subdomain, f"c-{m}@test.local")
        guru_tok = await _login(subdomain, f"ct-{m}@test.local")
        siswa_tok = await _login(subdomain, f"cs-{m}@test.local")
        S, C, SUB, _STU = str(ids["school"]), str(ids["class"]), str(ids["subject"]), str(ids["stu"])

        # --- CBT: create → soal → publish → detail/list → attempt siswa → jawab → submit → monitor → close
        ex = await _gql("mutation($c:ID!,$s:ID!){ createExam(classId:$c,title:\"Ujian Flow\",subjectId:$s,startAt:\"2026-01-01T00:00:00Z\",endAt:\"2027-01-01T00:00:00Z\",durationMinutes:60){ id title } }",
                        guru_tok, {"c": C, "s": SUB})
        assert "errors" not in ex, ex
        exam_id = ex["data"]["createExam"]["id"]
        q = await _gql("mutation($e:ID!){ addExamQuestion(examId:$e,prompt:\"1+1?\",points:10,options:[{label:\"2\",isCorrect:true},{label:\"3\",isCorrect:false}]){ id } }",
                       guru_tok, {"e": exam_id})
        assert "errors" not in q, q
        qid = q["data"]["addExamQuestion"]["id"]
        pub = await _gql("mutation($e:ID!){ publishExam(examId:$e){ id } }", guru_tok, {"e": exam_id})
        assert "errors" not in pub, pub
        detail = await _gql("query($e:ID!){ examDetail(examId:$e){ id title } }", guru_tok, {"e": exam_id})
        assert "errors" not in detail, detail
        lst = await _gql("query($c:ID!){ exams(classId:$c){ id } }", guru_tok, {"c": C})
        assert any(e["id"] == exam_id for e in lst["data"]["exams"]), lst
        mine = await _gql("query{ myExams { id } }", siswa_tok)
        assert any(e["id"] == exam_id for e in mine["data"]["myExams"]), mine
        att = await _gql("mutation($e:ID!){ startExamAttempt(examId:$e){ id } }", siswa_tok, {"e": exam_id})
        assert "errors" not in att, att
        att_id = att["data"]["startExamAttempt"]["id"]
        full = await _gql("query($a:ID!){ examAttempt(attemptId:$a){ id } }", siswa_tok, {"a": att_id})
        assert "errors" not in full, full
        opts = await _gql("query($a:ID!){ examAttemptStatus(attemptId:$a){ attemptId } }", siswa_tok, {"a": att_id})
        assert "errors" not in opts, opts
        # ambil optionId benar dari examDetail sebagai guru (punya kunci)
        det = await _gql("query($e:ID!){ examDetail(examId:$e){ questions { id options { id isCorrect } } } }", guru_tok, {"e": exam_id})
        correct_opt = next(o["id"] for qq in det["data"]["examDetail"]["questions"] for o in qq["options"] if o["isCorrect"])
        saved = await _gql("mutation($a:ID!,$q:ID!,$o:ID!){ saveExamAnswer(attemptId:$a,questionId:$q,optionId:$o){ saved } }", siswa_tok, {"a": att_id, "q": qid, "o": correct_opt})
        assert "errors" not in saved, saved
        await _gql("mutation($a:ID!){ recordExamProctorEvent(attemptId:$a,eventType:\"tab_hidden\"){ counted } }", siswa_tok, {"a": att_id})
        sub = await _gql("mutation($a:ID!){ submitExamAttempt(attemptId:$a){ attemptId score } }", siswa_tok, {"a": att_id})
        assert "errors" not in sub, sub
        mon = await _gql("query($e:ID!){ examAttempts(examId:$e){ attemptId } }", guru_tok, {"e": exam_id})
        assert mon["data"]["examAttempts"], mon
        evs = await _gql("query($a:ID!){ examAttemptEvents(attemptId:$a){ id } }", guru_tok, {"a": att_id})
        assert "errors" not in evs, evs
        closed = await _gql("mutation($e:ID!){ closeExam(examId:$e){ id } }", guru_tok, {"e": exam_id})
        assert "errors" not in closed, closed
        deleted = await _gql("mutation($e:ID!){ deleteExam(examId:$e) }", guru_tok, {"e": exam_id})
        # ujian yang sudah publish/close tidak bisa dihapus (hanya draf)
        assert deleted["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED", deleted

        # --- Assignments: buat → kumpul → nilai → query
        asg = await _gql("mutation($s:ID!,$c:ID!,$sub:ID!){ createAssignment(schoolId:$s,classId:$c,title:\"PR Flow\",subjectId:$sub,maxScore:100){ id title } }",
                         guru_tok, {"s": S, "c": C, "sub": SUB})
        assert "errors" not in asg, asg
        asg_id = asg["data"]["createAssignment"]["id"]
        sub1 = await _gql("mutation($a:ID!){ submitAssignment(assignmentId:$a,content:\"jawaban saya\"){ id } }", siswa_tok, {"a": asg_id})
        assert "errors" not in sub1, sub1
        sub_id = sub1["data"]["submitAssignment"]["id"]
        graded = await _gql("mutation($s:ID!,$f:String){ gradeSubmission(submissionId:$s,score:90,feedback:$f){ id score } }".replace("$f", "$fb"),
                            guru_tok, {"s": sub_id, "fb": "bagus"})
        assert "errors" not in graded, graded

        # --- Wali melihat tugas anaknya (studentAssignments) + anak orang lain ditolak
        wali_tok = await _login(subdomain, f"cp-{m}@test.local")
        mine = await _gql(
            "query($s:ID!){ studentAssignments(studentId:$s){ id title submitted score feedback } }",
            wali_tok, {"s": _STU},
        )
        assert "errors" not in mine, mine
        row = next((a for a in mine["data"]["studentAssignments"] if a["id"] == asg_id), None)
        assert row is not None and row["submitted"] is True and row["score"] == 90.0 and row["feedback"] == "bagus", mine
        other = await _gql(
            "query($s:ID!){ studentAssignments(studentId:$s){ id } }",
            wali_tok, {"s": str(uuid.uuid4())},
        )
        assert other["errors"][0]["extensions"]["code"] == "FORBIDDEN", other
        # siswa yang sama juga bisa melihat daftarnya sendiri
        own = await _gql(
            "query($s:ID!){ studentAssignments(studentId:$s){ id submitted } }",
            siswa_tok, {"s": _STU},
        )
        assert "errors" not in own, own
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM exam_answers WHERE attempt_id IN (SELECT id FROM exam_attempts WHERE exam_id IN (SELECT id FROM exams WHERE class_id = :c))"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM exam_attempts WHERE exam_id IN (SELECT id FROM exams WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM exam_questions WHERE exam_id IN (SELECT id FROM exams WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM exams WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE guardian_id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM guardians WHERE id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM assignment_submissions WHERE assignment_id IN (SELECT id FROM assignments WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM assignments WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_student", "u_parent")]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_student", "u_parent")]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_student", "u_parent")]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_student", "u_parent")]})
                conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_student", "u_parent")]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
