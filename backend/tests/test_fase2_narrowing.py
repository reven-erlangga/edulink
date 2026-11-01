"""Fase 2 — students narrowing row-level `08` §8.5 — EDULINK_DB_TESTS=1.

- school admin/principal: SEMUA students di sekolahnya (accessible snapshot)
- org owner: SEMUA students org
- teacher: hanya siswa dari kelas diajar (class_subjects) & wali (homeroom)
- parent: hanya anak (student_guardians)
- student: hanya self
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
TEACHER_PWD = ph.hash("guru-narrow")
PARENT_PWD = ph.hash("ortu-narrow")
STUDENT_PWD = ph.hash("siswa-narrow")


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
async def narrow_fixture():
    """Seeded: school, 2 kelas, class_subject (kelas A diajar guru), enrollments A/B,
    teacher user, parent (guardian) linked ke A, student self user link A."""
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        org = c.execute(s("SELECT id FROM organizations WHERE slug = 'demo'")).scalar()
        school = c.execute(s("SELECT id FROM schools WHERE organization_id = :o LIMIT 1"), {"o": org}).scalar()
        ay = c.execute(
            s("INSERT INTO academic_years (id, school_id, name, is_active) "
              "VALUES (gen_random_uuid(), :s, :n, true) "
              "ON CONFLICT (school_id, name) DO UPDATE SET is_active = true RETURNING id"),
            {"s": school, "n": f"AYN{MARK}"}).scalar()
        grade = c.execute(
            s("SELECT id FROM grade_levels WHERE organization_id = :o LIMIT 1"), {"o": org}).scalar()
        if grade is None:
            grade = c.execute(
                s("INSERT INTO grade_levels (id, organization_id, code, name) "
                  "VALUES (gen_random_uuid(), :o, 'X', 'Kelas X') RETURNING id"), {"o": org}).scalar()
        cls_a = c.execute(
            s("INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id, homeroom_teacher_id) "
              "VALUES (gen_random_uuid(), :s, :ay, :n, :g, NULL) "
              "ON CONFLICT (school_id, academic_year_id, name) DO UPDATE SET homeroom_teacher_id = NULL RETURNING id"),
            {"s": school, "ay": ay, "n": f"Nkl-A-{MARK}", "g": grade}).scalar()
        cls_b = c.execute(
            s("INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id) "
              "VALUES (gen_random_uuid(), :s, :ay, :n, :g) "
              "ON CONFLICT (school_id, academic_year_id, name) DO UPDATE SET grade_level_id = EXCLUDED.grade_level_id RETURNING id"),
            {"s": school, "ay": ay, "n": f"Nkl-B-{MARK}", "g": grade}).scalar()

        # teacher
        tuid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"),
            {"o": org, "e": f"narrow-guru-{MARK}@demo.sch.id", "p": TEACHER_PWD, "n": "Guru Narrow"}).scalar()
        c.execute(s("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, :s, 'teacher')"),
                  {"o": org, "u": tuid, "s": school})

        # students A & B
        sid_a = c.execute(
            s("INSERT INTO students (id, organization_id, current_school_id, nis, full_name) "
              "VALUES (gen_random_uuid(), :o, :s, :n, :f) RETURNING id"),
            {"o": org, "s": school, "n": f"NA{MARK}", "f": f"Siswa A {MARK}"}).scalar()
        sid_b = c.execute(
            s("INSERT INTO students (id, organization_id, current_school_id, nis, full_name) "
              "VALUES (gen_random_uuid(), :o, :s, :n, :f) RETURNING id"),
            {"o": org, "s": school, "n": f"NB{MARK}", "f": f"Siswa B {MARK}"}).scalar()
        c.execute(s("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id) "
                    "VALUES (gen_random_uuid(), :sc, :st, :c, :ay)"),
                  {"sc": school, "st": sid_a, "c": cls_a, "ay": ay})
        c.execute(s("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id) "
                    "VALUES (gen_random_uuid(), :sc, :st, :c, :ay)"),
                  {"sc": school, "st": sid_b, "c": cls_b, "ay": ay})

        # parent + link ke A
        parent_uid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"),
            {"o": org, "e": f"narrow-ortu-{MARK}@demo.sch.id", "p": PARENT_PWD, "n": "Ortu Narrow"}).scalar()
        c.execute(s("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, NULL, 'parent')"),
                  {"o": org, "u": parent_uid})
        gid = c.execute(
            s("INSERT INTO guardians (id, organization_id, full_name, user_id) "
              "VALUES (gen_random_uuid(), :o, :f, :u) RETURNING id"),
            {"o": org, "f": "Wali", "u": parent_uid}).scalar()
        c.execute(s("INSERT INTO student_guardians (id, organization_id, student_id, guardian_id) "
                    "VALUES (gen_random_uuid(), :o, :st, :g)"),
                  {"o": org, "st": sid_a, "g": gid})

        # student self link A
        student_uid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"),
            {"o": org, "e": f"narrow-siswa-{MARK}@demo.sch.id", "p": STUDENT_PWD, "n": "Siswa Narrow"}).scalar()
        c.execute(s("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, :s, 'student')"),
                  {"o": org, "u": student_uid, "s": school})
        c.execute(s("UPDATE students SET user_id = :u WHERE id = :id"),
                  {"u": student_uid, "id": sid_a})

    yield {
        "org": str(org), "school": str(school),
        "cls_a": str(cls_a), "cls_b": str(cls_b),
        "sid_a": str(sid_a), "sid_b": str(sid_b),
        "guru_email": f"narrow-guru-{MARK}@demo.sch.id",
        "ortu_email": f"narrow-ortu-{MARK}@demo.sch.id",
        "siswa_email": f"narrow-siswa-{MARK}@demo.sch.id",
        "nis_a": f"NA{MARK}", "nis_b": f"NB{MARK}",
    }
    expr = "'narrow-%@demo.sch.id'"
    with pl.begin() as c:
        # order benar: class_subjects → student_guardians → enrollments (by classes)
        # → guardians → students → user_sessions/roles/users → classes → academic_year
        c.execute(s(f"DELETE FROM class_subjects WHERE teacher_id IN (SELECT id FROM users WHERE email LIKE {expr})"))
        c.execute(s(f"DELETE FROM student_guardians sg USING guardians g "
                    f"WHERE sg.guardian_id = g.id "
                    f"AND (sg.student_id IN (:a, :b) OR g.user_id IN "
                    f"(SELECT id FROM users WHERE email LIKE {expr}))"),
                  {"a": sid_a, "b": sid_b})
        c.execute(s("DELETE FROM enrollments WHERE student_id IN (:a, :b) OR class_id IN (:ca, :cb)"),
                  {"a": sid_a, "b": sid_b, "ca": cls_a, "cb": cls_b})
        c.execute(s(f"DELETE FROM guardians WHERE user_id IN (SELECT id FROM users WHERE email LIKE {expr})"))
        c.execute(s("DELETE FROM students WHERE id IN (:a, :b)"), {"a": sid_a, "b": sid_b})
        c.execute(s(f"DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE {expr})"))
        c.execute(s(f"DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE {expr})"))
        c.execute(s(f"DELETE FROM users WHERE email LIKE {expr}"))
        c.execute(s("DELETE FROM classes WHERE id IN (:a, :b)"), {"a": cls_a, "b": cls_b})
        c.execute(s("DELETE FROM academic_years WHERE id = :ay"), {"ay": ay})
    pl.dispose()


async def test_owner_lihat_all_students(narrow_fixture):
    """org owner → SEMUA students org (termasuk narrowed A & B)."""
    fx = narrow_fixture
    token = await login("demo", "owner@demo.sch.id", "demo-password")
    res = await gql("query { students (limit: 200) { nis } }", token=token)
    niss = {i["nis"] for i in res["data"]["students"]}
    print("OWNER LIST COUNT:", len(niss))
    assert fx["nis_a"] in niss, (fx["nis_a"], sorted(niss)[:10])
    assert fx["nis_b"] in niss


async def test_narrow_teacher_only_own_class(narrow_fixture):
    fx = narrow_fixture
    # class_subjects utk kelas A — guru mengajar (utk setup dilakukan post-fixture)
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        tuid = c.execute(s("SELECT id FROM users WHERE email = :e"), {"e": fx["guru_email"]}).scalar()
        c.execute(s("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) "
                    "SELECT gen_random_uuid(), :s, c.id, "
                    "(SELECT id FROM subjects WHERE organization_id = :o LIMIT 1), :t "
                    "FROM classes c WHERE c.id = :ca"),
                  {"s": fx["school"], "o": fx["org"], "t": tuid, "ca": fx["cls_a"]})
    pl.dispose()

    token = await login("demo", fx["guru_email"], "guru-narrow")
    res = await gql("query { students { nis } }", token=token)
    niss = {r["nis"] for r in res["data"]["students"]}
    assert fx["nis_a"] in niss
    assert fx["nis_b"] not in niss   # ❗ narrowing own_class (lihat 8 §8.5)


async def test_narrow_parent_own_children(narrow_fixture):
    fx = narrow_fixture
    token = await login("demo", fx["ortu_email"], "ortu-narrow")
    res = await gql("query { students { nis } }", token=token)
    niss = {r["nis"] for r in res["data"]["students"]}
    assert fx["nis_a"] in niss
    assert fx["nis_b"] not in niss


async def test_narrow_student_self(narrow_fixture):
    fx = narrow_fixture
    token = await login("demo", fx["siswa_email"], "siswa-narrow")
    res = await gql("query { students { nis } }", token=token)
    niss = {r["nis"] for r in res["data"]["students"]}
    assert niss == {fx["nis_a"]}
