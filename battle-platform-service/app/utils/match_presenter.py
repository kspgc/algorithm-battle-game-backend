# backend/battle-platform-service/app/utils/match_presenter.py

from app.core.exceptions import MatchNotFinishedError
from app.models import Match
from app.models.match_report import MatchReport
from app.schemas.match import (
    GameSummary,
    MatchDetail,
    MatchSummary,
    PlayerRef,
    ReplayGame,
    ReplayResponse,
)


def _build_player_ref(match: Match, side: str) -> PlayerRef:
    if side == "player_one":
        return PlayerRef(
            bot_id=match.player_one_bot_id,
            bot_name=match.player_one_bot_name,
            user_id=match.player_one_user_id,
            user_name=match.player_one_user_name,
            language=match.player_one_language,
        )
    return PlayerRef(
        bot_id=match.player_two_bot_id,
        bot_name=match.player_two_bot_name,
        user_id=match.player_two_user_id,
        user_name=match.player_two_user_name,
        language=match.player_two_language,
    )


def _build_game_summaries(report: MatchReport) -> list[GameSummary]:
    return [
        GameSummary(
            game_number=game.game_number,
            first_mover=game.first_mover,
            winner=game.winner,
            player_one_score=game.player_one_score,
            player_two_score=game.player_two_score,
            termination_reason=game.termination_reason,
            has_replay=bool(game.replay_frames),
            player_one_stderr=game.player_one_stderr,
            player_two_stderr=game.player_two_stderr,
        )
        for game in report.games
    ]


def build_match_summary(match: Match) -> MatchSummary:
    return MatchSummary(
        id=match.id,
        game_type=match.game_type,
        status=match.status,
        player_one=_build_player_ref(match, "player_one"),
        player_two=_build_player_ref(match, "player_two"),
        winner=match.winner,
        player_one_total_score=match.player_one_total_score,
        player_two_total_score=match.player_two_total_score,
        created_at=match.created_at,
        started_at=match.started_at,
        finished_at=match.finished_at,
    )


def build_match_detail(match: Match) -> MatchDetail:
    report = match.report
    games = _build_game_summaries(report) if report is not None else []
    return MatchDetail(
        **build_match_summary(match).model_dump(),
        seed=match.seed,
        error_message=match.error_message,
        games=games,
    )


def build_replay_response(match: Match) -> ReplayResponse:
    report = match.report
    if report is None:
        raise MatchNotFinishedError("對局尚未完成")
    games = [
        ReplayGame(
            game_number=game.game_number,
            first_mover=game.first_mover,
            winner=game.winner,
            player_one_score=game.player_one_score,
            player_two_score=game.player_two_score,
            termination_reason=game.termination_reason,
            player_one_stderr=game.player_one_stderr,
            player_two_stderr=game.player_two_stderr,
            replay_frames=game.replay_frames,
        )
        for game in report.games
    ]
    return ReplayResponse(
        match_id=match.id,
        game_type=match.game_type,
        seed=match.seed,
        winner=report.winner,
        player_one_total_score=report.player_one_total_score,
        player_two_total_score=report.player_two_total_score,
        player_one=_build_player_ref(match, "player_one"),
        player_two=_build_player_ref(match, "player_two"),
        games=games,
    )
