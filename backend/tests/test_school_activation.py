"""Aktivasi undangan sekolah (portal #2): token valid/kedaluwarsa/hangus, set password owner, nama+logo."""
from __future__ import annotations

import hashlib
import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings

ph = PasswordHasher()
OLD_PWD = "activation-old-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"

# PNG 1x1 transparan
PNG_B64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII="


async def _gql_admin(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/admin/graphql", json=payload, headers=headers)).json()


async def _gql_tenant(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_activate_school_invitation_paths():
    tenant_engine = create_engine(settings().migration_url_tenant)
    plat_engine = create_engine(settings().migration_url_platform)
    m = uuid.uuid4().hex[:8]
    org_id = uuid.uuid4()
    subdomain = f"act{m}"
    owner_id = uuid.uuid4()
    token_plain = f"token-{m}-rahasia"
    token_hash = hashlib.sha256(token_plain.encode()).hexdigest()
    try:
        with tenant_engine.begin() as conn:
            conn.execute(sa_text("INSERT INTO organizations (id, name, slug, subdomain, is_active) VALUES (:i,:n,:s,:sd,true)"),
                         {"i": org_id, "n": "Yayasan Aktivasi Uji", "s": subdomain, "sd": subdomain})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": owner_id, "o": org_id, "e": f"owner@{subdomain}.sch.id", "p": ph.hash(OLD_PWD), "n": "Owner Uji"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": owner_id})
        with plat_engine.begin() as conn:
            conn.execute(sa_text(
                "INSERT INTO tenants (id, subdomain, name, db_name, plan_code, status, owner_email, provisioned_at) "
                "VALUES (:i,:sd,'Yayasan Aktivasi Uji','edulink_tenant','enterprise','active',:e,now())"),
                {"i": org_id, "sd": subdomain, "e": f"owner@{subdomain}.sch.id"})
            conn.execute(sa_text(
                "INSERT INTO school_invitations (id, tenant_id, email, token_hash, expires_at) VALUES "
                "(gen_random_uuid(),:o,:e,:h, now() + interval '1 day')"),
                {"o": org_id, "e": f"owner@{subdomain}.sch.id", "h": token_hash})

        activate = (
            "mutation($t:String!,$p:String!,$n:String,$l:String,$d:Boolean){ activateSchoolInvitation("
            "token:$t,newPassword:$p,schoolName:$n,logoDataUrl:$l,acceptDpa:$d){ organizationId subdomain schoolName } }"
        )

        # Token salah → ditolak
        wrong = await _gql_admin(activate, variables={"t": "salah", "p": "password-baru-1"})
        assert wrong["errors"], wrong

        # Token valid + nama + logo → password owner berubah, branding tersimpan, accepted tercatat
        logo = f"data:image/png;base64,{PNG_B64}"
        ok = await _gql_admin(activate, variables={
            "t": token_plain, "p": "password-baru-1", "n": "Yayasan Aktivasi Final", "l": logo, "d": True,
        })
        assert "errors" not in ok, ok
        assert ok["data"]["activateSchoolInvitation"]["schoolName"] == "Yayasan Aktivasi Final"

        # Password lama gagal, password baru berhasil (login tenant)
        old_login = await _gql_tenant(
            "mutation($a:LoginArgs!){ authLogin(args:$a){ accessToken } }",
            variables={"a": {"subdomain": subdomain, "email": f"owner@{subdomain}.sch.id", "password": OLD_PWD}},
        )
        assert old_login.get("errors"), old_login
        new_login = await _gql_tenant(
            "mutation($a:LoginArgs!){ authLogin(args:$a){ accessToken } }",
            variables={"a": {"subdomain": subdomain, "email": f"owner@{subdomain}.sch.id", "password": "password-baru-1"}},
        )
        assert new_login["data"]["authLogin"]["accessToken"], new_login

        with tenant_engine.connect() as conn:
            org = conn.execute(sa_text("SELECT name, branding FROM organizations WHERE id = :o"), {"o": org_id}).mappings().first()
            assert org["name"] == "Yayasan Aktivasi Final"
            assert "/media/object/logos/" in (org["branding"] or {}).get("logo_url", ""), org
            acc = conn.execute(
                sa_text("SELECT dpa_version, document_hash FROM dpa_acceptances WHERE organization_id = :o"), {"o": org_id}
            ).mappings().first()
            assert acc is not None and len(acc["document_hash"]) == 64, acc

        # Token yang sama tidak bisa dipakai dua kali
        reuse = await _gql_admin(activate, variables={"t": token_plain, "p": "password-lain-2"})
        assert reuse["errors"], reuse

        # Token kedaluwarsa & hangus (revoked) ditolak
        expired_hash = hashlib.sha256(b"expired-token").hexdigest()
        revoked_hash = hashlib.sha256(b"revoked-token").hexdigest()
        with plat_engine.begin() as conn:
            conn.execute(sa_text(
                "INSERT INTO school_invitations (id, tenant_id, email, token_hash, expires_at) VALUES "
                "(gen_random_uuid(),:o,:e,:h, now() - interval '1 hour')"),
                {"o": org_id, "e": f"owner@{subdomain}.sch.id", "h": expired_hash})
            conn.execute(sa_text(
                "INSERT INTO school_invitations (id, tenant_id, email, token_hash, expires_at, revoked_at) VALUES "
                "(gen_random_uuid(),:o,:e,:h, now() + interval '1 day', now())"),
                {"o": org_id, "e": f"owner@{subdomain}.sch.id", "h": revoked_hash})
        for raw in ("expired-token", "revoked-token"):
            res = await _gql_admin(activate, variables={"t": raw, "p": "password-baru-9"})
            assert res["errors"], (raw, res)
    finally:
        with plat_engine.begin() as conn:
            conn.execute(sa_text("DELETE FROM school_invitations WHERE tenant_id = :o"), {"o": org_id})
            conn.execute(sa_text("DELETE FROM tenants WHERE id = :o"), {"o": org_id})
        with tenant_engine.begin() as conn:
            conn.execute(sa_text("DELETE FROM dpa_acceptances WHERE organization_id = :o"), {"o": org_id})
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": owner_id})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": owner_id})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": owner_id})
            conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": owner_id})
            conn.execute(sa_text("DELETE FROM organizations WHERE id = :o"), {"o": org_id})
        tenant_engine.dispose()
        plat_engine.dispose()
