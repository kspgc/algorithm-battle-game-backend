from __future__ import annotations

import asyncio
import contextlib
from datetime import UTC, datetime
from typing import cast

import pytest
from sqlmodel import Session

from app.models.bot import Language
from app.models.match import Match, MatchStatus, PlayerSnapshot, Winner
from app.models.match_report import GameReport, MatchReport
from app.schemas.match_queue import (
    MatchResultError,
    MatchResultMessage,
    ResultStatus,
)
from app.worker import result_consumer
from app.worker.result_consumer import apply_match_result

TIMESTAMP = datetime(2026, 12, 15, 12, 0, 5, tzinfo=UTC)


class FakeSession:
    def __init__(self, matches: dict[str, Match] | None = None) -> None:
        self.matches: dict[str, Match] = matches or {}
        self.commit_count: int = 0
        self.rollback_count: int = 0

    def get(self, _model: type[Match], match_id: str) -> Match | None:
        return self.matches.get(match_id)

    def commit(self) -> None:
        self.commit_count += 1

    def rollback(self) -> None:
        self.rollback_count += 1


def as_session(value: object) -> Session:
    return cast(Session, value)


def make_match() -> Match:
    return Match.create(
        seed=812736451,
        player_one=PlayerSnapshot(
            bot_id=1,
            bot_name="A",
            user_id=1,
            user_name="alice",
            language=Language.PYTHON,
        ),
        player_two=PlayerSnapshot(
            bot_id=2,
            bot_name="B",
            user_id=2,
            user_name="bob",
            language=Language.CPP,
        ),
    )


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


def make_report(match_id: str) -> MatchReport:
    return MatchReport(
        match_id=match_id,
        seed=812736451,
        winner=Winner.PLAYER_ONE,
        player_one_total_score=2,
        player_two_total_score=0,
        games=[make_game_report(1), make_game_report(2)],
    )


def make_message(
    match_id: str,
    *,
    status: ResultStatus = "running",
    report: MatchReport | None = None,
    error: MatchResultError | None = None,
) -> MatchResultMessage:
    return MatchResultMessage(
        match_id=match_id,
        status=status,
        report=report,
        error=error,
        timestamp=TIMESTAMP,
    )


@pytest.mark.parametrize(
    ("initial_status", "expected_commit"),
    [
        (MatchStatus.QUEUED, 1),
        (MatchStatus.RUNNING, 0),
        (MatchStatus.FINISHED, 0),
        (MatchStatus.FAILED, 0),
    ],
)
def test_apply_running_transitions_only_from_queued(
    initial_status: MatchStatus,
    expected_commit: int,
) -> None:
    match = make_match()
    match.status = initial_status
    session = FakeSession({match.id: match})

    changed = apply_match_result(
        make_message(match.id, status="running"),
        as_session(session),
    )

    assert changed is (expected_commit == 1)
    assert session.commit_count == expected_commit
    if expected_commit == 1:
        assert match.status is MatchStatus.RUNNING
        assert match.started_at is not None


def test_apply_finished_sets_report_and_scores() -> None:
    match = make_match()
    _ = match.mark_running()
    session = FakeSession({match.id: match})
    report = make_report(match.id)

    changed = apply_match_result(
        make_message(match.id, status="finished", report=report),
        as_session(session),
    )

    assert changed is True
    assert match.status is MatchStatus.FINISHED
    assert match.winner is Winner.PLAYER_ONE
    assert match.player_one_total_score == 2
    assert match.report_json == report.model_dump(mode="json")
    assert session.commit_count == 1


def test_apply_finished_after_finish_is_ignored() -> None:
    match = make_match()
    _ = match.mark_finished(make_report(match.id))
    session = FakeSession({match.id: match})

    changed = apply_match_result(
        make_message(match.id, status="finished", report=make_report(match.id)),
        as_session(session),
    )

    assert changed is False
    assert session.commit_count == 0


def test_apply_failed_sets_combined_error_message() -> None:
    match = make_match()
    _ = match.mark_running()
    session = FakeSession({match.id: match})

    changed = apply_match_result(
        make_message(
            match.id,
            status="failed",
            error=MatchResultError(code="engine_error", message="boom"),
        ),
        as_session(session),
    )

    assert changed is True
    assert match.status is MatchStatus.FAILED
    assert match.error_message == "engine_error: boom"
    assert match.finished_at is not None
    assert session.commit_count == 1


def test_apply_failed_after_finish_is_ignored() -> None:
    match = make_match()
    _ = match.mark_finished(make_report(match.id))
    session = FakeSession({match.id: match})

    changed = apply_match_result(
        make_message(
            match.id,
            status="failed",
            error=MatchResultError(code="engine_error", message="late"),
        ),
        as_session(session),
    )

    assert changed is False
    assert match.status is MatchStatus.FINISHED
    assert session.commit_count == 0


def test_apply_unknown_match_is_ignored() -> None:
    session = FakeSession()

    changed = apply_match_result(
        make_message("missing", status="running"),
        as_session(session),
    )

    assert changed is False
    assert session.commit_count == 0


def test_handle_discards_invalid_payload_without_opening_session(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def fail_if_called() -> None:
        raise AssertionError("session should not be opened")

    monkeypatch.setattr(result_consumer, "SessionLocal", fail_if_called)

    asyncio.run(result_consumer.handle_match_result({"unexpected": True}))


def test_handle_applies_valid_payload_and_commits(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    match = make_match()
    session = FakeSession({match.id: match})
    monkeypatch.setattr(
        result_consumer,
        "SessionLocal",
        lambda: contextlib.nullcontext(session),
    )
    payload = {
        "schema_version": 1,
        "match_id": match.id,
        "status": "running",
        "report": None,
        "error": None,
        "timestamp": "2026-12-15T12:00:05Z",
    }

    asyncio.run(result_consumer.handle_match_result(payload))

    assert match.status is MatchStatus.RUNNING
    assert session.commit_count == 1


def test_handle_rolls_back_and_reraises_on_processing_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    match = make_match()
    session = FakeSession({match.id: match})

    def failing_commit() -> None:
        raise RuntimeError("db down")

    session.commit = failing_commit  # type: ignore[method-assign]
    monkeypatch.setattr(
        result_consumer,
        "SessionLocal",
        lambda: contextlib.nullcontext(session),
    )
    payload = {
        "schema_version": 1,
        "match_id": match.id,
        "status": "running",
        "report": None,
        "error": None,
        "timestamp": "2026-12-15T12:00:05Z",
    }

    with pytest.raises(RuntimeError, match="db down"):
        asyncio.run(result_consumer.handle_match_result(payload))

    assert session.rollback_count == 1
