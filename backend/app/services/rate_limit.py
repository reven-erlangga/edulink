"""Rate limit shared (plans/33 §7.4) — Redis bila tersedia, fallback in-process.

Best-effort untuk endpoint mahal (voice, upload, webhook): kegagalan Redis
tidak boleh menggagalkan request; limiter turun ke sliding-window memory
proses yang sama seperti versi sebelumnya.
"""
from __future__ import annotations

import threading
import time
from typing import Any

_LOCK = threading.Lock()
_HITS: dict[str, list[float]] = {}
_REDIS_CLIENT: Any = None
_REDIS_TRIED = False


def _redis() -> Any:
    global _REDIS_CLIENT, _REDIS_TRIED
    if _REDIS_TRIED:
        return _REDIS_CLIENT
    _REDIS_TRIED = True
    try:
        import redis as _redis_lib

        from app.core.config import settings

        _REDIS_CLIENT = _redis_lib.Redis.from_url(
            settings().redis_url, socket_connect_timeout=0.2, socket_timeout=0.2, decode_responses=True
        )
        _REDIS_CLIENT.ping()
        return _REDIS_CLIENT
    except Exception:
        _REDIS_CLIENT = None
        return None


def _allow_memory(key: str, limit: int, window_seconds: int) -> bool:
    now = time.monotonic()
    cutoff = now - max(1, window_seconds)
    with _LOCK:
        hits = [t for t in _HITS.get(key, []) if t > cutoff]
        if len(hits) >= limit:
            _HITS[key] = hits
            return False
        hits.append(now)
        _HITS[key] = hits
        if len(_HITS) > 5000:
            for k in [k for k, v in _HITS.items() if not v or v[-1] <= cutoff]:
                _HITS.pop(k, None)
        return True


def allow(key: str, limit: int, window_seconds: int = 60) -> bool:
    if limit <= 0:
        return True
    client = _redis()
    if client is not None:
        try:
            redis_key = f"rate:{key}"
            pipe = client.pipeline()
            pipe.incr(redis_key)
            pipe.ttl(redis_key)
            count, ttl = pipe.execute()
            if int(ttl) < 0:
                client.expire(redis_key, max(1, int(window_seconds)))
            return int(count) <= int(limit)
        except Exception:
            pass
    return _allow_memory(key, limit, window_seconds)


def reset() -> None:
    with _LOCK:
        _HITS.clear()
    client = _REDIS_CLIENT
    if client is not None:
        try:
            keys = list(client.scan_iter(match="rate:*"))
            if keys:
                client.delete(*keys)
        except Exception:
            pass
