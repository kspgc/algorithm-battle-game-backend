from __future__ import annotations

from typing import Any

import pytest
from sqlmodel import Session

from app.models.bot import Language
from app.models.match import Match, MatchStatus, Winner
from app.models.match_report import GameReport, MatchReport

pytestmark = pytest.mark.db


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


def make_game_report(game_number: int) -> GameReport:
    return GameReport(
        game_number=game_number,
        first_mover="player_one",
        winner=Winner.PLAYER_TWO,
        player_one_score=0,
        player_two_score=1,
        termination_reason="max_steps_exceeded",
        replay_frames=[{"type": "init"}],
    )


def make_report() -> MatchReport:
    return MatchReport(
        match_id="m1",
        seed=812736451,
        winner=Winner.PLAYER_TWO,
        player_one_total_score=1,
        player_two_total_score=2,
        games=[make_game_report(1), make_game_report(2)],
    )


def test_match_persists_int64_seed_and_json_report(
    db_session: Session,
) -> None:
    match = make_match(seed=9_000_000_000_000_000_000)
    report = make_report()
    _ = match.mark_finished(report)
    db_session.add(match)
    db_session.commit()
    match_id = match.id

    db_session.expire_all()
    loaded = db_session.get(Match, match_id)

    assert loaded is not None
    assert loaded.seed == 9_000_000_000_000_000_000
    assert loaded.report_json == report.model_dump(mode="json")
    assert loaded.report == report
    assert loaded.winner == Winner.PLAYER_TWO


def test_match_status_transitions_persist_after_commit(
    db_session: Session,
) -> None:
    match = make_match()
    db_session.add(match)
    db_session.commit()
    match_id = match.id

    changed = match.mark_running()
    db_session.commit()
    db_session.expire_all()
    loaded = db_session.get(Match, match_id)

    assert changed is True
    assert loaded is not None
    assert loaded.status == MatchStatus.RUNNING
    assert loaded.started_at is not None
