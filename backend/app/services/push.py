"""Web Push (PWA) — ringan, lintas web/Android/iOS (RFC 8030 + VAPID).

Dikirim fire-and-forget lewat `asyncio.create_task`: kegagalan push tidak
pernah menggagalkan mutasi utama. Kunci VAPID berasal dari env `EDULINK_VAPID_*`.
"""
from __future__ import annotations

import asyncio
import json
import logging
from typing import Any, Iterable

from app.core.config import settings

log = logging.getLogger(__name__)


def push_configured() -> bool:
    s = settings()
    return bool(s.vapid_public_key and s.vapid_private_key)


def _send_one_sync(sub: dict[str, Any], payload: dict[str, Any]) -> bool:
    try:
        from pywebpush import webpush
    except Exception:  # pragma: no cover — dependensi opsional
        return False
    s = settings()
    try:
        webpush(
            subscription_info={
                "endpoint": sub["endpoint"],
                "keys": {"p256dh": sub["p256dh"], "auth": sub["auth"]},
            },
            data=json.dumps(payload),
            vapid_private_key=s.vapid_private_key,
            vapid_claims={"sub": s.vapid_subject},
            timeout=10,
        )
        return True
    except Exception as exc:  # noqa: BLE001 — endpoint mati/kedaluwarsa
        log.info("webpush skip (%s): %s", type(exc).__name__, str(exc)[:160])
        return False


def _send_many_sync(subs: Iterable[dict[str, Any]], payload: dict[str, Any]) -> int:
    return sum(1 for sub in subs if _send_one_sync(sub, payload))


async def send_push_many(subs: list[dict[str, Any]], title: str, body: str, url: str = "/") -> int:
    """Kirim notifikasi ke semua subscription (non-blocking untuk event loop)."""
    if not subs or not push_configured():
        return 0
    payload = {"title": title, "body": body[:240], "url": url or "/", "tag": "edulink"}
    try:
        return await asyncio.to_thread(_send_many_sync, subs, payload)
    except Exception as exc:  # noqa: BLE001
        log.info("webpush batch gagal: %s", type(exc).__name__)
        return 0


def schedule_push(subs: list[dict[str, Any]], title: str, body: str, url: str = "/") -> None:
    """Jadwalkan pengiriman tanpa menunggu (fire-and-forget)."""
    if not subs or not push_configured():
        return
    try:
        asyncio.create_task(send_push_many(subs, title, body, url))
    except RuntimeError:
        pass
