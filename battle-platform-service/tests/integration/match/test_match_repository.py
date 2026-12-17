from __future__ import annotations

from datetime import UTC, datetime, timedelta

import pytest
from sqlmodel import Session

from app.models.bot import Language
from app.models.match import Match, MatchStatus, PlayerSnapshot
from app.repositories.match import MatchRepository

pytestmark = pytest.mark.db


def make_player(
    bot_id: int,
    user_id: int,
    user_name: str,
) -> PlayerSnapshot:
    return PlayerSnapshot(
        bot_id=bot_id,
        bot_name=f"bot{bot_id}",
        user_id=user_id,
        user_name=user_name,
        language=Language.PYTHON,
    )


def make_match(
    *,
    user_one_id: int = 1,
    user_two_id: int = 2,
    created_at: datetime | None = None,
    status: MatchStatus = MatchStatus.QUEUED,
) -> Match:
    match = Match.create(
        seed=812736451,
        player_one=make_player(1, user_one_id, f"user{user_one_id}"),
        player_two=make_player(2, user_two_id, f"user{user_two_id}"),
    )
    if created_at is not None:
        match.created_at = created_at
    match.status = status
    return match


def test_add_assigns_match_and_persists_after_commit(
    db_session: Session,
) -> None:
    repository = MatchRepository(db_session)
    match = make_match()

    created = repository.add(match)
    repository.commit()

    assert repository.get_by_id(created.id) is created


def test_get_by_id_returns_none_for_missing_match(
    db_session: Session,
) -> None:
    repository = MatchRepository(db_session)

    assert repository.get_by_id("missing") is None


def test_list_matches_orders_created_at_desc_then_id_asc(
    db_session: Session,
) -> None:
    repository = MatchRepository(db_session)
    base = datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC)
    older = repository.add(make_match(created_at=base))
    first = repository.add(
        make_match(created_at=base + timedelta(seconds=1))
    )
    second = repository.add(
        make_match(created_at=base + timedelta(seconds=1))
    )
    repository.commit()

    matches = repository.list_matches(limit=10, offset=0)

    ordered_ids = [match.id for match in matches]
    expected_same_time = sorted([first.id, second.id])
    assert ordered_ids == [*expected_same_time, older.id]


def test_list_matches_filters_by_status(db_session: Session) -> None:
    repository = MatchRepository(db_session)
    queued = repository.add(make_match(status=MatchStatus.QUEUED))
    finished = repository.add(make_match(status=MatchStatus.FINISHED))
    repository.commit()

    matches = repository.list_matches(
        limit=10,
        offset=0,
        status=MatchStatus.FINISHED,
    )

    assert [match.id for match in matches] == [finished.id]
    assert queued.id not in [match.id for match in matches]


def test_list_matches_filters_mine_for_either_player(
    db_session: Session,
) -> None:
    repository = MatchRepository(db_session)
    as_player_one = repository.add(make_match(user_one_id=1, user_two_id=2))
    as_player_two = repository.add(make_match(user_one_id=2, user_two_id=1))
    _ = repository.add(make_match(user_one_id=2, user_two_id=3))
    repository.commit()

    matches = repository.list_matches(limit=10, offset=0, mine_user_id=1)

    assert set(match.id for match in matches) == {
        as_player_one.id,
        as_player_two.id,
    }


def test_list_matches_respects_limit_and_offset(
    db_session: Session,
) -> None:
    repository = MatchRepository(db_session)
    base = datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC)
    first = repository.add(make_match(created_at=base))
    second = repository.add(
        make_match(created_at=base + timedelta(seconds=1))
    )
    repository.commit()

    matches = repository.list_matches(limit=1, offset=1)

    assert [match.id for match in matches] == [first.id]
    assert second.id not in [match.id for match in matches]


def test_count_matches_applies_filters(db_session: Session) -> None:
    repository = MatchRepository(db_session)
    _ = repository.add(make_match(user_one_id=1, user_two_id=2))
    _ = repository.add(
        make_match(
            user_one_id=1,
            user_two_id=2,
            status=MatchStatus.FINISHED,
        )
    )
    repository.commit()

    assert repository.count_matches() == 2
    assert repository.count_matches(status=MatchStatus.FINISHED) == 1
    assert repository.count_matches(mine_user_id=1) == 2
    assert repository.count_matches(mine_user_id=3) == 0
