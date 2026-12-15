# backend/battle-platform-service/app/main.py

from contextlib import asynccontextmanager

from fastapi import FastAPI

from app.api.v1 import router
from app.core.global_exception_handler import GlobalExceptionHandler
from app.libs.db import create_db_and_tables
from app.libs.redis import close_redis, init_redis


@asynccontextmanager
async def lifespan(_app: FastAPI):
    create_db_and_tables()
    init_redis()
    yield
    await close_redis()

def create_app() -> FastAPI:
    app = FastAPI(
        title="battle-platform-service",
        lifespan=lifespan,
        debug=True,
        docs_url="/docs",
        redoc_url="/redoc",
        openapi_url="/openapi.json"
    )

    app.include_router(router)

    _ = GlobalExceptionHandler(app)

    return app


app = create_app()
