"""Fase 2 — Guardian, Activation Codes, createClassSubject — EDULINK_DB_TESTS=1.

1. owner demo: createGuardian → issue code (parent) → activate → login OK
2. siswa: enroll dulu → issue code student → activate → login OK (role student)
3. SISWA belum enroll → issue gagal PRECONDITION_FAILED
4. teacher mismatch →ClassSubject teacher tanpa role teacher → PERMISSION_DENIED
5. kode dipakai dua kali → CONFLICT
"""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
import pytest_asyncio
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as s

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402

ph = PasswordHasher()
MARK = uuid.uuid4().hex[:6]
GURU = ph.hash("guru-pwd")


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def login(sub: str, email: str, password: str) -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": sub, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest_asyncio.fixture
async def owner_fixture():
    token = await login("demo", "owner@demo.sch.id", "demo-password")
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        org = c.execute(s("SELECT id FROM organizations WHERE slug = 'demo'")).scalar()
        school = c.execute(s("SELECT id FROM schools WHERE organization_id = :o LIMIT 1"), {"o": org}).scalar()
        ay = c.execute(
            s("INSERT INTO academic_years (id, school_id, name, is_active) "
              "VALUES (gen_random_uuid(), :s, :n, true) "
              "ON CONFLICT (school_id, name) DO UPDATE SET is_active = true RETURNING id"),
            {"s": school, "n": f"AY{MARK}"}).scalar()
        grade = c.execute(
            s("SELECT id FROM grade_levels WHERE organization_id = :o LIMIT 1"), {"o": org}).scalar()
        if grade is None:
            grade = c.execute(
                s("INSERT INTO grade_levels (id, organization_id, code, name) "
                  "VALUES (gen_random_uuid(), :o, 'X', 'Kelas X') RETURNING id"), {"o": org}).scalar()
        subj = c.execute(
            s("INSERT INTO subjects (id, organization_id, code, name) "
              "VALUES (gen_random_uuid(), :o, :c, :n) "
              "ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name RETURNING id"),
            {"o": org, "c": f"S{MARK}", "n": f"Mapel {MARK}"}).scalar()
        cls = c.execute(
            s("INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id) "
              "VALUES (gen_random_uuid(), :s, :ay, :n, :g) "
              "ON CONFLICT (school_id, academic_year_id, name) DO UPDATE SET grade_level_id = EXCLUDED.grade_level_id "
              "RETURNING id"),
            {"s": school, "ay": ay, "n": f"Kls-{MARK}", "g": grade}).scalar()
    yield {"token": token, "school": school, "ay": ay, "subj": subj, "cls": cls}
    pl.dispose()


async def test_G1_guardian_parent_activation_cycle(owner_fixture):
    fx = owner_fixture
    tok = fx["token"]

    gid = (await gql(
        "mutation($a: CreateGuardianArgs!) { createGuardian(args: $a) }",
        token=tok, variables={"a": {"fullName": "Wali Ortu", "phone": "0812xxxx"}},
    ))["data"]["createGuardian"]

    code = (await gql(
        "mutation($g: ID!) { issueActivationCode(role: \"parent\", guardianId: $g) { code role } }",
        token=tok, variables={"g": gid},
    ))["data"]["issueActivationCode"]["code"]
    assert code.startswith("EDU")

    email = f"parent-{MARK}@demo.sch.id"
    act = await gql(
        "mutation($c: String!, $e: String!, $ct: String!, $pv: String!) { activateCode(code: $c, email: $e, password: \"ortu-2026\", fullName: \"Wali Ortu\", subdomain: \"demo\", consentType: $ct, policyVersion: $pv) { ok userId } }",
        variables={"c": code, "e": email, "ct": "parental_consent", "pv": "v1"},
    )
    assert "errors" not in act, act
    uid = act["data"]["activateCode"]["userId"]

    me = await gql("query { me { roles { role } } }", token=await login("demo", email, "ortu-2026"))
    roles = {r["role"] for r in me["data"]["me"]["roles"]}
    assert roles == {"parent"}


async def test_G2_student_not_enrolled_issue_gagal(owner_fixture):
    fx = owner_fixture
    sid = (await gql(
        "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }",
        token=fx["token"], variables={"a": {"nis": f"NOS{MARK}", "fullName": f"Unenrolled {MARK}"}},
    ))["data"]["createStudent"]["id"]

    res = await gql(
        'mutation($s: ID!) { issueActivationCode(role: "student", studentId: $s) { code } }',
        token=fx["token"], variables={"s": sid},
    )
    assert "errors" in res, res
    assert res["errors"][0].get("extensions", {}).get("code") == "PRECONDITION_FAILED", res


async def test_G3_student_activation_flow(owner_fixture):
    fx = owner_fixture
    sid = (await gql(
        "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }",
        token=fx["token"], variables={"a": {"nis": f"STU{MARK}", "fullName": f"Siswa {MARK}"}},
    ))["data"]["createStudent"]["id"]
    # enroll — debug print school id along
    print('DEBUG fixture school/cls/ay:', fx['school'], fx['cls'], fx['ay'])
    enroll = await gql(
        "mutation($s: ID!, $c: ID!, $ay: ID!) { createEnrollment(studentId: $s, classId: $c, academicYearId: $ay) }",
        token=fx["token"], variables={"s": sid, "c": str(fx["cls"]), "ay": str(fx["ay"])},
    )
    assert "errors" not in enroll, enroll

    code = (await gql(
        'mutation($s: ID!) { issueActivationCode(role: "student", studentId: $s) { code } }',
        token=fx["token"], variables={"s": sid},
    ))["data"]["issueActivationCode"]["code"]

    email = f"siswa-{MARK}@demo.sch.id"
    act = await gql(
        'mutation($c: String!, $e: String!) { activateCode(code: $c, email: $e, password: "siswa-2026", fullName: "Siswa Baru", subdomain: "demo") { ok } }',
        variables={"c": code, "e": email},
    )
    assert "errors" not in act, act

    me = await gql("query { me { roles { role } } }",
                   token=await login("demo", email, "siswa-2026"))
    roles = {r["role"] for r in me["data"]["me"]["roles"]}
    assert roles == {"student"}


async def test_G4_activate_double_gagal(owner_fixture):
    fx = owner_fixture
    gid = (await gql(
        "mutation($a: CreateGuardianArgs!) { createGuardian(args: $a) }",
        token=fx["token"], variables={"a": {"fullName": f"Wali G4 {MARK}"}},
    ))["data"]["createGuardian"]
    code = (await gql(
        'mutation($g: ID!) { issueActivationCode(role: "parent", guardianId: $g) { code } }',
        token=fx["token"], variables={"g": gid},
    ))["data"]["issueActivationCode"]["code"]

    r1 = await gql(
        'mutation($c: String!, $e: String!, $ct: String!, $pv: String!) { activateCode(code: $c, email: $e, password: "pw-2026", subdomain: "demo", consentType: $ct, policyVersion: $pv) { ok } }',
        variables={"c": code, "e": f"g4-{MARK}@demo.sch.id", "ct": "parental_consent", "pv": "v1"},
    )
    assert "errors" not in r1, r1

    r2 = await gql(
        'mutation($c: String!, $e: String!, $ct: String!, $pv: String!) { activateCode(code: $c, email: $e, password: "pw-2026", subdomain: "demo", consentType: $ct, policyVersion: $pv) { ok } }',
        variables={"c": code, "e": f"g4b-{MARK}@demo.sch.id", "ct": "parental_consent", "pv": "v1"},
    )
    assert "errors" in r2
    assert r2["errors"][0].get("extensions", {}).get("code") == "CONFLICT"


async def test_G5_class_subject_teacher_mismatch(owner_fixture):
    """teacher role school lain → ditolak (assign guru)."""
    fx = owner_fixture
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        uid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), :e, :p, :n) RETURNING id"),
            {"e": f"t-{MARK}@demo.sch.id", "p": GURU, "n": "Guru Saja"}).scalar()
        # role teacher di school LAIN (org sama tapi school berbeda)
        school_lain = c.execute(
            s("SELECT s.id FROM schools s WHERE s.organization_id = (SELECT id FROM organizations WHERE slug='demo') "
              "AND s.id <> :c LIMIT 1"), {"c": str(fx["school"])}).scalar()
        assert school_lain is not None, "butuh ≥2 sekolah di demo org"
        c.execute(s(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
            "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), :u, :s, 'teacher')"),
            {"u": uid, "s": school_lain})
    try:
        res = await gql(
            "mutation($c: ID!, $s: ID!, $t: ID!) { createClassSubject(classId: $c, subjectId: $s, teacherId: $t) }",
            token=fx["token"],
            variables={"c": str(fx["cls"]), "s": str(fx["subj"]), "t": str(uid)},
        )
        assert "errors" in res, res
        assert res["errors"][0].get("extensions", {}).get("code") == "PERMISSION_DENIED", res
    finally:
        with pl.begin() as c:
            c.execute(s("DELETE FROM user_roles WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM user_sessions WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM users WHERE id = :u"), {"u": uid})
    pl.dispose()


async def test_G6_class_subject_ok_dan_upsert(owner_fixture):
    fx = owner_fixture
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        uid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), :e, :p, :n) RETURNING id"),
            {"e": f"t{MARK}@demo.sch.id", "p": GURU, "n": "Guru Benar"}).scalar()
        c.execute(s(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
            "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), :u, :s, 'teacher')"),
            {"u": uid, "s": fx["school"]})
    try:
        res = await gql(
            "mutation($c: ID!, $s: ID!, $t: ID!) { createClassSubject(classId: $c, subjectId: $s, teacherId: $t, weeklyHours: 3) }",
            token=fx["token"],
            variables={"c": str(fx["cls"]), "s": str(fx["subj"]), "t": str(uid)},
        )
        assert "errors" not in res, res
        # upsert: assigned kembali ke teacher_id yang sama
        res2 = await gql(
            "mutation($c: ID!, $s: ID!, $t: ID!) { createClassSubject(classId: $c, subjectId: $s, teacherId: $t, weeklyHours: 4) }",
            token=fx["token"],
            variables={"c": str(fx["cls"]), "s": str(fx["subj"]), "t": str(uid)},
        )
        assert "errors" not in res2, res2
    finally:
        with pl.begin() as c:
            c.execute(s("DELETE FROM class_subjects WHERE teacher_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM user_roles WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM user_sessions WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM users WHERE id = :u"), {"u": uid})
    pl.dispose()
