from __future__ import annotations

import asyncio
from typing import cast

import pytest

from app.core.exceptions import (
    BotNotFoundError,
    EnqueueFailedError,
    MatchNotFoundError,
    MatchNotFinishedError,
)
from app.models.bot import Bot, Language
from app.models.match import Match, MatchStatus, Winner
from app.models.match_report import GameReport, MatchReport
from app.models.user import Role, User
from app.repositories.bot import BotRepository
from app.repositories.match import MatchRepository
from app.repositories.user import UserRepository
from app.schemas.match import MatchCreateRequest, MatchDetail
from app.schemas.match_queue import MatchTaskMessage
from app.services.match_service import MatchService
from app.utils.match_presenter import (
    build_match_detail,
    build_match_summary,
    build_replay_response,
)


class InMemoryUserRepository:
    def __init__(self) -> None:
        self.users: dict[int, User] = {}

    def get_by_id(self, id: int) -> User | None:
        return self.users.get(id)


class InMemoryBotRepository:
    def __init__(self) -> None:
        self.bots: dict[int, Bot] = {}

    def get_by_id(self, bot_id: int) -> Bot | None:
        return self.bots.get(bot_id)


class InMemoryMatchRepository:
    def __init__(self) -> None:
        self.matches: dict[str, Match] = {}
        self.commit_count: int = 0

    def add(self, match: Match) -> Match:
        self.matches[match.id] = match
        return match

    def commit(self) -> None:
        self.commit_count += 1

    def get_by_id(self, match_id: str) -> Match | None:
        return self.matches.get(match_id)

    def list_matches(
        self,
        *,
        limit: int,
        offset: int,
        status: MatchStatus | None = None,
        mine_user_id: int | None = None,
    ) -> list[Match]:
        return self._filtered(status, mine_user_id)[offset : offset + limit]

    def count_matches(
        self,
        *,
        status: MatchStatus | None = None,
        mine_user_id: int | None = None,
    ) -> int:
        return len(self._filtered(status, mine_user_id))

    def _filtered(
        self,
        status: MatchStatus | None,
        mine_user_id: int | None,
    ) -> list[Match]:
        matches = list(self.matches.values())
        if status is not None:
            matches = [match for match in matches if match.status == status]
        if mine_user_id is not None:
            matches = [
                match
                for match in matches
                if mine_user_id
                in (match.player_one_user_id, match.player_two_user_id)
            ]
        return matches


class InMemoryEnqueuer:
    def __init__(self) -> None:
        self.messages: list[MatchTaskMessage] = []
        self.should_fail: bool = False

    async def __call__(self, message: MatchTaskMessage) -> None:
        if self.should_fail:
            raise ConnectionError("redis down")
        self.messages.append(message)


class MatchServiceFixture:
    def __init__(self) -> None:
        self.users = InMemoryUserRepository()
        self.bots = InMemoryBotRepository()
        self.matches = InMemoryMatchRepository()
        self.enqueuer = InMemoryEnqueuer()
        self.service = MatchService(
            cast(MatchRepository, cast(object, self.matches)),
            cast(BotRepository, cast(object, self.bots)),
            cast(UserRepository, cast(object, self.users)),
            self.enqueuer,
        )


def make_fixture() -> MatchServiceFixture:
    fixture = MatchServiceFixture()
    alice = User(
        id=1,
        user_name="alice",
        hash_password="hash",
        role=Role.USER,
    )
    bob = User(
        id=2,
        user_name="bob",
        hash_password="hash",
        role=Role.USER,
    )
    operator = User(
        id=3,
        user_name="operator",
        hash_password="hash",
        role=Role.OPERATOR,
    )
    fixture.users.users = {1: alice, 2: bob, 3: operator}
    fixture.bots.bots = {
        12: Bot(
            id=12,
            owner_id=1,
            name="A",
            language=Language.PYTHON,
            source_code="print(1)",
        ),
        13: Bot(
            id=13,
            owner_id=2,
            name="B",
            language=Language.CPP,
            source_code="int main(){}",
        ),
    }
    return fixture


def run_create(
    fixture: MatchServiceFixture,
    current_user: User,
    command: MatchCreateRequest,
) -> MatchDetail:
    return asyncio.run(fixture.service.create_match(current_user, command))


def make_game_report(game_number: int = 1) -> GameReport:
    return GameReport(
        game_number=game_number,
        first_mover="player_one",
        winner=Winner.PLAYER_ONE,
        player_one_score=1,
        player_two_score=0,
        termination_reason="max_steps_exceeded",
        replay_frames=[{"type": "init"}],
        player_one_stderr="err1",
    )


def make_report() -> MatchReport:
    return MatchReport(
        match_id="m1",
        seed=812736451,
        winner=Winner.PLAYER_ONE,
        player_one_total_score=2,
        player_two_total_score=0,
        games=[make_game_report(1), make_game_report(2)],
    )


def test_create_match_persists_queued_match_and_enqueues_task() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=12,
        seed=812736451,
    )

    detail = run_create(fixture, alice, command)

    match = fixture.matches.matches[detail.id]
    assert detail.status is MatchStatus.QUEUED
    assert detail.seed == 812736451
    assert detail.player_one.bot_id == 12
    assert fixture.matches.commit_count == 1
    assert len(fixture.enqueuer.messages) == 1
    assert fixture.enqueuer.messages[0].match_id == match.id
    assert fixture.enqueuer.messages[0].player_one_code == "print(1)"


def test_create_match_snapshots_both_bot_owners() -> None:
    fixture = make_fixture()
    operator = fixture.users.users[3]
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=13,
        seed=7,
    )

    detail = run_create(fixture, operator, command)

    assert detail.player_one.user_id == 1
    assert detail.player_one.user_name == "alice"
    assert detail.player_two.user_id == 2
    assert detail.player_two.user_name == "bob"
    assert fixture.enqueuer.messages[0].player_two_code == "int main(){}"


def test_create_match_generates_seed_when_missing(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    monkeypatch.setattr(
        "app.services.match_service.secrets.randbits",
        lambda _bits: 12345,
    )
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=12,
    )

    detail = run_create(fixture, alice, command)

    assert detail.seed == 12345


def test_create_match_with_missing_bot_raises_not_found() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=999,
    )

    with pytest.raises(BotNotFoundError):
        _ = run_create(fixture, alice, command)


def test_create_match_with_other_users_bot_raises_permission_error() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=13,
        seed=1,
    )

    with pytest.raises(PermissionError):
        _ = run_create(fixture, alice, command)


def test_create_match_operator_can_use_other_users_bots() -> None:
    fixture = make_fixture()
    operator = fixture.users.users[3]
    command = MatchCreateRequest(
        player_one_bot_id=12,
        player_two_bot_id=13,
        seed=1,
    )

    detail = run_create(fixture, operator, command)

    assert detail.id in fixture.matches.matches


def test_create_match_enqueue_failure_marks_failed_and_raises() -> None:
    fixture = make_fixture()
    fixture.enqueuer.should_fail = True
    alice = fixture.users.users[1]

    with pytest.raises(EnqueueFailedError):
        _ = run_create(
            fixture,
            alice,
            MatchCreateRequest(
                player_one_bot_id=12,
                player_two_bot_id=12,
                seed=1,
            ),
        )

    match = next(iter(fixture.matches.matches.values()))
    assert match.status is MatchStatus.FAILED
    assert match.error_message == "enqueue_failed"
    assert fixture.matches.commit_count == 2


def test_mark_enqueue_failed_marks_match_failed_and_commits() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]

    fixture.service.mark_enqueue_failed(match)

    assert match.status is MatchStatus.FAILED
    assert match.error_message == "enqueue_failed"
    assert fixture.matches.commit_count == 2


def test_list_matches_passes_filters_and_returns_total() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )

    matches, total = fixture.service.list_matches(
        current_user=alice,
        limit=10,
        offset=0,
        status=MatchStatus.QUEUED,
    )

    assert [match.id for match in matches] == [detail.id]
    assert total == 1


def test_get_match_returns_match() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )

    found = fixture.service.get_match(detail.id)

    assert found.id == detail.id


def test_get_missing_match_raises_not_found() -> None:
    fixture = make_fixture()

    with pytest.raises(MatchNotFoundError):
        _ = fixture.service.get_match("missing")


def test_get_replay_for_unfinished_match_raises_conflict() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )

    with pytest.raises(MatchNotFinishedError):
        _ = fixture.service.get_replay(detail.id)


def test_get_replay_returns_frames_for_finished_match() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]
    _ = match.mark_finished(make_report())

    replay = fixture.service.get_replay(detail.id)

    assert replay.match_id == detail.id
    assert len(replay.games) == 2
    assert replay.games[0].replay_frames == [{"type": "init"}]
    assert replay.games[0].player_one_stderr == "err1"


def test_build_match_summary_maps_snapshots() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]

    summary = build_match_summary(match)

    assert summary.id == match.id
    assert summary.player_one.bot_id == 12
    assert summary.player_one.user_name == "alice"
    assert summary.winner is None


def test_build_match_detail_before_finish_has_empty_games() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]

    built = build_match_detail(match)

    assert built.games == []
    assert built.seed == 1


def test_build_match_detail_after_finish_excludes_frames() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]
    _ = match.mark_finished(make_report())

    built = build_match_detail(match)

    assert len(built.games) == 2
    assert built.games[0].has_replay is True
    assert "replay_frames" not in built.games[0].model_dump()


def test_build_replay_response_without_report_raises_conflict() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]
    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=12, seed=1),
    )
    match = fixture.matches.matches[detail.id]

    with pytest.raises(MatchNotFinishedError):
        _ = build_replay_response(match)


def test_create_match_allows_preset_bot_for_regular_user() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]

    detail = run_create(
        fixture,
        alice,
        MatchCreateRequest(player_one_bot_id=12, player_two_bot_id=-1, seed=3),
    )

    assert detail.player_two.bot_id == -1
    assert detail.player_two.bot_name == "Easy"
    assert detail.player_two.user_id == 0
    assert detail.player_two.user_name == "system"
    assert detail.player_two.language is Language.PYTHON
    assert "EasyBot" in fixture.enqueuer.messages[0].player_two_code


def test_create_match_with_unknown_preset_bot_raises_not_found() -> None:
    fixture = make_fixture()
    alice = fixture.users.users[1]

    with pytest.raises(BotNotFoundError):
        run_create(
            fixture,
            alice,
            MatchCreateRequest(
                player_one_bot_id=12,
                player_two_bot_id=-999,
                seed=1,
            ),
        )
