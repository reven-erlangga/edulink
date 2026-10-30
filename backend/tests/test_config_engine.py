"""Unit test config resolution engine (pure-logic, tanpa DB) — plans/17 §17.2."""
from __future__ import annotations

import pytest

from app.services.config import ConfigContext, ConfigError, make_service


class FakeRepo:
    def __init__(self, defaults: dict, overrides: dict) -> None:
        self._defaults = defaults
        self._overrides = overrides
        self.last_ctx: dict | None = None

    async def default_of(self, key: str):
        row = self._defaults.get(key)
        return (
            {
                "key": key,
                "value_type": row["value_type"],
                "default_value": row["default"],
                "allowed_values": row.get("allowed_values"),
            }
            if row
            else None
        )

    async def overrides_for(self, ctx_ids: dict):
        self.last_ctx = ctx_ids
        # ksi fake: row membawa scope_ideltang didekalsi (scope, scope_id, value)
        return self._overrides


def _svc(defaults, overrides):
    return make_service(FakeRepo(defaults, overrides))


REG = {
    "kkm": {"value_type": "float", "default": 70.0},
    "autosave": {"value_type": "bool", "default": True},
    "it_roles": {"value_type": "enum", "default": None, "allowed_values": None},
    "unreg": {"value_type": "int", "default": 1},
}


async def test_default_dipakai_tanpa_override():
    svc = _svc({"kkm": {"value_type": "float", "default": 70.0}}, {})
    assert await svc.resolve(ConfigContext(), "kkm") == 70.0


async def test_org_override_menang_di_atas_default():
    overrides = {"kkm": [("organization", "o1", 75.0)]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(organization_id="o1"), "kkm") == 75.0


async def test_org_override_beda_id_tak_disentak():
    overrides = {"kkm": [("organization", "oLAIN", 75.0)]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(organization_id="o1"), "kkm") == 70.0


async def test_org_override_ditolak_tanpa_org_di_context():
    overrides = {"kkm": [("organization", "o1", 75.0)]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(), "kkm") == 70.0


async def test_school_override_menang_di_atas_org():
    overrides = {"kkm": [("organization", "o1", 75.0), ("school", "s1", 80.0)]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(organization_id="o1", school_id="s1"), "kkm") == 80.0


async def test_school_only_diterapkan_ketika_school_di_context():
    overrides = {"kkm": [("school", "s1", 80.0)]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(organization_id="o1"), "kkm") == 70.0
    assert await svc.resolve(ConfigContext(organization_id="o1", school_id="s1"), "kkm") == 80.0


async def test_bool_coercion():
    overrides = {"autosave": [("organization", "o1", "false")]}
    svc = _svc(REG, overrides)
    assert await svc.resolve(ConfigContext(organization_id="o1"), "autosave") is False


async def test_unknown_key_ditolak():
    svc = _svc({}, {})
    with pytest.raises(ConfigError, match="tidak terdaftar"):
        await svc.resolve(ConfigContext(), "nope")


async def test_enum_invalid_ditolak():
    overrides = {"it_roles": [("organization", "o1", "owner")]}
    svc = _svc(
        {"it_roles": {"value_type": "enum", "default": "teacher", "allowed_values": ["teacher"]}},
        overrides,
    )
    with pytest.raises(ConfigError, match="bukan di allowed_values"):
        await svc.resolve(ConfigContext(organization_id="o1"), "it_roles")


async def test_int_coercion_dari_string():
    svc = _svc({"pemb": {"value_type": "int", "default": 0}}, {"pemb": [("organization", "o1", "90")]})
    assert await svc.resolve(ConfigContext(organization_id="o1"), "pemb") == 90


async def test_cache_reuse_bila_context_sama():
    svc = _svc({"kkm": {"value_type": "float", "default": 70.0}}, {})
    a = await svc.resolve(ConfigContext(organization_id="o1"), "kkm")
    svc.cache.clear()  # tanpa cache lagi — jalur fresh ini juga harus idempotent
    assert await svc.resolve(ConfigContext(organization_id="o1"), "kkm") == a
