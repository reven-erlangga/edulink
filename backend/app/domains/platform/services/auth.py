"""Platform auth — `platform_users` (DB `edulink_platform`) — plans/08 §8.6.

Scheme JWT sama (secret sama) tapi claim `typ: "platform"` + `perms` — token
tenant TIDAK diterima di `/admin/graphql`, dan token platform TIDAK diterima
di `/graphql` (namespace terpisah, `03` §3.3.1).
"""
from __future__ import annotations

from datetime import UTC, datetime, timedelta
from typing import Tuple
from uuid import UUID

from argon2 import PasswordHasher
from argon2.exceptions import VerifyMismatchError
from jose import ExpiredSignatureError, JWTError, jwt
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services.auth import AuthError

ph = PasswordHasher()

PERMISSIONS: dict[str, set[str]] = {
    # plans/08 §8.6 — subset Fase 1
    "superadmin": {
        "platform.organization.create", "platform.organization.update",
        "platform.organization.suspend", "platform.school.create",
        "platform.school.update", "platform.plan.manage", "platform.billing.manage",
        "platform.impersonate", "platform.audit.read", "platform.stats.read",
        "platform.monitoring.read", "platform.flag.manage",
    },
    "support": {
        "platform.organization.update", "platform.school.create",
        "platform.school.update", "platform.billing.manage", "platform.audit.read",
        "platform.stats.read", "platform.monitoring.read",
    },
}


def _db():
    return create_engine(settings().migration_url_platform)


def platform_login(email: str, password: str) -> Tuple[UUID, str]:
    """Verify + return (platform_user_id, role)."""
    engine = _db()
    try:
        with engine.begin() as conn:
            row = (
                conn.execute(
                    sa_text(
                        "SELECT id, password_hash, role, is_active "
                        "FROM platform_users WHERE lower(email) = :e"
                    ),
                    {"e": email.strip().lower()},
                )
            ).mappings().first()
            if row is None or not row["is_active"]:
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS")
            try:
                ph.verify(row["password_hash"], password)
            except VerifyMismatchError as e:
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS") from e
            return (row["id"], row["role"])
    finally:
        engine.dispose()


def issue_platform_token(platform_user_id: UUID, role: str) -> str:
    now = datetime.now(UTC)
    payload = {
        "typ": "platform",
        "sub": str(platform_user_id),
        "role": role,
        "perms": sorted(PERMISSIONS.get(role, set())),
        "iat": int(now.timestamp()),
        "exp": int((now + timedelta(hours=8)).timestamp()),
        "iss": "edulink",
    }
    return jwt.encode(payload, settings().jwt_secret, algorithm="HS256")


def verify_platform_token(token: str) -> dict:
    try:
        payload = jwt.decode(token, settings().jwt_secret, algorithms=["HS256"], issuer="edulink")
    except ExpiredSignatureError as e:
        raise AuthError("token platform expired", code="TOKEN_EXPIRED") from e
    except JWTError as e:
        raise AuthError("token platform invalid", code="TOKEN_INVALID") from e
    if payload.get("typ") != "platform":
        raise AuthError("token tenant tidak berlaku di /admin/graphql", code="TOKEN_INVALID")
    return payload


def has_platform_permission(payload: dict, permission: str) -> bool:
    return permission in (payload.get("perms") or [])
