from __future__ import annotations

from datetime import UTC, datetime

import pytest
from sqlmodel import Session

from app.models.bot import Language
from app.models.match import Match, MatchStatus, PlayerSnapshot, Winner
from app.models.match_report import GameReport, MatchReport
from app.schemas.match_queue import MatchResultError, MatchResultMessage
from app.worker.result_consumer import apply_match_result

pytestmark = pytest.mark.db

TIMESTAMP = datetime(2026, 12, 15, 12, 0, 5, tzinfo=UTC)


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


def make_game_report(game_number: int) -> GameReport:
    return GameReport(
        game_number=game_number,
        first_mover="player_one" if game_number == 1 else "player_two",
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


def test_apply_result_persists_running_then_finished(
    db_session: Session,
) -> None:
    match = make_match()
    db_session.add(match)
    db_session.commit()
    match_id = match.id
    running = MatchResultMessage(
        match_id=match_id,
        status="running",
        report=None,
        error=None,
        timestamp=TIMESTAMP,
    )

    changed_running = apply_match_result(running, db_session)
    finished = MatchResultMessage(
        match_id=match_id,
        status="finished",
        report=make_report(match_id),
        error=None,
        timestamp=TIMESTAMP,
    )
    changed_finished = apply_match_result(finished, db_session)

    db_session.expire_all()
    loaded = db_session.get(Match, match_id)
    assert changed_running is True
    assert changed_finished is True
    assert loaded is not None
    assert loaded.status is MatchStatus.FINISHED
    assert loaded.winner is Winner.PLAYER_ONE
    assert loaded.report is not None
    assert len(loaded.report.games) == 2
    assert loaded.started_at is not None
    assert loaded.finished_at is not None


def test_apply_result_persists_failed_and_ignores_duplicate(
    db_session: Session,
) -> None:
    match = make_match()
    db_session.add(match)
    db_session.commit()
    failed = MatchResultMessage(
        match_id=match.id,
        status="failed",
        report=None,
        error=MatchResultError(code="engine_error", message="boom"),
        timestamp=TIMESTAMP,
    )

    first = apply_match_result(failed, db_session)
    second = apply_match_result(failed, db_session)

    db_session.expire_all()
    loaded = db_session.get(Match, match.id)
    assert first is True
    assert second is False
    assert loaded is not None
    assert loaded.status is MatchStatus.FAILED
    assert loaded.error_message == "engine_error: boom"
