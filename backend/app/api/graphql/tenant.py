"""GraphQL tenant schema — `/graphql`  (Fase 1: auth + context + guards).

Setiap request: JWT → verify_access() → compute_access() → context.
Resolver memakai guards require_permission + pinned runtime session (RLS).
"""
from __future__ import annotations

import uuid

import strawberry
from fastapi import Depends, Request
from strawberry.fastapi import BaseContext, GraphQLRouter

from app.core.permissions import Permission
from app.core.rbac import PermissionDenied
from app.db.tenant_router import TenantInactiveError, TenantNotFoundError, router
from app.domains.tenant.services import auth as auth_service
from app.domains.tenant.services import onboarding
from app.domains.tenant.services.auth import AuthError
from app.domains.tenant.services.scope import (
    Access,
    compute_access,
    pinned_session,
    session_factory,
)
from app.api.graphql.guards import require_permission

from sqlalchemy import text as sa_text


async def _it_config(ctx: TenantContext):
    """Baca allowlist `it` dari config engine (RLS-filtered) — Fase 1 wire."""
    from app.services.config import ConfigContext as Ctx, make_service
    from app.services.config_repo import SqlConfigRepo

    access = await ctx.authenticate()
    svc = make_service(SqlConfigRepo(ctx.db))
    c = Ctx(organization_id=str(access.organization_id))
    assignable = await svc.resolve(c, "school.it_assignable_roles")
    can_manage = await svc.resolve(c, "school.it_can_manage_admins")
    from app.domains.tenant.services.roles import it_config_from_resolution

    return it_config_from_resolution(str(assignable), bool(can_manage))


def _auth_error(e: AuthError) -> strawberry.exceptions.GraphQLError:
    return strawberry.exceptions.GraphQLError(
        str(e), extensions={"code": e.code}
    )


def _config_denied(e: PermissionDenied) -> strawberry.exceptions.GraphQLError:
    return strawberry.exceptions.GraphQLError(
        str(e), extensions={"code": "PERMISSION_DENIED", "reason": e.args[0]}
    )


# ---------------------------------------------------------------------------
# Context
# ---------------------------------------------------------------------------
class TenantContext(BaseContext):
    def __init__(self, request: Request) -> None:
        self.request = request
        self.access: Access | None = None
        self.db = None  # engine tenant aktif (diisi saat authenticate)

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
            raise strawberry.exceptions.GraphQLError(
                "Autentikasi diperlukan", extensions={"code": "UNAUTHENTICATED"}
            )
        payload = auth_service.verify_access(token)
        org_id = uuid.UUID(payload["org"])
        # PC-3: catalog resolve → status gating + engine per tenant
        try:
            tenant_row = await router.catalog.get_by_id(org_id)
        except TenantNotFoundError:
            raise strawberry.exceptions.GraphQLError(
                "Tenant tidak terdaftar di katalog",
                extensions={"code": "TENANT_NOT_FOUND"},
            )
        except TenantInactiveError as e:
            raise strawberry.exceptions.GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            )
        try:
            engine = router.acquire_by_row(tenant_row)
        except TenantInactiveError as e:
            raise strawberry.exceptions.GraphQLError(
                f"Tenant tidak aktif (status={e.status})",
                extensions={"code": "TENANT_SUSPENDED", "status": e.status},
            )
        self.db = engine
        self.access = compute_access(
            uuid.UUID(payload["sub"]), org_id, db_name=tenant_row.db_name
        )
        return self.access


async def tenant_context_getter(request: Request) -> TenantContext:
    return TenantContext(request)


# ---------------------------------------------------------------------------
# Types & resolvers
# ---------------------------------------------------------------------------
@strawberry.type
class SchoolType:
    id: strawberry.ID
    name: str
    code: str


@strawberry.type
class RoleType:
    role: str
    school_id: strawberry.ID | None


@strawberry.type
class MeType:
    user_id: strawberry.ID
    organization_id: strawberry.ID
    roles: list[RoleType]
    permissions: list[str]
    accessible_school_ids: list[strawberry.ID]


@strawberry.input
class LoginArgs:
    subdomain: str | None = None
    email: str
    password: str


@strawberry.type
class AuthPayload:
    access_token: str
    refresh_token: str


async def _resolve_me(info: "strawberry.Info") -> MeType:
    access = await info.context.authenticate()
    return MeType(
        user_id=str(access.user_id),
        organization_id=str(access.organization_id),
        roles=[RoleType(role=r.role, school_id=str(r.school_id) if r.school_id else None)
               for r in access.authz.user_roles],
        permissions=list(sorted(access.permissions)),
        accessible_school_ids=[str(s) for s in access.accessible_schools],
    )


@strawberry.type
class TenantMutation:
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
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "CONFLICT"}) from ve
        return SchoolType(id=str(school_id), name=name, code=code)

    @strawberry.mutation
    async def assign_role(
        self, info: "strawberry.Info", user_id: strawberry.ID, role: str,
        school_id: strawberry.ID | None = None,
    ) -> bool:
        """Guarded RBAC — delegasi `it` & org admin, invariant D1–D6 (`21` §21.3)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        # org admin pakai `org.role.assign`, `it` memakai `role.assign`
        if any(r.role in ("owner", "admin") and r.school_id is None for r in access.authz.user_roles):
            require_permission(access, Permission.ORG_ROLE_ASSIGN)
        else:
            require_permission(access, Permission.ROLE_ASSIGN)
        it_cfg = await _it_config(ctx)
        from app.domains.tenant.services.roles import role_assign as _assign
        from app.core.rbac import PermissionDenied
        try:
            _assign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise strawberry.exceptions.GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
        return True

    @strawberry.mutation
    async def unassign_role(
        self, info: "strawberry.Info", user_id: strawberry.ID, role: str,
        school_id: strawberry.ID | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if any(r.role in ("owner", "admin") and r.school_id is None for r in access.authz.user_roles):
            require_permission(access, Permission.ORG_ROLE_ASSIGN)
        else:
            require_permission(access, Permission.ROLE_ASSIGN)
        it_cfg = await _it_config(ctx)
        from app.domains.tenant.services.roles import role_unassign as _unassign
        from app.core.rbac import PermissionDenied
        try:
            _unassign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise strawberry.exceptions.GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise strawberry.exceptions.GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
        return True

    @strawberry.mutation
    async def auth_login(self, info: "strawberry.Info", args: LoginArgs) -> AuthPayload:
        req = info.context.request
        try:
            pair = await auth_service.login(
                args.email, args.password, args.subdomain,
                device=req.client.host if req.client else None,
                ip=req.client.host if req.client else None,
                user_agent=req.headers.get("user-agent"),
            )
        except AuthError as e:
            raise _auth_error(e) from e
        return AuthPayload(access_token=pair.access_token, refresh_token=pair.refresh_token)

    @strawberry.mutation
    async def auth_refresh(
        self, info: "strawberry.Info", refresh_token: str, subdomain: str | None = None
    ) -> AuthPayload:
        req = info.context.request
        try:
            pair = await auth_service.refresh(
                refresh_token,
                subdomain=subdomain,
                device=req.client.host if req.client else None,
                ip=req.client.host if req.client else None,
                user_agent=req.headers.get("user-agent"),
            )
        except AuthError as e:
            raise _auth_error(e) from e
        return AuthPayload(access_token=pair.access_token, refresh_token=pair.refresh_token)

    @strawberry.mutation
    async def auth_logout(
        self, info: "strawberry.Info", refresh_token: str, subdomain: str | None = None
    ) -> bool:
        try:
            await auth_service.logout(refresh_token, subdomain=subdomain)
        except AuthError as e:
            raise _auth_error(e) from e
        return True


@strawberry.type
class TenantQuery:
    me: MeType = strawberry.field(resolver=_resolve_me)

    @strawberry.field
    async def schools(self, info: "strawberry.Info") -> list[SchoolType]:
        """Guarded `school.read`; hasil dibatasi RLS snapshot accessible_schools."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_READ)
        engine = ctx.db  # PC-3: engine tenant dari router (bukan global)
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            res = await conn.execute(
                sa_text("SELECT id, name, code FROM schools WHERE is_active ORDER BY name")
            )
            rows = res.fetchall()
        return [SchoolType(id=str(r[0]), name=r[1], code=r[2]) for r in rows]


_schema = strawberry.Schema(query=TenantQuery, mutation=TenantMutation)


graphql_tenant_router: GraphQLRouter = GraphQLRouter(
    _schema,
    path="/graphql",
    context_getter=tenant_context_getter,
    graphql_ide="in-playground",
)
