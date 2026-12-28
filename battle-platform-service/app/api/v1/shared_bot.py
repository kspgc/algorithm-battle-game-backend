from fastapi import APIRouter, Query, status

from app.api.deps import SharedBotServiceDep
from app.api.security import CurrentUserDep
from app.models.bot import Language
from app.models.shared_bot import SharedBotSort
from app.schemas.match import MatchDetail
from app.schemas.shared_bot import (
    SharedBotChallengeRequest,
    SharedBotCreateRequest,
    SharedBotListResponse,
    SharedBotResponse,
)

router = APIRouter(prefix="/shared-bots", tags=["SharedBot"])


@router.get("", response_model=SharedBotListResponse)
def list_shared_bots(
    current_user: CurrentUserDep,
    service: SharedBotServiceDep,
    limit: int = Query(default=20, ge=1, le=100),
    offset: int = Query(default=0, ge=0),
    language: Language | None = None,
    sort: SharedBotSort = SharedBotSort.LATEST,
    mine: bool = False,
) -> SharedBotListResponse:
    """列出挑戰區中公開的 Bot（不包含原始碼）。"""
    return service.list_shared(
        current_user,
        limit=limit,
        offset=offset,
        language=language,
        sort=sort,
        mine=mine,
    )


@router.post("", response_model=SharedBotResponse, status_code=status.HTTP_201_CREATED)
def publish_shared_bot(
    request: SharedBotCreateRequest,
    current_user: CurrentUserDep,
    service: SharedBotServiceDep,
) -> SharedBotResponse:
    """將自己的 Bot 發佈至挑戰區。"""
    return service.publish(current_user, request)


@router.delete("/{shared_bot_id}")
def delete_shared_bot(
    shared_bot_id: int,
    current_user: CurrentUserDep,
    service: SharedBotServiceDep,
) -> dict[str, str]:
    """取消發佈自己的 Bot（管理員可移除任何分享）。"""
    service.delete_shared(current_user, shared_bot_id)
    return {"detail": "已取消發佈 Bot"}


@router.post(
    "/{shared_bot_id}/matches",
    response_model=MatchDetail,
    status_code=status.HTTP_201_CREATED,
)
async def challenge_shared_bot(
    shared_bot_id: int,
    request: SharedBotChallengeRequest,
    current_user: CurrentUserDep,
    service: SharedBotServiceDep,
) -> MatchDetail:
    """以自己的一個 Bot 挑戰挑戰區中的 Bot。"""
    return await service.challenge(current_user, shared_bot_id, request)
