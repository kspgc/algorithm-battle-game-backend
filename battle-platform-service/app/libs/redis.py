# backend/battle-platform-service/app/libs/redis.py

from __future__ import annotations

from redis.asyncio import Redis

from app.core.config import settings

redis_client: Redis | None = None


def init_redis() -> Redis:
    global redis_client
    redis_client = Redis.from_url(
        settings.redis_url,
        encoding="utf-8",
        decode_responses=True,
    )
    return redis_client


def get_redis() -> Redis:
    if redis_client is None:
        return init_redis()
    return redis_client


async def close_redis() -> None:
    global redis_client
    if redis_client is not None:
        await redis_client.aclose()
        redis_client = None


__all__ = ["close_redis", "get_redis", "init_redis", "redis_client"]
