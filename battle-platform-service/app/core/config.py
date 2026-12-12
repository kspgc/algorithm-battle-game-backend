from __future__ import annotations

from pathlib import Path

from pydantic import Field, computed_field, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict

# config.py -> core -> app -> battle-platform-service -> backend -> algorithm-battle-game
SERVICE_DIR = Path(__file__).resolve().parents[2]
ROOT_DIR = Path(__file__).resolve().parents[4]


class Settings(BaseSettings):
    raw_database_url: str | None = Field(default=None, validation_alias="db_url", repr=False)
    app_env: str = Field(default="development", validation_alias="app_env")
    # another config or environmental variables...

    model_config = SettingsConfigDict(
        env_file=(ROOT_DIR / ".env", SERVICE_DIR / ".env"),
        env_file_encoding="utf-8",
        extra="ignore",
    )

    @model_validator(mode="after")
    def validate_database_url(self) -> Settings:
        if not self.raw_database_url:
            raise ValueError("環境變數中缺少必要的 'db_url' 或 'database_url' 設定")
        return self

    @computed_field
    @property
    def database_url(self) -> str:
        assert self.raw_database_url is not None
        return self.raw_database_url

    @computed_field
    @property
    def is_development(self) -> bool:
        return self.app_env.lower() in ("development", "dev")


settings = Settings()

__all__ = ["settings"]
