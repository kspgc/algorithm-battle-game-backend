# backend/battle-platform-service/tests/unit/libs/test_queue.py
# pyright: reportUnknownMemberType=false
from __future__ import annotations

import asyncio
import json

import pytest

from app.libs import queue as queue_module


class FakeRedisClient:
    def __init__(self, pop_results: list[list[str] | None] | None = None) -> None:
        self.pushed: list[tuple[str, str]] = []
        self.brpop_calls: list[tuple[str, int]] = []
        self.pop_results: list[list[str] | None] = pop_results or []

    async def lpush(self, key: str, value: str) -> int:
        self.pushed.append((key, value))
        return len(self.pushed)

    async def brpop(self, key: str, timeout: int) -> list[str] | None:
        self.brpop_calls.append((key, timeout))
        if not self.pop_results:
            await asyncio.sleep(0.01)
            return None
        return self.pop_results.pop(0)


def install_fake_redis(
    monkeypatch: pytest.MonkeyPatch,
    fake_redis: FakeRedisClient,
) -> None:
    monkeypatch.setattr(queue_module, "get_redis", lambda: fake_redis)


def test_push_json_lpushes_compact_single_line_json(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_redis = FakeRedisClient()
    install_fake_redis(monkeypatch, fake_redis)
    payload = {"id": 1, "code": "import sys\nprint('hi')", "text": "中文"}

    asyncio.run(queue_module.push_json(queue_module.MATCH_TASK_QUEUE, payload))

    expected = '{"id":1,"code":"import sys\\nprint(\'hi\')","text":"中文"}'
    assert fake_redis.pushed == [(queue_module.MATCH_TASK_QUEUE, expected)]
    assert "\n" not in fake_redis.pushed[0][1]


def test_pop_json_brpops_and_parses_message(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    payload = {"id": 1, "text": "中文"}
    fake_redis = FakeRedisClient(
        pop_results=[[queue_module.MATCH_RESULT_QUEUE, json.dumps(payload, ensure_ascii=False)]]
    )
    install_fake_redis(monkeypatch, fake_redis)

    result = asyncio.run(queue_module.pop_json(queue_module.MATCH_RESULT_QUEUE, timeout=3))

    assert result == payload
    assert fake_redis.brpop_calls == [(queue_module.MATCH_RESULT_QUEUE, 3)]


def test_pop_json_returns_none_when_brpop_times_out(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_redis = FakeRedisClient(pop_results=[None])
    install_fake_redis(monkeypatch, fake_redis)

    result = asyncio.run(queue_module.pop_json(queue_module.MATCH_TASK_QUEUE))

    assert result is None
    assert fake_redis.brpop_calls == [
        (queue_module.MATCH_TASK_QUEUE, queue_module.DEFAULT_BLOCK_TIMEOUT_SECONDS)
    ]


def test_pop_json_raises_decode_error_for_invalid_json(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_redis = FakeRedisClient(pop_results=[[queue_module.MATCH_TASK_QUEUE, "{not-json"]])
    install_fake_redis(monkeypatch, fake_redis)

    with pytest.raises(json.JSONDecodeError):
        _ = asyncio.run(queue_module.pop_json(queue_module.MATCH_TASK_QUEUE))


def test_consume_once_discards_unparseable_message(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    received: list[dict[str, object]] = []

    async def failing_pop(_key: str, timeout: int = 5) -> None:
        raise json.JSONDecodeError("invalid", "{", 1)

    async def handler(message: dict[str, object]) -> None:
        received.append(message)

    monkeypatch.setattr(queue_module, "pop_json", failing_pop)

    asyncio.run(queue_module._consume_once("key", handler, 5))  # type: ignore[arg-type]

    assert received == []


def test_consume_once_sleeps_before_retrying_after_redis_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    delays: list[float] = []

    async def failing_pop(_key: str, timeout: int = 5) -> None:
        raise ConnectionError("redis down")

    async def fake_sleep(seconds: float) -> None:
        delays.append(seconds)

    async def handler(_message: dict[str, object]) -> None:
        raise AssertionError("handler should not be called")

    monkeypatch.setattr(queue_module, "pop_json", failing_pop)
    monkeypatch.setattr(queue_module.asyncio, "sleep", fake_sleep)

    asyncio.run(queue_module._consume_once("key", handler, 5))  # type: ignore[arg-type]

    assert delays == [queue_module.REDIS_ERROR_RETRY_DELAY_SECONDS]


def test_consume_once_returns_without_calling_handler_on_timeout(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    received: list[dict[str, object]] = []

    async def empty_pop(_key: str, timeout: int = 5) -> None:
        return None

    async def handler(message: dict[str, object]) -> None:
        received.append(message)

    monkeypatch.setattr(queue_module, "pop_json", empty_pop)

    asyncio.run(queue_module._consume_once("key", handler, 5))  # type: ignore[arg-type]

    assert received == []


def test_consume_once_swallows_handler_exception(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    received: list[dict[str, object]] = []

    async def single_pop(_key: str, timeout: int = 5) -> dict[str, object]:
        return {"id": 1}

    async def failing_handler(message: dict[str, object]) -> None:
        received.append(message)
        raise RuntimeError("boom")

    monkeypatch.setattr(queue_module, "pop_json", single_pop)

    asyncio.run(queue_module._consume_once("key", failing_handler, 5))  # type: ignore[arg-type]

    assert received == [{"id": 1}]


def test_queue_consumer_preserves_handler_name() -> None:
    @queue_module.queue_consumer(queue_module.MATCH_RESULT_QUEUE)
    async def handle_match_result(_message: dict[str, object]) -> None:
        return None

    assert handle_match_result.__name__ == "handle_match_result"


def test_queue_consumer_dispatches_messages_until_cancelled(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    first_message = json.dumps({"id": 1})
    second_message = json.dumps({"id": 2})
    fake_redis = FakeRedisClient(
        pop_results=[
            [queue_module.MATCH_RESULT_QUEUE, first_message],
            [queue_module.MATCH_RESULT_QUEUE, second_message],
        ]
    )
    install_fake_redis(monkeypatch, fake_redis)
    received: list[dict[str, object]] = []

    async def scenario() -> list[dict[str, object]]:
        handler_called = asyncio.Event()

        async def handler(message: dict[str, object]) -> None:
            received.append(message)
            if len(received) == 2:
                handler_called.set()

        run_forever = queue_module.queue_consumer(
            queue_module.MATCH_RESULT_QUEUE,
            timeout=1,
        )(handler)
        task = asyncio.create_task(run_forever())

        await asyncio.wait_for(handler_called.wait(), timeout=1)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task
        return received

    result = asyncio.run(scenario())

    assert result == [{"id": 1}, {"id": 2}]
    assert [call[0] for call in fake_redis.brpop_calls[:2]] == [
        queue_module.MATCH_RESULT_QUEUE,
        queue_module.MATCH_RESULT_QUEUE,
    ]
