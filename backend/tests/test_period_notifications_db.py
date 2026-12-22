"""DB e2e — EDUKINK_DB_TESTS=1: (a) notif periode paksa sampai ke siswa+wali,
(b) assessments ter-scope tahun ajaran aktif via kelasnya."""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
from sqlalchemy import create_engine, text as sa_text

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402

MARK = uuid.uuid4().hex[:6]


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def login_owner() -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": "demo", "email": "owner@demo.sch.id", "password": "demo-password"}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


async def test_force_period_change_notifies_student_and_guardian_and_assessments_scoped():
    tok = await login_owner()
    pl = create_engine(settings().migration_url_tenant)
    ids: dict[str, object] = {}
    try:
        with pl.begin() as c:
            org, school = c.execute(sa_text(
                "SELECT id, (SELECT id FROM schools WHERE organization_id = organizations.id LIMIT 1) "
                "FROM organizations WHERE slug = 'demo'")).fetchone()
            ay_id, other_ay_id = uuid.uuid4(), uuid.uuid4()
            stu_uid, grd_uid = uuid.uuid4(), uuid.uuid4()
            ids.update(org=str(org), school=str(school), ay=str(ay_id), other=str(other_ay_id),
                       stu_uid=str(stu_uid), grd_uid=str(grd_uid))
            c.execute(sa_text(
                "INSERT INTO academic_years (id, school_id, name, start_date, end_date, curriculum_code, is_active) "
                "VALUES (:i,:s,:n,'2025-07-01','2026-06-30','MERDEKA-SD',false)"),
                {"i": ay_id, "s": school, "n": f"PN{MARK}"})
            c.execute(sa_text(
                "INSERT INTO academic_years (id, school_id, name, start_date, end_date, is_active) "
                "VALUES (:i,:s,:n,'2026-07-01','2027-06-30',false)"),
                {"i": other_ay_id, "s": school, "n": f"PO{MARK}"})
            cls_id, other_cls_id = uuid.uuid4(), uuid.uuid4()
            ids.update(cls=str(cls_id), other_cls=str(other_cls_id))
            for cid, ay, nm in ((cls_id, ay_id, f"PNK-{MARK}"), (other_cls_id, other_ay_id, f"POK-{MARK}")):
                c.execute(sa_text(
                    "INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,:n)"),
                    {"i": cid, "s": school, "a": ay, "n": nm})
            for uid, em in ((stu_uid, f"stu-pn{MARK}@demo.sch.id"), (grd_uid, f"grd-pn{MARK}@demo.sch.id")):
                c.execute(sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,'x',:n)"),
                    {"i": uid, "o": org, "e": em, "n": f"PN User {MARK}"})
            for aid, cid, title in ((uuid.uuid4(), cls_id, f"Asesmen Tahun Ini {MARK}"),
                                    (uuid.uuid4(), other_cls_id, f"Asesmen Tahun Depan {MARK}")):
                c.execute(sa_text(
                    "INSERT INTO assessments (id, school_id, class_id, title) VALUES (:i,:s,:c,:t)"),
                    {"i": aid, "s": school, "c": cid, "t": title})
            ids["aid_this"] = str(aid)

        stu = await gql(
            "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }",
            token=tok, variables={"a": {"nis": f"PN{MARK}", "fullName": f"Siswa Notif {MARK}"}},
        )
        assert "errors" not in stu, stu
        student_id = stu["data"]["createStudent"]["id"]
        ids["student"] = student_id
        enr = await gql(
            "mutation($s: ID!, $c: ID!, $ay: ID!) { createEnrollment(studentId: $s, classId: $c, academicYearId: $ay) }",
            token=tok, variables={"s": student_id, "c": ids["cls"], "ay": ids["ay"]},
        )
        assert enr["data"]["createEnrollment"] is True, enr

        with pl.begin() as c:
            c.execute(sa_text("UPDATE students SET user_id = :u WHERE id = :id"),
                      {"u": uuid.UUID(ids["stu_uid"]), "id": student_id})
            gid = uuid.uuid4()
            ids["guardian"] = str(gid)
            c.execute(sa_text(
                "INSERT INTO guardians (id, organization_id, full_name, user_id) VALUES (:i,:o,:n,:u)"),
                {"i": gid, "o": uuid.UUID(ids["org"]), "n": f"Wali PN {MARK}", "u": uuid.UUID(ids["grd_uid"])})
            c.execute(sa_text(
                "INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) VALUES (gen_random_uuid(),:o,:s,:g,true)"),
                {"o": uuid.UUID(ids["org"]), "s": student_id, "g": gid})

        # (b) assessments ter-scope: hanya milik kelas tahun ini
        scoped = await gql(
            "query($a: ID!) { assessments(academicYearId: $a) { id title academicYearId } }",
            token=tok, variables={"a": ids["ay"]},
        )
        assert "errors" not in scoped, scoped
        titles = [a["title"] for a in scoped["data"]["assessments"]]
        assert any("Tahun Ini" in t for t in titles), titles
        assert not any("Tahun Depan" in t for t in titles), titles
        assert all(a["academicYearId"] == ids["ay"] for a in scoped["data"]["assessments"])

        # (a) ganti periode paksa → notif ke siswa + wali
        upd = await gql(
            "mutation($a: ID!) { updateAcademicYearPeriod(academicYearId: $a, startDate: \"2025-07-15\", "
            "endDate: \"2026-06-15\", force: true) { id startDate } }",
            token=tok, variables={"a": ids["ay"]},
        )
        assert "errors" not in upd, upd
        assert upd["data"]["updateAcademicYearPeriod"]["startDate"] == "2025-07-15"

        with pl.connect() as c:
            rows = c.execute(sa_text(
                "SELECT user_id::text, category FROM notifications WHERE category = 'academic_period' "
                "AND user_id = ANY(:us)"),
                {"us": [uuid.UUID(ids["stu_uid"]), uuid.UUID(ids["grd_uid"])]}).fetchall()
        reached = {r[0] for r in rows}
        assert reached == {ids["stu_uid"], ids["grd_uid"]}, rows
    finally:
        if not ids:
            pl.dispose()
            return
        with pl.begin() as c:
            pair = [uuid.UUID(ids.get(k) or str(uuid.uuid4())) for k in ("stu_uid", "grd_uid")]
            c.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:p)"), {"p": pair})
            if "student" in ids:
                c.execute(sa_text("DELETE FROM enrollments WHERE student_id = :s"), {"s": ids["student"]})
                c.execute(sa_text("DELETE FROM student_guardians WHERE student_id = :s"), {"s": ids["student"]})
                c.execute(sa_text("DELETE FROM students WHERE id = :s"), {"s": ids["student"]})
            if "guardian" in ids:
                c.execute(sa_text("DELETE FROM guardians WHERE id = :g"), {"g": ids["guardian"]})
            def _pair(k1, k2):
                return [uuid.UUID(ids[k]) for k in (k1, k2) if ids.get(k)]
            for sql, keys in (
                ("DELETE FROM assessments WHERE class_id = ANY(:p)", ("cls", "other_cls")),
                ("DELETE FROM classes WHERE id = ANY(:p)", ("cls", "other_cls")),
                ("DELETE FROM academic_years WHERE id = ANY(:p)", ("ay", "other")),
                ("DELETE FROM users WHERE id = ANY(:p)", ("stu_uid", "grd_uid")),
            ):
                vals = _pair(*keys)
                if vals:
                    c.execute(sa_text(sql), {"p": vals})
        pl.dispose()
