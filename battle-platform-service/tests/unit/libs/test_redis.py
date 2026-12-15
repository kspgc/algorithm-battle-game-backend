# backend/battle-platform-service/tests/unit/libs/test_redis.py
# pyright: reportUnknownMemberType=false
from __future__ import annotations

import asyncio
from collections.abc import Generator

import pytest

from app.libs import redis as redis_module


class FakeRedisClient:
    def __init__(self) -> None:
        self.is_closed: bool = False

    async def aclose(self) -> None:
        self.is_closed = True


@pytest.fixture(autouse=True)
def reset_redis_state() -> Generator[None, None, None]:
    """確保每個單元測試前後，模組的全域狀態都保持乾淨。"""
    redis_module.redis_client = None
    yield
    redis_module.redis_client = None


def test_get_redis_initializes_and_returns_shared_client() -> None:
    assert redis_module.redis_client is None

    client = redis_module.get_redis()

    assert client is not None
    assert client is redis_module.redis_client
    assert redis_module.get_redis() is client


def test_init_redis_decodes_responses_as_utf8() -> None:
    client = redis_module.init_redis()
    connection_kwargs = client.connection_pool.connection_kwargs

    assert connection_kwargs["decode_responses"] is True
    assert connection_kwargs["encoding"] == "utf-8"


def test_close_redis_closes_and_resets_module_client(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_client = FakeRedisClient()
    monkeypatch.setattr(redis_module, "redis_client", fake_client)

    asyncio.run(redis_module.close_redis())

    assert fake_client.is_closed is True
    assert redis_module.redis_client is None
