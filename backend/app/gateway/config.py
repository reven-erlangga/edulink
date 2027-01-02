"""Gateway configuration and per-domain rollout flags (plans/35 Phase 1)."""
from __future__ import annotations

from app.core.config import settings

SERVICE_NAMES: tuple[str, ...] = (
    "auth",
    "access",
    "platform",
    "academic",
    "communication",
    "messaging",
    "finance",
    "cbt",
    "media",
    "asset",
)


def _url_map() -> dict[str, str]:
    s = settings()
    return {
        "auth": s.auth_service_url,
        "access": s.access_service_url,
        "platform": s.platform_service_url,
        "academic": s.academic_service_url,
        "communication": s.communication_service_url,
        "messaging": s.messaging_service_url,
        "finance": s.finance_service_url,
        "cbt": s.cbt_service_url,
        "media": s.media_service_url,
        "asset": s.asset_service_url,
    }


def service_base_url(service: str) -> str:
    """Return the configured base URL for a gateway upstream service."""
    name = service.strip().lower()
    if name not in SERVICE_NAMES:
        raise ValueError(f"layanan gateway tidak dikenal: {service}")
    return _url_map()[name].rstrip("/")


def enabled_domains() -> frozenset[str]:
    raw = (settings().gateway_domains or "").strip().lower()
    if not raw:
        return frozenset()
    return frozenset(part.strip() for part in raw.split(",") if part.strip())


def domain_enabled(domain: str) -> bool:
    """True when resolvers for this domain should delegate to its service."""
    return domain.strip().lower() in enabled_domains()
