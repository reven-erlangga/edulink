"""Coverage extras: school_settings (config/geofence) + identity (invitation/import/reset)."""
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
PWD = "extras-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str, password: str = PWD) -> str:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_settings_and_identity_extras():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "u_owner", "u_teacher")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"EX School {m}", "c": f"E{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A EX')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            for key, email, role, sid in [
                ("u_owner", f"x-{m}@test.local", "owner", None),
                ("u_teacher", f"xt-{m}@test.local", "teacher", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
        tok = await _login(subdomain, f"x-{m}@test.local")
        S, _AY, C = str(ids["school"]), str(ids["ay"]), str(ids["class"])

        # --- school_settings
        cfgs = await _gql("query($s:ID){ configSettings(schoolId:$s){ key valueJson } }", tok, {"s": S})
        assert cfgs["data"]["configSettings"], cfgs
        key = next((c["key"] for c in cfgs["data"]["configSettings"] if c["key"] == "attendance.voice_enabled"), "attendance.voice_enabled")
        setc = await _gql("mutation($k:String!,$v:String!,$s:ID!){ setConfigSetting(key:$k,valueJson:$v,scopeType:\"school\",schoolId:$s){ key valueJson } }",
                          tok, {"k": key, "v": "true", "s": S})
        assert "errors" not in setc, setc
        geo = await _gql("query($s:ID!){ attendanceGeofenceSettings(schoolId:$s){ schoolName classes { classId } } }", tok, {"s": S})
        assert "errors" not in geo, geo
        setgeo = await _gql("mutation($s:ID!){ setSchoolGeofence(schoolId:$s,latitude:-6.2,longitude:106.8,radiusM:200){ schoolName radiusM } }", tok, {"s": S})
        assert "errors" not in setgeo, setgeo
        setcls = await _gql("mutation($c:ID!){ setClassGeofence(classId:$c,roomName:\"Lab\",latitude:-6.21,longitude:106.81,radiusM:100){ className roomName } }", tok, {"c": C})
        assert "errors" not in setcls, setcls
        cons2 = await _gql("mutation($ct:String!,$pv:String!){ recordConsent(consentType:$ct,policyVersion:$pv) }", tok, {"ct": "attendance_voice_policy", "pv": "v1"})
        assert cons2["data"]["recordConsent"] is True, cons2
        cons3 = await _gql("mutation($s:ID!){ recordSchoolConsent(schoolId:$s,policyVersion:\"v1\"){ consented } }", tok, {"s": S})
        assert cons3["data"]["recordSchoolConsent"]["consented"] is True, cons3

        # --- identity extras: invitation resend/cancel, importUsers, reset password
        inv = await _gql("mutation($s:ID!,$e:String!){ inviteUser(fullName:\"Calon Guru\",email:$e,role:\"teacher\",schoolId:$s){ id } }",
                         tok, {"s": S, "e": f"calon-{m}@test.local"})
        assert "errors" not in inv, inv
        inv_id = inv["data"]["inviteUser"]["id"]
        resend = await _gql("mutation($i:ID!){ resendInvitation(invitationId:$i) }", tok, {"i": inv_id})
        assert resend.get("data"), resend
        cancel = await _gql("mutation($i:ID!){ cancelInvitation(invitationId:$i) }", tok, {"i": inv_id})
        assert cancel.get("data"), cancel
        imp = await _gql("mutation($r:[ImportUserInput!]!){ importUsers(records:$r){ created } }",
                         tok, {"r": [{"fullName": "Impor Satu", "email": f"impor-{m}@test.local", "role": "student", "schoolId": S}]})
        assert "errors" not in imp, imp
        upd_user = await _gql("mutation($u:ID!){ updateUser(userId:$u,fullName:\"Guru X\") }", tok, {"u": str(ids["u_teacher"])})
        assert upd_user["data"]["updateUser"] is True, upd_user
        req = await _gql("mutation($u:ID!){ requestPasswordReset(userId:$u) }", tok, {"u": str(ids["u_teacher"])})
        assert "errors" not in req, req
        tok_reset = req["data"]["requestPasswordReset"]
        if tok_reset:
            rst = await _gql("mutation($t:String!,$sd:String){ resetPassword(token:$t,newPassword:\"reset-secret-1\",subdomain:$sd) }",
                             variables={"t": tok_reset, "sd": subdomain})
            assert rst["data"]["resetPassword"] is True, rst
            assert await _login(subdomain, f"xt-{m}@test.local", "reset-secret-1")
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM password_resets WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_invitations WHERE organization_id = :o AND email LIKE :e"), {"o": org_id, "e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM config_overrides WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM consent_records WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
