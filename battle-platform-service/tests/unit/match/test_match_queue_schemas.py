from __future__ import annotations

from datetime import UTC
from typing import Any

import pytest
from pydantic import ValidationError

from app.models.bot import SOURCE_CODE_MAX_BYTES, Language
from app.models.match import Winner
from app.schemas.match_queue import (
    GameReport,
    MatchReport,
    MatchResultError,
    MatchResultMessage,
    MatchTaskMessage,
)


def make_task_payload(**overrides: Any) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "match_id": "m1",
        "game_type": "tactics",
        "seed": 812736451,
        "player_one_language": "python",
        "player_one_code": "print(1)",
        "player_two_language": "cpp",
        "player_two_code": "int main(){}",
    }
    payload.update(overrides)
    return payload


def make_game_payload(**overrides: Any) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "game_number": 1,
        "first_mover": "player_one",
        "winner": "player_one",
        "player_one_score": 1,
        "player_two_score": 0,
        "termination_reason": "max_steps_exceeded",
        "replay_frames": [{"type": "init"}],
    }
    payload.update(overrides)
    return payload


def make_report_payload(**overrides: Any) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "match_id": "m1",
        "seed": 812736451,
        "winner": "player_one",
        "player_one_total_score": 2,
        "player_two_total_score": 1,
        "games": [
            make_game_payload(),
            make_game_payload(
                game_number=2,
                first_mover="player_two",
                winner="player_two",
            ),
        ],
    }
    payload.update(overrides)
    return payload


def make_result_payload(**overrides: Any) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "match_id": "m1",
        "status": "running",
        "report": None,
        "error": None,
        "timestamp": "2026-12-15T12:00:05Z",
    }
    payload.update(overrides)
    return payload


def test_task_message_defaults_schema_version() -> None:
    message = MatchTaskMessage.model_validate(make_task_payload())

    assert message.schema_version == 1


def test_task_message_serializes_languages_as_strings() -> None:
    message = MatchTaskMessage.model_validate(make_task_payload())

    dumped = message.model_dump(mode="json")

    assert dumped["player_one_language"] == "python"
    assert dumped["player_two_language"] == "cpp"
    assert message.player_one_language is Language.PYTHON


@pytest.mark.parametrize(
    "overrides",
    [
        {"player_one_language": "ruby"},
        {"player_two_language": "unknown"},
        {"schema_version": 2},
    ],
)
def test_task_message_rejects_invalid_values(overrides: dict[str, Any]) -> None:
    with pytest.raises(ValidationError):
        _ = MatchTaskMessage.model_validate(make_task_payload(**overrides))


@pytest.mark.parametrize("field", ["player_one_code", "player_two_code"])
def test_task_message_rejects_empty_code(field: str) -> None:
    with pytest.raises(ValidationError):
        _ = MatchTaskMessage.model_validate(make_task_payload(**{field: ""}))


@pytest.mark.parametrize("field", ["player_one_code", "player_two_code"])
def test_task_message_rejects_code_over_byte_limit(field: str) -> None:
    oversized = "a" * (SOURCE_CODE_MAX_BYTES + 1)

    with pytest.raises(ValidationError):
        _ = MatchTaskMessage.model_validate(make_task_payload(**{field: oversized}))


def test_task_message_accepts_code_at_byte_limit() -> None:
    code = "a" * SOURCE_CODE_MAX_BYTES

    message = MatchTaskMessage.model_validate(make_task_payload(player_one_code=code))

    assert message.player_one_code == code


def test_task_message_ignores_unknown_fields() -> None:
    message = MatchTaskMessage.model_validate(make_task_payload(extra_field=1))

    assert not hasattr(message, "extra_field")


def test_result_running_accepts_null_report_and_error() -> None:
    message = MatchResultMessage.model_validate(make_result_payload())

    assert message.status == "running"
    assert message.report is None
    assert message.error is None


def test_result_finished_parses_report_and_defaults_stderr() -> None:
    report_payload = make_report_payload()
    message = MatchResultMessage.model_validate(
        make_result_payload(status="finished", report=report_payload)
    )

    assert message.report is not None
    assert message.report.winner is Winner.PLAYER_ONE
    assert message.report.games[0].player_one_stderr == ""
    assert message.report.games[0].replay_frames == [{"type": "init"}]
    assert message.report.system_error == ""


def test_result_failed_parses_error() -> None:
    message = MatchResultMessage.model_validate(
        make_result_payload(
            status="failed",
            error={"code": "engine_error", "message": "boom"},
        )
    )

    assert isinstance(message.error, MatchResultError)
    assert message.error.code == "engine_error"
    assert message.error.message == "boom"


def test_result_timestamp_is_parsed_as_utc() -> None:
    message = MatchResultMessage.model_validate(make_result_payload())

    assert message.timestamp.tzinfo == UTC


@pytest.mark.parametrize(
    "overrides",
    [
        {"report": make_report_payload()},
        {"error": {"code": "x", "message": "y"}},
    ],
)
def test_result_running_rejects_report_or_error(overrides: dict[str, Any]) -> None:
    with pytest.raises(ValidationError):
        _ = MatchResultMessage.model_validate(make_result_payload(**overrides))


@pytest.mark.parametrize(
    "overrides",
    [
        {"status": "finished", "report": None},
        {
            "status": "finished",
            "report": make_report_payload(),
            "error": {"code": "x", "message": "y"},
        },
        {"status": "failed", "error": None},
        {
            "status": "failed",
            "error": {"code": "x", "message": "y"},
            "report": make_report_payload(),
        },
    ],
)
def test_result_rejects_inconsistent_payloads(
    overrides: dict[str, Any],
) -> None:
    with pytest.raises(ValidationError):
        _ = MatchResultMessage.model_validate(make_result_payload(**overrides))


@pytest.mark.parametrize("game_count", [0, 1, 3])
def test_match_report_requires_exactly_two_games(game_count: int) -> None:
    games = [make_game_payload() for _ in range(game_count)]

    with pytest.raises(ValidationError):
        _ = MatchReport.model_validate(make_report_payload(games=games))


@pytest.mark.parametrize("winner", ["unknown", "", None])
def test_match_report_rejects_invalid_winner(winner: Any) -> None:
    with pytest.raises(ValidationError):
        _ = MatchReport.model_validate(make_report_payload(winner=winner))


@pytest.mark.parametrize("first_mover", ["player_one", "player_two"])
def test_game_report_accepts_valid_first_mover(first_mover: str) -> None:
    game = GameReport.model_validate(make_game_payload(first_mover=first_mover))

    assert game.first_mover == first_mover


@pytest.mark.parametrize("first_mover", ["draw", "player_three", ""])
def test_game_report_rejects_invalid_first_mover(first_mover: str) -> None:
    with pytest.raises(ValidationError):
        _ = GameReport.model_validate(make_game_payload(first_mover=first_mover))


def test_game_report_accepts_arbitrary_replay_frames() -> None:
    game = GameReport.model_validate(
        make_game_payload(replay_frames=[{"type": "init"}, [1, 2], "raw"])
    )

    assert game.replay_frames == [{"type": "init"}, [1, 2], "raw"]
