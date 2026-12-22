"""GraphQL platform schema — `/admin/graphql` (Fase 1 inti).

Namespace `platform.*` — TIDAK pernah menyentuh tabel tenant via union role;
menulis tenant DB mewakili operasi onboarding (audit `platform_audit_logs`).
"""
from __future__ import annotations

import uuid

import strawberry
from fastapi import Request
from strawberry.fastapi import BaseContext, GraphQLRouter

from app.domains.platform.services import auth as plat_auth
from app.domains.tenant.services.auth import AuthError
from app.domains.tenant.services.onboarding import create_organization


class PlatformContext(BaseContext):
    def __init__(self, request: Request) -> None:
        self.request = request
        self.claims: dict | None = None

    def _token(self) -> str | None:
        h = self.request.headers.get("authorization") or ""
        return h[7:] if h.lower().startswith("bearer ") else None

    def authenticate(self) -> dict:
        if self.claims is not None:
            return self.claims
        token = self._token()
        if token is None:
            raise strawberry.exceptions.GraphQLError(
                "Autentikasi platform diperlukan", extensions={"code": "UNAUTHENTICATED"}
            )
        try:
            self.claims = plat_auth.verify_platform_token(token)
        except AuthError as e:
            raise strawberry.exceptions.GraphQLError(str(e), extensions={"code": e.code}) from e
        return self.claims

    def protect(self, permission: str) -> dict:
        claims = self.authenticate()
        if not plat_auth.has_platform_permission(claims, permission):
            raise strawberry.exceptions.GraphQLError(
                "Akses ditolak — izin platform tidak dimiliki",
                extensions={"code": "PERMISSION_DENIED", "permission": permission},
            )
        return claims


async def platform_context_getter(request: Request) -> PlatformContext:
    return PlatformContext(request)


@strawberry.type
class PlatformMe:
    platform_user_id: strawberry.ID
    role: str
    permissions: list[str]


@strawberry.type
class OrgCreated:
    organization_id: strawberry.ID
    subdomain: str
    owner_user_id: strawberry.ID


@strawberry.input
class CreateOrgArgs:
    name: str
    subdomain: str
    owner_email: str
    owner_password: str
    owner_full_name: str
    plan_code: str | None = None


@strawberry.type
class PlatformMutation:
    @strawberry.mutation
    async def platform_login(self, info: "strawberry.Info", email: str, password: str) -> str:
        try:
            uid, role = plat_auth.platform_login(email, password)
        except AuthError as e:
            raise strawberry.exceptions.GraphQLError(str(e), extensions={"code": e.code}) from e
        return plat_auth.issue_platform_token(uid, role)

    @strawberry.mutation
    async def create_organization(self, info: "strawberry.Info", args: CreateOrgArgs) -> OrgCreated:
        ctx: PlatformContext = info.context
        claims = ctx.protect("platform.organization.create")

        actor = uuid.UUID(claims["sub"])
        try:
            org_id, owner_id, role_id, _ = create_organization(
                name=args.name,
                subdomain=args.subdomain,
                owner_email=args.owner_email,
                owner_password=args.owner_password,
                full_name=args.owner_full_name,
                actor_platform_user_id=actor,
                plan_code=args.plan_code,
            )
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(
                str(ve), extensions={"code": "CONFLICT"}
            ) from ve
        from app.services.product_events import emit as _emit_event

        await _emit_event(
            "organization.created",
            organization_id=org_id,
            user_id=owner_id,
            actor_role="superadmin",
            properties={"subdomain": args.subdomain.lower().strip(), "plan_code": args.plan_code},
        )
        return OrgCreated(
            organization_id=str(org_id),
            subdomain=args.subdomain.lower().strip(),
            owner_user_id=str(owner_id),
        )


    @strawberry.mutation
    async def tenant_cache_invalidate(self, info: "strawberry.Info", tenant_id: str) -> bool:
        """PC-5 — dipanggil Laravel saat suspend/activate/markPaid (
        supaya TenantCatalog cache TTL 300s tidak menunda status)."""
        ctx: PlatformContext = info.context
        ctx.protect("platform.organization.update")
        from app.db.tenant_router import router

        router.catalog.invalidate(tenant_id)
        return True


@strawberry.type
class FunnelStage:
    stage: str
    organizations: int
    events: int


def _platform_sync_engine():
    from sqlalchemy import create_engine

    from app.core.config import settings

    return create_engine(settings().migration_url_platform)


# Event "aksi inti" untuk Weekly Active School (plans/15 §15.5) — prefix attendance.* + login.
_CORE_EVENT_PREFIXES = ("attendance.",)
_CORE_EVENTS_EXACT = ("auth.login",)


@strawberry.type
class PlatformQuery:
    @strawberry.field
    async def weekly_active_schools(self, info: "strawberry.Info", days: int = 7) -> int:
        """North Star: jumlah organization dengan ≥1 aksi inti dalam N hari terakhir."""
        ctx: PlatformContext = info.context
        ctx.protect("platform.stats.read")
        from sqlalchemy import text as sa_text

        engine = _platform_sync_engine()
        try:
            with engine.connect() as conn:
                n = conn.execute(
                    sa_text(
                        "SELECT count(DISTINCT organization_id) FROM product_events "
                        "WHERE organization_id IS NOT NULL "
                        "AND occurred_at >= now() - (:d || ' days')::interval "
                        "AND (event LIKE 'attendance.%' OR event = 'auth.login')"
                    ),
                    {"d": max(1, min(days, 90))},
                ).scalar()
            return int(n or 0)
        finally:
            engine.dispose()

    @strawberry.field
    async def onboarding_funnel(self, info: "strawberry.Info") -> list[FunnelStage]:
        """Funnel onboarding per tahap (organization distinct) — kita tahu di mana org berhenti."""
        ctx: PlatformContext = info.context
        ctx.protect("platform.stats.read")
        from sqlalchemy import text as sa_text

        stages = ["organization.created", "school.created", "auth.login", "attendance.submit"]
        engine = _platform_sync_engine()
        try:
            with engine.connect() as conn:
                rows = conn.execute(
                    sa_text(
                        "SELECT event, count(*) AS events, count(DISTINCT organization_id) AS orgs "
                        "FROM product_events WHERE event = ANY(:stages) GROUP BY event"
                    ),
                    {"stages": stages},
                ).mappings().all()
            by_stage = {r["event"]: r for r in rows}
            return [
                FunnelStage(
                    stage=s,
                    organizations=int(by_stage[s]["orgs"]) if s in by_stage else 0,
                    events=int(by_stage[s]["events"]) if s in by_stage else 0,
                )
                for s in stages
            ]
        finally:
            engine.dispose()

    @strawberry.field
    async def me(self, info: "strawberry.Info") -> PlatformMe:
        claims = info.context.authenticate()
        return PlatformMe(
            platform_user_id=str(claims["sub"]),
            role=claims["role"],
            permissions=list(claims.get("perms") or []),
        )

    @strawberry.field
    def health(self) -> str:  # noqa: A003
        return "edulink platform ok"


_schema = strawberry.Schema(query=PlatformQuery, mutation=PlatformMutation)

graphql_platform_router: GraphQLRouter = GraphQLRouter(
    _schema,
    path="/admin/graphql",
    context_getter=platform_context_getter,
    graphql_ide="in-playground",
)
