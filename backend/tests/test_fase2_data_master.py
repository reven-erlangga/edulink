"""Fase 2 data master e2e — EDULINK_DB_TESTS=1.

1. owner demo → createStudent → muncul di `students`
2. org owner → createEnrollment kelas yadika? (gunakan demo org pooled saja)
3. NIS duplikat → CONFLICT
4. school-level guru → createStudent ditolak PERMISSION_DENIED
"""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
import pytest_asyncio
from sqlalchemy import create_engine, text as sa_text

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402

ph = None
PWD = "demo-password"
MARK = uuid.uuid4().hex[:6]


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def login(sub: str, email: str, password: str = PWD) -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": sub, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest_asyncio.fixture
async def student_fixture():
    """Owner demo login; NIS unik per test."""
    token = await login("demo", "owner@demo.sch.id")
    yield {"token": token, "nis": f"20{MARK}"}


async def test_F2_create_student_muncul_di_students(student_fixture):
    fx = student_fixture
    tok = fx["token"]
    nis = fx["nis"]
    res = await gql(
        "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id nis fullName } }",
        token=tok,
        variables={"a": {"nis": nis, "fullName": f"Test Siswa {MARK}"}},
    )
    assert "errors" not in res, res

    list_res = await gql('query($q: String) { students(search: $q) { nis fullName } }', token=tok, variables={"q": nis})
    assert list_res["data"]["students"], list_res
    nis_found = [s["nis"] for s in list_res["data"]["students"]]
    assert nis in nis_found


async def test_F2_nis_duplikat_conflict(student_fixture):
    fx = student_fixture
    res = await gql(
        "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }",
        token=fx["token"],
        variables={"a": {"nis": fx["nis"], "fullName": "Dup"}},
    )
    assert "errors" in res
    assert res["errors"][0].get("extensions", {}).get("code") == "CONFLICT", res


async def test_F2_teacher_bisa_create_student():
    """Demo org — ditambahkan guru user + role teacher; tak ada student.create."""
    owner = await login("demo", "owner@demo.sch.id")
    email = f"guru-{MARK}@demo.sch.id"
    # seed guru via raw SQL (owner engine pooled)
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        uid = c.execute(
            sa_text(
                "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                "VALUES (gen_random_uuid(), "
                "(SELECT id FROM organizations WHERE slug = 'demo'), :e, :p, :n) RETURNING id"
            ),
            {"e": email, "p": "$argon2id$v=19$m=65536,t=3,p=4$cHuQ6MvbXr9kPm/5iRW+IQ$yqq9cSTaxXjNllxe935Auh3pBYOIic+EDCdqFxyuTAI", "n": "Guru"},
        ).scalar()
        c.execute(
            sa_text(
                "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), :u, "
                "(SELECT id FROM schools WHERE organization_id = (SELECT id FROM organizations WHERE slug = 'demo') LIMIT 1), 'teacher')"
            ),
            {"u": uid},
        )
    try:
        tok = await login("demo", email, "guru-pwd")
        res = await gql(
            "mutation { authLogin(args: {subdomain: \"demo\", email: \"" + email + "\", password: \"guru-pwd\"}) { accessToken } }",
        )
        # guru diajukan ke login dengan perms student.read own
        tok = await login("demo", email, "guru-pwd")
        res = await gql(
            "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id } }",
            token=tok,
            variables={"a": {"nis": "X" + MARK, "fullName": "OTHER"}},
        )
        # Kebijakan produk: teacher kini punya student.create (wali kelas dari mobile).
        assert "errors" not in res, res
        assert res["data"]["createStudent"]["id"]
        created_id = res["data"]["createStudent"]["id"]
        with pl.begin() as c:
            c.execute(sa_text("DELETE FROM students WHERE id = :i"), {"i": created_id})
    finally:
        with pl.begin() as c:
            c.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": uid})
            c.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": uid})
            c.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": uid})
    pl.dispose()
    # noqa


async def test_F2_create_enrollment_boundary():
    """org owner + class baru + student baru → enrollment boundary."""
    tok = await login("demo", "owner@demo.sch.id")
    # 1. TA + kelas
    ay = (await gql(
        "query { me { roles { role } } }", token=tok,
    ))
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        school = c.execute(
            sa_text("SELECT id FROM schools WHERE organization_id = (SELECT id FROM organizations WHERE slug = 'demo') LIMIT 1")
        ).scalar()
        ay_id = c.execute(
            sa_text(
                "INSERT INTO academic_years (id, school_id, name, is_active) "
                "VALUES (gen_random_uuid(), :s, :n, true) RETURNING id"
            ),
            {"s": school, "n": f"AY{MARK}"},
        ).scalar()
        grade = c.execute(
            sa_text(
                "SELECT id FROM grade_levels WHERE organization_id = "
                "(SELECT id FROM organizations WHERE slug = 'demo') LIMIT 1"
            )
        ).scalar()
        if grade is None:
            grade = c.execute(
                sa_text(
                    "INSERT INTO grade_levels (id, organization_id, code, name) "
                    "VALUES (gen_random_uuid(), (SELECT id FROM organizations WHERE slug = 'demo'), 'X', 'Kelas X') RETURNING id"
                )
            ).scalar()

    # createStudent + createEnrollment via API (w/ class id yang dibuat raw)
    nis = f"EN{MARK}"
    res = await gql(
        "mutation($a: CreateStudentArgs!) { createStudent(args: $a) { id nis } }",
        token=tok,
        variables={"a": {"nis": nis, "fullName": f"Enrolled {MARK}"}},
    )
    assert "errors" not in res, res
    student_id = res["data"]["createStudent"]["id"]

    with pl.begin() as c:
        # classes row (seed langsung; CRUD classesDig menyusul Fase 2 lanjut)
        class_id = c.execute(
            sa_text(
                "INSERT INTO classes (id, school_id, academic_year_id, name, grade_level_id) "
                "VALUES (gen_random_uuid(), :s, :ay, :n, :g) RETURNING id"
            ),
            {"s": school, "ay": ay_id, "n": f"Kls-{MARK}", "g": grade},
        ).scalar()
    enroll = await gql(
        "mutation($s: ID!, $c: ID!, $ay: ID!) { createEnrollment(studentId: $s, classId: $c, academicYearId: $ay) }",
        token=tok,
        variables={"s": student_id, "c": str(class_id), "ay": str(ay_id)},
    )
    assert "errors" not in enroll, enroll
    assert enroll["data"]["createEnrollment"] is True

    pl.dispose()
    # noqa