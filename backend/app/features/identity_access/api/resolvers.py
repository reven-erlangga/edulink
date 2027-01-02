"""Resolver GraphQL feature identity_access (plans/33).

Dipindah verbatim dari `TenantQuery`/`TenantMutation` di
`app.api.graphql.tenant` (kecuali nama kelas gabungan
`IdentityQuery`/`IdentityMutation` untuk `merge_types`). Logika bisnis
tetap didelegasikan ke service domain lama (`auth`, `roles`, config
engine); semua SQL feature ini tinggal di `infrastructure/repository.py`.
"""
from __future__ import annotations

import uuid

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.core.rbac import ItConfig, PermissionDenied
from app.domains.tenant.services import auth as auth_service
from app.domains.tenant.services.auth import AuthError
from app.domains.tenant.services.scope import pinned_session
from app.features.identity_access.api.types import (
    AuthPayload,
    ImportErrorType,
    ImportResultType,
    ImportUserInput,
    InvitationType,
    LoginArgs,
    MeType,
    RoleMatrixType,
    RoleType,
    SessionType,
    StudentActivationOK,
    UserType,
)
from app.features.identity_access.infrastructure import repository as repo
from app.gateway.adapters import AccessServiceGateway, AuthServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError
from app.shared.graphql_ids import gid, gid_opt


def _gql_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _request_headers(info: "strawberry.Info") -> dict[str, str]:
    return dict(info.context.request.headers)


def _invitation_from_gateway(data: dict[str, object]) -> InvitationType:
    email_raw = data.get("email")
    phone_raw = data.get("phone")
    return InvitationType(
        id=gid(data.get("id")),
        full_name=str(data.get("full_name") or data.get("name") or ""),
        email=str(email_raw) if email_raw is not None else None,
        phone=str(phone_raw) if phone_raw is not None else None,
        role=str(data.get("role") or ""),
        school_id=gid_opt(data.get("school_id") or None),
        status=str(data.get("status") or "pending"),
        expires_at=str(data.get("expires_at") or ""),
        created_at=str(data.get("created_at") or ""),
    )


async def _it_config(ctx: TenantContext) -> ItConfig:
    """Baca allowlist `it` dari config engine (RLS-filtered) — Fase 1 wire."""
    from app.services.config import ConfigContext as Ctx
    from app.services.config import make_service
    from app.services.config_repo import SqlConfigRepo

    access = await ctx.authenticate()
    svc = make_service(SqlConfigRepo(ctx.db))
    c = Ctx(organization_id=str(access.organization_id))
    assignable = await svc.resolve(c, "school.it_assignable_roles")
    can_manage = await svc.resolve(c, "school.it_can_manage_admins")
    from app.domains.tenant.services.roles import it_config_from_resolution

    return it_config_from_resolution(str(assignable), bool(can_manage))


def _auth_error(e: AuthError) -> GraphQLError:
    return GraphQLError(
        str(e), extensions={"code": e.code}
    )


def _config_denied(e: PermissionDenied) -> GraphQLError:
    return GraphQLError(
        str(e), extensions={"code": "PERMISSION_DENIED", "reason": e.args[0]}
    )


async def _resolve_me(info: "strawberry.Info") -> MeType:
    access = await info.context.authenticate()
    if domain_enabled("auth") and info.context._token():
        try:
            data = await AuthServiceGateway().me(
                token=info.context._token() or "",
                request_headers=_request_headers(info),
            )
        except AppError as exc:
            raise _gql_error(exc) from exc
        raw_roles = data.get("roles") or []
        roles = [
            RoleType(role=str(r.get("role") if isinstance(r, dict) else r), school_id=None)
            for r in raw_roles
        ]
        return MeType(
            user_id=gid(data.get("user_id") or data.get("id") or access.user_id),
            organization_id=gid(data.get("organization_id") or data.get("org_id") or access.organization_id),
            full_name=str(data.get("full_name") or data.get("name") or ""),
            email=str(data.get("email") or ""),
            phone=data.get("phone"),
            photo_url=data.get("photo_url"),
            roles=roles,
            permissions=list(sorted(str(p) for p in (data.get("permissions") or []))),
            accessible_school_ids=[gid(s) for s in (data.get("accessible_school_ids") or [])],
        )
    full_name, email, phone, photo_url = "", "", None, None
    async with pinned_session(
        info.context.db, access.organization_id, access.accessible_schools
    ) as conn:
        row = await repo.fetch_me_profile(conn, access.user_id)
        if row:
            full_name = row["full_name"] or ""
            email = row["email"] or ""
            phone = row["phone"]
            photo_url = row["photo_url"]
    return MeType(
        user_id=gid(access.user_id),
        organization_id=gid(access.organization_id),
        full_name=full_name,
        email=email,
        phone=phone,
        photo_url=photo_url,
        roles=[RoleType(role=r.role, school_id=gid_opt(r.school_id))
               for r in access.authz.user_roles],
        permissions=list(sorted(access.permissions)),
        accessible_school_ids=[gid(s) for s in access.accessible_schools],
    )


@strawberry.type
class IdentityQuery:
    me: MeType = strawberry.field(resolver=_resolve_me)

    @strawberry.field
    async def users(
        self, info: "strawberry.Info", search: str | None = None,
        role: str | None = None, status: str | None = None,
        limit: int = 50, offset: int = 0,
    ) -> list[UserType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        if domain_enabled("auth") and ctx._token():
            try:
                rows_gw = await AuthServiceGateway().users(
                    token=ctx._token() or "",
                    search=search,
                    limit=limit,
                    offset=offset,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            out_gw: list[UserType] = []
            for u in rows_gw:
                roles_gw = [
                    RoleType(role=str(r), school_id=None)
                    for r in (u.get("roles") or [])
                ]
                if role and not any(x.role == role for x in roles_gw):
                    continue
                if status:
                    want_active = status.strip().lower() in {"active", "aktif", "true", "1"}
                    if bool(u.get("is_active")) != want_active:
                        continue
                out_gw.append(
                    UserType(
                        id=gid(u.get("id")),
                        full_name=str(u.get("full_name") or ""),
                        email=str(u.get("email") or ""),
                        phone=u.get("phone"),
                        is_active=bool(u.get("is_active")),
                        roles=roles_gw,
                    )
                )
            return out_gw
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.fetch_users(
                conn, access.organization_id, search=search, status=status,
                limit=limit, offset=offset,
            )
        out: list[UserType] = []
        for r in rows:
            roles_list: list[RoleType] = []
            if r[5]:
                for chunk in str(r[5]).split(","):
                    if ":" in chunk:
                        rr, sid = chunk.split(":", 1)
                        roles_list.append(RoleType(role=rr, school_id=gid(sid) if sid else None))
            if role and not any(x.role == role for x in roles_list):
                continue
            out.append(UserType(
                id=gid(r[0]), full_name=r[1], email=r[2], phone=r[3],
                is_active=bool(r[4]), roles=roles_list,
            ))
        return out

    @strawberry.field
    async def invitations(self, info: "strawberry.Info", status: str | None = None) -> list[InvitationType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        if domain_enabled("auth") and ctx._token():
            try:
                rows_gw = await AuthServiceGateway().invitations(
                    token=ctx._token() or "",
                    status=status,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return [_invitation_from_gateway(r) for r in rows_gw]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.fetch_invitations(conn, access.organization_id, status=status)
        return [
            InvitationType(
                id=gid(r[0]), full_name=r[1], email=r[2], phone=r[3], role=r[4],
                school_id=gid_opt(r[5]), status=r[6],
                expires_at=r[7].isoformat() if r[7] else "", created_at=r[8].isoformat() if r[8] else "",
            )
            for r in rows
        ]

    @strawberry.field
    async def sessions(self, info: "strawberry.Info") -> list[SessionType]:
        """US-03: daftar perangkat/sesi aktif milik sendiri."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if domain_enabled("auth") and ctx._token():
            try:
                items = await AuthServiceGateway().sessions(
                    token=ctx._token() or "", request_headers=_request_headers(info)
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return [
                SessionType(
                    id=gid(r.get("id")),
                    device=r.get("device"),
                    ip=r.get("ip"),
                    user_agent=r.get("user_agent"),
                    expires_at=str(r.get("expires_at") or ""),
                    created_at=str(r.get("created_at") or ""),
                )
                for r in items
            ]
        rows = auth_service.list_sessions(access.user_id, db_name=access.db_name)
        return [
            SessionType(
                id=gid(r["id"]), device=r.get("device"), ip=r.get("ip"),
                user_agent=r.get("user_agent"),
                expires_at=r["expires_at"].isoformat() if r.get("expires_at") else "",
                created_at=r["created_at"].isoformat() if r.get("created_at") else "",
            )
            for r in rows
        ]

    @strawberry.field
    async def role_matrix(self, info: "strawberry.Info") -> list[RoleMatrixType]:
        ctx: TenantContext = info.context
        await ctx.authenticate()
        if domain_enabled("access") and ctx._token():
            try:
                rows = await AccessServiceGateway().roles(
                    token=ctx._token() or "",
                    default=True,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return [
                RoleMatrixType(role=str(r.get("role") or ""), permissions=list(r.get("permissions") or []))
                for r in rows
            ]
        from app.core.permissions import DEFAULT_ROLE_PERMISSIONS
        return [RoleMatrixType(role=r, permissions=sorted(list(p))) for r, p in DEFAULT_ROLE_PERMISSIONS.items()]


    @strawberry.field
    async def audit_logs(
        self, info: "strawberry.Info", user_id: strawberry.ID | None = None, limit: int = 50
    ) -> list[str]:
        """U14: riwayat audit akun (guard audit.read). Return JSON ringkas per baris."""
        import json as _json

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.AUDIT_READ)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await repo.fetch_audit_logs(conn, user_id=user_id, limit=limit)
        return [
            _json.dumps(
                {"action": r[0], "actor": str(r[1]) if r[1] else None,
                 "entity": r[2], "at": r[3].isoformat() if r[3] else None},
                ensure_ascii=False,
            )
            for r in rows
        ]

@strawberry.type
class IdentityMutation:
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
        if domain_enabled("access") and ctx._token():
            try:
                await AccessServiceGateway().assign_role(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    role=role,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return True
        it_cfg = await _it_config(ctx)
        from app.core.rbac import PermissionDenied
        from app.domains.tenant.services.roles import role_assign as _assign
        try:
            _assign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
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
        if domain_enabled("access") and ctx._token():
            try:
                await AccessServiceGateway().revoke_role(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    role=role,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return True
        it_cfg = await _it_config(ctx)
        from app.core.rbac import PermissionDenied
        from app.domains.tenant.services.roles import role_unassign as _unassign
        try:
            _unassign(
                access=access,
                it_cfg=it_cfg,
                target_user_id=uuid.UUID(str(user_id)),
                target_school_id=uuid.UUID(str(school_id)) if school_id else None,
                role=role,
            )
        except PermissionDenied as d:
            raise GraphQLError(
                str(d), extensions={"code": "PERMISSION_DENIED", "reason": str(d)}
            ) from d
        except ValueError as ve:
            raise GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
        return True

    @strawberry.mutation
    async def auth_login(self, info: "strawberry.Info", args: LoginArgs) -> AuthPayload:
        req = info.context.request
        if domain_enabled("auth"):
            try:
                out = await AuthServiceGateway().login(
                    tenant=args.subdomain or req.headers.get("x-tenant-host"),
                    identifier=args.email,
                    password=args.password,
                    device=req.client.host if req.client else None,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return AuthPayload(
                access_token=str(out.get("access_token") or ""),
                refresh_token=str(out.get("refresh_token") or ""),
            )
        try:
            pair = await auth_service.login(
                args.email, args.password, args.subdomain,
                device=req.client.host if req.client else None,
                ip=req.client.host if req.client else None,
                user_agent=req.headers.get("user-agent"),
            )
        except AuthError as e:
            raise _auth_error(e) from e
        try:
            from app.services.product_events import emit as _emit_event

            claims = auth_service.verify_access(pair.access_token)
            await _emit_event(
                "auth.login",
                organization_id=claims.get("org") or claims.get("organization_id"),
                user_id=claims.get("sub"),
                properties={"subdomain": args.subdomain},
            )
        except Exception:  # noqa: BLE001 — metrik tidak boleh menggagalkan login
            pass
        return AuthPayload(access_token=pair.access_token, refresh_token=pair.refresh_token)

    @strawberry.mutation
    async def auth_refresh(
        self, info: "strawberry.Info", refresh_token: str, subdomain: str | None = None
    ) -> AuthPayload:
        req = info.context.request
        if domain_enabled("auth"):
            try:
                out = await AuthServiceGateway().refresh(
                    refresh_token=refresh_token,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return AuthPayload(
                access_token=str(out.get("access_token") or ""),
                refresh_token=str(out.get("refresh_token") or ""),
            )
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
        if domain_enabled("auth"):
            try:
                await AuthServiceGateway().logout(
                    refresh_token=refresh_token,
                    access_token=info.context._token(),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return True
        try:
            await auth_service.logout(refresh_token, subdomain=subdomain)
        except AuthError as e:
            raise _auth_error(e) from e
        return True

    @strawberry.mutation
    async def change_password(
        self, info: "strawberry.Info", old_password: str, new_password: str,
        keep_refresh_token: str | None = None,
    ) -> bool:
        """US-06: ganti password sendiri → cabut sesi lain kecuali sesi aktif.
        `keep_refresh_token` dikirim SPA (token di localStorage); cookie
        `edulink_rt` tetap dipakai sebagai fallback untuk app web client."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().change_password(
                    token=ctx._token() or "",
                    old_password=old_password,
                    new_password=new_password,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        refresh_hint = keep_refresh_token or info.context.request.cookies.get("edulink_rt")
        keep = None
        if refresh_hint:
            import hashlib as _hl

            keep = _hl.sha256(refresh_hint.encode()).hexdigest()
        try:
            auth_service.change_password(
                access.user_id, old_password, new_password,
                db_name=access.db_name, keep_refresh_hash=keep,
            )
        except AuthError as e:
            raise _auth_error(e) from e
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="user.change_password", actor_user_id=access.user_id,
            organization_id=access.organization_id, entity_type="users",
            entity_id=access.user_id, after={"changed": True},
        )
        return True

    @strawberry.mutation
    async def update_my_profile(
        self, info: "strawberry.Info",
        full_name: str | None = None,
        phone: str | None = None,
        photo_url: str | None = None,
    ) -> MeType:
        """Profil sendiri: nama, nomor HP, URL foto profil. None = tidak diubah;
        string kosong pada phone/photo_url = dikosongkan. Email tidak bisa diubah di sini."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()

        def _invalid(msg: str) -> GraphQLError:
            return GraphQLError(msg, extensions={"code": "VALIDATION_FAILED"})

        updates: dict[str, str | None] = {}
        if full_name is not None:
            name = full_name.strip()
            if not name or len(name) > 255:
                raise _invalid("Nama lengkap wajib diisi (maksimal 255 karakter).")
            updates["full_name"] = name
        if phone is not None:
            p = phone.strip()
            if len(p) > 30:
                raise _invalid("Nomor HP maksimal 30 karakter.")
            updates["phone"] = p or None
        if photo_url is not None:
            u = photo_url.strip()
            if u and (len(u) > 500 or not u.startswith(("http://", "https://"))):
                raise _invalid("URL foto profil harus diawali http:// atau https:// (maksimal 500 karakter).")
            updates["photo_url"] = u or None
        if updates:
            async with pinned_session(
                ctx.db, access.organization_id, access.accessible_schools
            ) as conn:
                await repo.update_my_profile_fields(conn, access.user_id, updates)
                await conn.commit()
            from app.domains.tenant.services import audit as _audit

            _audit.audit(
                action="user.update_profile", actor_user_id=access.user_id,
                organization_id=access.organization_id, entity_type="users",
                entity_id=access.user_id, after={"fields": sorted(updates)},
            )
        return await _resolve_me(info)

    @strawberry.mutation
    async def update_avatar(self, info: "strawberry.Info", asset_code: strawberry.ID) -> MeType:
        """Set avatar from a presigned upload key (``avatars/...``)."""
        from app.core.config import settings as _settings

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        key = str(asset_code).strip()
        if not key.startswith(("avatars/", "logos/")) or ".." in key or len(key) > 255:
            raise GraphQLError(
                "assetCode avatar tidak valid", extensions={"code": "VALIDATION_FAILED"}
            )
        base = (_settings().public_base_url or str(info.context.request.base_url)).rstrip("/")
        photo_url = f"{base}/media/object/{key}"
        async with pinned_session(
            ctx.db, access.organization_id, access.accessible_schools
        ) as conn:
            await repo.update_my_profile_fields(conn, access.user_id, {"photo_url": photo_url})
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="user.update_profile",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            entity_type="users",
            entity_id=access.user_id,
            after={"fields": ["photo_url"]},
        )
        return await _resolve_me(info)

    @strawberry.mutation
    async def revoke_session(self, info: "strawberry.Info", session_id: strawberry.ID) -> bool:
        """US-03: kick 1 device."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if domain_enabled("auth") and ctx._token():
            try:
                ok = await AuthServiceGateway().revoke_session(
                    token=ctx._token() or "",
                    session_id=str(session_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            if not ok:
                raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
            return True
        ok = auth_service.revoke_session(access.user_id, uuid.UUID(str(session_id)), db_name=access.db_name)
        if not ok:
            raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
        return True

    @strawberry.mutation
    async def revoke_all_sessions(self, info: "strawberry.Info") -> bool:
        """US-03: logout semua device."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().revoke_all_sessions(
                    token=ctx._token() or "", request_headers=_request_headers(info)
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        auth_service.revoke_all(access.user_id, db_name=access.db_name)
        return True

    @strawberry.mutation
    async def request_password_reset(self, info: "strawberry.Info", user_id: strawberry.ID) -> str:
        """US-07: admin minta token reset untuk user (single-use 24 jam)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_RESET_PASSWORD)
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().request_password_reset(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        try:
            token = auth_service.request_password_reset(uuid.UUID(str(user_id)), db_name=access.db_name)
        except AuthError as e:
            raise _auth_error(e) from e
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="user.request_reset", actor_user_id=access.user_id,
            organization_id=access.organization_id, entity_type="users",
            entity_id=uuid.UUID(str(user_id)), after={"issued": True},
        )
        # Email reset (fail-open — token tetap dikembalikan untuk salin manual)
        try:
            from app.services.mailer import mail_config, reset_mail, send_mail

            cfg = mail_config()
            engine = ctx.db
            target_email: str | None = None
            target_name = "Pengguna"
            org_name = "Sekolah"
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                _u = await repo.fetch_user_email_name(_c, user_id)
                if _u:
                    target_email, target_name = _u["email"], _u["full_name"] or "Pengguna"
                _org = await repo.fetch_organization_name(_c, access.organization_id)
                if _org:
                    org_name = _org
            if target_email:
                subject, body = reset_mail(target_name, org_name, token, cfg["frontend_url"])
                send_mail(target_email, subject, body)
        except Exception:  # noqa: BLE001
            pass
        return token

    @strawberry.mutation
    async def reset_password(
        self, info: "strawberry.Info", token: str, new_password: str, subdomain: str | None = None
    ) -> bool:
        """US-07 public: tukar token → password baru."""
        sd = subdomain or info.context.subdomain_hint()
        if domain_enabled("auth"):
            try:
                return await AuthServiceGateway().reset_password(
                    token_value=token,
                    password=new_password,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        try:
            auth_service.reset_password_with_token(sd, token, new_password)
        except AuthError as e:
            raise _auth_error(e) from e
        return True

    @strawberry.mutation
    async def activate_invitation(
        self, info: "strawberry.Info", token: str, password: str,
        full_name: str | None = None, phone: str | None = None,
        email: str | None = None, subdomain: str | None = None,
    ) -> StudentActivationOK:
        from app.db.tenant_router import router as tenant_router
        sd = (subdomain or info.context.subdomain_hint())
        if not sd:
            raise GraphQLError("subdomain diperlukan", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("auth"):
            try:
                out = await AuthServiceGateway().accept_invitation(
                    invitation_token=token,
                    password=password,
                    full_name=full_name,
                    phone=phone,
                    email=email,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return StudentActivationOK(ok=True, user_id=gid(out.get("user_id")))
        row = await tenant_router.catalog.get_by_subdomain(sd.strip().lower())
        if row is None or not row.is_active:
            raise GraphQLError("tenant tidak aktif", extensions={"code": "TENANT_SUSPENDED"})

        from app.domains.tenant.services.auth import _owner_engine as auth_owner_engine
        engine = auth_owner_engine(row.db_name)
        from datetime import datetime, timezone
        user_id = uuid.uuid4()
        with engine.begin() as conn:
            inv = repo.fetch_invitation_by_token_sync(conn, token.strip())
            if inv is None:
                raise GraphQLError("undangan tidak valid", extensions={"code": "NOT_FOUND"})
            if inv["status"] != "pending":
                raise GraphQLError("undangan sudah dipakai/dibatalkan", extensions={"code": "CONFLICT"})
            if inv["expires_at"] < datetime.now(timezone.utc):
                raise GraphQLError("undangan kedaluwarsa", extensions={"code": "CONFLICT"})

            email_norm = (email or inv["email"] or "").strip().lower()
            if not email_norm:
                raise GraphQLError("email wajib", extensions={"code": "BAD_REQUEST"})
            dup = repo.exists_user_by_email_sync(conn, inv["organization_id"], email_norm)
            if dup:
                raise GraphQLError("email sudah digunakan", extensions={"code": "CONFLICT"})

            fullname = (full_name or inv["full_name"] or "Pengguna").strip()
            phone_val = phone or inv["phone"]
            from argon2 import PasswordHasher as _Argon2Ph
            pw_hash = _Argon2Ph().hash(password)

            repo.insert_user_sync(
                conn, user_id=user_id, organization_id=inv["organization_id"],
                email=email_norm, password_hash=pw_hash, full_name=fullname,
                phone=phone_val,
            )
            role = inv["role"]
            school_id = inv["school_id"]
            if role in ("owner", "admin", "treasurer"):
                repo.insert_user_role_org_sync(
                    conn, role_id=uuid.uuid4(), organization_id=inv["organization_id"],
                    user_id=user_id, role=role,
                )
            else:
                if school_id is None:
                    raise GraphQLError("undangan school-level tanpa school_id", extensions={"code": "PRECONDITION_FAILED"})
                repo.insert_user_role_school_sync(
                    conn, role_id=uuid.uuid4(), organization_id=inv["organization_id"],
                    user_id=user_id, school_id=school_id, role=role,
                )
            repo.mark_invitation_used_sync(conn, user_id=user_id, invitation_id=inv["id"])

        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.activate_invitation",
            actor_user_id=user_id,
            organization_id=inv["organization_id"],
            school_id=school_id,
            entity_type="user_invitations",
            entity_id=inv["id"],
            after={"user_id": str(user_id), "role": role},
        )
        try:
            from app.services.mailer import mail_config, send_mail, welcome_mail

            cfg = mail_config()
            send_mail(email_norm, *welcome_mail(fullname, sd, cfg["frontend_url"]))
        except Exception:  # noqa: BLE001 — fail-open
            pass
        return StudentActivationOK(ok=True, user_id=strawberry.ID(str(user_id)))

    @strawberry.mutation
    async def invite_user(
        self, info: "strawberry.Info", full_name: str, email: str,
        phone: str | None = None, role: str = "teacher",
        school_id: strawberry.ID | None = None,
    ) -> InvitationType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_CREATE)

        from app.core.permissions import ORG_LEVEL_ROLES, SCHOOL_LEVEL_ROLES
        if role in ORG_LEVEL_ROLES:
            if school_id is not None:
                raise GraphQLError(
                    "role org-level tidak boleh terikat sekolah",
                    extensions={"code": "BAD_REQUEST"},
                )
            sid = None
        else:
            if role not in SCHOOL_LEVEL_ROLES:
                raise GraphQLError(
                    "role tidak dikenal", extensions={"code": "BAD_REQUEST"}
                )
            if school_id is None:
                raise GraphQLError(
                    "school_id wajib untuk role school-level",
                    extensions={"code": "BAD_REQUEST"},
                )
            sid = uuid.UUID(str(school_id))
            if sid not in access.accessible_schools:
                raise GraphQLError(
                    "sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )

        if domain_enabled("auth") and ctx._token():
            try:
                inv_gw = await AuthServiceGateway().create_invitation(
                    token=ctx._token() or "",
                    full_name=full_name.strip(),
                    email=email.strip().lower(),
                    phone=phone,
                    role=role,
                    school_id=str(sid) if sid is not None else None,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            return _invitation_from_gateway(inv_gw)

        import secrets
        from datetime import datetime, timedelta, timezone

        token = secrets.token_urlsafe(32)
        expires = datetime.now(timezone.utc) + timedelta(days=7)
        inv_id = uuid.uuid4()
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            dup = await repo.exists_user_by_email(
                conn, access.organization_id, email.strip().lower()
            )
            if dup:
                raise GraphQLError(
                    "email sudah terdaftar", extensions={"code": "CONFLICT"}
                )
            # U1: telepon tidak boleh duplikat dalam satu tenant bila diisi
            if phone and phone.strip():
                dup_p = await repo.exists_user_by_phone(
                    conn, access.organization_id, phone.strip()
                )
                if dup_p:
                    raise GraphQLError(
                        "nomor HP sudah terdaftar di tenant ini", extensions={"code": "CONFLICT"}
                    )
            await repo.insert_invitation(
                conn, inv_id=inv_id, organization_id=access.organization_id,
                school_id=sid, full_name=full_name.strip(),
                email=email.strip().lower(), phone=phone, role=role,
                token=token, expires=expires, invited_by=access.user_id,
            )
            await conn.commit()

        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.invite",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            school_id=sid,
            entity_type="user_invitations",
            entity_id=inv_id,
            after={"full_name": full_name, "email": email, "role": role},
        )
        # Email undangan (fail-open — undangan tetap valid bila SMTP mati)
        try:
            from app.services.mailer import invitation_mail, mail_config, send_mail

            cfg = mail_config()
            org_name = "Sekolah"
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                _org = await repo.fetch_organization_name(_c, access.organization_id)
                if _org:
                    org_name = _org
            subject, body = invitation_mail(full_name.strip(), org_name, role, token, cfg["frontend_url"])
            send_mail(email.strip().lower(), subject, body)
        except Exception:  # noqa: BLE001 — fail-open
            pass
        return InvitationType(
            id=gid(inv_id), full_name=full_name.strip(), email=email.strip().lower(),
            phone=phone, role=role, school_id=gid_opt(sid),
            status="pending", expires_at=expires.isoformat(), created_at=datetime.now(timezone.utc).isoformat(),
        )

    @strawberry.mutation
    async def resend_invitation(self, info: "strawberry.Info", invitation_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_CREATE)
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().resend_invitation(
                    token=ctx._token() or "",
                    invitation_id=str(invitation_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        import secrets
        from datetime import datetime, timedelta, timezone
        new_token = secrets.token_urlsafe(32)
        new_exp = datetime.now(timezone.utc) + timedelta(days=7)
        engine = ctx.db
        inv_email: str | None = None
        inv_name = "Pengguna"
        inv_role = "teacher"
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            row = await repo.fetch_invitation_by_id(conn, invitation_id)
            if row is None:
                raise GraphQLError("undangan tidak ditemukan", extensions={"code": "NOT_FOUND"})
            inv_email, inv_name, inv_role = row["email"], row["full_name"] or "Pengguna", row["role"]
            await repo.resend_invitation_token(conn, invitation_id, new_token, new_exp)
            await conn.commit()
        # Email ulang (fail-open)
        try:
            if inv_email:
                from app.services.mailer import invitation_mail, mail_config, send_mail

                cfg = mail_config()
                org_name = "Sekolah"
                async with pinned_session(engine, access.organization_id, access.accessible_schools) as _c:
                    _org = await repo.fetch_organization_name(_c, access.organization_id)
                    if _org:
                        org_name = _org
                subject, body = invitation_mail(inv_name, org_name, inv_role, new_token, cfg["frontend_url"])
                send_mail(inv_email, subject, body)
        except Exception:  # noqa: BLE001
            pass
        return True

    @strawberry.mutation
    async def cancel_invitation(self, info: "strawberry.Info", invitation_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_CREATE)
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().cancel_invitation(
                    token=ctx._token() or "",
                    invitation_id=str(invitation_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await repo.cancel_invitation_row(conn, invitation_id)
            await conn.commit()
        return True

    @strawberry.mutation
    async def update_user(
        self, info: "strawberry.Info", user_id: strawberry.ID,
        full_name: str | None = None, phone: str | None = None, email: str | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_UPDATE)
        if full_name is None and phone is None and email is None:
            return True
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().update_user(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    full_name=full_name,
                    phone=phone,
                    email=email,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await repo.update_user_row(
                conn, user_id, access.organization_id,
                full_name=full_name, phone=phone, email=email,
            )
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.update",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            entity_type="users",
            entity_id=uuid.UUID(str(user_id)),
            after={"full_name": full_name, "phone": phone, "email": email},
        )
        return True

    @strawberry.mutation
    async def deactivate_user(self, info: "strawberry.Info", user_id: strawberry.ID, reason: str = "") -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_DELETE)
        if str(user_id) == str(access.user_id):
            raise GraphQLError("tidak bisa menonaktifkan diri sendiri", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().deactivate_user(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rowcount = await repo.deactivate_user_row(conn, user_id, access.organization_id)
            await conn.commit()
            if rowcount == 0:
                raise GraphQLError("user tidak ditemukan", extensions={"code": "NOT_FOUND"})
        from app.domains.tenant.services.auth import revoke_all
        revoke_all(uuid.UUID(str(user_id)), db_name=access.db_name)
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.deactivate",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            entity_type="users",
            entity_id=uuid.UUID(str(user_id)),
            after={"is_active": False, "reason": reason},
        )
        return True

    @strawberry.mutation
    async def reactivate_user(self, info: "strawberry.Info", user_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_DELETE)
        if domain_enabled("auth") and ctx._token():
            try:
                return await AuthServiceGateway().reactivate_user(
                    token=ctx._token() or "",
                    user_id=str(user_id),
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await repo.reactivate_user_row(conn, user_id, access.organization_id)
            await conn.commit()
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.reactivate",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            entity_type="users",
            entity_id=uuid.UUID(str(user_id)),
            after={"is_active": True},
        )
        return True

    @strawberry.mutation
    async def update_profile(
        self, info: "strawberry.Info", full_name: str | None = None,
        phone: str | None = None, photo_url: str | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        engine = ctx.db
        if full_name is None and phone is None and photo_url is None:
            return True
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await repo.update_profile_row(
                conn, access.user_id, access.organization_id,
                full_name=full_name, phone=phone, photo_url=photo_url,
            )
            await conn.commit()
        return True

    @strawberry.mutation
    async def import_users(self, info: "strawberry.Info", records: list[ImportUserInput]) -> ImportResultType:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_CREATE)

        if domain_enabled("auth") and ctx._token():
            payload: list[dict[str, object]] = []
            for rec in records:
                row: dict[str, object] = {
                    "email": (rec.email or "").strip().lower(),
                    "full_name": (rec.fullName or "").strip(),
                    "phone": rec.phone,
                    "role": (rec.role or "").strip() or "student",
                }
                if rec.schoolId is not None:
                    row["school_id"] = str(rec.schoolId)
                payload.append(row)
            try:
                out = await AuthServiceGateway().import_users(
                    token=ctx._token() or "",
                    users=payload,
                    request_headers=_request_headers(info),
                )
            except AppError as exc:
                raise _gql_error(exc) from exc
            errors_gw: list[ImportErrorType] = []
            email_index = {
                str(row.get("email") or ""): idx
                for idx, row in enumerate(payload, start=1)
            }
            for row_out in out.get("rows") or []:
                if not isinstance(row_out, dict):
                    continue
                err_text = str(row_out.get("error") or "").strip()
                status_text = str(row_out.get("status") or "").strip().lower()
                if err_text or status_text not in {"", "created", "ok", "pending", "invited"}:
                    idx = email_index.get(str(row_out.get("email") or ""), 0)
                    errors_gw.append(
                        ImportErrorType(row=idx, reason=err_text or status_text or "gagal")
                    )
            return ImportResultType(created=int(out.get("created") or 0), errors=errors_gw)

        import re
        import secrets
        from datetime import datetime, timedelta, timezone

        created = 0
        errors: list[ImportErrorType] = []
        for idx, rec in enumerate(records, start=1):
            full_name = (rec.fullName or "").strip()
            email = (rec.email or "").strip().lower()
            role = (rec.role or "").strip() or "student"
            phone = (rec.phone or None)
            if not full_name or not email:
                errors.append(ImportErrorType(row=idx, reason="nama/email wajib"))
                continue
            if not re.match(r"^[^@\s]+@[^@\s]+\.[^@\s]+$", email):
                errors.append(ImportErrorType(row=idx, reason="format email tidak valid"))
                continue
            from app.core.permissions import ORG_LEVEL_ROLES, SCHOOL_LEVEL_ROLES
            if role in ORG_LEVEL_ROLES:
                sid = None
            elif role in SCHOOL_LEVEL_ROLES:
                if rec.schoolId is None:
                    errors.append(ImportErrorType(row=idx, reason="schoolId wajib untuk role school-level"))
                    continue
                sid = uuid.UUID(str(rec.schoolId))
                if sid not in access.accessible_schools:
                    errors.append(ImportErrorType(row=idx, reason="sekolah di luar scope"))
                    continue
            else:
                errors.append(ImportErrorType(row=idx, reason="role tidak dikenal"))
                continue

            engine = ctx.db
            async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
                dup = await repo.exists_user_by_email(conn, access.organization_id, email)
                if dup:
                    errors.append(ImportErrorType(row=idx, reason="email sudah terdaftar"))
                    continue
                inv_dup = await repo.exists_pending_invitation_by_email(
                    conn, access.organization_id, email
                )
                if inv_dup:
                    errors.append(ImportErrorType(row=idx, reason="undangan pending sudah ada"))
                    continue
                token = secrets.token_urlsafe(32)
                expires = datetime.now(timezone.utc) + timedelta(days=7)
                inv_id = uuid.uuid4()
                await repo.insert_invitation(
                    conn, inv_id=inv_id, organization_id=access.organization_id,
                    school_id=sid, full_name=full_name, email=email, phone=phone,
                    role=role, token=token, expires=expires,
                    invited_by=access.user_id,
                )
                await conn.commit()
                created += 1
        from app.domains.tenant.services import audit as tenant_audit
        tenant_audit.audit(
            action="user.import",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            after={"created": created, "errors": len(errors)},
        )
        return ImportResultType(created=created, errors=errors)
