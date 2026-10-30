"""EduLink API entrypoint — 1 service, 2 endpoint, 2 database (plans/03 §3.3.1).

- /graphql         → tenant apps (client/)   → edulink_tenant
- /admin/graphql   → portal apps (portal/)   → edulink_platform
- /healthz, /readyz → ops
"""
from __future__ import annotations

import strawberry
import structlog
from fastapi import FastAPI
from strawberry.fastapi import GraphQLRouter
from strawberry.schema.config import StrawberryConfig

from app.api.graphql.tenant import graphql_tenant_router
from app.api.graphql.platform import graphql_platform_router
from app.core.config import settings
from app.db.session import registry

logger = structlog.get_logger()


def create_app() -> FastAPI:
    application = FastAPI(
        title="EduLink API",
        version="0.1.0",
        docs_url="/docs" if settings().env == "dev" else None,
    )
    application.include_router(graphql_tenant_router)
    application.include_router(graphql_platform_router)

    @application.get("/healthz")
    def healthz() -> dict:
        return {"status": "ok", "env": settings().env}

    @application.get("/readyz")
    async def readyz() -> dict:
        out: dict = {"tenant": None, "platform": None}
        for name, engine in (("tenant", registry.tenant), ("platform", registry.platform)):
            try:
                async with engine.connect() as conn:
                    await conn.exec_driver_sql("SELECT 1")
                out[name] = "ok"
            except Exception as exc:  # pragma: no cover — infra down
                out[name] = f"error: {type(exc).__name__}"
        return out

    return application


app = create_app()
