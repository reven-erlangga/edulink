"""Tenant router — plans/22 §22.5 (PC-3).

Catalog `tenants` di `edulink_platform` = sumber kebenaran:
    organization_id (JWT) → row {subdomain, db_name, status} → engine per-db.

- Engine per tenant di-cache (LRU bounded) — PC-1 dev: max ~8 aktif/proses;
  prod: PgBouncer + pool kecil per tenant.
- Status gating: provisioning/suspended/terminated → TenantInactiveError.
- Hybrid ready (R10): row `db_name` bisa menunjuk `edulink_tenant` (pooled)
  — konsumen (scope/auth) tidak tahu bedanya.
"""
from __future__ import annotations

from collections import OrderedDict
from dataclasses import dataclass
from uuid import UUID

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncEngine, create_async_engine

from app.core.config import settings


class TenantNotFoundError(Exception):
    pass


class TenantInactiveError(Exception):
    def __init__(self, status: str) -> None:
        super().__init__(f"tenant status={status}")
        self.status = status


@dataclass(frozen=True)
class TenantRow:
    id: UUID
    subdomain: str
    db_name: str
    status: str
    db_endpoint: str | None = None

    @property
    def is_active(self) -> bool:
        return self.status == "active"


class TenantCatalog:
    """Baca catalog (platform DB) dengan cache TTL 300s."""

    TTL = 300

    def __init__(self) -> None:
        self._cache: dict[str, tuple[float, TenantRow | None]] = {}

    def invalidate(self, tenant_key: str) -> None:
        """PC-5: portal suspend/activate → clear 2 cache keys."""
        self._cache.pop(f"id:{tenant_key}", None)
        self._cache.pop(f"sd:{tenant_key}", None)

    def _platform_engine(self) -> AsyncEngine:
        return _shared_platform_engine()

    async def get_by_id(self, organization_id: UUID) -> TenantRow:
        key = f"id:{organization_id}"
        hit = self._cache.get(key)
        if hit and (__import__("time").time() - hit[0] < self.TTL):
            if hit[1] is None:
                raise TenantNotFoundError()
            return hit[1]
        async with self._platform_engine().connect() as conn:
            row = (
                await conn.execute(
                    sa_text(
                        "SELECT id, subdomain, db_name, status, db_endpoint "
                        "FROM tenants WHERE id = :oid"
                    ),
                    {"oid": str(organization_id)},
                )
            ).mappings().first()
        parsed = (
            TenantRow(
                id=UUID(str(row["id"])),
                subdomain=row["subdomain"],
                db_name=row["db_name"],
                status=row["status"],
                db_endpoint=row["db_endpoint"],
            )
            if row
            else None
        )
        self._cache[key] = (__import__("time").time(), parsed)
        if parsed is None:
            raise TenantNotFoundError()
        return parsed

    async def list_tenants(self) -> list[TenantRow]:
        """Semua baris katalog (untuk job terjadwal lintas-tenant, mis. retention)."""
        async with self._platform_engine().connect() as conn:
            rows = (
                await conn.execute(
                    sa_text("SELECT id, subdomain, db_name, status, db_endpoint FROM tenants ORDER BY subdomain")
                )
            ).mappings().all()
        return [
            TenantRow(
                id=UUID(str(r["id"])), subdomain=r["subdomain"], db_name=r["db_name"],
                status=r["status"], db_endpoint=r["db_endpoint"],
            )
            for r in rows
        ]

    async def get_by_subdomain(self, subdomain: str) -> TenantRow:
        key = f"sd:{subdomain}"
        hit = self._cache.get(key)
        if hit and (__import__("time").time() - hit[0] < self.TTL):
            if hit[1] is None:
                raise TenantNotFoundError()
            return hit[1]
        async with self._platform_engine().connect() as conn:
            row = (
                await conn.execute(
                    sa_text(
                        "SELECT id, subdomain, db_name, status, db_endpoint "
                        "FROM tenants WHERE subdomain = :sd"
                    ),
                    {"sd": subdomain},
                )
            ).mappings().first()
        parsed = (
            TenantRow(
                id=UUID(str(row["id"])),
                subdomain=row["subdomain"],
                db_name=row["db_name"],
                status=row["status"],
                db_endpoint=row["db_endpoint"],
            )
            if row
            else None
        )
        self._cache[key] = (__import__("time").time(), parsed)
        if parsed is None:
            raise TenantNotFoundError()
        return parsed


_shared_platform: AsyncEngine | None = None


def _shared_platform_engine() -> AsyncEngine:
    global _shared_platform
    if _shared_platform is None:
        _shared_platform = create_async_engine(
            settings().database_url_platform.replace("+psycopg", "+asyncpg"),
            pool_size=5, max_overflow=5,
        )
    return _shared_platform


class TenantRouter:
    """Engine per tenant DB, LRU bounded; invalidate on demand."""

    MAX_ACTIVE_ENGINES = 8

    def __init__(self, catalog: TenantCatalog | None = None) -> None:
        self.catalog = catalog or TenantCatalog()
        self._engines: "OrderedDict[str, AsyncEngine]" = OrderedDict()

    def acquire_by_row(self, row: TenantRow) -> AsyncEngine:
        if not row.is_active:
            raise TenantInactiveError(row.status)
        db = row.db_name
        eng = self._engines.get(db)
        if eng is not None:
            self._engines.move_to_end(db)
            return eng
        eng = create_async_engine(self._build_url(row), pool_size=2, max_overflow=3, pool_pre_ping=True)
        self._engines[db] = eng
        self._evict_if_overflow()
        return eng

    async def acquire_for_org(self, organization_id: UUID) -> AsyncEngine:
        row = await self.catalog.get_by_id(organization_id)
        return self.acquire_by_row(row)

    async def acquire_for_subdomain(self, subdomain: str) -> AsyncEngine:
        row = await self.catalog.get_by_subdomain(subdomain)
        return self.acquire_by_row(row)

    def _build_url(self, row: TenantRow) -> str:
        base = settings().database_url_tenant  # pooled default (host/creds sama)
        head, tail = base.rsplit("/", 1)
        return f"{head}/{row.db_name}"

    def _evict_if_overflow(self) -> None:
        while len(self._engines) > self.MAX_ACTIVE_ENGINES:
            _, evict = self._engines.popitem(last=False)
            evict.sync_engine.dispose()


router = TenantRouter()
