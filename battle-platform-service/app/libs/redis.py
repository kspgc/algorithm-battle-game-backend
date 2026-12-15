# backend/battle-platform-service/app/libs/redis.py

from __future__ import annotations

from redis.asyncio import Redis

from app.core.config import settings

# 模組層級共用同一個 async client。
redis_client: Redis = Redis.from_url(
    settings.redis_url,
    encoding="utf-8",
    decode_responses=True,
)


def get_redis() -> Redis:
    return redis_client


async def close_redis() -> None:
    await redis_client.aclose()


__all__ = ["close_redis", "get_redis", "redis_client"]
