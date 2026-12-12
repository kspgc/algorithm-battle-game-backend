from contextlib import asynccontextmanager

from fastapi import FastAPI

from app.api.v1 import router


@asynccontextmanager
async def lifespan(app: FastAPI):
    yield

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

    return app


app = create_app()
