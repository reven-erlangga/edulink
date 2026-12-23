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
class SchoolActivationResult:
    organization_id: strawberry.ID
    subdomain: str
    school_name: str


@strawberry.type
class PlatformMutation:
    @strawberry.mutation
    async def activate_school_invitation(
        self, info: "strawberry.Info", token: str, new_password: str,
        school_name: str | None = None, logo_data_url: str | None = None,
        accept_dpa: bool = False,
    ) -> SchoolActivationResult:
        """Aktivasi akun admin sekolah dari undangan portal (publik, token sekali pakai).

        Portal membuat baris `school_invitations` (hash token, kedaluwarsa dari
        portal_settings). Di sini: set kata sandi owner, lengkapi nama/logo
        awal sekolah, tandai undangan accepted.
        """
        import base64 as _b64
        import hashlib
        import re as _re
        from datetime import datetime, timezone

        from sqlalchemy import create_engine
        from sqlalchemy import text as sa_text

        from app.core.config import settings as _settings

        if len(new_password or "") < 8:
            raise strawberry.exceptions.GraphQLError(
                "kata sandi minimal 8 karakter", extensions={"code": "BAD_REQUEST"}
            )
        token_hash = hashlib.sha256((token or "").strip().encode()).hexdigest()
        plat = create_engine(_settings().migration_url_platform)
        try:
            with plat.connect() as conn:
                inv = conn.execute(
                    sa_text(
                        "SELECT tenant_id, expires_at, accepted_at, revoked_at FROM school_invitations "
                        "WHERE token_hash = :h ORDER BY created_at DESC LIMIT 1"
                    ),
                    {"h": token_hash},
                ).mappings().first()
        finally:
            plat.dispose()
        if inv is None or inv["accepted_at"] is not None or inv["revoked_at"] is not None:
            raise strawberry.exceptions.GraphQLError(
                "undangan tidak valid atau sudah tidak berlaku", extensions={"code": "BAD_REQUEST"}
            )
        expires = inv["expires_at"]
        if expires.tzinfo is None:
            expires = expires.replace(tzinfo=timezone.utc)
        if expires < datetime.now(timezone.utc):
            raise strawberry.exceptions.GraphQLError(
                "undangan kedaluwarsa — minta portal mengirim ulang", extensions={"code": "BAD_REQUEST"}
            )
        org_id = str(inv["tenant_id"])
        from app.db.tenant_router import router

        row = await router.catalog.get_by_id(uuid.UUID(org_id))
        engine = router.acquire_by_row(row)
        subdomain = row.subdomain
        from argon2 import PasswordHasher

        from app.domains.tenant.services.scope import pinned_session as _pinned

        new_hash = PasswordHasher().hash(new_password)
        logo_url: str | None = None
        if logo_data_url:
            m = _re.match(r"^data:image/(png|jpeg|jpg|webp);base64,(.+)$", logo_data_url, _re.S)
            if not m:
                raise strawberry.exceptions.GraphQLError(
                    "logo harus PNG/JPEG/WebP", extensions={"code": "BAD_REQUEST"}
                )
            raw = _b64.b64decode(m.group(2), validate=True)
            if len(raw) > 1_500_000:
                raise strawberry.exceptions.GraphQLError(
                    "logo maksimal 1,5 MB", extensions={"code": "BAD_REQUEST"}
                )
            ext = "jpg" if m.group(1) in ("jpeg", "jpg") else m.group(1)
            key = f"logos/{uuid.uuid4().hex}.{ext}"
            from app.services.storage import get_storage

            get_storage().put_bytes(key, raw, f"image/{'jpeg' if ext == 'jpg' else ext}", "public, max-age=86400")
            base = (_settings().public_base_url or "http://localhost:8100").rstrip("/")
            logo_url = f"{base}/media/object/{key}"

        async with _pinned(engine, uuid.UUID(org_id), set()) as conn:
            owner = (await conn.execute(
                sa_text(
                    "SELECT u.id FROM users u JOIN user_roles ur ON ur.user_id = u.id "
                    "WHERE ur.role = 'owner' AND ur.school_id IS NULL LIMIT 1"
                )
            )).first()
            if owner is None:
                raise strawberry.exceptions.GraphQLError(
                    "akun owner sekolah tidak ditemukan", extensions={"code": "NOT_FOUND"}
                )
            await conn.execute(
                sa_text("UPDATE users SET password_hash = :h, updated_at = now() WHERE id = :u"),
                {"h": new_hash, "u": str(owner[0])},
            )
            org_name_row = (await conn.execute(
                sa_text("SELECT name FROM organizations WHERE id = :o"), {"o": org_id}
            )).scalar()
            final_name = (school_name or "").strip()[:255] or str(org_name_row)
            if logo_url:
                await conn.execute(
                    sa_text(
                        "UPDATE organizations SET name = :n, "
                        "branding = COALESCE(branding, '{}'::jsonb) || jsonb_build_object('logo_url', CAST(:l AS text)), "
                        "updated_at = now() WHERE id = :o"
                    ),
                    {"n": final_name, "l": logo_url, "o": org_id},
                )
            elif (school_name or "").strip():
                await conn.execute(
                    sa_text("UPDATE organizations SET name = :n, updated_at = now() WHERE id = :o"),
                    {"n": final_name, "o": org_id},
                )
            await conn.commit()
        if accept_dpa:
            from app.features.organizations.dpa import get_active_dpa

            dpa_version, _dpa_body, doc_hash = get_active_dpa()
            ip = info.context.request.client.host if info.context.request.client else None
            async with _pinned(engine, uuid.UUID(org_id), set()) as conn:
                await conn.execute(
                    sa_text(
                        "INSERT INTO dpa_acceptances (id, organization_id, user_id, dpa_version, document_hash, ip_address) "
                        "VALUES (:i, :o, :u, :v, :h, :ip)"
                    ),
                    {"i": str(uuid.uuid4()), "o": org_id, "u": str(owner[0]), "v": dpa_version, "h": doc_hash, "ip": ip},
                )
                await conn.commit()
        plat = create_engine(_settings().migration_url_platform)
        try:
            with plat.begin() as conn:
                conn.execute(
                    sa_text("UPDATE school_invitations SET accepted_at = now() WHERE token_hash = :h"),
                    {"h": token_hash},
                )
        finally:
            plat.dispose()
        return SchoolActivationResult(
            organization_id=strawberry.ID(org_id),
            subdomain=subdomain,
            school_name=final_name,
        )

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

    @strawberry.mutation
    async def create_platform_announcement(
        self, info: "strawberry.Info", tenant_id: str, title: str, body: str, is_pinned: bool = False
    ) -> bool:
        """SaaS admin → pengumuman untuk yayasan (audiens 'foundation').

        Ditulis ke DB tenant tujuan: announcement + notifikasi untuk
        owner/admin/treasurer yayasan. Author dicatat sebagai owner yayasan
        (FK users.id di DB tenant), pengirim/audit ada di portal.
        """
        ctx: PlatformContext = info.context
        ctx.protect("platform.organization.update")
        from datetime import datetime, timezone

        from sqlalchemy import text as sa_text

        if not title.strip() or not body.strip():
            raise strawberry.exceptions.GraphQLError(
                "judul dan isi wajib diisi", extensions={"code": "BAD_REQUEST"}
            )
        from app.db.tenant_router import router
        from app.domains.tenant.services.scope import pinned_session as _pinned

        row = await router.catalog.get_by_id(uuid.UUID(tenant_id))
        engine = router.acquire_by_row(row)
        org_id = str(row.id)
        now = datetime.now(timezone.utc)
        async with _pinned(engine, uuid.UUID(org_id), set()) as conn:
            author = (await conn.execute(
                sa_text(
                    "SELECT u.id FROM users u JOIN user_roles ur ON ur.user_id = u.id "
                    "WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
                    "AND ur.role IN ('owner','admin','treasurer') "
                    "ORDER BY CASE ur.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END LIMIT 1"
                ),
                {"org": org_id},
            )).first()
            if author is None:
                raise strawberry.exceptions.GraphQLError(
                    "tidak ada admin yayasan untuk tenant ini", extensions={"code": "NOT_FOUND"}
                )
            await conn.execute(
                sa_text(
                    "INSERT INTO announcements (id, organization_id, school_id, class_id, author_id, title, body, audience, is_pinned, published_at) "
                    "VALUES (:id, CAST(:org AS uuid), NULL, NULL, :author, :t, :b, 'foundation', :pin, :now)"
                ),
                {"id": str(uuid.uuid4()), "org": org_id, "author": author[0],
                 "t": title.strip(), "b": body.strip(), "pin": is_pinned, "now": now},
            )
            await conn.execute(
                sa_text(
                    "INSERT INTO notifications (id, organization_id, school_id, user_id, title, body, category, link) "
                    "SELECT gen_random_uuid(), CAST(:org AS uuid), NULL, ur.user_id, CAST(:t AS text), CAST(:b AS text), 'announcement', '/announcements' "
                    "FROM user_roles ur WHERE ur.organization_id = CAST(:org AS uuid) AND ur.is_active = true "
                    "AND ur.role IN ('owner','admin','treasurer')"
                ),
                {"org": org_id, "t": title.strip(), "b": body.strip()[:500]},
            )
            await conn.commit()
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
class ActiveDpaGql:
    version: str
    title: str
    body: str
    effective_at: str | None


@strawberry.type
class PlatformQuery:
    @strawberry.field
    async def active_dpa(self, info: "strawberry.Info") -> ActiveDpaGql:
        """DPA aktif untuk halaman legal publik (tanpa auth)."""
        from app.features.organizations.dpa import get_active_dpa

        version, body, _hash = get_active_dpa()
        return ActiveDpaGql(version=version, title=f"Data Processing Agreement v{version}", body=body, effective_at=None)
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
