# backend/battle-platform-service/app/services/match_service.py

import secrets

from app.core.exceptions import (
    BotNotFoundError,
    MatchNotFoundError,
    MatchNotFinishedError,
)
from app.models import Bot, Match, User
from app.models.match import MatchStatus, PlayerSnapshot
from app.models.match_report import MatchReport
from app.repositories.bot import BotRepository
from app.repositories.match import MatchRepository
from app.repositories.user import UserRepository
from app.schemas.match import (
    GameSummary,
    MatchCreateRequest,
    MatchDetail,
    MatchSummary,
    PlayerRef,
    ReplayGame,
    ReplayResponse,
)
from app.schemas.match_queue import MatchTaskMessage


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


class MatchService:

    _match_repository: MatchRepository
    _bot_repository: BotRepository
    _user_repository: UserRepository

    def __init__(
        self,
        match_repository: MatchRepository,
        bot_repository: BotRepository,
        user_repository: UserRepository,
    ) -> None:
        self._match_repository = match_repository
        self._bot_repository = bot_repository
        self._user_repository = user_repository

    def create_match(
        self,
        current_user: User,
        command: MatchCreateRequest,
    ) -> tuple[Match, MatchTaskMessage]:
        player_one_bot = self._get_bot_or_raise(command.player_one_bot_id)
        player_two_bot = self._get_bot_or_raise(command.player_two_bot_id)
        self._ensure_can_use_bots(
            current_user,
            [player_one_bot, player_two_bot],
        )

        seed = (
            command.seed
            if command.seed is not None
            else secrets.randbits(63)
        )
        match = Match.create(
            seed=seed,
            player_one=self._snapshot_for_bot(player_one_bot),
            player_two=self._snapshot_for_bot(player_two_bot),
        )
        task_message = MatchTaskMessage(
            match_id=match.id,
            game_type=match.game_type,
            seed=match.seed,
            player_one_language=player_one_bot.language,
            player_one_code=player_one_bot.source_code,
            player_two_language=player_two_bot.language,
            player_two_code=player_two_bot.source_code,
        )
        created = self._match_repository.add(match)
        self._match_repository.commit()
        return created, task_message

    def mark_enqueue_failed(self, match: Match) -> None:
        if match.mark_failed("enqueue_failed"):
            self._match_repository.commit()

    def list_matches(
        self,
        *,
        limit: int,
        offset: int,
        status: MatchStatus | None = None,
        mine_user_id: int | None = None,
    ) -> tuple[list[Match], int]:
        matches = self._match_repository.list_matches(
            limit=limit,
            offset=offset,
            status=status,
            mine_user_id=mine_user_id,
        )
        total = self._match_repository.count_matches(
            status=status,
            mine_user_id=mine_user_id,
        )
        return matches, total

    def get_match(self, match_id: str) -> Match:
        match = self._match_repository.get_by_id(match_id)
        if match is None:
            raise MatchNotFoundError(f"找不到 ID 為 {match_id} 的對局")
        return match

    def get_replay(self, match_id: str) -> ReplayResponse:
        match = self.get_match(match_id)
        if match.status != MatchStatus.FINISHED:
            raise MatchNotFinishedError("對局尚未完成")
        return build_replay_response(match)

    def _get_bot_or_raise(self, bot_id: int) -> Bot:
        bot = self._bot_repository.get_by_id(bot_id)
        if bot is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的 Bot")
        return bot

    def _ensure_can_use_bots(
        self,
        current_user: User,
        bots: list[Bot],
    ) -> None:
        if current_user.is_operator_or_admin:
            return
        for bot in bots:
            if bot.owner_id != current_user.uid:
                raise PermissionError("無權使用他人的 Bot")

    def _snapshot_for_bot(self, bot: Bot) -> PlayerSnapshot:
        bot_id = bot.id
        if bot_id is None:
            raise BotNotFoundError("Bot 尚未寫入資料庫")
        owner = self._user_repository.get_by_id(bot.owner_id)
        if owner is None:
            raise BotNotFoundError(f"找不到 Bot 擁有者 ID 為 {bot.owner_id}")
        return PlayerSnapshot(
            bot_id=bot_id,
            bot_name=bot.name,
            user_id=owner.uid,
            user_name=owner.user_name,
            language=bot.language,
        )
