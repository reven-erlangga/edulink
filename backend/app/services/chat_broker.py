"""Broker event chat real-time: Redis pub/sub (multi-worker) + fallback in-process.

Channel per user: `edulink:chat:user:{user_id}`. SSE handler memakai `listen()`
yang berlangganan Redis; bila Redis tidak tersedia jatuh ke antrean memori.
"""
from __future__ import annotations

import asyncio
import json
from collections import defaultdict
from typing import Any, AsyncIterator, cast

from app.core.config import settings


def _channel(user_id: str) -> str:
    return f"edulink:chat:user:{user_id}"


class ChatBroker:
    def __init__(self) -> None:
        self._subs: dict[str, set[asyncio.Queue[Any]]] = defaultdict(set)
        self._lock = asyncio.Lock()

    async def publish(self, user_ids: list[str], event: dict[str, Any]) -> None:
        payload = json.dumps(event)
        delivered_redis = False
        try:
            import redis.asyncio as aioredis

            r = aioredis.from_url(settings().redis_url, socket_connect_timeout=0.8, decode_responses=True)
            try:
                for uid in set(str(u) for u in user_ids):
                    await r.publish(_channel(uid), payload)
                delivered_redis = True
            finally:
                await r.aclose()
        except Exception:
            delivered_redis = False
        if not delivered_redis:
            # Fallback in-process (Redis mati) agar chat dev tetap realtime 1 worker.
            async with self._lock:
                queues = [q for uid in set(str(u) for u in user_ids) for q in self._subs.get(uid, set())]
            for q in queues:
                try:
                    q.put_nowait(event)
                except asyncio.QueueFull:
                    pass

    async def listen(self, user_id: str) -> AsyncIterator[dict[str, Any]]:
        """Async iterator event untuk user (Redis pub/sub; fallback memori)."""
        memq: asyncio.Queue[Any] = asyncio.Queue(maxsize=100)
        async with self._lock:
            self._subs[str(user_id)].add(memq)
        redis_client = None
        pubsub = None
        use_redis = False
        try:
            try:
                import redis.asyncio as aioredis

                redis_client = aioredis.from_url(settings().redis_url, socket_connect_timeout=0.8, decode_responses=True)
                pubsub = redis_client.pubsub()
                await pubsub.subscribe(_channel(str(user_id)))
                use_redis = True
            except Exception:
                use_redis = False
            while True:
                if use_redis and pubsub is not None:
                    try:
                        msg = await pubsub.get_message(ignore_subscribe_messages=True, timeout=0.6)
                        if msg and isinstance(msg.get("data"), str):
                            try:
                                yield json.loads(msg["data"])
                            except ValueError:
                                pass
                            continue
                    except Exception:
                        use_redis = False
                try:
                    yield memq.get_nowait()
                    continue
                except asyncio.QueueEmpty:
                    pass
                try:
                    yield await asyncio.wait_for(memq.get(), timeout=0.15)
                except asyncio.TimeoutError:
                    pass
        finally:
            async with self._lock:
                self._subs[str(user_id)].discard(memq)
                if not self._subs[str(user_id)]:
                    self._subs.pop(str(user_id), None)
            if pubsub is not None:
                try:
                    await pubsub.unsubscribe(_channel(str(user_id)))
                    await cast(Any, pubsub).aclose()
                except Exception:
                    pass
            if redis_client is not None:
                try:
                    await cast(Any, redis_client).aclose()
                except Exception:
                    pass


broker = ChatBroker()
