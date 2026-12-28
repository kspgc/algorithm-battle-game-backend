from sqlalchemy import func, update
from sqlmodel import Session, col, select

from app.models import Bot, SharedBot, User
from app.models.bot import Language
from app.models.shared_bot import SharedBotSort


class SharedBotRepository:

    _db: Session

    def __init__(self, db: Session) -> None:
        self._db = db

    def commit(self) -> None:
        self._db.commit()

    def add(self, shared_bot: SharedBot) -> SharedBot:
        self._db.add(shared_bot)
        self._db.flush()
        return shared_bot

    def delete(self, shared_bot: SharedBot) -> None:
        self._db.delete(shared_bot)

    def get_by_id(self, shared_bot_id: int) -> SharedBot | None:
        return self._db.get(SharedBot, shared_bot_id)

    def get_by_bot_id(self, bot_id: int) -> SharedBot | None:
        statement = select(SharedBot).where(SharedBot.bot_id == bot_id)
        return self._db.exec(statement).first()

    def delete_by_bot_id(self, bot_id: int) -> None:
        shared_bot = self.get_by_bot_id(bot_id)
        if shared_bot is not None:
            self._db.delete(shared_bot)

    def increment_battle_count(self, shared_bot_id: int) -> None:
        statement = (
            update(SharedBot)
            .where(col(SharedBot.id) == shared_bot_id)
            .values(battle_count=col(SharedBot.battle_count) + 1)
        )
        self._db.exec(statement)
        self._db.commit()

    def list_with_details(
        self,
        *,
        limit: int,
        offset: int,
        language: Language | None = None,
        sort: SharedBotSort = SharedBotSort.LATEST,
        user_id: int | None = None,
    ) -> list[tuple[SharedBot, Bot, User]]:
        statement = self._base_statement(language=language, user_id=user_id)
        if sort == SharedBotSort.POPULAR:
            statement = statement.order_by(
                col(SharedBot.battle_count).desc(),
                col(SharedBot.created_at).desc(),
                col(SharedBot.id).asc(),
            )
        else:
            statement = statement.order_by(
                col(SharedBot.created_at).desc(),
                col(SharedBot.id).asc(),
            )
        statement = statement.offset(offset).limit(limit)
        rows = self._db.exec(statement).all()
        return [(row[0], row[1], row[2]) for row in rows]

    def count(
        self,
        *,
        language: Language | None = None,
        user_id: int | None = None,
    ) -> int:
        statement = (
            select(func.count())
            .select_from(SharedBot)
            .join(Bot, col(Bot.id) == col(SharedBot.bot_id))
            .join(User, col(User.id) == col(SharedBot.user_id))
        )
        if language is not None:
            statement = statement.where(Bot.language == language)
        if user_id is not None:
            statement = statement.where(SharedBot.user_id == user_id)
        return self._db.exec(statement).one()

    def _base_statement(
        self,
        *,
        language: Language | None,
        user_id: int | None,
    ):
        statement = (
            select(SharedBot, Bot, User)
            .join(Bot, col(Bot.id) == col(SharedBot.bot_id))
            .join(User, col(User.id) == col(SharedBot.user_id))
        )
        if language is not None:
            statement = statement.where(Bot.language == language)
        if user_id is not None:
            statement = statement.where(SharedBot.user_id == user_id)
        return statement
