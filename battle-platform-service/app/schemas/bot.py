# backend/battle-platform-service/app/schemas/bot.py

from __future__ import annotations

from datetime import datetime
from typing import ClassVar

from pydantic import BaseModel, ConfigDict

from app.models.bot import Language


class BotCreateRequest(BaseModel):
    name: str
    language: Language
    source_code: str


class BotUpdateRequest(BaseModel):
    name: str | None = None
    language: Language | None = None
    source_code: str | None = None


class BotResponse(BaseModel):
    model_config: ClassVar[ConfigDict] = ConfigDict(from_attributes=True)

    id: int
    name: str
    language: Language
    source_code: str
    created_at: datetime
    updated_at: datetime


class BotSummary(BaseModel):
    model_config: ClassVar[ConfigDict] = ConfigDict(from_attributes=True)

    id: int
    name: str
    language: Language
    created_at: datetime
    updated_at: datetime


class BotListResponse(BaseModel):
    items: list[BotSummary]
    total: int
