"""PDF rapor (render + storage) + konversi PPDB oleh admin (opsi kelas)."""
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
PWD = "pdf-ppdb-secret"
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


def test_render_report_pdf_bytes():
    from app.services.report_pdf import render_report_card_pdf

    pdf = render_report_card_pdf(
        school_name="SMP Uji", student_name="Budi Uji", academic_year_label="2026/2027",
        payload={
            "overall_average": 85.5,
            "subjects": [
                {"subject_name": "Matematika", "final_score": 90, "passing_grade": 75, "predicate": "A", "passed": True},
                {"subject_name": "IPA", "final_score": 81, "passing_grade": 75, "predicate": "B", "passed": True},
            ],
        },
    )
    assert pdf.startswith(b"%PDF")
    assert len(pdf) > 1500


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_pdf_generation_and_ppdb_conversion(monkeypatch):
    stored: dict[str, bytes] = {}

    class FakeStorage:
        def put_bytes(self, key, data, content_type="application/octet-stream", cache_control=None):  # noqa: ANN001, ANN202
            stored[key] = bytes(data)
            return key

    monkeypatch.setattr("app.services.storage.get_storage", lambda: FakeStorage())

    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "stu", "u_owner")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"PDF School {m}", "c": f"R{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A PDF')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Matematika')"),
                         {"i": ids["subject"], "o": org_id, "c": f"R{m}"[:10]})
            conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) VALUES (:i,:o,:s,:n,'Siswa PDF','L')"),
                         {"i": ids["stu"], "o": org_id, "s": ids["school"], "n": f"RP{m}1"})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu"], "c": ids["class"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": ids["u_owner"], "o": org_id, "e": f"r-{m}@test.local", "p": ph.hash(PWD), "n": "owner"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
        tok = await _login(subdomain, f"r-{m}@test.local")
        S, AY, C, SUB, STU = (str(ids[k]) for k in ("school", "ay", "class", "subject", "stu"))

        asm = await _gql("mutation($c:ID!,$s:ID!){ createAssessment(classId:$c,title:\"UH1\",subjectId:$s,category:\"daily\"){ id } }", tok, {"c": C, "s": SUB})
        aid = asm["data"]["createAssessment"]["id"]
        await _gql("mutation($a:ID!,$e:[GradeEntryInput!]!){ recordGrades(assessmentId:$a,entries:$e) }", tok, {"a": aid, "e": [{"studentId": STU, "score": 88.0}]})
        card = await _gql("mutation($s:ID!,$st:ID!,$a:ID!){ generateReportCard(schoolId:$s,studentId:$st,academicYearId:$a,passingGrade:75){ id } }", tok, {"s": S, "st": STU, "a": AY})
        assert "errors" not in card, card
        rc_id = card["data"]["generateReportCard"]["id"]
        url = await _gql("mutation($r:ID!){ generateReportCardPdf(reportCardId:$r) }", tok, {"r": rc_id})
        pdf_url = url["data"]["generateReportCardPdf"]
        assert f"/media/object/reports/{rc_id}.pdf" in pdf_url, url
        assert stored[f"reports/{rc_id}.pdf"].startswith(b"%PDF")

        # PPDB: daftar publik → admin konversi (dengan kelas) → siswa + wali + enrollment
        reg = f"PPDB-TEST-{m}"
        with owner.begin() as conn:
            conn.execute(sa_text(
                "INSERT INTO ppdb_applications (id, school_id, registration_no, full_name, nisn, gender, birth_date, parent_name, parent_phone, parent_email, previous_school, target_grade, status) "
                "VALUES (gen_random_uuid(),:s,:reg,'Calon Siswa','1234567890','L','2013-05-01','Ortu Calon','0812000111','ortu@contoh.id','SDN 1','7','submitted')"),
                {"s": ids["school"], "reg": reg})
            app_id = conn.execute(sa_text("SELECT id FROM ppdb_applications WHERE registration_no = :r"), {"r": reg}).scalar()
        conv = await _gql("mutation($a:ID!,$c:ID!){ convertPpdbApplication(applicationId:$a,classId:$c){ id status convertedStudentId } }",
                          tok, {"a": str(app_id), "c": C})
        assert "errors" not in conv, conv
        assert conv["data"]["convertPpdbApplication"]["status"] == "converted"
        new_stu = conv["data"]["convertPpdbApplication"]["convertedStudentId"]
        with owner.connect() as conn:
            stu_row = conn.execute(sa_text("SELECT nis, full_name FROM students WHERE id = :i"), {"i": new_stu}).mappings().first()
            assert stu_row["nis"] == "1234567890"
            enr = conn.execute(sa_text("SELECT 1 FROM enrollments WHERE student_id = :i AND class_id = :c"), {"i": new_stu, "c": C}).scalar()
            assert enr
            link = conn.execute(sa_text("SELECT 1 FROM student_guardians WHERE student_id = :i"), {"i": new_stu}).scalar()
            assert link
        again = await _gql("mutation($a:ID!){ convertPpdbApplication(applicationId:$a){ id } }", tok, {"a": str(app_id)})
        assert again["errors"][0]["extensions"]["code"] == "CONFLICT", again
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM report_cards WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM grades WHERE assessment_id IN (SELECT id FROM assessments WHERE class_id = :c)"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM assessments WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM ppdb_applications WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE student_id IN (SELECT id FROM students WHERE current_school_id = :s)"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM guardians WHERE organization_id = :o AND full_name = 'Ortu Calon'"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["u_owner"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
