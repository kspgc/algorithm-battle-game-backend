# backend/battle-platform-service/app/schemas/match_queue.py

from datetime import datetime
from typing import Any, Literal, Self

from pydantic import BaseModel, Field, field_validator, model_validator

from app.models.bot import SOURCE_CODE_MAX_BYTES, Language
from app.models.match import Winner

ResultStatus = Literal["running", "finished", "failed"]
FirstMover = Literal["player_one", "player_two"]


class MatchTaskMessage(BaseModel):
    schema_version: Literal[1] = 1
    match_id: str
    game_type: str
    seed: int
    player_one_language: Language
    player_one_code: str
    player_two_language: Language
    player_two_code: str

    @field_validator("player_one_code", "player_two_code")
    @classmethod
    def validate_code(cls, value: str) -> str:
        if not value:
            raise ValueError("程式碼不可為空")
        if len(value.encode("utf-8")) > SOURCE_CODE_MAX_BYTES:
            raise ValueError(f"程式碼不可超過 {SOURCE_CODE_MAX_BYTES} bytes")
        return value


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


class MatchResultError(BaseModel):
    code: str
    message: str


class MatchResultMessage(BaseModel):
    schema_version: Literal[1] = 1
    match_id: str
    status: ResultStatus
    report: MatchReport | None = None
    error: MatchResultError | None = None
    timestamp: datetime

    @model_validator(mode="after")
    def validate_payload_matches_status(self) -> Self:
        if self.status == "running" and (
            self.report is not None or self.error is not None
        ):
            raise ValueError("running 事件不可帶 report 或 error")
        if self.status == "finished" and (
            self.report is None or self.error is not None
        ):
            raise ValueError("finished 事件必須帶 report 且不可帶 error")
        if self.status == "failed" and (
            self.report is not None or self.error is None
        ):
            raise ValueError("failed 事件必須帶 error 且不可帶 report")
        return self
