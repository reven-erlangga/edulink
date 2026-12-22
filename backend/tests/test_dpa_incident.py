"""DPA elektronik + notifikasi insiden (Fase 1A #11): accept → status → notify → terkirim."""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings

ph = PasswordHasher()
PWD = "dpa-incident-secret"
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


def test_schema_has_dpa_fields():
    from app.api.graphql.tenant import _schema

    sdl = _schema.as_str()
    for f in ("dpaStatus", "acceptDpa", "notifySecurityIncident", "DpaStatus"):
        assert f in sdl, f


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_dpa_acceptance_and_incident_notification():
    owner = create_engine(settings().migration_url_tenant)
    plat = create_engine(settings().migration_url_platform)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "u_owner", "u_teacher")}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
            had_dpa = conn.execute(sa_text("SELECT 1 FROM dpa_acceptances WHERE organization_id = :o"), {"o": org_id}).scalar()
        if had_dpa:
            pytest.skip("org demo sudah pernah menerima DPA — acceptance test harus di org bersih")
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"DPA School {m}", "c": f"D{m}"})
            for key, email, role, sid in [
                ("u_owner", f"d-{m}@test.local", "owner", None),
                ("u_teacher", f"dt-{m}@test.local", "teacher", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
        tok_owner = await _login(subdomain, f"d-{m}@test.local")
        tok_teacher = await _login(subdomain, f"dt-{m}@test.local")

        st0 = await _gql("query{ dpaStatus { accepted version documentHash } }", tok_owner)
        assert st0["data"]["dpaStatus"]["accepted"] is False, st0
        version = st0["data"]["dpaStatus"]["version"]
        doc_hash = st0["data"]["dpaStatus"]["documentHash"]

        denied = await _gql("mutation($v:String!){ acceptDpa(version:$v){ accepted } }", tok_teacher, {"v": version})
        assert denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED", denied

        bad_version = await _gql("mutation($v:String!){ acceptDpa(version:$v){ accepted } }", tok_owner, {"v": "9.9"})
        assert bad_version["errors"][0]["extensions"]["code"] == "BAD_REQUEST", bad_version

        acc = await _gql("mutation($v:String!){ acceptDpa(version:$v){ accepted documentHash } }", tok_owner, {"v": version})
        assert acc["data"]["acceptDpa"]["accepted"] is True, acc
        assert acc["data"]["acceptDpa"]["documentHash"] == doc_hash

        st1 = await _gql("query{ dpaStatus { accepted acceptedAt acceptedByName } }", tok_owner)
        assert st1["data"]["dpaStatus"]["accepted"] is True, st1
        assert st1["data"]["dpaStatus"]["acceptedByName"]

        # Notifikasi insiden: hanya admin; terkirim ke owner (dan admin lain org)
        denied2 = await _gql("mutation{ notifySecurityIncident(title:\"Uji\",body:\"isi\") }", tok_teacher)
        assert denied2["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED", denied2
        sent = await _gql("mutation($s:ID!){ notifySecurityIncident(schoolId:$s,title:\"Insiden uji\",body:\"Dry-run: tidak ada dampak.\") }",
                          tok_owner, {"s": str(ids["school"])})
        assert sent["data"]["notifySecurityIncident"] >= 1, sent

        notifs = await _gql("query{ notifications { title category } }", tok_owner)
        assert any(n["title"] == "Insiden uji" for n in notifs["data"]["notifications"]), notifs

        with owner.connect() as conn:
            audit = conn.execute(sa_text("SELECT action FROM audit_logs WHERE actor_user_id = :u AND action LIKE 'incident.%'"), {"u": ids["u_owner"]}).fetchall()
            assert audit, "audit incident.notified harus tercatat"
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM dpa_acceptances WHERE organization_id = :o"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM notifications WHERE organization_id = :o AND title = 'Insiden uji'"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email LIKE :e)"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM users WHERE email LIKE :e"), {"e": f"%{m}@test.local"})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
            with plat.begin() as conn:
                conn.execute(sa_text("DELETE FROM product_events WHERE organization_id = :o AND event = 'incident.notified'"), {"o": org_id})
        owner.dispose()
        plat.dispose()
