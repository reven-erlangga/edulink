"""Verifikasi access token Ory Hydra — plans/30 §5.4.

Backend adalah resource server: Hydra menerbitkan token, backend
memverifikasi (introspection, di-cache ≤30 detik) lalu melanjutkan ke
compute_access() + RLS seperti biasa. Token HS256 lama (iss=edulink)
tetap diterima selama masa migrasi lewat jalur auth.verify_access().
"""
from __future__ import annotations

import base64
import hashlib
import time
from typing import Any, cast

import httpx

from app.core.config import settings
from app.domains.tenant.services.auth import AuthError

_cache: dict[str, tuple[float, dict[str, Any]]] = {}


def looks_like_legacy_jwt(token: str) -> bool:
    """True bila token JWT HS256 lama kita (iss=edulink) — dipakai untuk
    memilih jalur verifikasi lama selama masa migrasi dual-mode."""
    parts = token.split(".")
    if len(parts) != 3:
        return False
    try:
        import json as _json

        payload = _json.loads(base64.urlsafe_b64decode(parts[1] + "=" * (-len(parts[1]) % 4)))
        return cast(dict[str, Any], payload).get("iss") == "edulink"
    except Exception:
        return False


def _introspect(token: str) -> dict[str, Any]:
    """Panggil endpoint introspection (auth normalized atau Hydra langsung)."""
    s = settings()
    url = (getattr(s, "auth_introspect_url", "") or "").strip() or s.hydra_introspection_url
    headers = {}
    if s.hydra_client_id and s.hydra_client_secret:
        basic = base64.b64encode(f"{s.hydra_client_id}:{s.hydra_client_secret}".encode()).decode()
        headers["Authorization"] = f"Basic {basic}"
    resp = httpx.post(
        url,
        data={"token": token},
        headers=headers,
        timeout=3.0,
    )
    resp.raise_for_status()
    return cast(dict[str, Any], resp.json())


def _first_claim(data: dict[str, Any], names: tuple[str, ...]) -> str | None:
    for name in names:
        value = data.get(name)
        if value:
            return str(value)
    for nest_key in ("session", "ext"):
        nested = data.get(nest_key)
        if isinstance(nested, dict):
            for name in names:
                value = nested.get(name)
                if value:
                    return str(value)
    return None


def verify_hydra_token(token: str) -> dict[str, Any]:
    """Introspect token ke Hydra; kembalikan claims ternormalisasi:
    {"sub", "org_id", "tenant", "email"} (org_id/tenant boleh None)."""
    key = hashlib.sha256(token.encode()).hexdigest()
    now = time.time()
    hit = _cache.get(key)
    if hit and hit[0] > now:
        return hit[1]

    try:
        data = _introspect(token)
    except Exception as e:
        raise AuthError("token invalid", code="TOKEN_INVALID") from e
    if not data.get("active"):
        raise AuthError("token invalid", code="TOKEN_INVALID")

    exp = data.get("exp")
    if exp is not None and int(exp) <= int(now):
        raise AuthError("token expired", code="TOKEN_EXPIRED")

    issuer = data.get("iss")
    if issuer and issuer.rstrip("/") != settings().hydra_issuer.rstrip("/"):
        raise AuthError("token invalid", code="TOKEN_INVALID")

    aud = data.get("aud")
    audiences = aud if isinstance(aud, list) else [aud] if aud else []
    if audiences and settings().hydra_audience not in audiences:
        raise AuthError("token invalid", code="TOKEN_INVALID")

    claims: dict[str, Any] = {
        "sub": data.get("sub") or data.get("user_id"),
        "org_id": _first_claim(data, ("org_id", "org", "organization_id", "edulink_org_id")),
        "tenant": _first_claim(data, ("tenant", "edulink_tenant")),
        "email": data.get("username") or _first_claim(data, ("email",)),
    }
    if not claims["sub"]:
        raise AuthError("token invalid", code="TOKEN_INVALID")
    for claim_key in ("name", "role", "roles", "schools", "accessible_schools", "classes"):
        value = data.get(claim_key)
        if value:
            claims[claim_key] = value

    ttl = min(30, int(exp) - int(now)) if exp else 30
    if ttl > 0:
        _cache[key] = (now + ttl, claims)
    return claims
