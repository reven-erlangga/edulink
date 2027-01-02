"""GraphQL Gateway / BFF building blocks (plans/35).

The gateway keeps the FE-facing GraphQL contract stable while handing domain
work to the owning microservices. Service REST/gRPC endpoints remain internal;
only GraphQL and the documented HTTP exceptions are public.

Feature flags use ``EDULINK_GATEWAY_DOMAINS`` (comma-separated, e.g. ``auth,access``)
so migration can be rolled out per domain with an immediate rollback to the
monolith path.
"""
from __future__ import annotations

from app.gateway.client import GatewayClient
from app.gateway.config import domain_enabled, enabled_domains, service_base_url
from app.gateway.loaders import BatchLoader

__all__ = [
    "BatchLoader",
    "GatewayClient",
    "domain_enabled",
    "enabled_domains",
    "service_base_url",
]
