from __future__ import annotations

from datetime import UTC, datetime, timedelta
from typing import Protocol

import pytest
from sqlmodel import Session

from app.models.bot import Bot, Language
from app.models.user import Role, User
from app.repositories.bot import BotRepository

pytestmark = pytest.mark.db


class UserFactory(Protocol):
    def __call__(
        self,
        *,
        user_name: str | None = None,
        password: str = "password123",
        role: Role = Role.USER,
    ) -> User: ...


def make_bot(
    owner_id: int,
    name: str,
    *,
    created_at: datetime | None = None,
) -> Bot:
    bot = Bot.create(
        owner_id=owner_id,
        name=name,
        language=Language.PYTHON,
        source_code="print(1)",
    )
    if created_at is not None:
        bot.created_at = created_at
    return bot


def test_add_assigns_id_and_persists_after_commit(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    repository = BotRepository(db_session)
    bot = make_bot(owner.uid, "A")

    created = repository.add(bot)
    repository.commit()

    assert created.id is not None
    assert repository.get_by_id(created.id) is created


def test_get_by_id_returns_none_for_missing_bot(db_session: Session) -> None:
    repository = BotRepository(db_session)

    assert repository.get_by_id(999) is None


def test_get_by_owner_and_name_matches_owner_and_name(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    other = user_factory()
    repository = BotRepository(db_session)
    bot = repository.add(make_bot(owner.uid, "A"))
    _ = repository.add(make_bot(other.uid, "A"))
    repository.commit()

    found = repository.get_by_owner_and_name(owner.uid, "A")

    assert found is bot


def test_list_by_owner_orders_created_at_desc_then_id_asc(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    other = user_factory()
    repository = BotRepository(db_session)
    base = datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC)
    older = repository.add(make_bot(owner.uid, "older", created_at=base))
    same_time_first = repository.add(
        make_bot(owner.uid, "same_first", created_at=base + timedelta(seconds=1))
    )
    same_time_second = repository.add(
        make_bot(owner.uid, "same_second", created_at=base + timedelta(seconds=1))
    )
    _ = repository.add(make_bot(other.uid, "other"))
    repository.commit()

    bots = repository.list_by_owner(owner.uid, limit=10, offset=0)

    assert [bot.id for bot in bots] == [
        same_time_first.id,
        same_time_second.id,
        older.id,
    ]


def test_list_by_owner_respects_limit_and_offset(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    repository = BotRepository(db_session)
    base = datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC)
    first = repository.add(make_bot(owner.uid, "A", created_at=base))
    second = repository.add(
        make_bot(owner.uid, "B", created_at=base + timedelta(seconds=1))
    )
    repository.commit()

    bots = repository.list_by_owner(owner.uid, limit=1, offset=1)

    assert [bot.id for bot in bots] == [first.id]
    assert second.id not in [bot.id for bot in bots]


def test_count_by_owner_counts_only_owned_bots(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    other = user_factory()
    repository = BotRepository(db_session)
    _ = repository.add(make_bot(owner.uid, "A"))
    _ = repository.add(make_bot(owner.uid, "B"))
    _ = repository.add(make_bot(other.uid, "C"))
    repository.commit()

    assert repository.count_by_owner(owner.uid) == 2


def test_delete_removes_bot_after_commit(
    db_session: Session,
    user_factory: UserFactory,
) -> None:
    owner = user_factory()
    repository = BotRepository(db_session)
    bot = repository.add(make_bot(owner.uid, "A"))
    repository.commit()
    bot_id = bot.id

    repository.delete(bot)
    repository.commit()

    assert bot_id is not None
    assert repository.get_by_id(bot_id) is None
