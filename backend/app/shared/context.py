"""Shared kernel — request context GraphQL tenant (plans/33).

Dipindah dari `app.api.graphql.tenant` tanpa perubahan perilaku:
JWT (legacy HS256 / Hydra) -> katalog tenant -> status gate -> engine
per-tenant -> `Access`. `tenant.py` mere-ekspor nama lama untuk
kompatibilitas import (`TenantContext`, `tenant_context_getter`).
"""
from __future__ import annotations

import uuid

from fastapi import Request
from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncEngine
from strawberry.fastapi import BaseContext

from app.core.config import settings as _settings
from app.db.tenant_router import TenantInactiveError, TenantNotFoundError, router
from app.domains.tenant.services import auth as auth_service
from app.domains.tenant.services import hydra_auth
from app.domains.tenant.services.scope import Access, compute_access


class TenantContext(BaseContext):
    def __init__(self, request: Request) -> None:
        self.request: Request = request
        self.access: Access | None = None
        self.db: AsyncEngine | None = None  # engine tenant aktif (diisi saat authenticate)

    def _token(self) -> str | None:
        h = self.request.headers.get("authorization") or ""
        return h[7:] if h.lower().startswith("bearer ") else None

    def subdomain_hint(self) -> str | None:
        """PC-4: header testing `X-Tenant-Host` — dipakai hanya oleh resolver
        yang butuh routing tanpa JWT (mis. login dari client)."""
        v = self.request.headers.get("x-tenant-host")
        return v.split(".")[0].lower() if v else None

    async def authenticate(self) -> Access:
        if self.access is not None:
            return self.access
        token = self._token()
        if token is None:
            raise GraphQLError(
                "Autentikasi diperlukan", extensions={"code": "UNAUTHENTICATED"}
            )
        # plans/30: token Hydra (bila aktif) diverifikasi via introspection;
        # token HS256 lama (iss=edulink) tetap diterima selama masa migrasi.
        user_id: uuid.UUID
        org_id: uuid.UUID | None = None
        tenant_claim: str | None = None
        # Dual-mode: legacy HS256 (iss=edulink) stays accepted during
        # migration; every other token is verified via auth/Hydra introspection.
        if not hydra_auth.looks_like_legacy_jwt(token):
            claims = hydra_auth.verify_hydra_token(token)
            user_id = uuid.UUID(str(claims["sub"]))
            tenant_claim = claims.get("tenant")
            if claims.get("org_id"):
                org_id = uuid.UUID(str(claims["org_id"]))
        else:
            payload = auth_service.verify_access(token)
            user_id = uuid.UUID(payload["sub"])
            org_id = uuid.UUID(payload["org"])

        # PC-3 + plans/30 §5.7: catalog resolve → status gating + engine per tenant
        try:
            if org_id is not None:
                tenant_row = await router.catalog.get_by_id(org_id)
            elif tenant_claim:
                tenant_row = await router.catalog.get_by_subdomain(tenant_claim)
                org_id = tenant_row.id
            else:
                raise GraphQLError(
                    "token tidak memiliki konteks tenant",
                    extensions={"code": "TOKEN_INVALID"},
                )
        except TenantNotFoundError as e:
            raise GraphQLError(
                "Tenant tidak terdaftar di katalog",
                extensions={"code": "TENANT_NOT_FOUND"},
            ) from e
        except TenantInactiveError as e:
            raise GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            ) from e
        if tenant_claim and tenant_row.subdomain != tenant_claim:
            raise GraphQLError(
                "konteks tenant token tidak cocok dengan tenant hasil resolusi",
                extensions={"code": "TENANT_MISMATCH"},
            )
        try:
            engine = router.acquire_by_row(tenant_row)
        except TenantInactiveError as e:
            raise GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            ) from e
        self.db = engine
        self.access = compute_access(
            user_id, tenant_row.id, db_name=tenant_row.db_name
        )
        return self.access


async def tenant_context_getter(request: Request) -> TenantContext:
    return TenantContext(request)
