"""Resolver GraphQL feature organizations (plans/33).

Dipindah verbatim dari `TenantQuery`/`TenantMutation` di `app.api.graphql.tenant`
(kecuali nama kelas gabungan untuk `merge_types`). Logika bisnis tetap
didelegasikan ke service domain lama — tidak ada lapisan kosong baru.
"""
from __future__ import annotations

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.db.tenant_router import router
from app.domains.tenant.services import onboarding
from app.domains.tenant.services.scope import pinned_session
from app.features.organizations.api.types import (
    PlanInfoType,
    SchoolType,
    TenantSummaryType,
)
from app.features.organizations.infrastructure import repository as org_repo
from app.shared.context import TenantContext


@strawberry.type
class OrganizationsQuery:
    @strawberry.field
    async def current_plan(self, info: "strawberry.Info") -> PlanInfoType | None:
        """Informasi paket & fitur aktif tenant saat ini (plans/17 §17.4)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        from sqlalchemy.ext.asyncio import create_async_engine

        from app.core.config import settings

        engine_plat = create_async_engine(settings().migration_url_platform.replace("+psycopg", "+asyncpg"))
        try:
            async with engine_plat.connect() as conn:
                row = await org_repo.fetch_plan_row(conn, str(access.organization_id))
                if not row:
                    return None
                feats = row["features"] or {}
                active_modules = [k for k, v in feats.items() if bool(v)]
                return PlanInfoType(
                    code=row["code"],
                    name=row["name"],
                    max_schools=row["max_schools"],
                    max_students=row["max_students"],
                    features=active_modules,
                )
        finally:
            await engine_plat.dispose()


    @strawberry.field
    async def tenant_by_subdomain(
        self, info: "strawberry.Info", subdomain: str
    ) -> TenantSummaryType | None:
        """Publik (tanpa auth): resolusi subdomain → ringkasan tenant dari katalog.

        Slug divalidasi pola sederhana; nama yayasan diambil dari DB tenant
        bila engine bisa dibuka (tenant suspended tetap terdeteksi dari status).
        """
        slug = subdomain.strip().lower().split(".")[0]
        if not slug or len(slug) > 63 or not all(c.isalnum() or c == "-" for c in slug):
            return None
        try:
            row = await router.catalog.get_by_subdomain(slug)
        except Exception:
            return None
        name = slug
        try:
            engine = router.acquire_by_row(row)
            async with pinned_session(engine, row.id, set()) as conn:
                org_name = await org_repo.fetch_organization_name(conn, str(row.id))
                if org_name:
                    name = org_name
        except Exception:
            pass
        return TenantSummaryType(id=strawberry.ID(str(row.id)), slug=row.subdomain, name=name, status=row.status)


    @strawberry.field
    async def schools(self, info: "strawberry.Info") -> list[SchoolType]:
        """Guarded `school.read`; hasil dibatasi RLS snapshot accessible_schools."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_READ)
        engine = ctx.db  # PC-3: engine tenant dari router (bukan global)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await org_repo.fetch_schools(conn)
        return [SchoolType(id=strawberry.ID(str(r["id"])), name=r["name"], code=r["code"]) for r in rows]


@strawberry.type
class OrganizationsMutation:
    @strawberry.mutation
    async def create_school(self, info: "strawberry.Info", name: str, code: str) -> SchoolType:
        """Wizard B (inti) — guard `org.school.create` (org-level role)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_SCHOOL_CREATE)
        try:
            school_id = onboarding.create_school(
                organization_id=access.organization_id, name=name, code=code,
                actor_user_id=access.user_id,
            )
        except ValueError as ve:
            raise GraphQLError(str(ve), extensions={"code": "CONFLICT"}) from ve
        return SchoolType(id=strawberry.ID(str(school_id)), name=name, code=code)
