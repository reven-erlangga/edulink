"""CBT / ujian daring + proctoring browser (plans/32).

Unit selalu jalan; E2E DB di-gate EDULINK_DB_TESTS=1.
"""
from __future__ import annotations

import os
import uuid
from datetime import datetime, timedelta, timezone

import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services import cbt as cbt_service

ph = PasswordHasher()
PWD = "fase-cbt-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


def test_cbt_grade_order_and_counted_events():
    questions = [
        {"id": "q1", "points": 50, "correct_option_id": "a"},
        {"id": "q2", "points": 50, "correct_option_id": "d"},
        {"id": "q3", "points": 20, "correct_option_id": None},
    ]
    res = cbt_service.grade_answers(questions, {"q1": "a", "q2": "b"})
    assert res["score"] == 50 and res["max_score"] == 120
    assert res["answers"]["q1"]["is_correct"] is True
    assert res["answers"]["q2"]["is_correct"] is False and res["answers"]["q2"]["score"] == 0
    assert res["answers"]["q3"]["selected_option_id"] is None
    assert cbt_service.remaining_seconds(datetime.now(timezone.utc) + timedelta(seconds=9)) in (8, 9, 10)
    assert cbt_service.remaining_seconds(datetime.now(timezone.utc) - timedelta(seconds=1)) == 0
    assert cbt_service.parse_iso_datetime("2026-12-20T10:00:00Z") == datetime(2026, 12, 20, 10, tzinfo=timezone.utc)
    assert cbt_service.parse_iso_datetime("bad") is None

    q_order, opt_orders = cbt_service.build_attempt_order(
        ["q1", "q2", "q3"], {"q1": ["a", "b"], "q2": ["c", "d"], "q3": ["e"]},
        shuffle_questions=True, shuffle_options=True, seed=42,
    )
    assert sorted(q_order) == ["q1", "q2", "q3"]
    assert sorted(opt_orders["q1"]) == ["a", "b"]
    q_order2, _ = cbt_service.build_attempt_order(
        ["q1", "q2", "q3"], {"q1": ["a", "b"], "q2": ["c", "d"], "q3": ["e"]},
        shuffle_questions=True, shuffle_options=True, seed=42,
    )
    assert q_order == q_order2  # stabil untuk seed yang sama

    exam = {"proctoring_enabled": True, "tab_switch_detection": True,
            "fullscreen_required": False, "block_copy_paste": True}
    counted = ["tab_hidden", "window_blur", "fullscreen_exit", "copy", "cut", "paste"]
    assert cbt_service.event_is_counted("tab_hidden", exam=exam, counted_events=counted)
    assert cbt_service.event_is_counted("window_blur", exam=exam, counted_events=counted)
    # fullscreen_exit hanya dihitung bila ujian mewajibkan fullscreen
    assert not cbt_service.event_is_counted("fullscreen_exit", exam=exam, counted_events=counted)
    assert cbt_service.event_is_counted("fullscreen_exit", exam={**exam, "fullscreen_required": True}, counted_events=counted)
    assert cbt_service.event_is_counted("paste", exam=exam, counted_events=counted)
    assert not cbt_service.event_is_counted("paste", exam={**exam, "block_copy_paste": False}, counted_events=counted)
    assert not cbt_service.event_is_counted("tab_visible", exam=exam, counted_events=counted)
    assert not cbt_service.event_is_counted("tab_hidden", exam={**exam, "proctoring_enabled": False}, counted_events=counted)
    assert cbt_service.normalize_counted_events('["tab_hidden", "paste"]') == {"tab_hidden", "paste"}


def test_schema_has_cbt_fields():
    from app.api.graphql.tenant import _schema
    sdl = _schema.as_str()
    for field in (
        "createExam", "addExamQuestion", "publishExam", "startExamAttempt",
        "saveExamAnswer", "submitExamAttempt", "recordExamProctorEvent",
        "myExams", "myExam", "examAttempt", "examAttemptStatus",
        "exams", "examDetail", "examAttempts", "examAttemptEvents", "examConfigDefaults",
    ):
        assert field in sdl, field
    for typ in ("ExamGql", "MyExamGql", "ExamAttemptGql", "ExamProctorResultGql", "ExamDefaultsGql"):
        assert typ in sdl, typ


async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    import httpx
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
async def test_cbt_exam_flow_proctoring_auto_submit_and_monitor():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in (
        "school", "ay", "class", "subject", "cs", "stu1", "stu2", "u_owner",
        "u_teacher", "u_teacher2", "u_s1", "u_s2",
    )}
    emails = {k: f"cbt-{k}-{m}@test.local" for k in ("owner", "teacher", "teacher2", "s1", "s2")}
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"CBT School {m}", "c": f"CB{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'9A CBT')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Informatika')"),
                         {"i": ids["subject"], "o": org_id, "c": f"C{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", emails["owner"], "owner", None),
                ("u_teacher", emails["teacher"], "teacher", ids["school"]),
                ("u_teacher2", emails["teacher2"], "teacher", ids["school"]),
                ("u_s1", emails["s1"], "student", ids["school"]),
                ("u_s2", emails["s2"], "student", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) VALUES (:i,:s,:c,:sub,:t)"),
                         {"i": ids["cs"], "s": ids["school"], "c": ids["class"], "sub": ids["subject"], "t": ids["u_teacher"]})
            for stu_key, user_key, nis, enr in [
                ("stu1", "u_s1", f"CB{m}1", True),
                ("stu2", "u_s2", f"CB{m}2", False),
            ]:
                conn.execute(
                    sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, user_id) "
                            "VALUES (:i,:o,:s,:n,:f,:u)"),
                    {"i": ids[stu_key], "o": org_id, "s": ids["school"], "n": nis, "f": f"Siswa {stu_key}", "u": ids[user_key]},
                )
                if enr:
                    conn.execute(
                        sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
                                "VALUES (gen_random_uuid(),:s,:st,:c,:a,'active')"),
                        {"s": ids["school"], "st": ids[stu_key], "c": ids["class"], "a": ids["ay"]},
                    )
        owner_tok = await _login(subdomain, emails["owner"])
        guru_tok = await _login(subdomain, emails["teacher"])
        guru2_tok = await _login(subdomain, emails["teacher2"])
        siswa_tok = await _login(subdomain, emails["s1"])
        siswa2_tok = await _login(subdomain, emails["s2"])

        # defaults config terbaca oleh guru
        defaults = await _gql("query($s:ID){ examConfigDefaults(schoolId:$s){ proctoringEnabled tabSwitchDetection fullscreenRequired blockCopyPaste maxViolations debounceSeconds armDelayMs heartbeatSeconds graceSeconds countedEvents } }", guru_tok, {"s": str(ids["school"])})
        assert "errors" not in defaults, defaults
        d = defaults["data"]["examConfigDefaults"]
        assert d["proctoringEnabled"] is True and d["tabSwitchDetection"] is True
        assert d["maxViolations"] == 3 and d["heartbeatSeconds"] >= 5 and "tab_hidden" in d["countedEvents"]

        now = datetime.now(timezone.utc)
        start_at = (now - timedelta(minutes=5)).isoformat()
        end_at = (now + timedelta(hours=1)).isoformat()
        create_q = """
        mutation($c:ID!,$t:String!,$sa:String!,$ea:String!,$dur:Int!,$d:String,$sub:ID,$sq:Boolean!,$so:Boolean!,$sr:Boolean!,$pe:Boolean,$tsd:Boolean,$fr:Boolean,$bcp:Boolean,$mv:Int){
          createExam(classId:$c,title:$t,startAt:$sa,endAt:$ea,durationMinutes:$dur,description:$d,subjectId:$sub,
            shuffleQuestions:$sq,shuffleOptions:$so,showResult:$sr,proctoringEnabled:$pe,tabSwitchDetection:$tsd,
            fullscreenRequired:$fr,blockCopyPaste:$bcp,maxViolations:$mv){
            id status title classId maxViolations proctoringEnabled tabSwitchDetection fullscreenRequired blockCopyPaste showResult questionCount
          }
        }"""
        vars_create = {"c": str(ids["class"]), "t": "UTS Informatika", "sa": start_at, "ea": end_at, "dur": 10,
                       "d": "Ujian tengah semester", "sub": str(ids["subject"]), "sq": False, "so": False,
                       "sr": True, "pe": True, "tsd": True, "fr": True, "bcp": True, "mv": 2}
        # guru kelas lain ditolak
        denied = await _gql(create_q, guru2_tok, vars_create)
        assert denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED", denied
        created = await _gql(create_q, guru_tok, vars_create)
        assert "errors" not in created, created
        exam_id = created["data"]["createExam"]["id"]
        assert created["data"]["createExam"]["status"] == "draft"
        assert created["data"]["createExam"]["maxViolations"] == 2

        add_q = """mutation($e:ID!,$p:String!,$pts:Float!,$opts:[ExamOptionInput!]!){
          addExamQuestion(examId:$e,prompt:$p,points:$pts,options:$opts){ id prompt points options{ id label isCorrect position } }
        }"""
        q1 = await _gql(add_q, guru_tok, {"e": exam_id, "p": "2 + 2 = ?", "pts": 50.0,
                                          "opts": [{"label": "3", "isCorrect": False}, {"label": "4", "isCorrect": True}]})
        assert "errors" not in q1, q1
        q2 = await _gql(add_q, guru_tok, {"e": exam_id, "p": "Ibu kota Indonesia?", "pts": 50.0,
                                          "opts": [{"label": "Bandung", "isCorrect": False}, {"label": "Jakarta", "isCorrect": True}, {"label": "Surabaya", "isCorrect": False}]})
        assert "errors" not in q2, q2
        q1_id = q1["data"]["addExamQuestion"]["id"]
        q2_id = q2["data"]["addExamQuestion"]["id"]
        q1_correct = next(o["id"] for o in q1["data"]["addExamQuestion"]["options"] if o["isCorrect"])
        q2_wrong = next(o["id"] for o in q2["data"]["addExamQuestion"]["options"] if not o["isCorrect"])
        # dua jawaban benar ditolak
        bad_q = await _gql(add_q, guru_tok, {"e": exam_id, "p": "Bad", "pts": 10.0,
                                             "opts": [{"label": "A", "isCorrect": True}, {"label": "B", "isCorrect": True}]})
        assert bad_q["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        # siswa belum bisa mulai sebelum publish
        early = await _gql("mutation($e:ID!){ startExamAttempt(examId:$e){ id } }", siswa_tok, {"e": exam_id})
        assert early["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"

        pub = await _gql("mutation($e:ID!){ publishExam(examId:$e){ id status questionCount } }", guru_tok, {"e": exam_id})
        assert "errors" not in pub and pub["data"]["publishExam"]["status"] == "published", pub
        # notifikasi in-app untuk siswa terdaftar
        notif = await _gql("query { notifications { title category link } }", siswa_tok)
        assert any(n["category"] == "exam" and n["link"] == f"/exams/{exam_id}" for n in notif["data"]["notifications"])

        # siswa tidak terdaftar di kelas ditolak
        other = await _gql("mutation($e:ID!){ startExamAttempt(examId:$e){ id } }", siswa2_tok, {"e": exam_id})
        assert other["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        my = await _gql("query { myExams { id title phase canStart attemptId attemptStatus } }", siswa_tok)
        assert "errors" not in my, my
        row = next(x for x in my["data"]["myExams"] if x["id"] == exam_id)
        assert row["phase"] == "open" and row["canStart"] is True

        start = await _gql("""mutation($e:ID!){ startExamAttempt(examId:$e){
          id examId status expiresAt serverTime score maxScore showResult proctoringEnabled
          tabSwitchDetection fullscreenRequired blockCopyPaste maxViolations armDelayMs heartbeatSeconds graceSeconds
          violationCount questions{ id prompt points position options{ id label position } selectedOptionId isCorrect correctOptionId }
        } }""", siswa_tok, {"e": exam_id})
        assert "errors" not in start, start
        att = start["data"]["startExamAttempt"]
        attempt_id = att["id"]
        assert att["status"] == "in_progress" and att["maxViolations"] == 2
        assert att["proctoringEnabled"] and att["fullscreenRequired"] and att["blockCopyPaste"]
        assert len(att["questions"]) == 2
        # jawaban benar tidak bocor saat ujian berjalan
        assert all(q["correctOptionId"] is None and q["isCorrect"] is None for q in att["questions"])
        for q in att["questions"]:
            assert all("isCorrect" not in o for o in q["options"])

        # simpan jawaban q1 benar & q2 salah
        save = """mutation($a:ID!,$q:ID!,$o:ID){ saveExamAnswer(attemptId:$a,questionId:$q,optionId:$o){
          saved attemptId status answeredCount questionCount remainingSeconds violationCount autoSubmitted } }"""
        s1 = await _gql(save, siswa_tok, {"a": attempt_id, "q": q1_id, "o": q1_correct})
        assert "errors" not in s1 and s1["data"]["saveExamAnswer"]["saved"] is True, s1
        assert s1["data"]["saveExamAnswer"]["attemptId"] == attempt_id
        assert s1["data"]["saveExamAnswer"]["answeredCount"] == 1
        s2 = await _gql(save, siswa_tok, {"a": attempt_id, "q": q2_id, "o": q2_wrong})
        assert s2["data"]["saveExamAnswer"]["answeredCount"] == 2
        # opsi bukan milik soal ditolak
        bad_opt = await _gql(save, siswa_tok, {"a": attempt_id, "q": q1_id, "o": q2_wrong})
        assert bad_opt["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        # proctoring: tab_hidden dihitung (1), window_blur segera setelahnya kena debounce (tidak dihitung)
        ev_m = """mutation($a:ID!,$ev:String!,$cts:String,$q:ID,$d:String){
          recordExamProctorEvent(attemptId:$a,eventType:$ev,clientTs:$cts,questionId:$q,detail:$d){
            counted violationCount maxViolations remainingWarnings autoSubmitted status remainingSeconds message
          }
        }"""
        toast = datetime.now(timezone.utc).isoformat()
        e1 = await _gql(ev_m, siswa_tok, {"a": attempt_id, "ev": "tab_hidden", "cts": toast})
        assert "errors" not in e1, e1
        assert e1["data"]["recordExamProctorEvent"]["counted"] is True
        assert e1["data"]["recordExamProctorEvent"]["violationCount"] == 1
        assert e1["data"]["recordExamProctorEvent"]["autoSubmitted"] is False
        e2 = await _gql(ev_m, siswa_tok, {"a": attempt_id, "ev": "window_blur", "cts": toast})
        assert e2["data"]["recordExamProctorEvent"]["counted"] is False
        assert e2["data"]["recordExamProctorEvent"]["violationCount"] == 1
        # event visible/non-counted tetap dicatat tanpa menambah pelanggaran
        e3 = await _gql(ev_m, siswa_tok, {"a": attempt_id, "ev": "tab_visible"})
        assert e3["data"]["recordExamProctorEvent"]["counted"] is False
        # event tak dikenal ditolak
        bad_ev = await _gql(ev_m, siswa_tok, {"a": attempt_id, "ev": "hack"})
        assert bad_ev["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        # backdate event terakhir agar lolos debounce → pelanggaran ke-2 memicu auto-submit
        with owner.begin() as conn:
            conn.execute(sa_text("UPDATE exam_events SET occurred_at = now() - interval '15 seconds' WHERE attempt_id = :a"),
                         {"a": attempt_id})
        e4 = await _gql(ev_m, siswa_tok, {"a": attempt_id, "ev": "window_blur", "cts": toast})
        assert "errors" not in e4, e4
        r4 = e4["data"]["recordExamProctorEvent"]
        assert r4["counted"] is True and r4["violationCount"] == 2
        assert r4["autoSubmitted"] is True and r4["status"] == "auto_submitted"
        assert "otomatis" in r4["message"].lower()

        # status & hasil: skor 50/100 (q1 benar, q2 salah)
        st = await _gql("""query($a:ID!){ examAttemptStatus(attemptId:$a){
          status autoSubmitted submitReason violationCount maxViolations score maxScore remainingSeconds
        } }""", siswa_tok, {"a": attempt_id})
        assert "errors" not in st, st
        sdata = st["data"]["examAttemptStatus"]
        assert sdata["status"] == "auto_submitted" and sdata["autoSubmitted"] is True
        assert sdata["submitReason"] == "violation_limit"
        assert sdata["score"] == 50.0 and sdata["maxScore"] == 100.0

        full = await _gql("""query($a:ID!){ examAttempt(attemptId:$a){
          status score maxScore questions { id selectedOptionId isCorrect correctOptionId }
        } }""", siswa_tok, {"a": attempt_id})
        assert "errors" not in full, full
        fa = full["data"]["examAttempt"]
        assert fa["status"] == "auto_submitted" and fa["score"] == 50.0
        q1_result = next(q for q in fa["questions"] if q["id"] == q1_id)
        assert q1_result["isCorrect"] is True and q1_result["correctOptionId"] == q1_correct

        # submit idempotent setelah auto-submitted tidak mengubah skor/status
        sub_again = await _gql("mutation($a:ID!){ submitExamAttempt(attemptId:$a){ status score submitReason } }", siswa_tok, {"a": attempt_id})
        assert sub_again["data"]["submitExamAttempt"]["status"] == "auto_submitted"

        # akun lain tidak bisa membaca attempt
        peek = await _gql("query($a:ID!){ examAttempt(attemptId:$a){ id } }", siswa2_tok, {"a": attempt_id})
        assert peek["errors"][0]["extensions"]["code"] == "NOT_FOUND"

        # monitoring guru: attempt + events
        mon = await _gql("""query($e:ID!){ examAttempts(examId:$e){
          attemptId studentName status score maxScore violationCount maxViolations eventCount countedEventCount lastEventType submitReason
        } }""", guru_tok, {"e": exam_id})
        assert "errors" not in mon, mon
        ma = next(x for x in mon["data"]["examAttempts"] if x["attemptId"] == attempt_id)
        assert ma["status"] == "auto_submitted" and ma["violationCount"] == 2 and ma["maxViolations"] == 2
        assert ma["score"] == 50.0 and ma["eventCount"] >= 4 and ma["countedEventCount"] == 2
        evs = await _gql("query($a:ID!){ examAttemptEvents(attemptId:$a){ eventType counted occurredAt } }", guru_tok, {"a": attempt_id})
        assert "errors" not in evs
        types = [x["eventType"] for x in evs["data"]["examAttemptEvents"]]
        assert "tab_hidden" in types and "window_blur" in types and "tab_visible" in types
        mon_denied = await _gql("query($e:ID!){ examAttempts(examId:$e){ attemptId } }", guru2_tok, {"e": exam_id})
        assert mon_denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # ujian kedua: waktu habis → auto_submitted time_expired saat sinkronisasi status
        created2 = await _gql(create_q, guru_tok, {**vars_create, "t": "Kuis Waktu Habis", "dur": 5, "mv": 0})
        exam2 = created2["data"]["createExam"]["id"]
        q = await _gql(add_q, guru_tok, {"e": exam2, "p": "1 + 1 = ?", "pts": 10.0,
                                        "opts": [{"label": "2", "isCorrect": True}, {"label": "3", "isCorrect": False}]})
        await _gql("mutation($e:ID!){ publishExam(examId:$e){ id } }", guru_tok, {"e": exam2})
        st2 = await _gql("mutation($e:ID!){ startExamAttempt(examId:$e){ id } }", siswa_tok, {"e": exam2})
        att2 = st2["data"]["startExamAttempt"]["id"]
        with owner.begin() as conn:
            conn.execute(sa_text("UPDATE exam_attempts SET expires_at = now() - interval '1 hour' WHERE id = :a"), {"a": att2})
        status2 = await _gql("query($a:ID!){ examAttemptStatus(attemptId:$a){ status autoSubmitted submitReason score maxScore } }", siswa_tok, {"a": att2})
        assert status2["data"]["examAttemptStatus"]["status"] == "auto_submitted"
        assert status2["data"]["examAttemptStatus"]["submitReason"] == "time_expired"
        assert status2["data"]["examAttemptStatus"]["score"] == 0.0
        close = await _gql("mutation($e:ID!){ closeExam(examId:$e){ status } }", guru_tok, {"e": exam2})
        assert close["data"]["closeExam"]["status"] == "closed"
        # ujian ditutup: tidak bisa mulai attempt baru (siswa2 tidak enrolled → cek siswa1 sudah submit → idempotent; buat cek myExam phase)
        my2 = await _gql("query($e:ID!){ myExam(examId:$e){ phase canStart attemptStatus } }", siswa_tok, {"e": exam2})
        assert my2["data"]["myExam"]["phase"] == "closed"
    finally:
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM exams WHERE school_id = :i"), {"i": ids["school"]})
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM enrollments WHERE class_id = :c"), {"c": ids["class"]})
            conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
            conn.execute(sa_text("DELETE FROM students WHERE id = ANY(ARRAY[:a,:b])"), {"a": ids["stu1"], "b": ids["stu2"]})
            conn.execute(sa_text("DELETE FROM classes WHERE id = :i"), {"i": ids["class"]})
            conn.execute(sa_text("DELETE FROM academic_years WHERE id = :i"), {"i": ids["ay"]})
            conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
