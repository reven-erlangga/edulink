"""Unit tests shared kernel (plans/33 §8.7) — murni, tanpa DB/jaringan."""
from __future__ import annotations

from contextlib import asynccontextmanager
from typing import Any

import pytest

from app.shared.config_client import ExamSettings, TypedConfigClient
from app.shared.errors import AppError, ErrorCategory, validation_error
from app.shared.logging import mask_pii_processor
from app.shared.persistence import UnitOfWork, build_update_clause
from app.shared.primitives import PageRequest, parse_uuid


def test_app_error_maps_to_graphql_and_http():
    err = validation_error("Judul wajib diisi", field="title")
    assert err.http_status == 400
    gql = err.to_graphql_error()
    assert gql.extensions["code"] == "BAD_REQUEST"
    assert gql.extensions["category"] == "validation"
    assert gql.extensions["field"] == "title"
    assert isinstance(err, AppError)
    assert err.category is ErrorCategory.VALIDATION


def test_page_request_normalizes_bounds():
    assert PageRequest.normalize(None, None).limit == 50
    assert PageRequest.normalize(0, -3).limit == 1
    assert PageRequest.normalize(0, -3).offset == 0
    assert PageRequest.normalize(9999, 5, max_limit=100).limit == 100
    assert parse_uuid("12345678-1234-5678-1234-567812345678")
    with pytest.raises(ValueError):
        parse_uuid("bukan-uuid", label="school_id")


def test_build_update_clause_allowlist():
    clause, params = build_update_clause(
        {"name": "X", "is_active": False},
        {"name": "name", "is_active": "is_active"},
    )
    assert clause == "name = :name, is_active = :is_active"
    assert params == {"name": "X", "is_active": False}
    with pytest.raises(AppError):
        build_update_clause({"password_hash": "x"}, {"name": "name"})
    with pytest.raises(AppError):
        build_update_clause({}, {"name": "name"})


class _FakeResult:
    def __init__(self, rows: list[dict[str, Any]]) -> None:
        self._rows = rows

    def mappings(self) -> "_FakeResult":
        return self

    def first(self) -> dict[str, Any] | None:
        return self._rows[0] if self._rows else None

    def all(self) -> list[dict[str, Any]]:
        return list(self._rows)

    def scalar(self) -> Any:
        return self._rows[0]["v"] if self._rows else None


class _FakeConn:
    def __init__(self) -> None:
        self.executed: list[tuple[Any, dict[str, Any]]] = []
        self.committed = False

    async def execute(self, stmt: Any, params: dict[str, Any] | None = None) -> _FakeResult:
        self.executed.append((stmt, dict(params or {})))
        sql = str(stmt)
        if "COUNT" in sql:
            return _FakeResult([{"v": 1}])
        return _FakeResult([{"id": "1", "name": "X"}])

    async def commit(self) -> None:
        self.committed = True


@pytest.mark.asyncio
async def test_unit_of_work_with_fake_connection():
    conn = _FakeConn()

    @asynccontextmanager
    async def cm():
        yield conn

    async with UnitOfWork(cm()) as uow:
        one = await uow.fetch_one("SELECT id, name FROM schools", {})
        assert one == {"id": "1", "name": "X"}
        assert await uow.exists("SELECT COUNT(*) v FROM schools", {}) is True
        await uow.commit()
    assert conn.committed is True


class _FakeConfigService:
    def __init__(self, values: dict[str, Any]) -> None:
        self._values = values

    async def resolve_many(self, ctx: Any, keys: list[str]) -> dict[str, Any]:
        return {k: self._values.get(k) for k in keys}


@pytest.mark.asyncio
async def test_typed_config_exam_settings():
    from app.services.config import ConfigContext

    values = {
        "exam.proctoring_enabled": True,
        "exam.tab_switch_detection": True,
        "exam.require_fullscreen": True,
        "exam.block_copy_paste": False,
        "exam.max_violations": 5,
        "exam.event_debounce_seconds": 2,
        "exam.proctor_arm_delay_ms": 500,
        "exam.heartbeat_seconds": 10,
        "exam.submit_grace_seconds": 30,
        "exam.counted_events": '["tab_hidden", "paste"]',
    }
    client = TypedConfigClient(_FakeConfigService(values))  # type: ignore[arg-type]
    settings = await client.exam_settings(ConfigContext(organization_id="o1"))
    assert isinstance(settings, ExamSettings)
    assert settings.require_fullscreen is True
    assert settings.block_copy_paste is False
    assert settings.max_violations == 5
    assert settings.counted_events == ("tab_hidden", "paste")


def test_logging_masks_pii():
    out = mask_pii_processor(
        None,  # type: ignore[arg-type]
        "info",
        {
            "event": "user.daftar",
            "email": "siswa@contoh.id",
            "profile": {"phone": "081234567890", "note": "hubungi siswa@contoh.id"},
        },
    )
    rendered = str(out)
    assert "siswa@contoh.id" not in rendered
    assert "081234567890" not in rendered
    assert "user.daftar" in rendered
