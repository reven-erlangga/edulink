"""Metrik produk (plans/15, plans/31 §13) — tulis ke `product_events` platform, TANPA PII.

Best-effort: kegagalan pencatatan metrik tidak pernah menggagalkan request pengguna.
Jangan pernah mengirim nama siswa, transkrip, koordinat mentah, atau audio ke properti.
"""
from __future__ import annotations

import asyncio
import logging
import uuid
from typing import Any

log = logging.getLogger(__name__)


async def emit(
    event: str,
    *,
    organization_id: uuid.UUID | str | None = None,
    user_id: uuid.UUID | str | None = None,
    actor_role: str | None = None,
    properties: dict[str, Any] | None = None,
) -> None:
    try:
        from app.db.session import registry
        from app.domains.platform.models import ProductEvent

        def _uuid(v: Any) -> uuid.UUID | None:
            if v is None or isinstance(v, uuid.UUID):
                return v
            return uuid.UUID(str(v))

        async with asyncio.timeout(3):
            async with registry.platform_session() as session:
                session.add(
                    ProductEvent(
                        event=event,
                        organization_id=_uuid(organization_id),
                        user_id=_uuid(user_id),
                        actor_role=actor_role,
                        properties=properties or {},
                    )
                )
                await session.commit()
    except Exception as exc:  # noqa: BLE001
        log.debug("product_event_failed", extra={"event": event, "error_type": type(exc).__name__})
