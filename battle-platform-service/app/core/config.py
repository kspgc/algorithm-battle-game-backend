# backend/battle-platform-service/app/core/config.py
from __future__ import annotations

from typing import ClassVar, Literal

from pydantic import (
    AliasChoices,
    Field,
    PostgresDsn,
    RedisDsn,
    SecretStr,
    computed_field,
    field_validator,
    model_validator,
)
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    raw_database_url: PostgresDsn | str | None = Field(
        default=None,
        validation_alias=AliasChoices("DATABASE_URL", "db_url"),
        repr=False,
    )
    raw_redis_url: RedisDsn | str | None = Field(
        default=None,
        validation_alias=AliasChoices("REDIS_URL", "redis_url"),
        repr=False,
    )
    app_env: Literal["development", "dev", "staging", "production"] = Field(
        default="development",
        validation_alias=AliasChoices("APP_ENV", "app_env"),
    )
    jwt_key: SecretStr = Field(
        default=SecretStr(""),
        validation_alias=AliasChoices("JWT_KEY", "jwt_key"),
    )

    model_config: ClassVar[SettingsConfigDict] = SettingsConfigDict(
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
        case_sensitive=False,
    )

    @field_validator("app_env", mode="before")
    @classmethod
    def normalize_app_env(cls, value: object) -> object:
        if isinstance(value, str):
            return value.lower()
        return value

    @model_validator(mode="after")
    def validate_required_urls(self) -> Settings:
        missing_vars: list[str] = []
        if not self.raw_database_url:
            missing_vars.append("DATABASE_URL (或 db_url)")
        if not self.raw_redis_url:
            missing_vars.append("REDIS_URL (或 redis_url)")
        if self.app_env == "production" and not self.jwt_key.get_secret_value():
            missing_vars.append("JWT_KEY")

        if missing_vars:
            raise ValueError(f"環境變數中缺少必要的設定: {', '.join(missing_vars)}")
        return self

    @computed_field
    @property
    def database_url(self) -> str:
        return str(self.raw_database_url)

    @computed_field
    @property
    def redis_url(self) -> str:
        return str(self.raw_redis_url)

    @computed_field
    @property
    def is_development(self) -> bool:
        return self.app_env.lower() in ("development", "dev")


settings = Settings()

__all__ = ["settings"]
