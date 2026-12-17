# backend/battle-platform-service/app/api/v1/match.py

from loguru import logger
from fastapi import APIRouter, Query, status

from app.api.deps import MatchServiceDep
from app.api.security import CurrentUserDep
from app.core.exceptions import EnqueueFailedError
from app.models.match import MatchStatus
from app.schemas.match import (
    MatchCreateRequest,
    MatchDetail,
    MatchListResponse,
    ReplayResponse,
)
from app.services.match_service import (
    build_match_detail,
    build_match_summary,
)
from app.services.queue_producer import enqueue_match_task

router = APIRouter(prefix="/matches", tags=["Match"])


@router.post("", response_model=MatchDetail, status_code=status.HTTP_201_CREATED)
async def create_match(
    request: MatchCreateRequest,
    current_user: CurrentUserDep,
    service: MatchServiceDep,
) -> MatchDetail:
    """建立對局並排入裁判佇列。"""
    match, task_message = service.create_match(current_user, request)
    try:
        await enqueue_match_task(task_message)
    except Exception:
        logger.exception(f"對局 {match.id} 寫入佇列失敗")
        service.mark_enqueue_failed(match)
        raise EnqueueFailedError("佇列寫入失敗")
    return build_match_detail(match)


@router.get("", response_model=MatchListResponse)
def list_matches(
    current_user: CurrentUserDep,
    service: MatchServiceDep,
    limit: int = Query(default=20, ge=1, le=100),
    offset: int = Query(default=0, ge=0),
    status: MatchStatus | None = None,
    mine: bool = False,
) -> MatchListResponse:
    """列出對局（所有已登入使用者可見）。"""
    matches, total = service.list_matches(
        limit=limit,
        offset=offset,
        status=status,
        mine_user_id=current_user.uid if mine else None,
    )
    return MatchListResponse(
        items=[build_match_summary(match) for match in matches],
        total=total,
    )


@router.get("/{match_id}", response_model=MatchDetail)
def get_match(
    match_id: str,
    current_user: CurrentUserDep,
    service: MatchServiceDep,
) -> MatchDetail:
    """取得對局詳情（輪詢狀態用）。"""
    match = service.get_match(match_id)
    return build_match_detail(match)


@router.get("/{match_id}/replay", response_model=ReplayResponse)
def get_replay(
    match_id: str,
    current_user: CurrentUserDep,
    service: MatchServiceDep,
) -> ReplayResponse:
    """取得對局回放（僅 finished 可用）。"""
    return service.get_replay(match_id)
