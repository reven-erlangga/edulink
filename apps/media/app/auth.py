from __future__ import annotations

import base64
import hashlib
import hmac
import json
import re
import time
from dataclasses import dataclass, field
from typing import Any

from app.errors import unauthorized

UUID_RE = re.compile(r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

ATTENDANCE_WRITE_ROLES = {"owner", "admin", "teacher", "superadmin"}
ASSESSMENT_WRITE_ROLES = {"owner", "admin", "principal", "teacher", "superadmin"}
ORG_ROLES = {"owner", "admin", "treasurer", "superadmin"}


@dataclass
class AuthUser:
    user_id: str
    org_id: str
    email: str = ""
    name: str = ""
    roles: list[str] = field(default_factory=list)
    schools: list[str] = field(default_factory=list)
    classes: list[str] = field(default_factory=list)
    tenant: str = ""
    raw_token: str = ""

    def has_role(self, role: str) -> bool:
        return role.lower() in self.roles

    def has_any_role(self, *roles: str) -> bool:
        return any(self.has_role(r) for r in roles)

    def has_org_role(self) -> bool:
        return self.has_any_role(*ORG_ROLES)

    def can_access_school(self, school_id: str | None) -> bool:
        if not school_id:
            return True
        if not self.schools:
            return self.has_org_role()
        return school_id.lower() in self.schools

    def can_write_assessment(self) -> bool:
        return self.has_any_role(*ASSESSMENT_WRITE_ROLES)

    def can_write_attendance(self) -> bool:
        return self.has_any_role(*ATTENDANCE_WRITE_ROLES)


def _b64decode(part: str) -> bytes:
    padding = "=" * (-len(part) % 4)
    return base64.urlsafe_b64decode(part + padding)


def _claim_str(claims: dict[str, Any], key: str) -> str:
    value = claims.get(key)
    return value.strip() if isinstance(value, str) else ""


def _claim_list(claims: dict[str, Any], *keys: str) -> list[str]:
    out: list[str] = []
    seen: set[str] = set()

    def add(raw: Any) -> None:
        if isinstance(raw, str):
            for part in raw.split(","):
                s = part.strip().lower()
                if s and s not in seen:
                    seen.add(s)
                    out.append(s)

    for key in keys:
        value = claims.get(key)
        if isinstance(value, list):
            for item in value:
                add(item)
        elif isinstance(value, str):
            add(value)
    return out


def _claim_audience_match(raw: Any, expected: str) -> bool:
    if isinstance(raw, str):
        return raw == expected
    if isinstance(raw, list):
        return any(item == expected for item in raw if isinstance(item, str))
    return False


def verify_token(token: str, secret: str, issuer: str = "edulink", audience: str = "", leeway: int = 0,
                 now: float | None = None) -> AuthUser:
    try:
        parts = token.split(".")
        if len(parts) != 3:
            raise ValueError()
        header = json.loads(_b64decode(parts[0]))
        if not isinstance(header, dict) or header.get("alg") != "HS256":
            raise ValueError()
        expected = hmac.new(secret.encode(), f"{parts[0]}.{parts[1]}".encode(), hashlib.sha256).digest()
        provided = _b64decode(parts[2])
        if not hmac.compare_digest(expected, provided):
            raise ValueError()
        claims = json.loads(_b64decode(parts[1]))
        if not isinstance(claims, dict):
            raise ValueError()
        current = time.time() if now is None else now
        exp = claims.get("exp")
        if not isinstance(exp, (int, float)) or current > exp + leeway:
            raise ValueError()
        nbf = claims.get("nbf")
        if nbf is not None and (not isinstance(nbf, (int, float)) or current + leeway < nbf):
            raise ValueError()
        if issuer and _claim_str(claims, "iss") != issuer:
            raise ValueError()
        if audience and not _claim_audience_match(claims.get("aud"), audience):
            raise ValueError()
        typ = _claim_str(claims, "typ")
        if typ and typ != "access":
            raise ValueError()
        sub = _claim_str(claims, "sub")
        if not UUID_RE.match(sub):
            raise ValueError()
        org = _claim_str(claims, "org") or _claim_str(claims, "org_id") or _claim_str(claims, "organization_id")
        if not UUID_RE.match(org):
            raise ValueError()
        roles = _claim_list(claims, "roles", "role")
        if not roles:
            roles = ["user"]
        role = _claim_str(claims, "role").lower()
        if role and role not in roles:
            roles.append(role)
        schools = _claim_list(claims, "schools", "accessible_schools", "school_ids")
        classes = _claim_list(claims, "classes", "class_ids", "taught_classes", "homeroom_classes")
        tenant = _claim_str(claims, "tenant") or _claim_str(claims, "subdomain")
        name = _claim_str(claims, "name") or _claim_str(claims, "full_name") or "Pengguna"
        return AuthUser(
            user_id=sub,
            org_id=org,
            email=_claim_str(claims, "email"),
            name=name,
            roles=roles,
            schools=schools,
            classes=classes,
            tenant=tenant,
            raw_token=token,
        )
    except Exception:
        raise unauthorized() from None


def parse_bearer(header: str | None) -> str:
    if not header or not header.strip():
        raise unauthorized("token autentikasi wajib diisi")
    parts = header.strip().split()
    if len(parts) != 2 or parts[0].lower() != "bearer" or not parts[1]:
        raise unauthorized("format Authorization harus Bearer <token>")
    return parts[1]
