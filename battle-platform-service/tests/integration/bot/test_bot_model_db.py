from __future__ import annotations

from typing import Protocol

import pytest
from sqlalchemy.exc import IntegrityError
from sqlmodel import Session

from app.models.bot import Bot, Language
from app.models.user import Role, User

pytestmark = pytest.mark.db


class UserFactory(Protocol):
    def __call__(
        self,
        *,
        user_name: str | None = None,
        password: str = "password123",
        role: Role = Role.USER,
    ) -> User: ...


def test_bot_round_trip_persists_all_fields(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    user = user_factory()
    bot = Bot.create(
        owner_id=user.uid,
        name="  貪心坦克  ",
        language=Language.CPP,
        source_code="int main() {}",
    )
    db_session.add(bot)
    db_session.commit()
    bot_id = bot.id

    db_session.expire_all()
    loaded = db_session.get(Bot, bot_id)

    assert loaded is not None
    assert loaded.owner_id == user.uid
    assert loaded.name == "貪心坦克"
    assert loaded.language == Language.CPP
    assert loaded.source_code == "int main() {}"
    assert loaded.created_at is not None
    assert loaded.updated_at is not None


def test_bot_with_missing_owner_raises_integrity_error(
    db_session: Session,
) -> None:
    bot = Bot.create(
        owner_id=999999,
        name="孤兒",
        language=Language.PYTHON,
        source_code="print(1)",
    )
    db_session.add(bot)

    with pytest.raises(IntegrityError):
        db_session.commit()

    db_session.rollback()
