"""Schema contract freeze (plans/35 Phase 0).

Any schema change must update the checked-in contract snapshots intentionally;
an accidental breaking change fails CI here before reaching the frontend.
"""
from __future__ import annotations

from pathlib import Path

from app.api.graphql.platform import _schema as platform_schema
from app.api.graphql.tenant import _schema as tenant_schema

CONTRACT_DIR = Path(__file__).parent / "contract"


def _assert_snapshot(actual: str, filename: str) -> None:
    expected = (CONTRACT_DIR / filename).read_text(encoding="utf-8")
    assert actual == expected, (
        f"GraphQL schema contract berubah ({filename}). "
        "Jika perubahan disengaja, perbarui snapshot kontrak dan catat di PR."
    )


def test_tenant_graphql_schema_matches_contract():
    _assert_snapshot(str(tenant_schema), "tenant_schema.graphql")


def test_platform_graphql_schema_matches_contract():
    _assert_snapshot(str(platform_schema), "platform_schema.graphql")


def test_plan35_gateway_contract_fields_exist():
    sdl = str(tenant_schema)
    for field in ("requestUpload", "updateAvatar", "authLogin", "me", "assignRole"):
        assert field in sdl, f"field GraphQL {field} hilang dari schema tenant"
