# backend/battle-platform-service/tests/unit/libs/test_redis.py
# pyright: reportUnknownMemberType=false
from __future__ import annotations

import asyncio

import pytest

from app.libs import redis as redis_module


class FakeRedisClient:
    def __init__(self) -> None:
        self.is_closed: bool = False

    async def aclose(self) -> None:
        self.is_closed = True


def test_get_redis_returns_module_shared_client() -> None:
    client = redis_module.get_redis()

    assert client is redis_module.redis_client


def test_redis_client_decodes_responses_as_utf8() -> None:
    connection_kwargs = redis_module.redis_client.connection_pool.connection_kwargs

    assert connection_kwargs["decode_responses"] is True
    assert connection_kwargs["encoding"] == "utf-8"


def test_close_redis_closes_module_client(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_client = FakeRedisClient()
    monkeypatch.setattr(redis_module, "redis_client", fake_client)

    asyncio.run(redis_module.close_redis())

    assert fake_client.is_closed is True
