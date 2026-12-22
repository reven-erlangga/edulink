"""MVP gaps: import .xlsx dry-run, export round-trip, retention purge (plans/06 #2/#9/#13)."""
from __future__ import annotations

import base64
import io
import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings

ph = PasswordHasher()
PWD = "mvp-gaps-secret"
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


def _xlsx_b64(rows: list[list[str]]) -> str:
    import openpyxl

    wb = openpyxl.Workbook()
    ws = wb.active
    for r in rows:
        ws.append(r)
    buf = io.BytesIO()
    wb.save(buf)
    return base64.b64encode(buf.getvalue()).decode()


def test_xlsx_to_csv_text_roundtrip():
    from app.domains.tenant.services import import_engine as eng

    b64 = _xlsx_b64([["NIS", "Nama Lengkap"], ["9001", "Budi Uji"]])
    text = eng.xlsx_to_csv_text(base64.b64decode(b64))
    rep = eng.dry_run(text)
    assert rep.total == 1 and rep.valid == 1, rep


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_xlsx_preview_export_roundtrip_and_retention():
    from app.services.retention import purge_tenant

    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "u_owner")}
    nis = f"RT{m}1"
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"MVP School {m}", "c": f"M{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                         {"i": ids["u_owner"], "o": org_id, "e": f"m-{m}@test.local", "p": ph.hash(PWD), "n": "owner"})
            conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,NULL,'owner')"),
                         {"o": org_id, "u": ids["u_owner"]})
        tok = await _login(subdomain, f"m-{m}@test.local")

        # 1) dry-run dari .xlsx: 1 valid, 1 error baris (NIS duplikat dalam file)
        b64 = _xlsx_b64([
            ["NIS", "Nama Lengkap", "L/P", "Tanggal Lahir"],
            [nis, "Siswa Roundtrip", "L", "12/01/2013"],
            [nis, "Duplikat", "P", "01/02/2013"],
        ])
        prev = await _gql(
            "mutation($f:String!,$n:String){ previewStudentImportFile(fileBase64:$f, filename:$n){ total valid errors{row} validRowsJson } }",
            tok, {"f": b64, "n": "siswa.xlsx"},
        )
        assert "errors" not in prev, prev
        data = prev["data"]["previewStudentImportFile"]
        assert data["total"] == 2 and data["valid"] == 1 and data["errors"][0]["row"] == 3
        assert nis in data["validRowsJson"]

        # 2) confirm → export → preview(export) valid (round-trip)
        conf = await _gql(
            "mutation($rows:[StudentImportRowInput!]!,$s:ID!,$a:ID!){ confirmStudentImport(rows:$rows, schoolId:$s, academicYearId:$a){ created errors{row} } }",
            tok, {"rows": [{"nis": nis, "fullName": "Siswa Roundtrip", "gender": "L", "birthDate": "12/01/2013"}],
                  "s": str(ids["school"]), "a": str(ids["ay"])},
        )
        assert conf["data"]["confirmStudentImport"]["created"] == 1, conf
        exp = await _gql("query($s:ID){ exportStudentsCsv(schoolId:$s) }", tok, {"s": str(ids["school"])})
        csv_text = exp["data"]["exportStudentsCsv"]
        assert nis in csv_text and "Siswa Roundtrip" in csv_text
        # round-trip sejati: hapus siswa asal, preview hasil export harus valid lagi
        with owner.begin() as conn:
            conn.execute(sa_text("UPDATE students SET deleted_at = now() WHERE nis = :n"), {"n": nis})
        prev2 = await _gql("mutation($t:String!){ previewStudentImport(csvText:$t){ total valid } }", tok, {"t": csv_text})
        assert prev2["data"]["previewStudentImport"]["valid"] >= 1, prev2

        # 3) retention: baris lama ter-purge, baris baru aman (dry-run tidak menghapus)
        with owner.begin() as conn:
            conn.execute(sa_text(
                "INSERT INTO user_sessions (id, user_id, refresh_hash, expires_at) VALUES "
                "(gen_random_uuid(), :u, 'old', now() - interval '2 days'), "
                "(gen_random_uuid(), :u, 'fresh', now() + interval '2 days')"),
                {"u": ids["u_owner"]})
        from sqlalchemy.ext.asyncio import create_async_engine

        aengine = create_async_engine(settings().migration_url_tenant)
        try:
            async with aengine.connect() as aconn:
                dry = await purge_tenant(aconn, session_days=0, dry_run=True)
                assert dry["sessions"] == 1
                real = await purge_tenant(aconn, session_days=0)
                assert real["sessions"] == 1
                await aconn.commit()
        finally:
            await aengine.dispose()
    finally:
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM students WHERE organization_id = :o AND nis = :n"), {"o": org_id, "n": nis})
            conn.execute(sa_text("DELETE FROM student_import_jobs WHERE created_by = :u"), {"u": ids["u_owner"]})
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = :u"), {"u": ids["u_owner"]})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["u_owner"]})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["u_owner"]})
            conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["u_owner"]})
            conn.execute(sa_text("DELETE FROM academic_years WHERE id = :i"), {"i": ids["ay"]})
            conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
