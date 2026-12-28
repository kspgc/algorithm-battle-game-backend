from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path

from app.models.bot import Language

SYSTEM_USER_ID = 0
SYSTEM_USER_NAME = "system"

_PRESET_BOTS_DIR = Path(__file__).resolve().parent.parent / "preset_bots"


@dataclass(frozen=True)
class PresetBot:
    id: int
    name: str
    language: Language
    filename: str

    @property
    def source_code(self) -> str:
        return _read_preset_source(self.filename)


@lru_cache(maxsize=8)
def _read_preset_source(filename: str) -> str:
    return (_PRESET_BOTS_DIR / filename).read_text(encoding="utf-8")


PRESET_BOTS: tuple[PresetBot, ...] = (
    PresetBot(id=-1, name="Easy", language=Language.PYTHON, filename="easy_bot.py"),
    PresetBot(id=-2, name="Normal", language=Language.PYTHON, filename="normal_bot.py"),
    PresetBot(id=-3, name="Hard", language=Language.PYTHON, filename="hard_bot.py"),
)

_PRESET_BOTS_BY_ID: dict[int, PresetBot] = {bot.id: bot for bot in PRESET_BOTS}


def list_preset_bots() -> list[PresetBot]:
    return list(PRESET_BOTS)


def get_preset_bot(bot_id: int) -> PresetBot | None:
    return _PRESET_BOTS_BY_ID.get(bot_id)


def is_preset_bot_id(bot_id: int) -> bool:
    return bot_id < 0
