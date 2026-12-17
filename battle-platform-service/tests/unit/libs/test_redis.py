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


class FakeSyncRedisClient:
    def __init__(self, *, ping_result: bool = True) -> None:
        self.ping_result: bool = ping_result
        self.is_closed: bool = False

    def ping(self) -> bool:
        return self.ping_result

    def close(self) -> None:
        self.is_closed = True


@pytest.fixture(autouse=True)
def reset_redis_state() -> Generator[None, None, None]:
    """確保每個單元測試前後，模組的全域狀態都保持乾淨。"""
    redis_module.redis_client = None
    redis_module.sync_redis_client = None
    yield
    redis_module.redis_client = None
    redis_module.sync_redis_client = None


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


def test_init_redis_disables_socket_timeout_for_blocking_queue_reads() -> None:
    client = redis_module.init_redis()
    connection_kwargs = client.connection_pool.connection_kwargs

    assert connection_kwargs["socket_timeout"] is None
    assert connection_kwargs["socket_connect_timeout"] == 5


def test_close_redis_closes_and_resets_module_client(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_client = FakeRedisClient()
    monkeypatch.setattr(redis_module, "redis_client", fake_client)

    asyncio.run(redis_module.close_redis())

    assert fake_client.is_closed is True
    assert redis_module.redis_client is None


def test_get_sync_redis_initializes_and_returns_shared_client() -> None:
    assert redis_module.sync_redis_client is None

    client = redis_module.get_sync_redis()

    assert client is redis_module.sync_redis_client
    assert redis_module.get_sync_redis() is client


def test_ping_redis_returns_true_when_ping_succeeds(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        redis_module,
        "sync_redis_client",
        FakeSyncRedisClient(ping_result=True),
    )

    assert redis_module.ping_redis() is True


def test_ping_redis_returns_false_when_ping_raises(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    class FailingSyncRedisClient(FakeSyncRedisClient):
        def ping(self) -> bool:
            raise ConnectionError("redis down")

    monkeypatch.setattr(
        redis_module,
        "sync_redis_client",
        FailingSyncRedisClient(),
    )

    assert redis_module.ping_redis() is False


def test_close_redis_also_closes_sync_client(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_async = FakeRedisClient()
    fake_sync = FakeSyncRedisClient()
    monkeypatch.setattr(redis_module, "redis_client", fake_async)
    monkeypatch.setattr(redis_module, "sync_redis_client", fake_sync)

    asyncio.run(redis_module.close_redis())

    assert fake_async.is_closed is True
    assert fake_sync.is_closed is True
    assert redis_module.sync_redis_client is None
