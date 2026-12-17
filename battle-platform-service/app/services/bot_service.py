# backend/battle-platform-service/app/services/bot_service.py

from app.core.exceptions import (
    BotAlreadyExistsError,
    BotNotFoundError,
)
from app.models import Bot, User
from app.repositories.bot import BotRepository
from app.schemas.bot import BotCreateRequest, BotUpdateRequest
from app.utils.locks import synchronized_write


class BotService:

    _bot_repository: BotRepository

    def __init__(self, bot_repository: BotRepository) -> None:
        self._bot_repository = bot_repository

    @synchronized_write
    def create(self, owner: User, command: BotCreateRequest) -> Bot:
        bot = Bot.create(
            owner_id=owner.uid,
            name=command.name,
            language=command.language,
            source_code=command.source_code,
        )
        if self._bot_repository.get_by_owner_and_name(owner.uid, bot.name):
            raise BotAlreadyExistsError(f"Bot 名稱 '{bot.name}' 已被使用")

        created = self._bot_repository.add(bot)
        self._bot_repository.commit()
        return created

    def list_bots(
        self,
        owner: User,
        *,
        limit: int,
        offset: int,
    ) -> tuple[list[Bot], int]:
        bots = self._bot_repository.list_by_owner(
            owner.uid,
            limit=limit,
            offset=offset,
        )
        total = self._bot_repository.count_by_owner(owner.uid)
        return bots, total

    def get_bot(self, current_user: User, bot_id: int) -> Bot:
        bot = self._get_bot_or_raise(bot_id)
        if bot.owner_id != current_user.uid and not current_user.is_admin:
            raise PermissionError("無權查看此 Bot")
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

        if command.name is not None:
            normalized_name = command.name.strip()
            existing = self._bot_repository.get_by_owner_and_name(
                bot.owner_id,
                normalized_name,
            )
            if existing is not None and existing.id != bot.id:
                raise BotAlreadyExistsError(
                    f"Bot 名稱 '{normalized_name}' 已被使用"
                )

        bot.update(
            name=command.name,
            language=command.language,
            source_code=command.source_code,
        )
        self._bot_repository.commit()
        return bot

    @synchronized_write
    def delete_bot(self, current_user: User, bot_id: int) -> None:
        bot = self._get_bot_or_raise(bot_id)
        self._ensure_owner(bot, current_user)
        self._bot_repository.delete(bot)
        self._bot_repository.commit()

    def _get_bot_or_raise(self, bot_id: int) -> Bot:
        bot = self._bot_repository.get_by_id(bot_id)
        if bot is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的 Bot")
        return bot

    def _ensure_owner(self, bot: Bot, current_user: User) -> None:
        if bot.owner_id != current_user.uid:
            raise PermissionError("無權操作此 Bot")
