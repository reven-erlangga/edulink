"""Logo yayasan: mutasi branding + logoUrl di tenantBySubdomain publik."""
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
PWD = "org-branding-secret"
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


def test_schema_has_org_branding():
    from app.api.graphql.tenant import _schema

    sdl = _schema.as_str()
    assert "updateOrganizationBranding" in sdl
    assert "logoUrl" in sdl


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_update_branding_and_public_summary():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("u_owner", "u_teacher")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
            old_logo = conn.execute(
                sa_text("SELECT branding->>'logo_url' FROM organizations WHERE id = :o"), {"o": org_id}
            ).scalar()
        with owner.begin() as conn:
            school_id = conn.execute(sa_text("SELECT id FROM schools WHERE organization_id = :o LIMIT 1"), {"o": org_id}).scalar()
            for key, email, role in [
                ("u_owner", f"b-{m}@test.local", "owner"),
                ("u_teacher", f"bt-{m}@test.local", "teacher"),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": None if role == "owner" else school_id, "r": role})
        tok = await _login(subdomain, f"b-{m}@test.local")
        guru_tok = await _login(subdomain, f"bt-{m}@test.local")
        url = f"http://localhost:8100/media/object/logos/test-{m}.png"

        denied = await _gql("mutation($u:String!){ updateOrganizationBranding(logoUrl:$u) }", guru_tok, {"u": url})
        assert denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        bad = await _gql("mutation($u:String!){ updateOrganizationBranding(logoUrl:$u) }", tok, {"u": "bukan-url"})
        assert bad["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        ok = await _gql("mutation($u:String!){ updateOrganizationBranding(logoUrl:$u) }", tok, {"u": url})
        assert ok["data"]["updateOrganizationBranding"] is True, ok

        pub = await _gql("query($s:String!){ tenantBySubdomain(subdomain:$s){ logoUrl } }", variables={"s": subdomain})
        assert pub["data"]["tenantBySubdomain"]["logoUrl"] == url, pub
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                if old_logo is None:
                    conn.execute(sa_text("UPDATE organizations SET branding = branding - 'logo_url' WHERE id = :o"), {"o": org_id})
                else:
                    conn.execute(sa_text("UPDATE organizations SET branding = COALESCE(branding,'{}'::jsonb) || jsonb_build_object('logo_url', CAST(:u AS text)) WHERE id = :o"),
                                 {"o": org_id, "u": old_logo})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": [ids[k] for k in ids]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ids]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ids]})
                conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ids]})
        owner.dispose()
