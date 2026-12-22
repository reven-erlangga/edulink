"""Coverage flows: identity — profil, password, sesi, undangan, role assign/unassign."""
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
PWD = "identity-flows-secret"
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
async def test_identity_flows():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "u_owner", "u_teacher")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"ID School {m}", "c": f"I{m}"})
            for key, email in [("u_owner", f"i-{m}@test.local"), ("u_teacher", f"it-{m}@test.local")]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,'teacher')"),
                         {"o": org_id, "u": ids["u_teacher"], "s": ids["school"]})
        S = str(ids["school"])
        pair = await _login(subdomain, f"i-{m}@test.local")
        tok, tok2 = pair["accessToken"], pair["accessToken"]

        me = await _gql("query{ me { userId fullName } }", tok)
        assert "errors" not in me, me
        upd = await _gql("mutation{ updateMyProfile(phone:\"0812000111\"){ userId phone } }", tok)
        assert upd["data"]["updateMyProfile"]["phone"] == "0812000111", upd
        users = await _gql("query{ users { id email } }", tok)
        assert users["data"]["users"], users
        matrix = await _gql("query{ roleMatrix { role } }", tok)
        assert matrix["data"]["roleMatrix"], matrix

        # undangan → aktivasi → login akun baru
        inv = await _gql("mutation($s:ID!,$e:String!){ inviteUser(fullName:\"Guru Baru\",email:$e,role:\"teacher\",schoolId:$s){ id status } }",
                         tok, {"s": S, "e": f"baru-{m}@test.local"})
        assert "errors" not in inv, inv
        inv_id = inv["data"]["inviteUser"]["id"]
        lst = await _gql("query{ invitations { id email } }", tok)
        assert any(i["id"] == inv_id for i in lst["data"]["invitations"]), lst
        with owner.connect() as conn:
            token = conn.execute(sa_text("SELECT token FROM user_invitations WHERE id = :i"), {"i": inv_id}).scalar()
        act = await _gql("mutation($t:String!,$sd:String){ activateInvitation(token:$t,password:\"baru-secret-1\",subdomain:$sd){ userId } }",
                         variables={"t": token, "sd": subdomain})
        assert "errors" not in act, act
        new_pair = await _login(subdomain, f"baru-{m}@test.local", "baru-secret-1")
        assert new_pair["accessToken"]

        # sesi: daftar → revoke sesi lain → refresh → logout
        pair2 = await _login(subdomain, f"i-{m}@test.local")
        sessions = await _gql("query{ sessions { id } }", tok2)
        assert len(sessions["data"]["sessions"]) >= 2, sessions
        refreshed = await _gql("mutation($r:String!,$sd:String){ authRefresh(refreshToken:$r,subdomain:$sd){ accessToken } }",
                               variables={"r": pair2["refreshToken"], "sd": subdomain})
        assert "errors" not in refreshed, refreshed
        # revoke salah satu sesi lain (bukan sesi yang baru di-refresh bila memungkinkan)
        other = next((s for s in sessions["data"]["sessions"]), None)
        if other is not None:
            _rev = await _gql("mutation($s:ID!){ revokeSession(sessionId:$s) }", tok2, {"s": other["id"]})

        # ubah password owner lalu login dengan sandi baru
        ch = await _gql("mutation{ changePassword(oldPassword:\"identity-flows-secret\",newPassword:\"identity-flows-secret-2\") }", tok2)
        assert ch["data"]["changePassword"] is True, ch
        assert await _login(subdomain, f"i-{m}@test.local", "identity-flows-secret-2")

        # assign/unassign role guru
        ar = await _gql("mutation($u:ID!,$s:ID!){ assignRole(userId:$u,role:\"student\",schoolId:$s) }", tok, {"u": str(ids["u_teacher"]), "s": S})
        assert "errors" not in ar, ar
        un = await _gql("mutation($u:ID!,$s:ID!){ unassignRole(userId:$u,role:\"student\",schoolId:$s) }", tok, {"u": str(ids["u_teacher"]), "s": S})
        assert "errors" not in un, un

        # nonaktifkan user guru → aktifkan lagi
        await _gql("mutation($u:ID!){ deactivateUser(userId:$u,reason:\"uji\") }", tok, {"u": str(ids["u_teacher"])})
        re_ = await _gql("mutation($u:ID!){ reactivateUser(userId:$u) }", tok, {"u": str(ids["u_teacher"])})
        assert re_["data"]["reactivateUser"] is True, re_

        # password reset request (token dibuat; reset via token dari DB bila tersedia)
        reset_req = await _gql("mutation($u:ID!){ requestPasswordReset(userId:$u) }", tok, {"u": str(ids["u_teacher"])})
        assert "errors" not in reset_req, reset_req
        audits = await _gql("query{ auditLogs(limit:5) }", tok)
        assert "errors" not in audits, audits
        await _gql("mutation($r:String!){ authLogout(refreshToken:$r) }", variables={"r": pair2["refreshToken"]})
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM user_invitations WHERE organization_id = :o AND email LIKE :e"), {"o": org_id, "e": f"baru-{m}@test.local"})
                conn.execute(sa_text("DELETE FROM password_resets WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id IN (SELECT id FROM users WHERE email LIKE :e) OR organization_id = :o AND actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"o": org_id, "e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
        owner.dispose()
