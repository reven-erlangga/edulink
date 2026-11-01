"""
Conftest — sink environment ke single session loop:

- engine pool tenant router dibuang tiap test agar tidak ikut loop berbeda
- platform singleton yang juga bermurah putus koneksi
"""
import pytest

@pytest.fixture(autouse=True)
def _reset_tenant_router_caches():
    yield
    from app.db import tenant_router
    tenant_router.router._engines.clear()
    tenant_router._shared_platform = None
    tenant_router.router.catalog._cache.clear()
