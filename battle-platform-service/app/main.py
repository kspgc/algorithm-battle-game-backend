# backend/battle-platform-service/app/main.py

import asyncio
from contextlib import asynccontextmanager

from fastapi import FastAPI

from app.api.v1 import router
from app.core.config import settings
from app.core.global_exception_handler import GlobalExceptionHandler
from app.libs.db import create_db_and_tables
from app.libs.redis import close_redis, init_redis
from app.worker.result_consumer import run_result_consumer


@asynccontextmanager
async def lifespan(_app: FastAPI):
    create_db_and_tables()
    init_redis()
    async def consume_results() -> None:
        await run_result_consumer()

    consumer_task = asyncio.create_task(consume_results())
    try:
        yield
    finally:
        consumer_task.cancel()
        try:
            await consumer_task
        except asyncio.CancelledError:
            pass
        await close_redis()

def create_app() -> FastAPI:
    app = FastAPI(
        title="battle-platform-service",
        lifespan=lifespan,
        debug=settings.is_development,
        docs_url="/docs",
        redoc_url="/redoc",
        openapi_url="/openapi.json"
    )

    app.include_router(router)

    _ = GlobalExceptionHandler(app)

    return app


app = create_app()
