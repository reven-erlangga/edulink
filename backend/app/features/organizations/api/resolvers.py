"""Resolver GraphQL feature organizations (plans/33).

Dipindah verbatim dari `TenantQuery`/`TenantMutation` di `app.api.graphql.tenant`
(kecuali nama kelas gabungan untuk `merge_types`). Logika bisnis tetap
didelegasikan ke service domain lama — tidak ada lapisan kosong baru.
"""
from __future__ import annotations

import uuid

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.db.tenant_router import router
from app.domains.tenant.services import onboarding
from app.domains.tenant.services.scope import pinned_session
from app.features.organizations.api.types import (
    DpaStatusType,
    PlanInfoType,
    SchoolType,
    TenantSummaryType,
)
from app.features.organizations.infrastructure import repository as org_repo
from app.gateway.adapters import PlatformServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError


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
        logo_url: str | None = None
        try:
            engine = router.acquire_by_row(row)
            async with pinned_session(engine, row.id, set()) as conn:
                org_name = await org_repo.fetch_organization_name(conn, str(row.id))
                if org_name:
                    name = org_name
                branding = await org_repo.fetch_organization_branding(conn, str(row.id))
                raw_logo = branding.get("logo_url")
                logo_url = str(raw_logo) if raw_logo else None
        except Exception:
            pass
        return TenantSummaryType(
            id=strawberry.ID(str(row.id)), slug=row.subdomain, name=name, status=row.status, logo_url=logo_url
        )


    @strawberry.field
    async def dpa_status(self, info: "strawberry.Info") -> DpaStatusType:
        """Status penerimaan DPA organisasi (Fase 1A #11) — hash terikat versi aktif."""
        from app.features.organizations.dpa import get_active_dpa

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        DPA_VERSION, _body, doc_hash = get_active_dpa()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await org_repo.fetch_latest_dpa_acceptance(conn, str(access.organization_id))
        accepted = row is not None and row["dpa_version"] == DPA_VERSION and row["document_hash"] == doc_hash
        return DpaStatusType(
            accepted=accepted,
            version=DPA_VERSION,
            document_hash=doc_hash,
            accepted_at=row["accepted_at"].isoformat() if row and accepted else None,
            accepted_by_name=str(row["user_name"]) if row and accepted else None,
        )

    @strawberry.field
    async def schools(self, info: "strawberry.Info") -> list[SchoolType]:
        """Guarded `school.read`; hasil dibatasi RLS snapshot accessible_schools."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_READ)
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().schools(
                    token=ctx._token() or "",
                    request_headers=dict(info.context.request.headers),
                )
            except AppError as exc:
                raise GraphQLError(exc.message, extensions=exc.to_graphql_extensions()) from exc
            return [
                SchoolType(
                    id=strawberry.ID(str(r.get("id"))),
                    name=str(r.get("name") or ""),
                    code=str(r.get("code") or ""),
                )
                for r in rows_gw
            ]
        engine = ctx.db  # PC-3: engine tenant dari router (bukan global)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await org_repo.fetch_schools(conn)
        return [SchoolType(id=strawberry.ID(str(r["id"])), name=r["name"], code=r["code"]) for r in rows]


@strawberry.type
class OrganizationsMutation:
    @strawberry.mutation
    async def accept_dpa(self, info: "strawberry.Info", version: str) -> DpaStatusType:
        """Terima DPA versi aktif — bukti elektronik (pengguna, waktu, hash dokumen, IP)."""
        import uuid as _uuid

        from app.features.organizations.dpa import get_active_dpa

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_CONFIG_UPDATE)
        DPA_VERSION, _body, _doc_hash = get_active_dpa()
        if version.strip() != DPA_VERSION:
            raise GraphQLError(f"versi DPA tidak dikenal: {version}", extensions={"code": "BAD_REQUEST"})
        doc_hash = _doc_hash
        ip = info.context.request.client.host if info.context.request.client else None
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await org_repo.insert_dpa_acceptance(
                conn, acceptance_id=str(_uuid.uuid4()), organization_id=str(access.organization_id),
                user_id=str(access.user_id), dpa_version=DPA_VERSION, document_hash=doc_hash, ip_address=ip,
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="organization.dpa.accept", actor_user_id=access.user_id,
            organization_id=access.organization_id, entity_type="organizations",
            entity_id=access.organization_id, after={"version": DPA_VERSION, "document_hash": doc_hash},
        )
        return DpaStatusType(accepted=True, version=DPA_VERSION, document_hash=doc_hash)

    @strawberry.mutation
    async def notify_security_incident(
        self, info: "strawberry.Info", title: str, body: str, school_id: strawberry.ID | None = None,
    ) -> int:
        """Kirim notifikasi insiden keamanan ke admin yayasan/sekolah (Fase 1A)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_CONFIG_UPDATE)
        sid = str(school_id) if school_id else None
        if sid is not None:
            import uuid as _uuid

            try:
                sid_uuid = _uuid.UUID(sid)
            except ValueError as exc:
                raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
            if sid_uuid not in access.accessible_schools:
                raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            count = await org_repo.insert_incident_notifications(
                conn, organization_id=str(access.organization_id), school_id=sid,
                title=title.strip()[:200], body=body.strip()[:2000],
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="incident.notified", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=uuid.UUID(sid) if sid else None,
            entity_type="notifications", after={"count": count, "title": title.strip()[:200]},
        )
        from app.services.product_events import emit as _emit_event

        await _emit_event(
            "incident.notified", organization_id=access.organization_id,
            user_id=access.user_id, properties={"school_id": sid, "recipients": count},
        )
        return count

    @strawberry.mutation
    async def update_organization_branding(self, info: "strawberry.Info", logo_url: str) -> bool:
        """Simpan logo yayasan (URL hasil /uploads/logo) ke branding organisasi."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_CONFIG_UPDATE)
        url = (logo_url or "").strip()
        if not url or len(url) > 2048 or not url.startswith(("http://", "https://")):
            raise GraphQLError("logo_url harus URL http(s) yang valid", extensions={"code": "BAD_REQUEST"})
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await org_repo.update_organization_logo(conn, str(access.organization_id), url)
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="organization.branding.update", actor_user_id=access.user_id,
            organization_id=access.organization_id, entity_type="organizations",
            entity_id=access.organization_id, after={"logo_url": url},
        )
        return True

    @strawberry.mutation
    async def create_school(self, info: "strawberry.Info", name: str, code: str) -> SchoolType:
        """Wizard B (inti) — guard `org.school.create` (org-level role)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ORG_SCHOOL_CREATE)
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().create_school(
                    token=ctx._token() or "",
                    name=name,
                    code=code,
                    request_headers=dict(info.context.request.headers),
                )
            except AppError as exc:
                raise GraphQLError(exc.message, extensions=exc.to_graphql_extensions()) from exc
            return SchoolType(
                id=strawberry.ID(str(row_gw.get("id"))),
                name=str(row_gw.get("name") or name),
                code=str(row_gw.get("code") or code),
            )
        try:
            school_id = onboarding.create_school(
                organization_id=access.organization_id, name=name, code=code,
                actor_user_id=access.user_id,
            )
        except ValueError as ve:
            raise GraphQLError(str(ve), extensions={"code": "CONFLICT"}) from ve
        from app.services.product_events import emit as _emit_event

        await _emit_event(
            "school.created",
            organization_id=access.organization_id,
            user_id=access.user_id,
            properties={"school_id": str(school_id)},
        )
        return SchoolType(id=strawberry.ID(str(school_id)), name=name, code=code)
