"""Fase 0 presensi otomatis (plans/31): config effective + bounds, mutation config,
migrasi 0024 (geofence/checkin) + RLS attendance_checkins.

Unit test selalu jalan; test DB di-gate EDULINK_DB_TESTS=1.
"""
from __future__ import annotations

import json
import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings
from app.core.permissions import Permission
from app.services.config import ConfigError, _coerce, resolve_registry_row


# ---------------------------------------------------------------------------
# Pure unit — config resolution + validasi
# ---------------------------------------------------------------------------
def test_resolve_registry_row_layering_and_bounds():
    reg = {"value_type": "int", "default_value": 20, "allowed_values": None,
           "min_value": 10, "max_value": 60}
    ctx = {"organization_id": "o1", "school_id": "s1"}
    assert resolve_registry_row(reg, [], ctx) == (20, "default")
    assert resolve_registry_row(reg, [("organization", "o1", 25)], ctx) == (25, "organization")
    assert resolve_registry_row(
        reg, [("organization", "o1", 25), ("school", "s1", 30)], ctx
    ) == (30, "school")
    # Override sekolah lain tidak boleh ikut terbaca
    assert resolve_registry_row(reg, [("school", "s2", 30)], ctx) == (20, "default")

    with pytest.raises(ConfigError):
        _coerce("int", 999, None, 10, 60)
    with pytest.raises(ConfigError):
        _coerce("int", 5, None, 10, 60)

    enum_reg = {"value_type": "enum", "default_value": "hadir",
                "allowed_values": ["hadir", "alpa"], "min_value": None, "max_value": None}
    assert resolve_registry_row(enum_reg, [("school", "s1", "alpa")], ctx) == ("alpa", "school")
    with pytest.raises(ConfigError):
        resolve_registry_row(enum_reg, [("school", "s1", "bolos")], ctx)

    json_reg = {"value_type": "jsonb", "default_value": {"sakit": ["sakit"]},
                "allowed_values": None, "min_value": None, "max_value": None}
    assert resolve_registry_row(json_reg, [("organization", "o1", '{"izin":["izin"]}')], ctx) == (
        {"izin": ["izin"]}, "organization"
    )


def test_schema_has_config_and_fase0_artifacts():
    from app.api.graphql.tenant import _schema
    sdl = _schema.as_str()
    assert "configSettings" in sdl and "setConfigSetting" in sdl
    for field in ("scope scopes allowedValues minValue maxValue valueType label group"):
        assert field in sdl, field
    # Migration 0024 memuat tabel/kolom fondasi
    from pathlib import Path
    mig = (Path(__file__).resolve().parents[1] / "migrations" / "tenant" / "versions" / "0024_attendance_automation.py").read_text()
    for token in ("attendance_checkins", "checkin_enabled", "qr_secret", "geo_lat", "preferred_name", "source"):
        assert token in mig, token


# ---------------------------------------------------------------------------
# DB tests
# ---------------------------------------------------------------------------
DB = os.environ.get("EDULINK_DB_TESTS") == "1"
ph = PasswordHasher()
PWD = "fase0-attendance-secret"
mark = lambda: uuid.uuid4().hex[:8]  # noqa: E731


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
async def test_config_settings_and_set_mutation_scope_and_validation():
    owner = create_engine(settings().migration_url_tenant)
    m = mark()
    key_bool = f"test.fase0_bool_{m}"
    key_int = f"test.fase0_int_{m}"
    with owner.connect() as conn:
        org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
        assert org_row, "jalankan make seed dulu"
        org_id, subdomain = org_row
        school = conn.execute(
            sa_text("SELECT id FROM schools WHERE organization_id = :o ORDER BY name LIMIT 1"), {"o": org_id}
        ).scalar()
        assert school
    created_users: list[uuid.UUID] = []
    owner_email = f"owner-fase0-{m}@test.local"
    guru_email = f"guru-fase0-{m}@test.local"
    with owner.begin() as conn:
        conn.execute(
            sa_text(
                "INSERT INTO config_registry (config_key, value_type, default_value, label, description, config_group, "
                "sort_order, is_sensitive, scope, min_value, max_value) VALUES "
                "(:k1, 'bool', 'false'::jsonb, 'Test bool', 'test', 'Attendance', 0, false, :sc1, NULL, NULL), "
                "(:k2, 'int', '3'::jsonb, 'Test int', 'test', 'Attendance', 0, false, :sc2, 1, 5)"
            ),
            {"k1": key_bool, "k2": key_int, "sc1": ["organization", "school"], "sc2": ["organization", "school"]},
        )
        for email, role, sid in [(owner_email, "owner", None), (guru_email, "teacher", school)]:
            uid = conn.execute(
                sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                    "VALUES (gen_random_uuid(), :o, :e, :p, :n) RETURNING id"
                ),
                {"o": org_id, "e": email, "p": ph.hash(PWD), "n": role},
            ).scalar()
            created_users.append(uid)
            conn.execute(
                sa_text(
                    "INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, :s, :r)"
                ),
                {"o": org_id, "u": uid, "s": sid, "r": role},
            )
    try:
        owner_tok = await _login(subdomain, owner_email)
        guru_tok = await _login(subdomain, guru_email)
        assert Permission.ORG_CONFIG_UPDATE.value == "org.config.update"

        # Query effective: default -> org override -> school override
        res = await _gql(
            "query { configSettings { key valueJson scope } }", owner_tok
        )
        assert "errors" not in res, res
        row = next(r for r in res["data"]["configSettings"] if r["key"] == key_bool)
        assert json.loads(row["valueJson"]) is False and row["scope"] == "default"

        set_org = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v) { key valueJson scope } }",
            owner_tok, {"k": key_bool, "v": "true"},
        )
        assert "errors" not in set_org, set_org
        assert json.loads(set_org["data"]["setConfigSetting"]["valueJson"]) is True

        set_school = await _gql(
            "mutation($k:String!, $v:String!, $s:ID!) { setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\", schoolId:$s) { key valueJson scope } }",
            owner_tok, {"k": key_bool, "v": "false", "s": str(school)},
        )
        assert "errors" not in set_school, set_school

        org_eff = await _gql("query { configSettings { key valueJson scope } }", owner_tok)
        row = next(r for r in org_eff["data"]["configSettings"] if r["key"] == key_bool)
        assert json.loads(row["valueJson"]) is True and row["scope"] == "organization"

        school_eff = await _gql(
            "query($s: ID) { configSettings(schoolId:$s) { key valueJson scope } }",
            guru_tok, {"s": str(school)},
        )
        assert "errors" not in school_eff, school_eff
        row = next(r for r in school_eff["data"]["configSettings"] if r["key"] == key_bool)
        assert json.loads(row["valueJson"]) is False and row["scope"] == "school"

        # Validasi nilai (batas min/max), JSON rusak, dan key tak dikenal
        bad_range = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v) { key } }",
            owner_tok, {"k": key_int, "v": "999"},
        )
        assert bad_range["errors"][0]["extensions"]["code"] == "BAD_REQUEST"
        bad_json = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v) { key } }",
            owner_tok, {"k": key_int, "v": "bukan-json"},
        )
        assert bad_json["errors"][0]["extensions"]["code"] == "BAD_REQUEST"
        unknown = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v) { key } }",
            owner_tok, {"k": f"tidak.ada.{m}", "v": "1"},
        )
        assert unknown["errors"][0]["extensions"]["code"] == "NOT_FOUND"

        # Guru tidak boleh mengubah config
        denied = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v) { key } }",
            guru_tok, {"k": key_bool, "v": "true"},
        )
        assert denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Scope tidak diizinkan key ini / school tanpa schoolId
        bad_scope = await _gql(
            "mutation($k:String!, $v:String!) { setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\") { key } }",
            owner_tok, {"k": key_int, "v": "4"},
        )
        assert bad_scope["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        with owner.connect() as conn:
            assert conn.execute(
                sa_text("SELECT count(*) FROM config_overrides WHERE config_key = :k AND scope = 'organization'"), {"k": key_int}
            ).scalar() == 0
    finally:
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM config_overrides WHERE config_key = ANY(ARRAY[:a, :b])"), {"a": key_bool, "b": key_int})
            conn.execute(sa_text("DELETE FROM config_registry WHERE config_key = ANY(ARRAY[:a, :b])"), {"a": key_bool, "b": key_int})
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": created_users})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": created_users})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": created_users})
            conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": created_users})
        owner.dispose()


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_migrasi_0024_dan_rls_attendance_checkins():
    owner = create_engine(settings().migration_url_tenant)
    m = mark()
    org_a, org_b, school_a, school_b = uuid.uuid4(), uuid.uuid4(), uuid.uuid4(), uuid.uuid4()
    ay_a, ay_b, cls_a, cls_b = uuid.uuid4(), uuid.uuid4(), uuid.uuid4(), uuid.uuid4()
    stu_a, stu_b, ses_a, ses_b = uuid.uuid4(), uuid.uuid4(), uuid.uuid4(), uuid.uuid4()
    chk_a, chk_b = uuid.uuid4(), uuid.uuid4()
    with owner.begin() as conn:
        for org, slug, name in [(org_a, f"f0a{m}", "F0 A"), (org_b, f"f0b{m}", "F0 B")]:
            conn.execute(
                sa_text("INSERT INTO organizations (id, name, slug, is_active) VALUES (:i, :n, :s, true)"),
                {"i": org, "n": name, "s": slug},
            )
        for sid_, org, code in [(school_a, org_a, f"A{m}"), (school_b, org_b, f"B{m}")]:
            conn.execute(
                sa_text("INSERT INTO schools (id, organization_id, name, code, is_active, latitude, longitude, geofence_radius_m) "
                        "VALUES (:i, :o, :n, :c, true, -6.2, 106.8, 100)"),
                {"i": sid_, "o": org, "n": f"Sekolah {code}", "c": code},
            )
        for ay, sid_ in [(ay_a, school_a), (ay_b, school_b)]:
            conn.execute(
                sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i, :s, '2026/2027', true)"),
                {"i": ay, "s": sid_},
            )
        for cls, sid_, ay in [(cls_a, school_a, ay_a), (cls_b, school_b, ay_b)]:
            conn.execute(
                sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i, :s, :a, '7A')"),
                {"i": cls, "s": sid_, "a": ay},
            )
        for stu, org, sid_, nis in [(stu_a, org_a, school_a, f"N{m}A"), (stu_b, org_b, school_b, f"N{m}B")]:
            conn.execute(
                sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, preferred_name) "
                        "VALUES (:i, :o, :s, :n, :f, 'Budi')"),
                {"i": stu, "o": org, "s": sid_, "n": nis, "f": f"Siswa {nis}"},
            )
        for ses, sid_, cls in [(ses_a, school_a, cls_a), (ses_b, school_b, cls_b)]:
            conn.execute(
                sa_text("INSERT INTO attendance_sessions (id, school_id, class_id, session_date, status, checkin_enabled) "
                        "VALUES (:i, :s, :c, CURRENT_DATE, 'draft', true)"),
                {"i": ses, "s": sid_, "c": cls},
            )
        for chk, org, sid_, ses, stu in [(chk_a, org_a, school_a, ses_a, stu_a), (chk_b, org_b, school_b, ses_b, stu_b)]:
            conn.execute(
                sa_text("INSERT INTO attendance_checkins (id, organization_id, school_id, session_id, student_id, method, status, distance_m) "
                        "VALUES (:i, :o, :s, :ses, :stu, 'qr', 'hadir', 12)"),
                {"i": chk, "o": org, "s": sid_, "ses": ses, "stu": stu},
            )
    runtime = create_async_engine(settings().database_url_tenant.replace("+psycopg", "+asyncpg"))
    try:
        async with runtime.connect() as conn:
            await conn.execute(sa_text("SELECT set_config('app.current_organization', :o, false)"), {"o": str(org_a)})
            await conn.execute(sa_text("SELECT set_config('app.accessible_schools', :s, false)"), {"s": str(school_a)})
            rows_a = {r[0] for r in (await conn.execute(sa_text("SELECT id FROM attendance_checkins"))).all()}
        assert chk_a in rows_a and chk_b not in rows_a
        async with runtime.connect() as conn:
            await conn.execute(sa_text("SELECT set_config('app.current_organization', :o, false)"), {"o": str(org_b)})
            await conn.execute(sa_text("SELECT set_config('app.accessible_schools', :s, false)"), {"s": str(school_b)})
            rows_b = {r[0] for r in (await conn.execute(sa_text("SELECT id FROM attendance_checkins"))).all()}
        assert chk_b in rows_b and chk_a not in rows_b
    finally:
        await runtime.dispose()
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM attendance_checkins WHERE id = ANY(ARRAY[:a, :b])"), {"a": chk_a, "b": chk_b})
            conn.execute(sa_text("DELETE FROM attendance_sessions WHERE id = ANY(ARRAY[:a, :b])"), {"a": ses_a, "b": ses_b})
            conn.execute(sa_text("DELETE FROM students WHERE id = ANY(ARRAY[:a, :b])"), {"a": stu_a, "b": stu_b})
            conn.execute(sa_text("DELETE FROM classes WHERE id = ANY(ARRAY[:a, :b])"), {"a": cls_a, "b": cls_b})
            conn.execute(sa_text("DELETE FROM academic_years WHERE id = ANY(ARRAY[:a, :b])"), {"a": ay_a, "b": ay_b})
            conn.execute(sa_text("DELETE FROM schools WHERE id = ANY(ARRAY[:a, :b])"), {"a": school_a, "b": school_b})
            conn.execute(sa_text("DELETE FROM organizations WHERE id = ANY(ARRAY[:a, :b])"), {"a": org_a, "b": org_b})
        owner.dispose()
