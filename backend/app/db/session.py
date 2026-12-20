"""Engines & session factories — 1 service, 2 databases (plans/03 §3.3.1).

- tenant_engine  : aplikasi sekolah/yayasan. Runtime = role `edulink_api` (RLS).
- platform_engine: data internal tim. Runtime = role `edulink_portal`.

RLS pins (dipasang oleh service tenant di awal request):
    SET LOCAL app.current_organization = '<uuid>'
    SET LOCAL app.accessible_schools   = '<uuid>,<uuid>,...'
"""
from __future__ import annotations

from sqlalchemy.ext.asyncio import AsyncEngine, AsyncSession, async_sessionmaker, create_async_engine

from app.core.config import settings


def _make_async_engine(url: str) -> AsyncEngine:
    return create_async_engine(
        url,
        pool_pre_ping=True,
        pool_size=10,
        max_overflow=10,
    )


class DatabaseRegistry:
    def __init__(self) -> None:
        self.tenant: AsyncEngine = _make_async_engine(settings().database_url_tenant.replace("+psycopg", "+asyncpg"))
        self.platform: AsyncEngine = _make_async_engine(settings().database_url_platform.replace("+psycopg", "+asyncpg"))
        self.tenant_session: async_sessionmaker[AsyncSession] = async_sessionmaker(bind=self.tenant, expire_on_commit=False)
        self.platform_session: async_sessionmaker[AsyncSession] = async_sessionmaker(bind=self.platform, expire_on_commit=False)


registry = DatabaseRegistry()
