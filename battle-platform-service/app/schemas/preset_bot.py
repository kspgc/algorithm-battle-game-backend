from __future__ import annotations

from pydantic import BaseModel

from app.models.bot import Language


class PresetBotResponse(BaseModel):
    id: int
    name: str
    language: Language


class PresetBotListResponse(BaseModel):
    items: list[PresetBotResponse]
