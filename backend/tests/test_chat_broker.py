"""Chat broker realtime: Redis pub/sub + fallback in-process."""
from __future__ import annotations

import asyncio

import pytest

from app.services.chat_broker import broker


@pytest.mark.asyncio
async def test_chat_broker_delivers_event_to_user():
    uid = "pytest-chat-user"

    async def reader():
        async for ev in broker.listen(uid):
            return ev

    task = asyncio.create_task(reader())
    await asyncio.sleep(0.35)
    await broker.publish([uid], {"type": "message.created", "room_id": "r1", "id": "m1", "body": "halo"})
    ev = await asyncio.wait_for(task, timeout=4)
    assert ev["type"] == "message.created"
    assert ev["body"] == "halo"
