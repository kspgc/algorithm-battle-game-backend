from app.core.exceptions import (
    BotAlreadyExistsError,
    BotNotFoundError,
)
from app.models import Bot, User
from app.repositories.bot import BotRepository
from app.repositories.shared_bot import SharedBotRepository
from app.schemas.bot import BotCreateRequest, BotUpdateRequest
from app.utils.locks import synchronized_write


class BotService:

    _bot_repository: BotRepository
    _shared_bot_repository: SharedBotRepository | None

    def __init__(
        self,
        bot_repository: BotRepository,
        shared_bot_repository: SharedBotRepository | None = None,
    ) -> None:
        self._bot_repository = bot_repository
        self._shared_bot_repository = shared_bot_repository

    @synchronized_write
    def create(self, current_user: User, command: BotCreateRequest) -> Bot:
        bot = Bot.create(
            owner_id=current_user.uid,
            name=command.name,
            language=command.language,
            source_code=command.source_code,
        )
        self._ensure_name_available(current_user.uid, bot.name)
        return self._bot_repository.add(bot)

    def list_bots(
        self,
        current_user: User,
        *,
        limit: int,
        offset: int,
    ) -> tuple[list[Bot], int]:
        bots = self._bot_repository.list_by_owner(
            current_user.uid,
            limit=limit,
            offset=offset,
        )
        total = self._bot_repository.count_by_owner(current_user.uid)
        return bots, total

    def get_bot(self, current_user: User, bot_id: int) -> Bot:
        bot = self._get_bot_or_raise(bot_id)
        self._ensure_can_view(bot, current_user)
        return bot

    @synchronized_write
    def update_bot(
        self,
        current_user: User,
        bot_id: int,
        command: BotUpdateRequest,
    ) -> Bot:
        bot = self._get_bot_or_raise(bot_id)
        self._ensure_owner(bot, current_user)

        normalized_name = (
            Bot.normalize_name(command.name) if command.name is not None else None
        )
        if normalized_name is not None and normalized_name != bot.name:
            self._ensure_name_available(
                bot.owner_id,
                normalized_name,
                exclude_bot_id=bot.id,
            )

        bot.update(
            name=normalized_name,
            language=command.language,
            source_code=command.source_code,
        )
        return bot

    @synchronized_write
    def delete_bot(self, current_user: User, bot_id: int) -> None:
        bot = self._get_bot_or_raise(bot_id)
        self._ensure_owner(bot, current_user)
        if self._shared_bot_repository is not None:
            self._shared_bot_repository.delete_by_bot_id(bot_id)
        self._bot_repository.delete(bot)

    def _get_bot_or_raise(self, bot_id: int) -> Bot:
        bot = self._bot_repository.get_by_id(bot_id)
        if bot is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的 Bot")
        return bot

    def _ensure_can_view(self, bot: Bot, current_user: User) -> None:
        is_owner = bot.owner_id == current_user.uid
        if not is_owner and not current_user.is_admin:
            raise PermissionError("無權查看此 Bot")

    def _ensure_owner(self, bot: Bot, current_user: User) -> None:
        if bot.owner_id != current_user.uid:
            raise PermissionError("無權操作此 Bot")

    def _ensure_name_available(
        self,
        owner_id: int,
        normalized_name: str,
        *,
        exclude_bot_id: int | None = None,
    ) -> None:
        existing = self._bot_repository.get_by_owner_and_name(
            owner_id,
            normalized_name,
        )
        if existing is not None and existing.id != exclude_bot_id:
            raise BotAlreadyExistsError(
                f"Bot 名稱 '{normalized_name}' 已被使用"
            )