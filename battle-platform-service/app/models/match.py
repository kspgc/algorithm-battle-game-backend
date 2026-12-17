# backend/battle-platform-service/app/models/match.py

from dataclasses import dataclass
from datetime import datetime
from enum import StrEnum
from typing import Any, Self
from uuid import uuid4

from sqlalchemy import JSON, BigInteger, Column, Text
from sqlmodel import Field, SQLModel

from app.libs.time import utc_now
from app.models.bot import Language
from app.models.match_report import MatchReport, Winner

DEFAULT_GAME_TYPE = "tactics"
INT64_MIN = -(2**63)
INT64_MAX = 2**63 - 1


class MatchStatus(StrEnum):
    QUEUED = "queued"
    RUNNING = "running"
    FINISHED = "finished"
    FAILED = "failed"


@dataclass(frozen=True)
class PlayerSnapshot:
    bot_id: int
    bot_name: str
    user_id: int
    user_name: str
    language: Language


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

    @classmethod
    def create(
        cls,
        *,
        seed: int,
        player_one: PlayerSnapshot,
        player_two: PlayerSnapshot,
        game_type: str = DEFAULT_GAME_TYPE,
    ) -> Self:
        if not (INT64_MIN <= seed <= INT64_MAX):
            raise ValueError("seed 必須是 int64 範圍內的整數")
        if not game_type.strip():
            raise ValueError("game_type 不可為空")
        return cls(
            game_type=game_type,
            seed=seed,
            player_one_bot_id=player_one.bot_id,
            player_one_bot_name=player_one.bot_name,
            player_one_user_id=player_one.user_id,
            player_one_user_name=player_one.user_name,
            player_one_language=player_one.language,
            player_two_bot_id=player_two.bot_id,
            player_two_bot_name=player_two.bot_name,
            player_two_user_id=player_two.user_id,
            player_two_user_name=player_two.user_name,
            player_two_language=player_two.language,
        )

    @property
    def is_terminal(self) -> bool:
        return self.status in (MatchStatus.FINISHED, MatchStatus.FAILED)

    def mark_running(self) -> bool:
        if self.status != MatchStatus.QUEUED:
            return False
        self.status = MatchStatus.RUNNING
        self.started_at = utc_now()
        return True

    @property
    def report(self) -> MatchReport | None:
        if self.report_json is None:
            return None
        return MatchReport.model_validate(self.report_json)

    def mark_finished(self, report: MatchReport) -> bool:
        if self.status not in (MatchStatus.QUEUED, MatchStatus.RUNNING):
            return False

        self.status = MatchStatus.FINISHED
        self.report_json = report.model_dump(mode="json")
        self.winner = report.winner
        self.player_one_total_score = report.player_one_total_score
        self.player_two_total_score = report.player_two_total_score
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
