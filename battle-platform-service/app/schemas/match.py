# backend/battle-platform-service/app/schemas/match.py

from __future__ import annotations

from datetime import datetime
from typing import Any, ClassVar, Literal

from pydantic import BaseModel, ConfigDict, Field

from app.models.bot import Language
from app.models.match import MatchStatus, Winner

FirstMover = Literal["player_one", "player_two"]


class PlayerRef(BaseModel):
    model_config: ClassVar[ConfigDict] = ConfigDict(from_attributes=True)

    bot_id: int
    bot_name: str
    user_id: int
    user_name: str
    language: Language


class MatchCreateRequest(BaseModel):
    player_one_bot_id: int
    player_two_bot_id: int
    seed: int | None = None


class MatchSummary(BaseModel):
    id: str
    game_type: str
    status: MatchStatus
    player_one: PlayerRef
    player_two: PlayerRef
    winner: Winner | None
    player_one_total_score: int | None
    player_two_total_score: int | None
    created_at: datetime
    started_at: datetime | None
    finished_at: datetime | None


class GameSummary(BaseModel):
    game_number: int
    first_mover: FirstMover
    winner: Winner
    player_one_score: int
    player_two_score: int
    termination_reason: str
    has_replay: bool
    player_one_stderr: str = ""
    player_two_stderr: str = ""


class MatchDetail(MatchSummary):
    seed: int
    error_message: str | None
    games: list[GameSummary] = Field(default_factory=list)


class MatchListResponse(BaseModel):
    items: list[MatchSummary]
    total: int


class ReplayGame(BaseModel):
    game_number: int
    first_mover: FirstMover
    winner: Winner
    player_one_score: int
    player_two_score: int
    termination_reason: str
    player_one_stderr: str = ""
    player_two_stderr: str = ""
    replay_frames: list[Any] = Field(default_factory=list)


class ReplayResponse(BaseModel):
    match_id: str
    game_type: str
    seed: int
    winner: Winner
    player_one_total_score: int
    player_two_total_score: int
    player_one: PlayerRef
    player_two: PlayerRef
    games: list[ReplayGame]
