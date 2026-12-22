# backend/battle-platform-service/app/api/v1/match.py

from fastapi import APIRouter, Query, status

from app.api.deps import MatchServiceDep
from app.api.security import CurrentUserDep
from app.models.match import MatchStatus
from app.schemas.match import (
    MatchCreateRequest,
    MatchDetail,
    MatchListResponse,
    ReplayResponse,
)
from app.utils.match_presenter import build_match_detail, build_match_summary

router = APIRouter(prefix="/matches", tags=["Match"])


@router.post("", response_model=MatchDetail, status_code=status.HTTP_201_CREATED)
async def create_match(
    request: MatchCreateRequest,
    current_user: CurrentUserDep,
    service: MatchServiceDep,
) -> MatchDetail:
    """建立對局並排入裁判佇列。"""
    return await service.create_match(current_user, request)


@router.get("", response_model=MatchListResponse)
def list_matches(
    current_user: CurrentUserDep,
    service: MatchServiceDep,
    limit: int = Query(default=20, ge=1, le=100),
    offset: int = Query(default=0, ge=0),
    status: MatchStatus | None = None,
    user_id: int | None = None,
) -> MatchListResponse:
    """列出對局（管理員可看全部，一般使用者僅能看自己的對局）。"""
    matches, total = service.list_matches(
        current_user=current_user,
        limit=limit,
        offset=offset,
        status=status,
        user_id=user_id,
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
