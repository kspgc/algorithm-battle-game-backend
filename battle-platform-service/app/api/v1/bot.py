# backend/battle-platform-service/app/api/v1/bot.py

from fastapi import APIRouter, Query, status

from app.api.deps import BotServiceDep, PresetBotServiceDep
from app.api.security import CurrentUserDep
from app.models import Bot
from app.schemas.bot import (
    BotCreateRequest,
    BotListResponse,
    BotResponse,
    BotSummary,
    BotUpdateRequest,
)
from app.schemas.preset_bot import PresetBotListResponse

router = APIRouter(prefix="/bots", tags=["Bot"])


@router.post("", response_model=BotResponse, status_code=status.HTTP_201_CREATED)
def create_bot(
    request: BotCreateRequest,
    current_user: CurrentUserDep,
    service: BotServiceDep,
) -> Bot:
    """建立 Bot（擁有者 = 目前使用者）。"""
    return service.create(current_user, request)


@router.get("", response_model=BotListResponse)
def list_bots(
    current_user: CurrentUserDep,
    service: BotServiceDep,
    limit: int = Query(default=50, ge=1, le=100),
    offset: int = Query(default=0, ge=0),
) -> BotListResponse:
    """列出目前使用者自己的 Bot（依 created_at 降序）。"""
    bots, total = service.list_bots(current_user, limit=limit, offset=offset)
    return BotListResponse(
        items=[BotSummary.model_validate(bot) for bot in bots],
        total=total,
    )


@router.get("/presets", response_model=PresetBotListResponse)
def list_preset_bots(
    current_user: CurrentUserDep,
    service: PresetBotServiceDep,
) -> PresetBotListResponse:
    """列出系統內建的預設 Bot。"""
    _ = current_user
    return service.list_presets()


@router.get("/{bot_id}", response_model=BotResponse)
def get_bot(
    bot_id: int,
    current_user: CurrentUserDep,
    service: BotServiceDep,
) -> Bot:
    """取得 Bot 詳情（擁有者或 admin）。"""
    return service.get_bot(current_user, bot_id)


@router.patch("/{bot_id}", response_model=BotResponse)
def update_bot(
    bot_id: int,
    request: BotUpdateRequest,
    current_user: CurrentUserDep,
    service: BotServiceDep,
) -> Bot:
    """更新自己的 Bot（欄位皆選填，至少一項）。"""
    return service.update_bot(current_user, bot_id, request)


@router.delete("/{bot_id}")
def delete_bot(
    bot_id: int,
    current_user: CurrentUserDep,
    service: BotServiceDep,
) -> dict[str, str]:
    """刪除自己的 Bot。"""
    service.delete_bot(current_user, bot_id)
    return {"detail": "已刪除 Bot"}
