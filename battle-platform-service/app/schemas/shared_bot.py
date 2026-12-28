from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel

from app.models.bot import Language


class SharedBotCreateRequest(BaseModel):
    bot_id: int


class SharedBotChallengeRequest(BaseModel):
    player_one_bot_id: int
    seed: int | None = None


class SharedBotResponse(BaseModel):
    id: int
    bot_id: int
    user_id: int
    bot_name: str
    language: Language
    owner_name: str
    battle_count: int
    created_at: datetime
    updated_at: datetime


class SharedBotListResponse(BaseModel):
    items: list[SharedBotResponse]
    total: int
