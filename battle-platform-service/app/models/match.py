# backend/battle-platform-service/app/models/match.py

from datetime import datetime
from enum import StrEnum
from typing import Any
from uuid import uuid4

from sqlalchemy import JSON, BigInteger, Column, Text
from sqlmodel import Field, SQLModel

from app.libs.time import utc_now
from app.models.bot import Language

DEFAULT_GAME_TYPE = "tactics"


class MatchStatus(StrEnum):
    QUEUED = "queued"
    RUNNING = "running"
    FINISHED = "finished"
    FAILED = "failed"


class Winner(StrEnum):
    PLAYER_ONE = "player_one"
    PLAYER_TWO = "player_two"
    DRAW = "draw"


class Match(SQLModel, table=True):
    id: str = Field(
        default_factory=lambda: str(uuid4()),
        primary_key=True,
        max_length=36,
    )
    game_type: str = Field(default=DEFAULT_GAME_TYPE, nullable=False)
    status: MatchStatus = Field(
        default=MatchStatus.QUEUED,
        nullable=False,
        index=True,
    )
    seed: int = Field(sa_column=Column(BigInteger, nullable=False))

    player_one_bot_id: int = Field(nullable=False)
    player_one_bot_name: str = Field(nullable=False)
    player_one_user_id: int = Field(nullable=False)
    player_one_user_name: str = Field(nullable=False)
    player_one_language: Language = Field(nullable=False)

    player_two_bot_id: int = Field(nullable=False)
    player_two_bot_name: str = Field(nullable=False)
    player_two_user_id: int = Field(nullable=False)
    player_two_user_name: str = Field(nullable=False)
    player_two_language: Language = Field(nullable=False)

    winner: Winner | None = Field(default=None, nullable=True)
    player_one_total_score: int | None = Field(default=None, nullable=True)
    player_two_total_score: int | None = Field(default=None, nullable=True)

    report_json: dict[str, Any] | None = Field(
        default=None,
        sa_column=Column(JSON, nullable=True),
    )
    error_message: str | None = Field(
        default=None,
        sa_column=Column(Text, nullable=True),
    )

    created_at: datetime = Field(
        default_factory=utc_now,
        nullable=False,
        index=True,
    )
    started_at: datetime | None = Field(default=None, nullable=True)
    finished_at: datetime | None = Field(default=None, nullable=True)

    @property
    def is_terminal(self) -> bool:
        return self.status in (MatchStatus.FINISHED, MatchStatus.FAILED)

    def mark_running(self) -> bool:
        if self.status != MatchStatus.QUEUED:
            return False
        self.status = MatchStatus.RUNNING
        self.started_at = utc_now()
        return True

    def mark_finished(self, report: dict[str, Any]) -> bool:
        if self.status not in (MatchStatus.QUEUED, MatchStatus.RUNNING):
            return False

        winner = Winner(report["winner"])
        player_one_total_score = report["player_one_total_score"]
        player_two_total_score = report["player_two_total_score"]

        self.status = MatchStatus.FINISHED
        self.report_json = report
        self.winner = winner
        self.player_one_total_score = player_one_total_score
        self.player_two_total_score = player_two_total_score
        self.finished_at = utc_now()
        return True

    def mark_failed(self, error_message: str) -> bool:
        if self.status not in (MatchStatus.QUEUED, MatchStatus.RUNNING):
            return False
        if not error_message:
            raise ValueError("失敗原因不可為空")

        self.status = MatchStatus.FAILED
        self.error_message = error_message
        self.finished_at = utc_now()
        return True
