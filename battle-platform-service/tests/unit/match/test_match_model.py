from __future__ import annotations

from typing import Any
from uuid import UUID

import pytest

from app.models.bot import Language
from app.models.match import (
    DEFAULT_GAME_TYPE,
    Match,
    MatchStatus,
    PlayerSnapshot,
    Winner,
)
from app.models.match_report import GameReport, MatchReport


def make_match(**overrides: Any) -> Match:
    defaults: dict[str, Any] = {
        "seed": 812736451,
        "player_one_bot_id": 1,
        "player_one_bot_name": "A",
        "player_one_user_id": 1,
        "player_one_user_name": "alice",
        "player_one_language": Language.PYTHON,
        "player_two_bot_id": 2,
        "player_two_bot_name": "B",
        "player_two_user_id": 2,
        "player_two_user_name": "bob",
        "player_two_language": Language.CPP,
    }
    defaults.update(overrides)
    return Match(**defaults)


def make_game_report(game_number: int = 1) -> GameReport:
    return GameReport(
        game_number=game_number,
        first_mover="player_one",
        winner=Winner.PLAYER_ONE,
        player_one_score=1,
        player_two_score=0,
        termination_reason="max_steps_exceeded",
        replay_frames=[{"type": "init"}],
    )


def make_report(
    *,
    winner: Winner = Winner.PLAYER_ONE,
    player_one_score: int = 2,
    player_two_score: int = 1,
) -> MatchReport:
    return MatchReport(
        match_id="m1",
        seed=812736451,
        winner=winner,
        player_one_total_score=player_one_score,
        player_two_total_score=player_two_score,
        games=[make_game_report(1), make_game_report(2)],
    )


def test_new_match_defaults_to_queued_with_uuid() -> None:
    match = make_match()

    assert UUID(match.id)
    assert match.status is MatchStatus.QUEUED
    assert match.game_type == DEFAULT_GAME_TYPE
    assert match.winner is None
    assert match.player_one_total_score is None
    assert match.report_json is None
    assert match.started_at is None
    assert match.finished_at is None


def test_mark_running_from_queued_sets_status_and_started_at() -> None:
    match = make_match()

    changed = match.mark_running()

    assert changed is True
    assert match.status is MatchStatus.RUNNING
    assert match.started_at is not None


def test_mark_running_twice_is_ignored() -> None:
    match = make_match()
    _ = match.mark_running()
    started_at = match.started_at

    changed = match.mark_running()

    assert changed is False
    assert match.started_at == started_at


@pytest.mark.parametrize(
    "status",
    [MatchStatus.FINISHED, MatchStatus.FAILED],
)
def test_mark_running_from_terminal_status_is_ignored(
    status: MatchStatus,
) -> None:
    match = make_match(status=status)

    changed = match.mark_running()

    assert changed is False
    assert match.status is status


@pytest.mark.parametrize(
    "initial_status",
    [MatchStatus.QUEUED, MatchStatus.RUNNING],
)
def test_mark_finished_sets_report_and_results(
    initial_status: MatchStatus,
) -> None:
    match = make_match(status=initial_status)
    report = make_report()

    changed = match.mark_finished(report)

    assert changed is True
    assert match.status is MatchStatus.FINISHED
    assert match.report_json == report.model_dump(mode="json")
    assert match.winner is Winner.PLAYER_ONE
    assert match.player_one_total_score == 2
    assert match.player_two_total_score == 1
    assert match.finished_at is not None


def test_mark_finished_twice_does_not_overwrite_result() -> None:
    match = make_match()
    _ = match.mark_finished(make_report())
    first_finished_at = match.finished_at

    changed = match.mark_finished(
        make_report(winner=Winner.DRAW, player_one_score=9, player_two_score=9)
    )

    assert changed is False
    assert match.winner is Winner.PLAYER_ONE
    assert match.player_one_total_score == 2
    assert match.finished_at == first_finished_at


def test_mark_finished_on_failed_is_ignored() -> None:
    match = make_match()
    _ = match.mark_failed("engine_error: boom")

    changed = match.mark_finished(make_report())

    assert changed is False
    assert match.status is MatchStatus.FAILED
    assert match.report_json is None


def test_report_property_returns_typed_report_after_finish() -> None:
    match = make_match()
    report = make_report()

    _ = match.mark_finished(report)

    assert match.report == report


def test_report_property_returns_none_before_finish() -> None:
    match = make_match()

    assert match.report is None


def test_mark_finished_from_queued_leaves_started_at_unset() -> None:
    match = make_match(status=MatchStatus.QUEUED, started_at=None)

    _ = match.mark_finished(make_report())

    assert match.started_at is None


@pytest.mark.parametrize(
    "initial_status",
    [MatchStatus.QUEUED, MatchStatus.RUNNING],
)
def test_mark_failed_sets_error_and_finished_at(
    initial_status: MatchStatus,
) -> None:
    match = make_match(status=initial_status)

    changed = match.mark_failed("engine_error: boom")

    assert changed is True
    assert match.status is MatchStatus.FAILED
    assert match.error_message == "engine_error: boom"
    assert match.finished_at is not None


def test_mark_failed_twice_does_not_overwrite_error() -> None:
    match = make_match()
    _ = match.mark_failed("first error")

    changed = match.mark_failed("second error")

    assert changed is False
    assert match.error_message == "first error"


def test_mark_failed_on_finished_is_ignored() -> None:
    match = make_match()
    _ = match.mark_finished(make_report())

    changed = match.mark_failed("late error")

    assert changed is False
    assert match.status is MatchStatus.FINISHED
    assert match.error_message is None


def test_mark_failed_with_empty_message_raises() -> None:
    match = make_match()

    with pytest.raises(ValueError, match="失敗原因不可為空"):
        _ = match.mark_failed("")

    assert match.status is MatchStatus.QUEUED


@pytest.mark.parametrize(
    ("status", "expected"),
    [
        (MatchStatus.QUEUED, False),
        (MatchStatus.RUNNING, False),
        (MatchStatus.FINISHED, True),
        (MatchStatus.FAILED, True),
    ],
)
def test_is_terminal(status: MatchStatus, expected: bool) -> None:
    match = make_match(status=status)

    assert match.is_terminal is expected


def make_player_snapshot(
    *,
    bot_id: int = 1,
    bot_name: str = "A",
    user_id: int = 1,
    user_name: str = "alice",
    language: Language = Language.PYTHON,
) -> PlayerSnapshot:
    return PlayerSnapshot(
        bot_id=bot_id,
        bot_name=bot_name,
        user_id=user_id,
        user_name=user_name,
        language=language,
    )


def test_create_copies_both_player_snapshots() -> None:
    player_one = make_player_snapshot()
    player_two = make_player_snapshot(
        bot_id=2,
        bot_name="B",
        user_id=2,
        user_name="bob",
        language=Language.CPP,
    )

    match = Match.create(
        seed=812736451,
        player_one=player_one,
        player_two=player_two,
    )

    assert match.player_one_bot_id == 1
    assert match.player_one_bot_name == "A"
    assert match.player_one_user_id == 1
    assert match.player_one_user_name == "alice"
    assert match.player_one_language is Language.PYTHON
    assert match.player_two_bot_id == 2
    assert match.player_two_bot_name == "B"
    assert match.player_two_user_id == 2
    assert match.player_two_user_name == "bob"
    assert match.player_two_language is Language.CPP


def test_create_defaults_to_queued_with_uuid_and_seed() -> None:
    match = Match.create(
        seed=812736451,
        player_one=make_player_snapshot(),
        player_two=make_player_snapshot(bot_id=2),
    )

    assert UUID(match.id)
    assert match.status is MatchStatus.QUEUED
    assert match.game_type == DEFAULT_GAME_TYPE
    assert match.seed == 812736451


@pytest.mark.parametrize("seed", [-(2**63), 2**63 - 1, 0])
def test_create_accepts_int64_boundary_seeds(seed: int) -> None:
    match = Match.create(
        seed=seed,
        player_one=make_player_snapshot(),
        player_two=make_player_snapshot(bot_id=2),
    )

    assert match.seed == seed


@pytest.mark.parametrize("seed", [2**63, -(2**63) - 1])
def test_create_rejects_seed_outside_int64(seed: int) -> None:
    with pytest.raises(ValueError):
        _ = Match.create(
            seed=seed,
            player_one=make_player_snapshot(),
            player_two=make_player_snapshot(bot_id=2),
        )


@pytest.mark.parametrize("game_type", ["", "   "])
def test_create_rejects_empty_game_type(game_type: str) -> None:
    with pytest.raises(ValueError):
        _ = Match.create(
            seed=1,
            player_one=make_player_snapshot(),
            player_two=make_player_snapshot(bot_id=2),
            game_type=game_type,
        )
