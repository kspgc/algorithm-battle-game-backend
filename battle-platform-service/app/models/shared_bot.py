from datetime import datetime
from enum import StrEnum

from sqlmodel import Field, SQLModel

from app.libs.time import utc_now


class SharedBotSort(StrEnum):
    LATEST = "latest"
    POPULAR = "popular"


class SharedBot(SQLModel, table=True):
    __tablename__ = "shared_bot"

    id: int | None = Field(default=None, primary_key=True)
    bot_id: int = Field(unique=True, index=True, nullable=False)
    user_id: int = Field(index=True, nullable=False)
    battle_count: int = Field(default=0, nullable=False, index=True)

    created_at: datetime = Field(
        default_factory=utc_now,
        nullable=False,
        index=True,
    )
    updated_at: datetime = Field(
        default_factory=utc_now,
        nullable=False,
        sa_column_kwargs={"onupdate": utc_now},
    )
