"""Fase E (1A): consentOverview — daftar consent_records per sekolah untuk admin."""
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
PWD = "fase-e-consent-secret"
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


def test_schema_has_consent_overview():
    from app.api.graphql.tenant import _schema

    sdl = _schema.as_str()
    for field in ("consentOverview", "activePolicies", "ConsentRecord", "ConsentSchoolStatus"):
        assert field in sdl, field


Q = """query($s: ID) { consentOverview(schoolId: $s) {
  totalRecords
  activePolicies { consentType policyVersion recordCount latestAcceptedAt }
  schools { schoolId schoolName consented policyVersion acceptedAt recordCount }
  records { id schoolId schoolName userName studentName consentType policyVersion acceptedAt }
} }"""


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_consent_overview_school_and_guardian_records():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "school2", "stu1", "u_owner", "u_parent", "u_teacher")}
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            for skey, code in (("school", f"E{m}"), ("school2", f"F{m}")):
                conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                             {"i": ids[skey], "o": org_id, "n": f"Consent School {code}", "c": code})
            for key, email, role, sid in [
                ("u_owner", f"c-{m}@test.local", "owner", None),
                ("u_parent", f"p-{m}@test.local", "parent", None),
                ("u_teacher", f"t-{m}@test.local", "teacher", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": f"User {key}"})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(
                sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name) VALUES (:i,:o,:s,:n,:f)"),
                {"i": ids["stu1"], "o": org_id, "s": ids["school"], "n": f"C{m}1", "f": "Anak Consent"},
            )
            # consent suara tingkat sekolah (via mutation resmi) + consent wali (school_id NULL, via siswa)
            conn.execute(sa_text(
                "INSERT INTO consent_records (id, organization_id, school_id, user_id, consent_type, policy_version) "
                "VALUES (gen_random_uuid(),:o,:s,:u,'attendance_voice_policy','v1')"),
                {"o": org_id, "s": ids["school"], "u": ids["u_owner"]})
            conn.execute(sa_text(
                "INSERT INTO consent_records (id, organization_id, user_id, student_id, consent_type, policy_version) "
                "VALUES (gen_random_uuid(),:o,:u,:st,'parental_consent','v2')"),
                {"o": org_id, "u": ids["u_parent"], "st": ids["stu1"]})
            # record tak terikat (recordConsent generik) — hanya tampil di tampilan semua sekolah
            conn.execute(sa_text(
                "INSERT INTO consent_records (id, organization_id, user_id, consent_type, policy_version) "
                "VALUES (gen_random_uuid(),:o,:u,'parental_consent','v2')"),
                {"o": org_id, "u": ids["u_parent"]})
        tok = await _login(subdomain, f"c-{m}@test.local")
        guru_tok = await _login(subdomain, f"t-{m}@test.local")

        res = await _gql("query($s:ID!){ consentOverview(schoolId:$s){ totalRecords activePolicies{consentType policyVersion recordCount} schools{schoolName consented policyVersion recordCount} records{schoolName userName studentName consentType policyVersion} } }",
                         tok, {"s": str(ids["school"])})
        assert "errors" not in res, res
        data = res["data"]["consentOverview"]
        assert data["totalRecords"] == 2
        assert {p["consentType"] for p in data["activePolicies"]} == {"attendance_voice_policy", "parental_consent"}
        assert data["schools"][0]["consented"] is True and data["schools"][0]["recordCount"] == 2
        assert {r["consentType"] for r in data["records"]} == {"attendance_voice_policy", "parental_consent"}
        assert all(r["schoolName"] == data["schools"][0]["schoolName"] for r in data["records"])

        # sekolah kedua (scope owner org) tampil belum consent, tanpa record sekolah pertama
        res2 = await _gql("query($s:ID!){ consentOverview(schoolId:$s){ totalRecords schools{consented recordCount} } }",
                          tok, {"s": str(ids["school2"])})
        assert res2["data"]["consentOverview"]["totalRecords"] == 0
        assert res2["data"]["consentOverview"]["schools"][0]["consented"] is False

        # tanpa filter sekolah: record tak terikat ikut tampil (3), yang terikat tetap 2 per sekolah di atas
        res_all = await _gql("query{ consentOverview { totalRecords } }", tok)
        assert res_all["data"]["consentOverview"]["totalRecords"] >= 3, res_all  # DB demo punya record lama

        # guru tanpa SCHOOL_CONFIG_UPDATE ditolak; sekolah di luar scope ditolak
        denied = await _gql(Q, guru_tok, {"s": str(ids["school"])})
        assert denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
    finally:
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM consent_records WHERE organization_id = :o AND (school_id IN (:a,:b) OR student_id = :st OR user_id = :up)"),
                         {"o": org_id, "a": ids["school"], "b": ids["school2"], "st": ids["stu1"], "up": ids["u_parent"]})
            conn.execute(sa_text("DELETE FROM students WHERE id = :i"), {"i": ids["stu1"]})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_parent", "u_teacher")]})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_parent", "u_teacher")]})
            conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_parent", "u_teacher")]})
            conn.execute(sa_text("DELETE FROM schools WHERE id IN (:a,:b)"), {"a": ids["school"], "b": ids["school2"]})
        owner.dispose()
