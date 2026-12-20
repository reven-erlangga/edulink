"""Shared kernel — Unit of Work dan helper query (plans/33 §6.2, §6.5)."""
from __future__ import annotations

from collections.abc import AsyncIterator, Mapping
from contextlib import asynccontextmanager
from typing import Any, Protocol

from sqlalchemy import text as sa_text

from app.shared.errors import validation_error


class _Connection(Protocol):
    async def execute(self, stmt: Any, params: Mapping[str, Any] | None = None) -> Any: ...
    async def commit(self) -> Any: ...


@asynccontextmanager
async def _default_session(engine: Any, organization_id: Any, accessible_schools: Any) -> AsyncIterator[Any]:
    from app.domains.tenant.services.scope import pinned_session

    async with pinned_session(engine, organization_id, accessible_schools) as conn:
        yield conn


class UnitOfWork:
    """Satu transaksi RLS-pinned untuk satu use-case.

    `session_cm` dapat diinjeksi pada unit test dengan fake connection;
    default memakai `pinned_session` yang sudah ada.
    """

    def __init__(self, session_cm: Any) -> None:
        self._session_cm = session_cm
        self._conn: Any = None
        self._cm: Any = None

    @classmethod
    def tenant(cls, engine: Any, organization_id: Any, accessible_schools: Any) -> "UnitOfWork":
        return cls(_default_session(engine, organization_id, accessible_schools))

    async def __aenter__(self) -> "UnitOfWork":
        self._cm = self._session_cm.__aenter__()
        self._conn = await self._cm
        return self

    async def __aexit__(self, *exc: object) -> None:
        if self._cm is not None:
            await self._session_cm.__aexit__(*exc)

    @property
    def conn(self) -> Any:
        if self._conn is None:
            raise RuntimeError("UnitOfWork belum dibuka")
        return self._conn

    async def execute(self, stmt: Any, params: Mapping[str, Any] | None = None) -> Any:
        return await self.conn.execute(stmt, dict(params or {}))

    async def fetch_one(self, stmt: Any, params: Mapping[str, Any] | None = None) -> dict[str, Any] | None:
        result = await self.execute(stmt, params)
        row = result.mappings().first()
        return dict(row) if row is not None else None

    async def fetch_all(self, stmt: Any, params: Mapping[str, Any] | None = None) -> list[dict[str, Any]]:
        result = await self.execute(stmt, params)
        return [dict(r) for r in result.mappings().all()]

    async def fetch_scalar(self, stmt: Any, params: Mapping[str, Any] | None = None) -> Any:
        result = await self.execute(stmt, params)
        return result.scalar()

    async def exists(self, stmt: Any, params: Mapping[str, Any] | None = None) -> bool:
        return await self.fetch_scalar(stmt, params) is not None

    async def commit(self) -> None:
        await self.conn.commit()


def build_update_clause(
    updates: Mapping[str, Any],
    allowed: Mapping[str, str],
) -> tuple[str, dict[str, Any]]:
    """Bangun SET clause SQL dari allowlist kolom.

    `allowed` memetakan nama field aplikasi → nama kolom SQL yang diizinkan.
    Placeholder memakai kolom SQL sehingga nilai tetap parameterized dan
    identifier tidak pernah berasal dari input pengguna.
    """
    sets: list[str] = []
    params: dict[str, Any] = {}
    for field_name, value in updates.items():
        column = allowed.get(field_name)
        if column is None:
            raise validation_error(f"field tidak diizinkan: {field_name}")
        sets.append(f"{column} = :{column}")
        params[column] = value
    if not sets:
        raise validation_error("Tidak ada field yang diubah")
    return ", ".join(sets), params


def text_sql(sql: str) -> Any:
    return sa_text(sql)
