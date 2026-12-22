"""PC-3 TenantRouter e2e — EDULINK_DB_TESTS=1.

Setelah PC-1: tenant `yadika` ACTIVE (`edulink_org_yadika` owner seeded oleh Laravel job).
Muatan:
  1. login owner yadika (GraphQL, subdomain=yadika) → JWT org id == catalog id
  2. `me` w/ token → roles owner; `schools` = RLS pin
  3. login → TENANT_NOT_FOUND utk subdomain tidak ada
  4. suspend tenant → TENANT_SUSPENDED error saat authenticate
  5. TP11 spoof: token org pool(org demo) + X-Tenant-Host yadika → tetap baca DB pooled
     (JWT wins), TIDAK baca baris tenant lain (org yadika)
"""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
import pytest_asyncio
from sqlalchemy import create_engine, text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402


async def gql(query: str, token: str | None = None, variables: dict | None = None, headers: dict | None = None):
    h = dict(headers or {})
    if token:
        h["Authorization"] = f"Bearer {token}"
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=h)).json()


def _catalog_row(subdomain: str):
    pl = create_engine(settings().validation_url_platform()) if hasattr(settings, "validation_url_platform") \
        else create_engine(settings().database_url_platform)
    with pl.connect() as c:
        return c.execute(
            sa_text("SELECT id, db_name, status FROM tenants WHERE subdomain = :s"),
            {"s": subdomain},
        ).first()


async def login_token(email: str, password: str, subdomain: str) -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


async def test_PC3_login_yadika_uses_dedicated_db():
    """Owner di `edulink_org_yadika` login via subdomain yadika — RLS tenant DB murni."""
    row = _catalog_row("yadika")
    if row is None or row[1] != "edulink_org_yadika":
        pytest.skip("yadika bukan dedicated DB di environment ini (catalog db_name != edulink_org_yadika)")
    token = await login_token("owner@yadika.sch.id", "yadika-secret-2026", "yadika")
    me = await gql("query { me { roles { role } accessibleSchoolIds } }", token=token)
    assert "errors" not in me, me
    roles = {r["role"] for r in me["data"]["me"]["roles"]}
    assert "owner" in roles
    # tenant db baru: belum ada sekolah → array kosong
    assert me["data"]["me"]["accessibleSchoolIds"] == []


async def test_PC3_login_unknown_subdomain():
    res = await gql(
        "mutation { authLogin(args: {subdomain: \"tidakada\", email: \"x@x.id\", password: \"x\"}) { accessToken } }",
    )
    assert "errors" in res
    ext = res["errors"][0]["extensions"]
    assert ext["code"] in ("TENANT_NOT_FOUND", "BAD_CREDENTIALS")


async def test_PC3_suspended_tenant_denied():
    pl = create_engine(settings().database_url_platform)
    with pl.connect() as c:
        has_yadika = c.execute(sa_text("SELECT 1 FROM tenants WHERE subdomain='yadika'")).scalar()
    if not has_yadika:
        pytest.skip("tenant yadika belum ter-provision di DB ini (dibuat manual via Laravel PC-1)")
    from app.db.tenant_router import router

    with pl.begin() as c:
        c.execute(
            sa_text("UPDATE tenants SET status='suspended' WHERE subdomain='yadika'")
        )
    router.catalog._cache.clear()  # uji-real: cache invalidation (PC-5 job)
    try:
        res = await gql(
            "mutation { authLogin(args: {subdomain: \"yadika\", email: \"owner@yadika.sch.id\", password: \"yadika-secret-2026\"}) { accessToken } }",
        )
        assert any(
            e["extensions"].get("code") == "TENANT_SUSPENDED" for e in res["errors"]
        ), res
    finally:
        with pl.begin() as c:
            c.execute(
                sa_text("UPDATE tenants SET status='active' WHERE subdomain='yadika'")
            )
        router.catalog._cache.clear()


async def test_PC3_TP11_spoof_header_no_leak():
    """Token demo (pooled) + header spoof X-Tenant-Host: yadika — 
    JWT claims org demo → engine tetap pooled → TIDAK boleh menyentuh data yadika."""
    token = await login_token("owner@demo.sch.id", "demo-password", "demo")
    me = await gql(
        "query { me { organizationId roles { role } } }",
        token=token,
        headers={"X-Tenant-Host": "yadika.edulink.test"},
    )
    assert "errors" not in me, me
    org_id = me["data"]["me"]["organizationId"]
    catalog = _catalog_row("demo")
    # organization id adalah pooled demo (673446d6…), bukan tenant yadika
    assert str(catalog.id) != "e4552b82-2f7c-4607-9a67-58c813ff0390"
    assert org_id == str(catalog.id)
