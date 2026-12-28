from __future__ import annotations

import pytest

from app.core.exceptions import BotNotFoundError
from app.models.bot import Language
from app.services.preset_bot_service import PresetBotService


def test_list_presets_returns_builtin_presets_without_source_code() -> None:
    service = PresetBotService()

    result = service.list_presets()

    assert [item.id for item in result.items] == [-1, -2, -3]
    assert [item.name for item in result.items] == ["Easy", "Normal", "Hard"]
    assert all(item.language is Language.PYTHON for item in result.items)
    assert all("source_code" not in item.model_dump() for item in result.items)


def test_get_preset_returns_matching_preset() -> None:
    service = PresetBotService()

    preset = service.get_preset(-1)

    assert preset.id == -1
    assert preset.name == "Easy"
    assert "EasyBot" in preset.source_code


def test_get_unknown_preset_raises_not_found() -> None:
    service = PresetBotService()

    with pytest.raises(BotNotFoundError):
        service.get_preset(-999)
