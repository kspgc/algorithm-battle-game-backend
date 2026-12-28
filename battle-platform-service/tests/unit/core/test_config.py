from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.core.config import Settings

DATABASE_URL = "postgresql+psycopg://postgres:postgres@localhost:5432/testdb"
REDIS_URL = "redis://localhost:6380/0"


def build_settings(**overrides: object) -> Settings:
    values: dict[str, object] = {
        "DATABASE_URL": DATABASE_URL,
        "REDIS_URL": REDIS_URL,
        **overrides,
    }
    return Settings.model_validate(values)


def test_database_url_returns_configured_value() -> None:
    settings = build_settings()

    assert settings.database_url == DATABASE_URL


def test_database_url_accepts_db_url_alias() -> None:
    settings = Settings.model_validate(
        {"db_url": DATABASE_URL, "REDIS_URL": REDIS_URL}
    )

    assert settings.database_url == DATABASE_URL


def test_redis_url_returns_configured_value() -> None:
    settings = build_settings()

    assert settings.redis_url == REDIS_URL


def test_redis_url_accepts_redis_url_alias() -> None:
    settings = Settings.model_validate(
        {"DATABASE_URL": DATABASE_URL, "redis_url": REDIS_URL}
    )

    assert settings.redis_url == REDIS_URL


@pytest.mark.parametrize(
    ("app_env", "expected"),
    [
        ("development", True),
        ("dev", True),
        ("DEV", True),
        ("production", False),
        ("staging", False),
    ],
)
def test_is_development_resolves_app_env(app_env: str, expected: bool) -> None:
    settings = build_settings(APP_ENV=app_env)

    assert settings.is_development is expected


def test_settings_without_database_url_raises_validation_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.delenv("DATABASE_URL", raising=False)
    monkeypatch.delenv("db_url", raising=False)

    with pytest.raises(ValidationError):
        _ = Settings.model_validate({})


def test_settings_without_redis_url_raises_validation_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.delenv("REDIS_URL", raising=False)
    monkeypatch.delenv("redis_url", raising=False)

    with pytest.raises(ValidationError):
        _ = Settings.model_validate({"DATABASE_URL": DATABASE_URL})


def test_production_requires_jwt_key() -> None:
    with pytest.raises(ValidationError):
        _ = build_settings(APP_ENV="production", JWT_KEY="")


def test_production_accepts_configured_jwt_key() -> None:
    settings = build_settings(APP_ENV="production", JWT_KEY="secret")

    assert settings.is_development is False
