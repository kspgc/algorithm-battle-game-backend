from __future__ import annotations

from typing import Any

from app.models.bot import Language
from app.models.match import MatchStatus, Winner
from app.schemas.match import (
    GameSummary,
    MatchCreateRequest,
    MatchDetail,
    MatchListResponse,
    MatchSummary,
    PlayerRef,
    ReplayGame,
    ReplayResponse,
)


def make_player_ref(**overrides: Any) -> PlayerRef:
    defaults: dict[str, Any] = {
        "bot_id": 1,
        "bot_name": "A",
        "user_id": 1,
        "user_name": "alice",
        "language": Language.PYTHON,
    }
    defaults.update(overrides)
    return PlayerRef(**defaults)


def make_match_summary(**overrides: Any) -> MatchSummary:
    defaults: dict[str, Any] = {
        "id": "3f2a9c1e-8b7d-4e21-9a60-5c1d2e3f4a5b",
        "game_type": "tactics",
        "status": MatchStatus.QUEUED,
        "player_one": make_player_ref(),
        "player_two": make_player_ref(bot_id=2, user_id=2, user_name="bob"),
        "winner": None,
        "player_one_total_score": None,
        "player_two_total_score": None,
        "created_at": "2026-12-15T10:00:00Z",
        "started_at": None,
        "finished_at": None,
    }
    defaults.update(overrides)
    return MatchSummary(**defaults)


def make_game_summary(**overrides: Any) -> GameSummary:
    defaults: dict[str, Any] = {
        "game_number": 1,
        "first_mover": "player_one",
        "winner": Winner.PLAYER_ONE,
        "player_one_score": 1,
        "player_two_score": 0,
        "termination_reason": "max_steps_exceeded",
        "has_replay": True,
    }
    defaults.update(overrides)
    return GameSummary(**defaults)


def test_match_create_request_seed_is_optional() -> None:
    request = MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=13)

    assert request.seed is None


def test_match_detail_defaults_games_to_empty_list() -> None:
    summary = make_match_summary()

    detail = MatchDetail(
        **summary.model_dump(),
        seed=812736451,
        error_message=None,
    )

    assert detail.games == []
    assert detail.seed == 812736451


def test_match_detail_serializes_finished_games() -> None:
    summary = make_match_summary(
        status=MatchStatus.FINISHED,
        winner=Winner.PLAYER_ONE,
        player_one_total_score=2,
        player_two_total_score=1,
    )

    detail = MatchDetail(
        **summary.model_dump(),
        seed=812736451,
        error_message=None,
        games=[make_game_summary()],
    )

    dumped = detail.model_dump(mode="json")

    assert dumped["games"][0]["first_mover"] == "player_one"
    assert dumped["games"][0]["has_replay"] is True
    assert dumped["player_one"]["language"] == "python"


def test_match_list_response_wraps_items_and_total() -> None:
    summary = make_match_summary()

    response = MatchListResponse(items=[summary], total=1)

    assert response.total == 1
    assert response.items[0].status is MatchStatus.QUEUED


def test_replay_response_contains_two_games_with_frames() -> None:
    games = [
        ReplayGame(
            game_number=1,
            first_mover="player_one",
            winner=Winner.PLAYER_ONE,
            player_one_score=1,
            player_two_score=0,
            termination_reason="max_steps_exceeded",
            replay_frames=[{"type": "init"}],
        ),
        ReplayGame(
            game_number=2,
            first_mover="player_two",
            winner=Winner.PLAYER_TWO,
            player_one_score=1,
            player_two_score=1,
            termination_reason="max_steps_exceeded",
            replay_frames=[{"type": "init"}],
        ),
    ]
    response = ReplayResponse(
        match_id="m1",
        game_type="tactics",
        seed=812736451,
        winner=Winner.DRAW,
        player_one_total_score=2,
        player_two_total_score=2,
        player_one=make_player_ref(),
        player_two=make_player_ref(bot_id=2, user_id=2, user_name="bob"),
        games=games,
    )

    dumped = response.model_dump(mode="json")

    assert len(dumped["games"]) == 2
    assert dumped["games"][0]["replay_frames"] == [{"type": "init"}]
    assert dumped["games"][0]["player_one_stderr"] == ""
