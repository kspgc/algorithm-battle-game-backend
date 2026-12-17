# backend/battle-platform-service/app/repositories/bot.py

from sqlalchemy import func
from sqlmodel import Session, col, select

from app.models import Bot


class BotRepository:

    _db: Session

    def __init__(self, db: Session) -> None:
        self._db = db

    def commit(self) -> None:
        self._db.commit()

    def add(self, bot: Bot) -> Bot:
        self._db.add(bot)
        self._db.flush()
        return bot

    def delete(self, bot: Bot) -> None:
        self._db.delete(bot)

    def get_by_id(self, bot_id: int) -> Bot | None:
        return self._db.get(Bot, bot_id)

    def get_by_owner_and_name(self, owner_id: int, name: str) -> Bot | None:
        statement = select(Bot).where(
            Bot.owner_id == owner_id,
            Bot.name == name,
        )
        return self._db.exec(statement).first()

    def list_by_owner(
        self,
        owner_id: int,
        *,
        limit: int,
        offset: int,
    ) -> list[Bot]:
        statement = (
            select(Bot)
            .where(Bot.owner_id == owner_id)
            .order_by(col(Bot.created_at).desc(), col(Bot.id).asc())
            .offset(offset)
            .limit(limit)
        )
        return list(self._db.exec(statement).all())

    def count_by_owner(self, owner_id: int) -> int:
        statement = (
            select(func.count())
            .select_from(Bot)
            .where(Bot.owner_id == owner_id)
        )
        return self._db.exec(statement).one()
