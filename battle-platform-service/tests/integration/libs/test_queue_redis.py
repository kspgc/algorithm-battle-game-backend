# backend/battle-platform-service/tests/integration/libs/test_queue_redis.py
from __future__ import annotations

import asyncio
from uuid import uuid4

import pytest
from redis.exceptions import ConnectionError as RedisConnectionError

from app.libs import queue as queue_module
from app.libs.redis import get_redis


def test_push_and_pop_json_round_trips_through_real_redis() -> None:
    queue_key = f"abg:test:queue:{uuid4()}"
    payload = {"id": 1, "text": "中文", "code": "import sys\nprint('hi')"}

    async def scenario() -> tuple[dict[str, object] | None, dict[str, object] | None]:
        client = get_redis()
        try:
            await queue_module.push_json(queue_key, payload)
            popped = await queue_module.pop_json(queue_key, timeout=1)
            timed_out = await queue_module.pop_json(queue_key, timeout=1)
            return popped, timed_out
        finally:
            await client.delete(queue_key)

    try:
        popped, timed_out = asyncio.run(scenario())
    except RedisConnectionError:
        pytest.skip("Redis 不可用，略過整合測試")

    assert popped == payload
    assert timed_out is None
