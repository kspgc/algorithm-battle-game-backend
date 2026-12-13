from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.core.config import Settings

DATABASE_URL = "postgresql+psycopg://postgres:postgres@localhost:5432/testdb"


def build_settings(**overrides: object) -> Settings:
    values: dict[str, object] = {"DATABASE_URL": DATABASE_URL, **overrides}
    return Settings.model_validate(values)


def test_database_url_returns_configured_value() -> None:
    settings = build_settings()

    assert settings.database_url == DATABASE_URL


def test_database_url_accepts_db_url_alias() -> None:
    settings = Settings.model_validate({"db_url": DATABASE_URL})

    assert settings.database_url == DATABASE_URL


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
