# backend/battle-platform-service/app/services/match_service.py

import secrets
from collections.abc import Awaitable, Callable

from loguru import logger

from app.core.exceptions import (
    BotNotFoundError,
    EnqueueFailedError,
    MatchNotFoundError,
    MatchNotFinishedError,
)
from app.core.preset_bots import (
    PresetBot,
    SYSTEM_USER_ID,
    SYSTEM_USER_NAME,
    get_preset_bot,
    is_preset_bot_id,
)
from app.models import Bot, Match, User
from app.models.match import MatchStatus, PlayerSnapshot
from app.repositories.bot import BotRepository
from app.repositories.match import MatchRepository
from app.repositories.user import UserRepository
from app.schemas.match import (
    MatchCreateRequest,
    MatchDetail,
    ReplayResponse,
)
from app.schemas.match_queue import MatchTaskMessage
from app.services.queue_producer import enqueue_match_task
from app.utils.match_presenter import (
    build_match_detail,
    build_replay_response,
)

MatchTaskEnqueuer = Callable[[MatchTaskMessage], Awaitable[None]]


class MatchService:

    _match_repository: MatchRepository
    _bot_repository: BotRepository
    _user_repository: UserRepository
    _enqueue_match_task: MatchTaskEnqueuer

    def __init__(
        self,
        match_repository: MatchRepository,
        bot_repository: BotRepository,
        user_repository: UserRepository,
        enqueue: MatchTaskEnqueuer | None = None,
    ) -> None:
        self._match_repository = match_repository
        self._bot_repository = bot_repository
        self._user_repository = user_repository
        self._enqueue_match_task = (
            enqueue if enqueue is not None else enqueue_match_task
        )

    async def create_match(
        self,
        current_user: User,
        command: MatchCreateRequest,
    ) -> MatchDetail:
        player_one_bot = self._resolve_match_bot(command.player_one_bot_id)
        player_two_bot = self._resolve_match_bot(command.player_two_bot_id)
        self._ensure_can_use_bots(
            current_user,
            [player_one_bot, player_two_bot],
        )
        match, task_message = self._prepare_match(
            player_one_bot,
            player_two_bot,
            command.seed,
        )
        await self._enqueue_or_fail(match, task_message)
        return build_match_detail(match)

    async def create_challenge_match(
        self,
        current_user: User,
        *,
        player_one_bot_id: int,
        player_two_bot: Bot,
        seed: int | None = None,
    ) -> MatchDetail:
        player_one_bot = self._resolve_match_bot(player_one_bot_id)
        self._ensure_can_use_bots(current_user, [player_one_bot])
        match, task_message = self._prepare_match(
            player_one_bot,
            player_two_bot,
            seed,
        )
        await self._enqueue_or_fail(match, task_message)
        return build_match_detail(match)

    async def _enqueue_or_fail(
        self,
        match: Match,
        task_message: MatchTaskMessage,
    ) -> None:
        try:
            await self._enqueue_match_task(task_message)
        except Exception:
            logger.exception(f"對局 {match.id} 寫入佇列失敗")
            self.mark_enqueue_failed(match)
            raise EnqueueFailedError("佇列寫入失敗")

    def mark_enqueue_failed(self, match: Match) -> None:
        if match.mark_failed("enqueue_failed"):
            self._match_repository.commit()

    def list_matches(
        self,
        *,
        current_user: User,
        limit: int,
        offset: int,
        status: MatchStatus | None = None,
        user_id: int | None = None,
    ) -> tuple[list[Match], int]:
        if current_user.is_operator_or_admin:
            target_user_id = user_id
        else:
            target_user_id = current_user.id

        matches = self._match_repository.list_matches(
            limit=limit,
            offset=offset,
            status=status,
            mine_user_id=target_user_id,
        )
        total = self._match_repository.count_matches(
            status=status,
            mine_user_id=target_user_id,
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

    def _prepare_match(
        self,
        player_one_bot: Bot | PresetBot,
        player_two_bot: Bot | PresetBot,
        seed: int | None,
    ) -> tuple[Match, MatchTaskMessage]:
        resolved_seed = (
            seed
            if seed is not None
            else secrets.randbits(63)
        )
        match = Match.create(
            seed=resolved_seed,
            player_one=self._snapshot_for_bot(player_one_bot),
            player_two=self._snapshot_for_bot(player_two_bot),
        )
        task_message = self._build_task_message(match, player_one_bot, player_two_bot)
        created = self._match_repository.add(match)
        self._match_repository.commit()
        return created, task_message

    def _build_task_message(
        self,
        match: Match,
        player_one_bot: Bot | PresetBot,
        player_two_bot: Bot | PresetBot,
    ) -> MatchTaskMessage:
        return MatchTaskMessage(
            match_id=match.id,
            game_type=match.game_type,
            seed=match.seed,
            player_one_language=player_one_bot.language,
            player_one_code=player_one_bot.source_code,
            player_two_language=player_two_bot.language,
            player_two_code=player_two_bot.source_code,
        )

    def _resolve_match_bot(self, bot_id: int) -> Bot | PresetBot:
        if is_preset_bot_id(bot_id):
            preset = get_preset_bot(bot_id)
            if preset is None:
                raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的預設 Bot")
            return preset
        return self._get_bot_or_raise(bot_id)

    def _get_bot_or_raise(self, bot_id: int) -> Bot:
        bot = self._bot_repository.get_by_id(bot_id)
        if bot is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的 Bot")
        return bot

    def _ensure_can_use_bots(
        self,
        current_user: User,
        bots: list[Bot | PresetBot],
    ) -> None:
        if current_user.is_operator_or_admin:
            return
        for bot in bots:
            if isinstance(bot, PresetBot):
                continue
            if bot.owner_id != current_user.uid:
                raise PermissionError("無權使用他人的 Bot")

    def _snapshot_for_bot(self, bot: Bot | PresetBot) -> PlayerSnapshot:
        if isinstance(bot, PresetBot):
            return PlayerSnapshot(
                bot_id=bot.id,
                bot_name=bot.name,
                user_id=SYSTEM_USER_ID,
                user_name=SYSTEM_USER_NAME,
                language=bot.language,
            )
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
