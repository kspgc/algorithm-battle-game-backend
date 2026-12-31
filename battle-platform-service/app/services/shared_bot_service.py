from app.core.exceptions import (
    BotNotFoundError,
    SharedBotAlreadyExistsError,
    SharedBotNotFoundError,
)
from app.models import Bot, SharedBot, SharedBotSort, User
from app.models.bot import Language
from app.repositories.bot import BotRepository
from app.repositories.shared_bot import SharedBotRepository
from app.repositories.user import UserRepository
from app.schemas.match import MatchDetail
from app.schemas.shared_bot import (
    SharedBotChallengeRequest,
    SharedBotCreateRequest,
    SharedBotListResponse,
    SharedBotResponse,
)
from app.services.match_service import MatchService
from app.utils.locks import synchronized_write

SUPPORTED_LANGUAGES = {
    Language.PYTHON,
    Language.JAVASCRIPT,
    Language.CPP,
    Language.RUST,
}


class SharedBotService:

    _shared_bot_repository: SharedBotRepository
    _bot_repository: BotRepository
    _user_repository: UserRepository
    _match_service: MatchService

    def __init__(
        self,
        shared_bot_repository: SharedBotRepository,
        bot_repository: BotRepository,
        user_repository: UserRepository,
        match_service: MatchService,
    ) -> None:
        self._shared_bot_repository = shared_bot_repository
        self._bot_repository = bot_repository
        self._user_repository = user_repository
        self._match_service = match_service

    @synchronized_write
    def publish(
        self,
        current_user: User,
        command: SharedBotCreateRequest,
    ) -> SharedBotResponse:
        bot = self._get_bot_or_raise(command.bot_id)
        if bot.owner_id != current_user.uid:
            raise PermissionError("無權發佈此 Bot")
        if bot.language not in SUPPORTED_LANGUAGES:
            raise ValueError("此語言目前不支援公開挑戰")

        bot_id = bot.id
        if bot_id is None:
            raise BotNotFoundError("Bot 尚未寫入資料庫")

        existing = self._shared_bot_repository.get_by_bot_id(bot_id)
        if existing is not None:
            raise SharedBotAlreadyExistsError(
                f"Bot '{bot.name}' 已發佈至挑戰區"
            )

        shared_bot = SharedBot(bot_id=bot_id, user_id=bot.owner_id)
        added = self._shared_bot_repository.add(shared_bot)
        self._shared_bot_repository.commit()
        return self._build_response(added, bot)

    def list_shared(
        self,
        current_user: User,
        *,
        limit: int,
        offset: int,
        language: Language | None = None,
        sort: SharedBotSort = SharedBotSort.LATEST,
        mine: bool = False,
    ) -> SharedBotListResponse:
        user_id = current_user.uid if mine else None
        rows = self._shared_bot_repository.list_with_details(
            limit=limit,
            offset=offset,
            language=language,
            sort=sort,
            user_id=user_id,
        )
        total = self._shared_bot_repository.count(
            language=language,
            user_id=user_id,
        )
        items = [
            self._build_response(shared_bot, bot, owner)
            for shared_bot, bot, owner in rows
        ]
        return SharedBotListResponse(items=items, total=total)

    @synchronized_write
    def delete_shared(self, current_user: User, shared_bot_id: int) -> None:
        shared_bot = self._get_shared_bot_or_raise(shared_bot_id)
        if shared_bot.user_id != current_user.uid and not current_user.is_admin:
            raise PermissionError("無權取消發佈此 Bot")
        self._shared_bot_repository.delete(shared_bot)
        self._shared_bot_repository.commit()

    async def challenge(
        self,
        current_user: User,
        shared_bot_id: int,
        command: SharedBotChallengeRequest,
    ) -> MatchDetail:
        shared_bot = self._get_shared_bot_or_raise(shared_bot_id)
        opponent_bot = self._get_bot_or_raise(shared_bot.bot_id)
        if opponent_bot.language not in SUPPORTED_LANGUAGES:
            raise ValueError("此 Bot 的語言目前不支援公開挑戰")

        detail = await self._match_service.create_challenge_match(
            current_user,
            player_one_bot_id=command.player_one_bot_id,
            player_two_bot=opponent_bot,
            seed=command.seed,
        )
        shared_id = shared_bot.id
        if shared_id is None:
            raise SharedBotNotFoundError("分享尚未寫入資料庫")
        self._shared_bot_repository.increment_battle_count(shared_id)
        return detail

    def _get_shared_bot_or_raise(self, shared_bot_id: int) -> SharedBot:
        shared_bot = self._shared_bot_repository.get_by_id(shared_bot_id)
        if shared_bot is None:
            raise SharedBotNotFoundError(
                f"找不到 ID 為 {shared_bot_id} 的分享 Bot"
            )
        return shared_bot

    def _get_bot_or_raise(self, bot_id: int) -> Bot:
        bot = self._bot_repository.get_by_id(bot_id)
        if bot is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的 Bot")
        return bot

    def _build_response(
        self,
        shared_bot: SharedBot,
        bot: Bot,
        owner: User | None = None,
    ) -> SharedBotResponse:
        if owner is None:
            owner = self._user_repository.get_by_id(bot.owner_id)
        if owner is None:
            raise BotNotFoundError(
                f"找不到 Bot 擁有者 ID 為 {bot.owner_id}"
            )
        shared_id = shared_bot.id
        if shared_id is None:
            raise RuntimeError("分享尚未寫入資料庫")
        return SharedBotResponse(
            id=shared_id,
            bot_id=bot.id or 0,
            user_id=shared_bot.user_id,
            bot_name=bot.name,
            language=bot.language,
            owner_name=owner.user_name,
            battle_count=shared_bot.battle_count,
            created_at=shared_bot.created_at,
            updated_at=shared_bot.updated_at,
        )
