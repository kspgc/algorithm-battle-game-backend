# backend/battle-platform-service/app/api/v1/health.py

from fastapi import APIRouter

from app.api.deps import HealthServiceDep
from app.schemas.health import ReadinessResponse

router = APIRouter(prefix="/health", tags=["System"])


@router.get("/liveness")
def liveness_check() -> dict[str, str]:
    """**後端存活檢查**

    檢查後端是否還活著，應用排程器每幾秒 call 一下。
    """
    return {"status": "ok", "service": "up"}


@router.get("/readiness", response_model=ReadinessResponse)
def readiness_check(service: HealthServiceDep) -> ReadinessResponse:
    """**系統就緒檢查**

    檢查應用程式是否已準備好接收流量（例如：資料庫連線是否正常）。

    要用外部應用排程器每幾秒 call 一下，若有元件異常，將回傳 503 狀態碼。
    """
    return service.check_readiness()
