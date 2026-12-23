"""Coverage flows: finance inti, assessments, communications, export ZIP (MVP #6/#9)."""
from __future__ import annotations

import base64
import io
import os
import uuid
import zipfile

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings

ph = PasswordHasher()
PWD = "feature-flows-secret"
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
async def test_finance_assessment_communications_flows(monkeypatch):
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "stu", "u_owner")}
    nis = f"FF{m}1"
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"Flow School {m}", "c": f"F{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A Flow')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Matematika')"),
                         {"i": ids["subject"], "o": org_id, "c": f"F{m}"[:10]})
            conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) VALUES (:i,:o,:s,:n,'Siswa Flow','L')"),
                         {"i": ids["stu"], "o": org_id, "s": ids["school"], "n": nis})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": ids["u_owner"], "o": org_id, "e": f"f-{m}@test.local", "p": ph.hash(PWD), "n": "owner"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
        tok = await _login(subdomain, f"f-{m}@test.local")
        S, AY, C, SUB, STU = (str(ids[k]) for k in ("school", "ay", "class", "subject", "stu"))

        # --- Finance: bill type → preview → generate → pay → verify → summary → void sebagian
        bt = await _gql("mutation($s:ID!,$c:String!,$n:String!,$a:Int!){ createBillType(schoolId:$s,code:$c,name:$n,defaultAmount:$a){ id code } }",
                        tok, {"s": S, "c": f"SPP{m}", "n": "SPP Bulanan", "a": 150000})
        assert "errors" not in bt, bt
        bt_id = bt["data"]["createBillType"]["id"]
        prev = await _gql("mutation($s:ID!,$b:ID!){ previewBulkBills(schoolId:$s,billTypeId:$b,title:\"SPP\",dueDate:\"2026-08-10\",periodMonth:\"2026-08\"){ totalStudents toCreate } }",
                          tok, {"s": S, "b": bt_id})
        assert prev["data"]["previewBulkBills"]["toCreate"] >= 1, prev
        gen = await _gql("mutation($s:ID!,$b:ID!,$k:String!){ generateBulkBills(schoolId:$s,billTypeId:$b,title:\"SPP\",dueDate:\"2026-08-10\",periodMonth:\"2026-08\",idempotencyKey:$k){ created skipped } }",
                         tok, {"s": S, "b": bt_id, "k": f"bulk-{m}"})
        assert "errors" not in gen, gen
        bills = await _gql("query{ studentBills { id amount status billTypeId } }", tok)
        bill = next(b for b in bills["data"]["studentBills"] if b["billTypeId"] == bt_id)
        pay = await _gql("mutation($b:ID!){ recordPayment(studentBillId:$b,amount:150000,method:\"transfer\",referenceNo:\"TRX1\"){ id status amount } }",
                         tok, {"b": bill["id"]})
        assert "errors" not in pay, pay
        ver = await _gql("mutation($p:ID!){ verifyPayment(paymentId:$p,approve:true){ id status } }", tok, {"p": pay["data"]["recordPayment"]["id"]})
        assert "errors" not in ver, ver
        summ = await _gql("query{ financeSummary { totalBilled totalPaid unpaidCount } }", tok)
        assert summ["data"]["financeSummary"]["totalPaid"] >= 150000, summ
        await _gql("mutation($b:ID!){ voidBill(studentBillId:$b,reason:\"koreksi\"){ id } }", tok, {"b": bill["id"]})

        # Gateway settings + payment listing (validasi live Midtrans di-mock)
        async def _fake_validate(key, is_prod):  # noqa: ANN001, ANN202
            return True, None

        monkeypatch.setattr("app.services.payments.validate_server_key", _fake_validate)
        save_gw = await _gql("mutation{ savePaymentGatewaySettings(environment:\"sandbox\",clientKey:\"SB-client-test\",serverKey:\"SB-server-test\",isActive:true){ provider environment clientKey hasServerKey } }", tok)
        assert "errors" not in save_gw, save_gw
        gw = await _gql("query{ paymentGatewaySettings { provider environment hasServerKey } }", tok)
        assert gw["data"]["paymentGatewaySettings"]["hasServerKey"] is True, gw
        pays = await _gql("query($b:ID!){ billPayments(studentBillId:$b){ id status } }", tok, {"b": bill["id"]})
        assert pays["data"]["billPayments"], pays

        # --- Assessments: create → record grades → query grades → remedial
        asm = await _gql("mutation($c:ID!,$sub:ID!){ createAssessment(classId:$c,title:\"Ulangan 1\",subjectId:$sub,assessmentType:\"uh\",category:\"daily\"){ id title } }",
                         tok, {"c": C, "sub": SUB})
        assert "errors" not in asm, asm
        aid = asm["data"]["createAssessment"]["id"]
        rec = await _gql("mutation($a:ID!,$e:[GradeEntryInput!]!){ recordGrades(assessmentId:$a,entries:$e) }",
                         tok, {"a": aid, "e": [{"studentId": STU, "score": 88.0}]})
        assert "errors" not in rec, rec
        grades = await _gql("query($a:ID!){ grades(assessmentId:$a){ studentId score } }", tok, {"a": aid})
        assert grades["data"]["grades"], grades
        rem = await _gql("mutation($a:ID!){ createRemedial(assessmentId:$a){ id category } }", tok, {"a": aid})
        assert "errors" not in rem, rem
        cards = await _gql("query{ reportCards { id } }", tok)
        assert "errors" not in cards, cards
        gen_card = await _gql("mutation($s:ID!,$st:ID!,$a:ID!){ generateReportCard(schoolId:$s,studentId:$st,academicYearId:$a,passingGrade:75){ id status } }",
                              tok, {"s": S, "st": STU, "a": AY})
        assert "errors" not in gen_card, gen_card
        pub_card = await _gql("mutation($r:ID!){ publishReportCard(reportCardId:$r){ id } }", tok, {"r": gen_card["data"]["generateReportCard"]["id"]})
        assert "errors" not in pub_card, pub_card
        analytics = await _gql("query($st:ID!){ studentAnalytics(studentId:$st) }", tok, {"st": STU})
        assert "errors" not in analytics, analytics
        exported = await _gql("query($s:ID!){ exportSchoolData(schoolId:$s) }", tok, {"s": S})
        assert STU in exported["data"]["exportSchoolData"], exported

        # --- Communications: announcement → notifications → mark read → search → dashboard
        ann = await _gql("mutation($s:ID!){ createAnnouncement(title:\"Libur\",body:\"Besok libur\",audience:\"all\",schoolId:$s){ id title } }",
                         tok, {"s": S})
        assert "errors" not in ann, ann
        notifs = await _gql("query{ notifications { id title } }", tok)
        assert "errors" not in notifs, notifs
        if notifs["data"]["notifications"]:
            nid = notifs["data"]["notifications"][0]["id"]
            mr = await _gql("mutation($n:ID!){ markNotificationRead(notificationId:$n) }", tok, {"n": nid})
            assert "errors" not in mr and mr["data"]["markNotificationRead"] is True, mr
        hits = await _gql("query($q:String!){ globalSearch(q:$q){ entity title } }", tok, {"q": "Flow"})
        assert "errors" not in hits, hits
        dash = await _gql("query{ dashboardSummary { totalStudents } }", tok)
        assert "errors" not in dash, dash
        anns = await _gql("query{ announcements { title } }", tok)
        assert any(a["title"] == "Libur" for a in anns["data"]["announcements"]), anns

        # --- Export ZIP round-trip (arsip berisi siswa.csv + manifest)
        z = await _gql("query($s:ID){ exportStudentsZip(schoolId:$s) }", tok, {"s": S})
        raw = base64.b64decode(z["data"]["exportStudentsZip"])
        with zipfile.ZipFile(io.BytesIO(raw)) as zf:
            assert "siswa.csv" in zf.namelist() and "manifest.json" in zf.namelist()
            assert nis in zf.read("siswa.csv").decode()
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM report_cards WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM payment_gateway_credentials WHERE organization_id = :o"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM notifications WHERE organization_id = :o"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM announcements WHERE organization_id = :o"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM grades WHERE assessment_id IN (SELECT id FROM assessments WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM assessments WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM payments WHERE student_bill_id IN (SELECT id FROM student_bills WHERE school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM student_bills WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM bulk_bill_runs WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM bill_types WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
