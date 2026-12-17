# backend/battle-platform-service/app/models/match_report.py

from __future__ import annotations

from enum import StrEnum
from typing import Any, Literal

from pydantic import BaseModel, Field

FirstMover = Literal["player_one", "player_two"]


class Winner(StrEnum):
    PLAYER_ONE = "player_one"
    PLAYER_TWO = "player_two"
    DRAW = "draw"


class GameReport(BaseModel):
    game_number: int
    first_mover: FirstMover
    winner: Winner
    player_one_score: int
    player_two_score: int
    termination_reason: str
    replay_frames: list[Any]
    player_one_stderr: str = ""
    player_two_stderr: str = ""


class MatchReport(BaseModel):
    match_id: str
    seed: int
    winner: Winner
    player_one_total_score: int
    player_two_total_score: int
    games: list[GameReport] = Field(min_length=2, max_length=2)
    system_error: str = ""
