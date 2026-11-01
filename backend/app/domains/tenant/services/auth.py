"""JWT auth — plans/03 §3.5 + plans/06 Fase 1.

- Access token: JWT HS256 15 menit, claim {sub: user_id, org: organization_id}.
- Refresh: token opaque (secrets.token_urlsafe), disimpan sebagai SHA-256 hash di
  `user_sessions`; setiap refresh ME-ROTASI (revoke baris lama + baris baru).
- Deteksi reuse: memakai refresh yang SUDAH di-rotate → revoke SEMUA session user.
"""
from __future__ import annotations

import hashlib
import hmac
import uuid
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta

from argon2 import PasswordHasher
from argon2.exceptions import VerifyMismatchError, InvalidHashError
from jose import ExpiredSignatureError, JWTError, jwt
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings

ph = PasswordHasher()


class AuthError(Exception):
    def __init__(self, message: str, code: str = "UNAUTHORIZED") -> None:
        super().__init__(message)
        self.code = code


@dataclass
class TokenPair:
    access_token: str
    refresh_token: str
    user_id: uuid.UUID
    organization_id: uuid.UUID


def _owner_engine(db_name: str | None = None):
    """Owner engine untuk tenant DB — PC-3: resolve per-db via TenantRouter.

    None = pooled `edulink_tenant` (dev/QA/template)."""
    from app.domains.tenant.services.scope import owner_engine_for

    return owner_engine_for(db_name)


def _hash(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


def _issue_access(user_id: uuid.UUID, organization_id: uuid.UUID) -> str:
    now = datetime.now(UTC)
    payload = {
        "typ": "access",
        "sub": str(user_id),
        "org": str(organization_id),
        "iat": int(now.timestamp()),
        "exp": int((now + timedelta(minutes=settings().jwt_access_ttl_min)).timestamp()),
        "iss": "edulink",
    }
    return jwt.encode(payload, settings().jwt_secret, algorithm="HS256")


def verify_access(token: str) -> dict:
    try:
        payload = jwt.decode(
            token, settings().jwt_secret, algorithms=["HS256"], issuer="edulink"
        )
    except ExpiredSignatureError as e:
        raise AuthError("token expired", code="TOKEN_EXPIRED") from e
    except JWTError as e:
        raise AuthError("token invalid", code="TOKEN_INVALID") from e
    if payload.get("typ") != "access" or not payload.get("sub") or not payload.get("org"):
        raise AuthError("token invalid", code="TOKEN_INVALID")
    return payload


def _hash(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


async def login(
    op_arg_email: str,
    password: str,
    op_subdomain: str | None,
    device: str | None,
    ip: str | None,
    user_agent: str | None,
) -> TokenPair:
    """Login — treat subdomain sebagai routing key (catalog `tenants`).

    Tanpa subdomain = pooled `edulink_tenant` (dev fallback + hybrid R10)."""
    email = op_arg_email.strip().lower()

    db_name: str | None = None
    if op_subdomain is not None:
        from app.db.tenant_router import (
            router as tenant_router,
            TenantInactiveError,
            TenantNotFoundError,
        )

        try:
            row = await tenant_router.catalog.get_by_subdomain(op_subdomain.strip().lower())
        except TenantNotFoundError as t:
            raise AuthError(
                f"subdomain `{op_subdomain}` tidak terdaftar", code="TENANT_NOT_FOUND"
            ) from t
        except TenantInactiveError as t:
            raise AuthError(f"tenant `{op_subdomain}` tidak aktif", code="TENANT_SUSPENDED") from t
        if row is None or not row.is_active:
            raise AuthError(
                f"tenant `{op_subdomain}` tidak aktif", code="TENANT_SUSPENDED"
            )
        db_name = row.db_name

    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            row = (
                conn.execute(
                    sa_text(
                        """
                        SELECT u.id, u.organization_id, u.password_hash, u.is_active,
                               o.subdomain
                        FROM users u JOIN organizations o ON o.id = u.organization_id
                        WHERE lower(u.email) = :email
                          AND (CAST(:sd AS text) IS NULL OR o.subdomain = CAST(:sd AS text))
                        ORDER BY (o.subdomain = CAST(:sd AS text)) DESC, u.id
                        LIMIT 1
                        """
                    ),
                    {"email": email, "sd": op_subdomain},
                )
            ).mappings().first()
            if row is None or not row["is_active"] or not row["password_hash"]:
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS")
            try:
                ph.verify(row["password_hash"], password)
            except VerifyMismatchError as vme:
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS") from vme
            except InvalidHashError as ih:
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS") from ih
            user_id = row["id"]
            organization_id = row["organization_id"]

            refresh = uuid.uuid4().hex + uuid.uuid4().hex
            expires = datetime.now(UTC) + timedelta(days=settings().jwt_refresh_ttl_days)
            conn.execute(
                sa_text(
                    """
                    INSERT INTO user_sessions
                      (id, user_id, refresh_hash, device, ip, user_agent, expires_at)
                    VALUES (:id, :uid, :rh, :dev, :ip, :ua, :exp)
                    """
                ),
                {
                    "id": uuid.uuid4(), "uid": user_id, "rh": _hash(refresh),
                    "dev": device, "ip": ip, "ua": user_agent, "exp": expires,
                },
            )
        return TokenPair(
            access_token=_issue_access(user_id, organization_id),
            refresh_token=refresh,
            user_id=user_id,
            organization_id=organization_id,
        )
    finally:
        engine.dispose()


async def refresh(
    op_refresh_token: str,
    subdomain: str | None,
    device: str | None,
    ip: str | None,
    user_agent: str | None,
) -> TokenPair:
    """Rotate: validasi → revoke baris lama (rotated_from=parent) → pair baru.

    Reuse token yang sudah rotated → revoke SEMUA session user.
    Routing: subdomain (katalog) → db; None → pooled fallback."""
    from app.db.tenant_router import (
        router as tenant_router,
        TenantInactiveError,
        TenantNotFoundError,
    )

    db_name: str | None = None
    if subdomain is not None:
        try:
            row = await tenant_router.catalog.get_by_subdomain(subdomain.strip().lower())
        except TenantNotFoundError as t:
            raise AuthError("subdomain tidak terdaftar", code="TENANT_NOT_FOUND") from t
        except TenantInactiveError as t:
            raise AuthError(f"tenant status={row.status}", code="TENANT_SUSPENDED") from t
        if row is None or not row.is_active:
            raise AuthError(f"tenant status={row.status}", code="TENANT_SUSPENDED")
        db_name = row.db_name

    engine = _owner_engine(db_name)
    """Rotate: validasi → revoke baris lama (rotated_from=parent) → pair baru.

    Reuse token yang sudah rotated → revoke SEMUA session user (plans/03 §3.5
    deteksi token reuse).
    """
    engine = _owner_engine()
    try:
        with engine.begin() as conn:
            row = (
                conn.execute(
                    sa_text(
                        """
                        SELECT s.id, s.user_id, s.expires_at, s.revoked_at,
                               u.organization_id, u.is_active,
                               EXISTS (SELECT 1 FROM user_sessions c WHERE c.rotated_from = s.id) AS was_rotated
                        FROM user_sessions s
                        JOIN users u ON u.id = s.user_id
                        WHERE s.refresh_hash = :rh
                        LIMIT 1
                        """
                    ),
                    {"rh": _hash(op_refresh_token)},
                )
            ).mappings().first()
            if row is None:
                raise AuthError("refresh token tidak dikenal", code="TOKEN_INVALID")
            if row["was_rotated"]:
                # reuse — revoke semua session user ini
                conn.execute(
                    sa_text("UPDATE user_sessions SET revoked_at = now() WHERE user_id = :u AND revoked_at IS NULL"),
                    {"u": row["user_id"]},
                )
                raise AuthError("refresh token sudah dipakai (reuse) — semua session dicabut", code="TOKEN_REUSE")
            if row["revoked_at"] is not None:
                raise AuthError("refresh token sudah dicabut", code="TOKEN_INVALID")
            if not row["is_active"]:
                raise AuthError("akun tidak aktif", code="BAD_CREDENTIALS")
            if row["expires_at"] < datetime.now(UTC):
                raise AuthError("refresh token kedaluwarsa", code="TOKEN_EXPIRED")

            user_id = row["user_id"]
            organization_id = row["organization_id"]
            new_refresh = uuid.uuid4().hex + uuid.uuid4().hex
            expires = datetime.now(UTC) + timedelta(days=settings().jwt_refresh_ttl_days)
            conn.execute(
                sa_text("UPDATE user_sessions SET revoked_at = now() WHERE id = :sid"),
                {"sid": row["id"]},
            )
            conn.execute(
                sa_text(
                    """
                    INSERT INTO user_sessions
                      (id, user_id, refresh_hash, device, ip, user_agent, expires_at, rotated_from)
                    VALUES (:id, :uid, :rh, :dev, :ip, :ua, :exp, :parent)
                    """
                ),
                {
                    "id": uuid.uuid4(), "uid": user_id, "rh": _hash(new_refresh),
                    "dev": device, "ip": ip, "ua": user_agent, "exp": expires,
                    "parent": row["id"],
                },
            )
        return TokenPair(
            access_token=_issue_access(user_id, organization_id),
            refresh_token=new_refresh,
            user_id=user_id,
            organization_id=organization_id,
        )
    finally:
        engine.dispose()


async def logout(op_refresh_token: str, subdomain: str | None = None) -> None:
    """Revoke 1 session (by refresh hash). Routing seperti refresh."""
    from app.db.tenant_router import router

    db_name: str | None = None
    if subdomain is not None:
        try:
            row = await router.catalog.get_by_subdomain(subdomain.strip().lower())
            db_name = row.db_name if row else None
        except Exception:
            db_name = None
    engine = _owner_engine(db_name)
    """Revoke 1 session (by refresh hash). Tanpa verifikasi user — sessionless."""
    engine = _owner_engine()
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text(
                    "UPDATE user_sessions SET revoked_at = now() "
                    "WHERE refresh_hash = :rh AND revoked_at IS NULL"
                ),
                {"rh": _hash(op_refresh_token)},
            )
    finally:
        engine.dispose()


def revoke_all(user_id: uuid.UUID, db_name: str | None = None) -> None:
    """R7 (plans/21): unassign role / deactivate → revoke semua session user."""
    engine = _owner_engine()
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text("UPDATE user_sessions SET revoked_at = now() WHERE user_id = :u AND revoked_at IS NULL"),
                {"u": user_id},
            )
    finally:
        engine.dispose()
