"""Fase 2 — Guardians & Teachers list queries — EDULINK_DB_TESTS=1.

- owner (org-level) melihat seluruh guardians & teachers org-nya
- teacher (school) hanya guru sekolah itu (via user_roles role=teacher)
- parent tidak punya user.read → PERMISSION_DENIED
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

MARK = uuid.uuid4().hex[:6]


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload = {"query": query}
    if variables:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def login(sub: str, email: str, password: str) -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": sub, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest_asyncio.fixture
async def people_fixture():
    pl = create_engine(settings().migration_url_tenant)
    with pl.begin() as c:
        org = c.execute(s("SELECT id FROM organizations WHERE slug = 'demo'")).scalar()
        school = c.execute(s("SELECT id FROM schools WHERE organization_id = :o LIMIT 1"), {"o": org}).scalar()
        pw = PasswordHasher().hash("guru-ppl")
        tuid = c.execute(
            s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
              "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"),
            {"o": org, "e": f"teacher-ppl-{MARK}@demo.sch.id", "p": pw, "n": "Guru People"}).scalar()
        c.execute(s("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, :s, 'teacher')"),
                  {"o": org, "u": tuid, "s": school})
        c.execute(s("INSERT INTO teachers (id, organization_id, user_id, nip) "
                    "VALUES (gen_random_uuid(), :o, :u, '19900101')"), {"o": org, "u": tuid})
        gid = c.execute(
            s("INSERT INTO guardians (id, organization_id, full_name, phone, relationship) "
              "VALUES (gen_random_uuid(), :o, :n, :p, 'ibu') RETURNING id"),
            {"o": org, "n": f"Ortu People {MARK}", "p": "0812ppl10"}).scalar()
    yield {"org": str(org), "teacher_uid": str(tuid), "gid": str(gid)}
    with pl.begin() as c:
        c.execute(s("DELETE FROM class_subjects WHERE teacher_id = :u"), {"u": tuid})
        c.execute(s("DELETE FROM user_roles WHERE user_id = :u"), {"u": tuid})
        c.execute(s("DELETE FROM user_sessions WHERE user_id = :u"), {"u": tuid})
        c.execute(s("DELETE FROM teachers WHERE user_id = :u"), {"u": tuid})
        c.execute(s("DELETE FROM users WHERE id = :u"), {"u": tuid})
        c.execute(s("DELETE FROM guardians WHERE id = :g"), {"g": gid})
    pl.dispose()


async def test_owner_guardians_teachers(people_fixture):
    fx = people_fixture
    tok = await login("demo", "owner@demo.sch.id", "demo-password")
    res = await gql("query { guardians { id fullName } }", token=tok)
    gids = [g["id"] for g in res["data"]["guardians"]]
    assert fx["gid"] in gids

    res2 = await gql("query { teachers { id userId fullName email nip } }", token=tok)
    match = [t for t in res2["data"]["teachers"] if t["userId"] == fx["teacher_uid"]]
    assert len(match) == 1
    assert match[0]["nip"] == "19900101"


async def test_school_teacher_denied_list(people_fixture):
    """teacher user.read = own-scope — list-all teacher ditolak (sampe P2 narrowing)."""
    fx = people_fixture
    tok = await login("demo", f"teacher-ppl-{MARK}@demo.sch.id", "guru-ppl")
    res = await gql("query { teachers { id userId } }", token=tok)
    assert "errors" in res, res
    assert res["errors"][0].get("extensions", {}).get("code") == "PERMISSION_DENIED", res


async def test_parent_user_read_denied(people_fixture):
    fx = people_fixture
    pl = None  # keep linter quiet
    # G1: parent role via activation Modal? gunakan flow yang sudah ada:
    # guardian activation → login parent → guardians query PUTUS karena tidak punya user.read
    tok = await login("demo", "owner@demo.sch.id", "demo-password")
    code = (await gql(
        'mutation($g: ID!) { issueActivationCode(role: "parent", guardianId: $g) { code } }',
        token=tok, variables={"g": fx["gid"]},
    ))["data"]["issueActivationCode"]["code"]
    email = f"ppl-pl-{MARK}@demo.sch.id"
    await gql('mutation($c: String!, $e: String!, $ct: String!, $pv: String!) { activateCode(code: $c, email: $e, password: "pw-2026", subdomain: "demo", consentType: $ct, policyVersion: $pv) { ok } }',
              variables={"c": code, "e": email, "ct": "parental_consent", "pv": "v1"})
    ptok = await login("demo", email, "pw-2026")
    res = await gql("query { guardians { id } }", token=ptok)
    assert "errors" in res, res
    assert res["errors"][0].get("extensions", {}).get("code") == "PERMISSION_DENIED", res
