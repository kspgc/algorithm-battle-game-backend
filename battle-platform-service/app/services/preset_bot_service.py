from app.core.preset_bots import (
    PresetBot,
    get_preset_bot,
    list_preset_bots,
)
from app.core.exceptions import BotNotFoundError
from app.schemas.preset_bot import PresetBotListResponse, PresetBotResponse


class PresetBotService:

    def list_presets(self) -> PresetBotListResponse:
        return PresetBotListResponse(
            items=[
                self._to_response(preset)
                for preset in list_preset_bots()
            ]
        )

    def get_preset(self, bot_id: int) -> PresetBot:
        preset = get_preset_bot(bot_id)
        if preset is None:
            raise BotNotFoundError(f"找不到 ID 為 {bot_id} 的預設 Bot")
        return preset

    @staticmethod
    def _to_response(preset: PresetBot) -> PresetBotResponse:
        return PresetBotResponse(
            id=preset.id,
            name=preset.name,
            language=preset.language,
        )
