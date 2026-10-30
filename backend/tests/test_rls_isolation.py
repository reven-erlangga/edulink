"""Isolation tests pada nivel de DB — `08` §8.9 (T1 / T7) — butuh database EnvKit.

Jalankan:  EDULINK_DB_TESTS=1 make test_bg? → lihat Makefile (target db-test)
Default SKIP supaya CI tanpa DB tetap hijau.

Fixture membuat org A (school A1) & org B (school B1) via engine owner (bypass
RLS), lalu pengujian pakai connection runtime role `edulink_api` (RLS aktif).
"""
from __future__ import annotations

import os
import uuid

import pytest
import pytest_asyncio
from sqlalchemy import create_engine, text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB live (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402


@pytest_asyncio.fixture
async def isolation_fixtures():
    owner = create_engine(settings().migration_url_tenant)
    org_a, org_b = uuid.uuid4(), uuid.uuid4()
    school_a1, school_b1 = uuid.uuid4(), uuid.uuid4()
    mark = uuid.uuid4().hex[:8]
    with owner.begin() as conn:
        conn.execute(
            sa_text("INSERT INTO organizations (id, name, slug, is_active) VALUES (:i, :n, :s, true)"),
            {"i": org_a, "n": "Test Org A", "s": f"t{mark}a"},
        )
        conn.execute(
            sa_text("INSERT INTO organizations (id, name, slug, is_active) VALUES (:i, :n, :s, true)"),
            {"i": org_b, "n": "Test Org B", "s": f"t{mark}b"},
        )
        conn.execute(
            sa_text(
                "INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i, :o, :n, :c, true)"
            ),
            {"i": school_a1, "o": org_a, "n": "Sekolah A1", "c": f"S{mark}a"},
        )
        conn.execute(
            sa_text(
                "INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i, :o, :n, :c, true)"
            ),
            {"i": school_b1, "o": org_b, "n": "Sekolah B1", "c": f"S{mark}b"},
        )
    yield {"org_a": org_a, "org_b": org_b, "school_a1": school_a1, "school_b1": school_b1}
    with owner.begin() as conn:
        conn.execute(
            sa_text("DELETE FROM user_roles WHERE organization_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": org_a, "b": org_b},
        )
        conn.execute(
            sa_text("DELETE FROM users WHERE organization_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": org_a, "b": org_b},
        )
        conn.execute(
            sa_text("DELETE FROM config_overrides WHERE organization_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": org_a, "b": org_b},
        )
        conn.execute(
            sa_text("DELETE FROM schools WHERE id = ANY (ARRAY[:x, :y]::uuid[])"),
            {"x": school_a1, "y": school_b1},
        )
        conn.execute(
            sa_text("DELETE FROM organization_settings WHERE organization_id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": org_a, "b": org_b},
        )
        conn.execute(
            sa_text("DELETE FROM organizations WHERE id = ANY (ARRAY[:a, :b]::uuid[])"),
            {"a": org_a, "b": org_b},
        )
    owner.dispose()


def _runtime_engine():
    return create_async_engine(settings().database_url_tenant.replace("+psycopg", "+asyncpg"))


async def _visible_ids(engine, org: uuid.UUID, school: uuid.UUID | None, table: str):
    async with engine.connect() as conn:
        # SET tidak bisa berparameter ($1) → pakai set_config()
        await conn.execute(
            sa_text("SELECT set_config('app.current_organization', :o, false)"), {"o": str(org)}
        )
        if school is not None:
            await conn.execute(
                sa_text("SELECT set_config('app.accessible_schools', :s, false)"), {"s": str(school)}
            )
        res = await conn.execute(sa_text(f"SELECT id FROM {table}"))
        return {row[0] for row in res}


async def test_T1_cross_org_ditolak(isolation_fixtures):
    fix = isolation_fixtures
    ids = await _visible_ids(_runtime_engine(), fix["org_a"], None, "organizations")
    assert fix["org_a"] in ids
    assert fix["org_b"] not in ids  # ❗T1


async def test_T7_cross_school_diatas_satu_org_ditolak(isolation_fixtures):
    fix = isolation_fixtures
    ids = await _visible_ids(_runtime_engine(), fix["org_a"], fix["school_a1"], "schools")
    assert fix["school_a1"] in ids
    assert fix["school_b1"] not in ids  # ❗T7 (org beda — school snapshot pun menutup)


async def test_positive_school_ctx_melihat_sekolahnya(isolation_fixtures):
    fix = isolation_fixtures
    ids = await _visible_ids(_runtime_engine(), fix["org_b"], fix["school_b1"], "schools")
    assert fix["school_b1"] in ids
    assert fix["school_a1"] not in ids
