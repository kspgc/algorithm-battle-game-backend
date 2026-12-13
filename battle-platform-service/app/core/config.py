# backend/battle-platform-service/app/core/config.py

from __future__ import annotations

from typing import ClassVar

from pydantic import AliasChoices, Field, computed_field, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    raw_database_url: str | None = Field(
        default=None,
        validation_alias=AliasChoices("DATABASE_URL", "db_url"),
        repr=False,
    )
    app_env: str = Field(
        default="development",
        validation_alias=AliasChoices("APP_ENV", "app_env"),
    )
    jwt_key: str = Field(default="")
    # another config or environmental variables...

    model_config: ClassVar[SettingsConfigDict] = SettingsConfigDict(
        env_file=".env",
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
