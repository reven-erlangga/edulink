"""Dry-run insiden (Fase 1A): containment token bocor + suspend tenant + restorasi.

Skenario: token pengguna uji dianggap bocor → cabut semua sesi (refresh mati),
suspend tenant di katalog → login ditolak TENANT_SUSPENDED, lalu pulihkan.
Berjalan di DB uji; status katalog demo dipulihkan di finally.
"""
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
PWD = "incident-drill-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str, password: str = PWD) -> dict:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken refreshToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_incident_drill_containment_suspend_restore():
    tenant_engine = create_engine(settings().migration_url_tenant)
    plat_engine = create_engine(settings().migration_url_platform)
    m = uuid.uuid4().hex[:8]
    uid = uuid.uuid4()
    org_id = None
    try:
        with tenant_engine.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with tenant_engine.begin() as conn:
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": uid, "o": org_id, "e": f"drill-{m}@test.local", "p": ph.hash(PWD), "n": "Drill"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": uid})

        # 1) Deteksi: token drill valid
        pair = await _login(subdomain, f"drill-{m}@test.local")
        me = await _gql("query{ me { userId } }", pair["accessToken"])
        assert me["data"]["me"]["userId"] == str(uid), me

        # 2) Containment: cabut semua sesi → refresh token mati
        rev = await _gql("mutation{ revokeAllSessions }", pair["accessToken"])
        assert rev["data"]["revokeAllSessions"] is True, rev
        refreshed = await _gql(
            "mutation($r:String!,$sd:String){ authRefresh(refreshToken:$r,subdomain:$sd){ accessToken } }",
            variables={"r": pair["refreshToken"], "sd": subdomain},
        )
        assert refreshed["errors"], refreshed

        # 3) Suspend tenant di katalog → login baru ditolak
        with plat_engine.begin() as conn:
            conn.execute(sa_text("UPDATE tenants SET status='suspended' WHERE subdomain=:sd"), {"sd": subdomain})
        from app.db.tenant_router import router

        router.catalog.invalidate(str(org_id))
        router.catalog._cache.clear()
        blocked = await _gql(
            "mutation($a:LoginArgs!){ authLogin(args:$a){ accessToken } }",
            variables={"a": {"subdomain": subdomain, "email": f"drill-{m}@test.local", "password": PWD}},
        )
        assert blocked["errors"][0]["extensions"]["code"] == "TENANT_SUSPENDED", blocked

        # 4) Restorasi: aktifkan kembali → login normal lagi
        with plat_engine.begin() as conn:
            conn.execute(sa_text("UPDATE tenants SET status='active' WHERE subdomain=:sd"), {"sd": subdomain})
        router.catalog.invalidate(str(org_id))
        router.catalog._cache.clear()
        pair2 = await _login(subdomain, f"drill-{m}@test.local")
        assert pair2["accessToken"]
    finally:
        if org_id is not None:
            with plat_engine.begin() as conn:
                conn.execute(sa_text("UPDATE tenants SET status='active' WHERE subdomain=:sd"), {"sd": subdomain})
            try:
                from app.db.tenant_router import router

                router.catalog.invalidate(str(org_id))
                router.catalog._cache.clear()
            except Exception:  # noqa: BLE001
                pass
            with tenant_engine.begin() as conn:
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": uid})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": uid})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": uid})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": uid})
        tenant_engine.dispose()
        plat_engine.dispose()
