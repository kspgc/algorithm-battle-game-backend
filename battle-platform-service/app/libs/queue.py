from __future__ import annotations

import asyncio
import json
from collections.abc import Awaitable, Callable
from functools import wraps
from typing import Any

from loguru import logger

from app.libs.redis import get_redis

MATCH_TASK_QUEUE = "abg:queue:match:tasks"
MATCH_RESULT_QUEUE = "abg:queue:match:results"
MATCH_TASK_DEAD_QUEUE = "abg:queue:match:tasks:dead"

DEFAULT_BLOCK_TIMEOUT_SECONDS = 5
REDIS_ERROR_RETRY_DELAY_SECONDS = 1.0

MessageHandler = Callable[[dict[str, Any]], Awaitable[None]]


async def push_json(key: str, payload: dict[str, Any]) -> None:
    serialized = json.dumps(payload, ensure_ascii=False, separators=(",", ":"))
    await get_redis().lpush(key, serialized)


async def pop_json(
    key: str,
    timeout: int = DEFAULT_BLOCK_TIMEOUT_SECONDS,
) -> dict[str, Any] | None:
    popped = await get_redis().brpop(key, timeout=timeout)
    if popped is None:
        return None

    _queue_key, raw_payload = popped
    return json.loads(raw_payload)


async def _consume_once(
    key: str,
    handler: MessageHandler,
    timeout: int,
) -> None:
    try:
        message = await pop_json(key, timeout=timeout)
    except json.JSONDecodeError:
        logger.warning(f"丟棄無法解析的訊息: key={key}")
        return
    except Exception:
        logger.exception(f"讀取佇列失敗，稍後重試: key={key}")
        await asyncio.sleep(REDIS_ERROR_RETRY_DELAY_SECONDS)
        return

    if message is None:
        return

    try:
        await handler(message)
    except Exception:
        logger.exception(f"處理佇列訊息失敗: key={key}, message={message!r}")


def queue_consumer(
    key: str,
    *,
    timeout: int = DEFAULT_BLOCK_TIMEOUT_SECONDS,
) -> Callable[[MessageHandler], Callable[[], Awaitable[None]]]:
    """把 handler 包成持續消費指定佇列的 coroutine function"""

    def decorator(handler: MessageHandler) -> Callable[[], Awaitable[None]]:
        @wraps(handler)
        async def run_forever() -> None:
            while True:
                await _consume_once(key, handler, timeout)

        return run_forever

    return decorator


__all__ = [
    "DEFAULT_BLOCK_TIMEOUT_SECONDS",
    "MATCH_RESULT_QUEUE",
    "MATCH_TASK_DEAD_QUEUE",
    "MATCH_TASK_QUEUE",
    "MessageHandler",
    "pop_json",
    "push_json",
    "queue_consumer",
]