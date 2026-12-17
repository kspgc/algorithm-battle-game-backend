from __future__ import annotations

from typing import cast

import pytest

from app.core.exceptions import BotAlreadyExistsError, BotNotFoundError
from app.models.bot import Bot, Language
from app.models.user import Role, User
from app.repositories.bot import BotRepository
from app.schemas.bot import BotCreateRequest, BotUpdateRequest
from app.services.bot_service import BotService


class InMemoryBotRepository:
    def __init__(self) -> None:
        self.bots: dict[int, Bot] = {}
        self.deleted: list[Bot] = []
        self.commit_count: int = 0
        self._next_id: int = 1

    def add(self, bot: Bot) -> Bot:
        if bot.id is None:
            bot.id = self._next_id
            self._next_id += 1
        self.bots[bot.id] = bot
        return bot

    def delete(self, bot: Bot) -> None:
        assert bot.id is not None
        self.bots.pop(bot.id, None)
        self.deleted.append(bot)

    def commit(self) -> None:
        self.commit_count += 1

    def get_by_id(self, bot_id: int) -> Bot | None:
        return self.bots.get(bot_id)

    def get_by_owner_and_name(self, owner_id: int, name: str) -> Bot | None:
        return next(
            (
                bot
                for bot in self.bots.values()
                if bot.owner_id == owner_id and bot.name == name
            ),
            None,
        )

    def list_by_owner(
        self,
        owner_id: int,
        *,
        limit: int,
        offset: int,
    ) -> list[Bot]:
        owned = sorted(
            (bot for bot in self.bots.values() if bot.owner_id == owner_id),
            key=lambda bot: (bot.created_at, bot.id or 0),
            reverse=True,
        )
        return owned[offset : offset + limit]

    def count_by_owner(self, owner_id: int) -> int:
        return sum(1 for bot in self.bots.values() if bot.owner_id == owner_id)


@pytest.fixture
def repository() -> InMemoryBotRepository:
    return InMemoryBotRepository()


@pytest.fixture
def service(repository: InMemoryBotRepository) -> BotService:
    return BotService(cast(BotRepository, cast(object, repository)))


def make_user(
    user_id: int = 1,
    *,
    role: Role = Role.USER,
) -> User:
    return User(
        id=user_id,
        user_name=f"user{user_id}",
        hash_password="hash",
        role=role,
    )


def make_create_request(
    *,
    name: str = "貪心坦克",
    language: Language = Language.PYTHON,
    source_code: str = "print(1)",
) -> BotCreateRequest:
    return BotCreateRequest(
        name=name,
        language=language,
        source_code=source_code,
    )


def test_create_adds_bot_with_normalized_name_and_commits(
    service: BotService,
    repository: InMemoryBotRepository,
) -> None:
    owner = make_user(1)

    bot = service.create(owner, make_create_request(name="  貪心坦克  "))

    assert bot.id is not None
    assert bot.owner_id == 1
    assert bot.name == "貪心坦克"
    assert repository.bots == {bot.id: bot}
    assert repository.commit_count == 1


def test_create_with_duplicate_name_same_owner_raises_conflict(
    service: BotService,
    repository: InMemoryBotRepository,
) -> None:
    owner = make_user(1)
    _ = service.create(owner, make_create_request(name="A"))

    with pytest.raises(BotAlreadyExistsError):
        _ = service.create(owner, make_create_request(name=" A "))

    assert len(repository.bots) == 1
    assert repository.commit_count == 1


def test_create_allows_same_name_for_different_owner(
    service: BotService,
) -> None:
    _ = service.create(make_user(1), make_create_request(name="A"))

    bot = service.create(make_user(2), make_create_request(name="A"))

    assert bot.owner_id == 2


@pytest.mark.parametrize(
    "command",
    [
        BotCreateRequest(name="   ", language=Language.PYTHON, source_code="x"),
        BotCreateRequest(name="A", language=Language.PYTHON, source_code=""),
    ],
)
def test_create_with_invalid_fields_raises_without_commit(
    service: BotService,
    repository: InMemoryBotRepository,
    command: BotCreateRequest,
) -> None:
    with pytest.raises(ValueError):
        _ = service.create(make_user(1), command)

    assert repository.bots == {}
    assert repository.commit_count == 0


def test_list_bots_returns_owned_bots_and_total(
    service: BotService,
) -> None:
    owner = make_user(1)
    other = make_user(2)
    first = service.create(owner, make_create_request(name="A"))
    second = service.create(owner, make_create_request(name="B"))
    _ = service.create(other, make_create_request(name="C"))

    bots, total = service.list_bots(owner, limit=10, offset=0)

    assert total == 2
    assert set(bot.id for bot in bots) == {first.id, second.id}


def test_list_bots_respects_limit_and_offset(
    service: BotService,
) -> None:
    owner = make_user(1)
    _ = service.create(owner, make_create_request(name="A"))
    _ = service.create(owner, make_create_request(name="B"))

    bots, total = service.list_bots(owner, limit=1, offset=1)

    assert total == 2
    assert len(bots) == 1


def test_get_bot_returns_own_bot(service: BotService) -> None:
    owner = make_user(1)
    bot = service.create(owner, make_create_request())

    found = service.get_bot(owner, bot.id or 0)

    assert found is bot


def test_get_bot_allows_admin_to_view_other_users_bot(
    service: BotService,
) -> None:
    owner = make_user(1)
    admin = make_user(2, role=Role.ADMIN)
    bot = service.create(owner, make_create_request())

    found = service.get_bot(admin, bot.id or 0)

    assert found is bot


def test_get_bot_for_other_user_raises_permission_error(
    service: BotService,
) -> None:
    owner = make_user(1)
    other = make_user(2)
    bot = service.create(owner, make_create_request())

    with pytest.raises(PermissionError):
        _ = service.get_bot(other, bot.id or 0)


def test_get_missing_bot_raises_not_found(service: BotService) -> None:
    with pytest.raises(BotNotFoundError):
        _ = service.get_bot(make_user(1), 999)


def test_update_bot_updates_fields_and_commits(
    service: BotService,
    repository: InMemoryBotRepository,
) -> None:
    owner = make_user(1)
    bot = service.create(owner, make_create_request())

    updated = service.update_bot(
        owner,
        bot.id or 0,
        BotUpdateRequest(
            name="新名稱",
            language=Language.CPP,
            source_code="int main(){}",
        ),
    )

    assert updated.name == "新名稱"
    assert updated.language is Language.CPP
    assert updated.source_code == "int main(){}"
    assert repository.commit_count == 2


def test_update_bot_with_empty_command_raises_value_error(
    service: BotService,
) -> None:
    owner = make_user(1)
    bot = service.create(owner, make_create_request())

    with pytest.raises(ValueError):
        _ = service.update_bot(owner, bot.id or 0, BotUpdateRequest())


def test_update_bot_name_to_same_own_name_succeeds(
    service: BotService,
) -> None:
    owner = make_user(1)
    bot = service.create(owner, make_create_request(name="A"))

    updated = service.update_bot(
        owner,
        bot.id or 0,
        BotUpdateRequest(name=" A "),
    )

    assert updated.name == "A"


def test_update_bot_name_to_existing_name_raises_conflict(
    service: BotService,
) -> None:
    owner = make_user(1)
    _ = service.create(owner, make_create_request(name="A"))
    bot = service.create(owner, make_create_request(name="B"))

    with pytest.raises(BotAlreadyExistsError):
        _ = service.update_bot(owner, bot.id or 0, BotUpdateRequest(name="A"))


def test_update_bot_by_non_owner_raises_permission_error(
    service: BotService,
) -> None:
    owner = make_user(1)
    admin = make_user(2, role=Role.ADMIN)
    bot = service.create(owner, make_create_request())

    with pytest.raises(PermissionError):
        _ = service.update_bot(admin, bot.id or 0, BotUpdateRequest(name="B"))


def test_update_missing_bot_raises_not_found(
    service: BotService,
) -> None:
    with pytest.raises(BotNotFoundError):
        _ = service.update_bot(make_user(1), 999, BotUpdateRequest(name="B"))


def test_delete_bot_removes_bot_and_commits(
    service: BotService,
    repository: InMemoryBotRepository,
) -> None:
    owner = make_user(1)
    bot = service.create(owner, make_create_request())

    service.delete_bot(owner, bot.id or 0)

    assert repository.bots == {}
    assert repository.deleted == [bot]
    assert repository.commit_count == 2


def test_delete_bot_by_non_owner_raises_permission_error(
    service: BotService,
) -> None:
    owner = make_user(1)
    other = make_user(2)
    bot = service.create(owner, make_create_request())

    with pytest.raises(PermissionError):
        service.delete_bot(other, bot.id or 0)


def test_delete_missing_bot_raises_not_found(
    service: BotService,
) -> None:
    with pytest.raises(BotNotFoundError):
        service.delete_bot(make_user(1), 999)
