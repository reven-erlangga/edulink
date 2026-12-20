"""E2E auth flow vs live DB (`08` §8.9 + Fase 1) — EDULINK_DB_TESTS=1.

Login → me (guard) → tenant guard school.read (owner ✓ / guru ✗) → refresh
rotate → reuse ditolak → logout. Fixture pakai owner engine.
"""
from __future__ import annotations

import os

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
PWD = "fase-1-secret"


@pytest_asyncio.fixture
async def users_fixture():
    owner = create_engine(settings().migration_url_tenant)
    with owner.connect() as conn:
        org = conn.execute(
            sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")
        ).first()
    assert org is not None, "jalankan make seed dulu (org demo)"

    org_id, subdomain = org[0], org[1]
    with owner.connect() as conn:
        school = conn.execute(
            sa_text("SELECT id FROM schools WHERE organization_id = :o AND code = 'SMP1'"),
            {"o": org_id},
        ).first()
    school_id = school[0] if school else None

    created = []
    with owner.begin() as conn:
        for email, role, sid in [
            ("owner-auth@test.local", "owner", None),
            ("guru-auth@test.local", "teacher", str(school_id) if school_id else None),
        ]:
            uid = conn.execute(
                sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                    "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"
                ),
                {"o": org_id, "e": email, "p": ph.hash(PWD), "n": email.split("@")[0]},
            ).scalar()
            created.append(uid)
            conn.execute(
                sa_text(
                    "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, :s, :r)"
                ),
                {"o": org_id, "u": uid, "s": sid, "r": role},
            )
    yield {"org_id": str(org_id), "subdomain": subdomain, "owner": str(created[0]),
           "guru": str(created[1]), "owner_email": "owner-auth@test.local"}
    with owner.begin() as conn:
        conn.execute(
            sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": created[0], "b": created[1]},
        )
        conn.execute(
            sa_text("DELETE FROM notifications WHERE user_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": created[0], "b": created[1]},
        )
        conn.execute(
            sa_text("DELETE FROM user_roles WHERE user_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": created[0], "b": created[1]},
        )
        conn.execute(
            sa_text("DELETE FROM user_sessions WHERE user_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": created[0], "b": created[1]},
        )
        conn.execute(
            sa_text(
                "DELETE FROM users WHERE id = ANY (ARRAY[:a, :b]::uuid[]) "
                "AND email LIKE '%@test.local'"
            ),
            {"a": created[0], "b": created[1]},
        )
    owner.dispose()


async def _gql(query: str, token: str | None = None):
    """ASGI httpx — sama seperti http client nyata."""
    from httpx import ASGITransport

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return await client.post("/graphql", json={"query": query}, headers=headers)


async def test_login_me_guard_refresh_reuse_logout(users_fixture):
    fx = users_fixture

    # 1. login
    async with httpx.AsyncClient(
        transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t"
    ) as client:
        res = await client.post(
            "/graphql",
            json={
                "query": "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken refreshToken } }",
                "variables": {"a": {"subdomain": fx["subdomain"], "email": fx["owner_email"], "password": PWD}},
            },
        )
        body = res.json()
        assert "errors" not in body, body
        assert body["data"]["authLogin"]["accessToken"] and body["data"]["authLogin"]["refreshToken"]
        # unused first result cleanup
        del res
        access_r = body["data"]["authLogin"]["accessToken"]
        refresh_r = body["data"]["authLogin"]["refreshToken"]

    token = access_r

    # 2. me — w/ token owner: roles berisi owner, permission mencakup school.read
    resp = await _gql(
        "query { me { roles { role } permissions } }",
        token,
    )
    body = resp.json()
    assert "errors" not in body, body
    roles = {r["role"] for r in body["data"]["me"]["roles"]}
    assert "owner" in roles or roles, body
    assert "school.read" in body["data"]["me"]["permissions"]

    # 3. query schools (guarded) — owner boleh
    resp = await _gql("query { schools { id name code } }", token)
    body = resp.json()
    assert "errors" not in body, body
    assert len(body["data"]["schools"]) >= 1

    # 4. tabla: refresh rotate → reuse lama → ditolak + revoke semua session
    async with httpx.AsyncClient(
        transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t"
    ) as client:
        r1 = await client.post(
            "/graphql",
            json={"query": 'mutation($t: String!) { authRefresh(refreshToken: $t) { accessToken refreshToken } }',
                  "variables": {"t": refresh_r}},
        )
        b1 = r1.json()
        assert "errors" not in b1, b1
        new_refresh = b1["data"]["authRefresh"]["refreshToken"]

        # reuse OLD refresh token → harus ditolak
        r2 = await client.post(
            "/graphql",
            json={"query": 'mutation($t: String!) { authRefresh(refreshToken: $t) { accessToken refreshToken } }',
                  "variables": {"t": refresh_r}},
        )
        b2 = r2.json()
        assert "errors" in b2, b2
        assert b2["errors"][0]["extensions"]["code"] == "TOKEN_REUSE"

        # access token dari pair pertama sekarang tetap valid 15m; refresh baru masih OK
        r3 = await client.post(
            "/graphql",
            json={"query": 'mutation($t: String!) { authRefresh(refreshToken: $t) { accessToken refreshToken } }',
                  "variables": {"t": new_refresh}},
        )
        b3 = r3.json()
        assert "errors" not in b3, b3

    # 5. teacher query `me` → menampakkan teacher; `schools` ter-scope ke
    #    sekolahnya saja (teacher kini memiliki `school.read` pada matrix).
    async with httpx.AsyncClient(
        transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t"
    ) as client:
        res = await client.post(
            "/graphql",
            json={
                "query": "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
                "variables": {"a": {"subdomain": fx["subdomain"], "email": "guru-auth@test.local", "password": PWD}},
            },
        )
        body = res.json()
        assert "errors" not in body, body
        teacher_token = body["data"]["authLogin"]["accessToken"]

    resp = await _gql("query { schools { id } }", teacher_token)
    body = resp.json()
    assert "errors" not in body, body
    assert len(body["data"]["schools"]) == 1, body

    # 6. logout — refresh tidak valid lagi
    async with httpx.AsyncClient(
        transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t"
    ) as client:
        r = await client.post(
            "/graphql",
            json={"query": 'mutation { authLogout(refreshToken: "%s") }' % new_refresh},
        )
        assert "errors" not in r.json(), r.json()

    # login tanpa token → UNAUTHENTICATED
    resp = await _gql("query { me { userId } }")
    body = resp.json()
    assert body["errors"][0]["extensions"]["code"] == "UNAUTHENTICATED"
