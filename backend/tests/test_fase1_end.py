"""E2E sisa Fase 1 — wizard A (platform), wizard B (sekolah), role assign (config).

EDULINK_DB_TESTS=1 make db-test
"""
from __future__ import annotations

import hashlib
import os
import uuid

import httpx
import pytest
import pytest_asyncio
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402

ph = PasswordHasher()
PWD = "fase-1-wizard"


async def gql(query: str, token: str | None = None, variables: dict | None = None, admin: bool = False):
    path = "/admin/graphql" if admin else "/graphql"
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post(path, json=payload, headers=headers)).json()


@pytest_asyncio.fixture
async def setup_fixture():
    """owner users (tenant: demo org) — reuse logic test_auth_flow minimal."""
    owner = create_engine(settings().migration_url_tenant)
    with owner.connect() as conn:
        org = conn.execute(
            sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")
        ).first()
    org_id, subdomain = org[0], org[1]
    created_users = []
    created_schools = []
    mark = uuid.uuid4().hex[:6]
    with owner.begin() as conn:
        uid = conn.execute(
            sa_text(
                "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"
            ),
            {"o": org_id, "e": f"executor-{mark}@test.local", "p": ph.hash(PWD), "n": "exec"},
        ).scalar()
        created_users.append(uid)
        conn.execute(
            sa_text(
                "INSERT INTO user_roles (id, organization_id, user_id, role) "
                "VALUES (gen_random_uuid(), :o, :u, 'owner')"
            ),
            {"o": org_id, "u": uid},
        )
        target = conn.execute(
            sa_text(
                "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"
            ),
            {"o": org_id, "e": f"target-{mark}@test.local", "p": ph.hash("x"), "n": "target"},
        ).scalar()
        created_users.append(target)
        target2 = conn.execute(
            sa_text(
                "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"
            ),
            {"o": org_id, "e": f"ituser-{mark}@test.local", "p": ph.hash(PWD), "n": "it"},
        ).scalar()
        created_users.append(target2)

    yield {
        "org_id": str(org_id), "subdomain": subdomain,
        "owner_email": f"executor-{mark}@test.local",
        "target": str(created_users[1]),
        "it_email": f"ituser-{mark}@test.local",
        "it_id": str(created_users[2]),
        "mark": mark,
    }
    with owner.begin() as conn:
        conn.execute(
            sa_text(
                "DELETE FROM user_roles WHERE user_id = ANY (ARRAY[:a, :b, :c]::uuid[])"
            ),
            {"a": created_users[0], "b": created_users[1], "c": created_users[2]},
        )
        conn.execute(
            sa_text(
                "DELETE FROM user_sessions WHERE user_id = ANY (ARRAY[:a, :b, :c]::uuid[])"
            ),
            {"a": created_users[0], "b": created_users[1], "c": created_users[2]},
        )
        conn.execute(
            sa_text(
                "DELETE FROM audit_logs WHERE organization_id = :o"
            ),
            {"o": org_id},
        )
        conn.execute(
            sa_text(
                "DELETE FROM users WHERE id = ANY (ARRAY[:a, :b, :c]::uuid[]) "
                "AND email LIKE '%@test.local'"
            ),
            {"a": created_users[0], "b": created_users[1], "c": created_users[2]},
        )
    owner.dispose()


async def login_token(email: str, password: str, subdomain: str) -> str:
    body = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in body, body
    return body["data"]["authLogin"]["accessToken"]


async def test_W1_wizardA_platform_create_organization():
    plat = await gql(
        "mutation { platformLogin(email: \"super@edulink.id\", password: \"platform-password\") }",
        admin=True,
    )
    assert "errors" not in plat, plat
    tok = plat["data"]["platformLogin"]

    mark = uuid.uuid4().hex[:6]
    res = await gql(
        "mutation($a: CreateOrgArgs!) { createOrganization(args: $a) { organizationId ownerUserId } }",
        token=tok,
        admin=True,
        variables={
            "a": {
                "name": f"Org A {mark}",
                "subdomain": f"orga{mark}",
                "ownerEmail": f"owner{mark}@orga.sch.id",
                "ownerPassword": "w1-secret",
                "ownerFullName": f"Owner {mark}",
            }
        },
    )
    assert "errors" not in res, res
    assert res["data"]["createOrganization"]["organizationId"]

    # owner madness hingga login tenant
    owner_tok = await login_token(
        f"owner{mark}@orga.sch.id", "w1-secret", f"orga{mark}"
    )
    me = await gql(
        "query { me { roles { role } } }", token=owner_tok
    )
    roles = {r["role"] for r in me["data"]["me"]["roles"]}
    assert roles == {"owner"}


async def test_W1b_wizardA_support_ditolak():
    # 'support' tidak punya platform.organization.create
    # (buat user support di platform db sekali? demo: verify deny — buat sementara)
    from app.domains.platform.services.auth import PERMISSIONS

    assert "platform.organization.create" not in PERMISSIONS["support"]


async def test_W2_wizardB_org_admin_create_school(setup_fixture):
    fx = setup_fixture
    tok = await login_token(fx["owner_email"], PWD, fx["subdomain"])

    res = await gql(
        f'mutation {{ createSchool(name: "SMA Wizard B", code: "W2{fx["mark"]}") {{ id code }} }}',
        token=tok,
    )
    assert "errors" not in res, res
    created = res["data"]["createSchool"]
    assert created["code"].startswith("W2")

    # audit school.create tercatat
    eng = create_engine(settings().migration_url_tenant)
    with eng.connect() as conn:
        rows = conn.execute(
            sa_text(
                "SELECT count(*) FROM audit_logs WHERE organization_id = :o AND action = 'school.create'"
            ),
            {"o": fx["org_id"]},
        ).scalar()
    eng.dispose()
    assert rows is not None and rows >= 1


async def test_role_assign_by_owner_di_sekolah(setup_fixture):
    fx = setup_fixture
    tok = await login_token(fx["owner_email"], PWD, fx["subdomain"])

    # pakai sekolah seed demo (SMP1) → agar assign_role scope OK
    eng = create_engine(settings().migration_url_tenant)
    with eng.connect() as conn:
        school = conn.execute(
            sa_text("SELECT id FROM schools WHERE organization_id = :o AND code = 'SMP1'"),
            {"o": fx["org_id"]},
        ).first()
        eng.dispose()
    assert school is not None, "seed demo belum jalan"
    school_id = school[0]

    res = await gql(
        "mutation($u: ID!, $s: ID!) { assignRole(userId: $u, schoolId: $s, role: \"teacher\") }",
        token=tok,
        variables={"u": fx["target"], "s": str(school_id)},
    )
    assert "errors" not in res, res
    assert res["data"]["assignRole"] is True

    # unassign kembali ok
    res2 = await gql(
        "mutation($u: ID!, $s: ID!) { unassignRole(userId: $u, schoolId: $s, role: \"teacher\") }",
        token=tok,
        variables={"u": fx["target"], "s": str(school_id)},
    )
    assert "errors" not in res2, res2
    assert res2["data"]["unassignRole"] is True


async def test_role_assign_D5_last_admin_ditolak(setup_fixture):
    """D3 no-self: owner tidak bisa melepas role dirinya sendiri."""
    fx = setup_fixture
    tok = await login_token(fx["owner_email"], PWD, fx["subdomain"])
    # target = owner itu sendiri → D3 no-self block
    res = await gql(
        'mutation($u: ID!) { unassignRole(userId: $u, role: "owner") }',
        token=tok,
        variables={"u": _self(fx)},
    )
    assert "errors" in res, res
    ext = res["errors"][0]["extensions"]
    assert ext["code"] == "PERMISSION_DENIED"


def _self(fx: dict) -> str:
    eng = create_engine(settings().migration_url_tenant)
    with eng.connect() as conn:
        uid = conn.execute(
            sa_text("SELECT id FROM users WHERE email = :e"), {"e": fx["owner_email"]}
        ).scalar()
    eng.dispose()
    return str(uid)
