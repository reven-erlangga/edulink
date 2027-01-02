"""Request-scoped batching loader to avoid N+1 internal service calls.

Usage in a resolver: create one loader per request context:
``loader = BatchLoader(fetch_users_by_ids)`` then ``await loader.load(id)``.
"""
from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable, Mapping
from typing import Generic, TypeVar

K = TypeVar("K")
V = TypeVar("V")


class BatchLoader(Generic[K, V]):
    """Coalesce concurrent ``load(key)`` calls into one batch function call."""

    def __init__(
        self,
        batch_fn: Callable[[list[K]], Awaitable[Mapping[K, V]]],
        *,
        max_batch: int = 50,
    ) -> None:
        self._batch_fn = batch_fn
        self._max_batch = max(1, int(max_batch))
        self._cache: dict[K, asyncio.Future[V]] = {}
        self._queue: list[K] = []
        self._scheduled = False

    def load(self, key: K) -> Awaitable[V]:
        cached = self._cache.get(key)
        if cached is not None:
            return cached
        future: asyncio.Future[V] = asyncio.get_running_loop().create_future()
        self._cache[key] = future
        self._queue.append(key)
        if not self._scheduled:
            self._scheduled = True
            asyncio.get_running_loop().call_soon(self._dispatch)
        return future

    async def load_many(self, keys: list[K]) -> list[V]:
        return list(await asyncio.gather(*(self.load(k) for k in keys)))

    def clear(self, key: K) -> None:
        self._cache.pop(key, None)

    def _dispatch(self) -> None:
        self._scheduled = False
        keys, self._queue = self._queue, []
        if not keys:
            return
        for i in range(0, len(keys), self._max_batch):
            asyncio.get_running_loop().create_task(self._run_batch(keys[i : i + self._max_batch]))

    async def _run_batch(self, keys: list[K]) -> None:
        try:
            result = await self._batch_fn(keys)
        except Exception as exc:  # noqa: BLE001 — propagate to every waiting caller
            for key in keys:
                fut = self._cache.get(key)
                if fut is not None and not fut.done():
                    fut.set_exception(exc)
            return
        for key in keys:
            fut = self._cache.get(key)
            if fut is None or fut.done():
                continue
            if key in result:
                fut.set_result(result[key])
            else:
                fut.set_exception(KeyError(key))
