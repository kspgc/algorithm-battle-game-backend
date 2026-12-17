# backend/battle-platform-service/app/libs/redis.py

from __future__ import annotations

from loguru import logger
from redis import Redis as SyncRedis
from redis.asyncio import Redis

from app.core.config import settings

redis_client: Redis | None = None
sync_redis_client: SyncRedis | None = None


def init_redis() -> Redis:
    global redis_client
    redis_client = Redis.from_url(
        settings.redis_url,
        encoding="utf-8",
        decode_responses=True,
        socket_timeout=None,
        socket_connect_timeout=5,
    )
    return redis_client


def get_redis() -> Redis:
    if redis_client is None:
        return init_redis()
    return redis_client


def get_sync_redis() -> SyncRedis:
    global sync_redis_client
    if sync_redis_client is None:
        sync_redis_client = SyncRedis.from_url(
            settings.redis_url,
            encoding="utf-8",
            decode_responses=True,
        )
    return sync_redis_client


def ping_redis() -> bool:
    try:
        return bool(get_sync_redis().ping())
    except Exception as exc:  # noqa: BLE001 Health probe must catch all connection errors
        logger.warning(f"Redis ping failed: {exc}")
        return False


def close_sync_redis() -> None:
    global sync_redis_client
    if sync_redis_client is not None:
        sync_redis_client.close()
        sync_redis_client = None


async def close_redis() -> None:
    global redis_client
    if redis_client is not None:
        await redis_client.aclose()
        redis_client = None
    close_sync_redis()


__all__ = [
    "close_redis",
    "close_sync_redis",
    "get_redis",
    "get_sync_redis",
    "init_redis",
    "ping_redis",
    "redis_client",
    "sync_redis_client",
]
