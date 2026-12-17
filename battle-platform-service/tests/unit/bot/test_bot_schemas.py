from __future__ import annotations

from datetime import UTC, datetime

from app.models.bot import Bot, Language
from app.schemas.bot import (
    BotCreateRequest,
    BotListResponse,
    BotResponse,
    BotSummary,
    BotUpdateRequest,
)


def test_create_request_accepts_language_string() -> None:
    request = BotCreateRequest(
        name="貪心坦克",
        language=Language.PYTHON,
        source_code="print(1)",
    )

    assert request.language is Language.PYTHON


def test_update_request_defaults_all_fields_to_none() -> None:
    request = BotUpdateRequest()

    assert request.name is None
    assert request.language is None
    assert request.source_code is None


def test_bot_response_can_be_built_from_orm_bot() -> None:
    bot = Bot(
        id=12,
        owner_id=3,
        name="貪心坦克",
        language=Language.PYTHON,
        source_code="print(1)",
    )

    response = BotResponse.model_validate(bot)

    assert response.id == 12
    assert response.source_code == "print(1)"
    assert response.language is Language.PYTHON


def test_bot_summary_excludes_source_code() -> None:
    bot = Bot(
        id=12,
        owner_id=3,
        name="貪心坦克",
        language=Language.CPP,
        source_code="int main(){}",
    )

    summary = BotSummary.model_validate(bot)

    assert summary.id == 12
    assert "source_code" not in summary.model_dump()


def test_bot_list_response_wraps_items_and_total() -> None:
    summary = BotSummary(
        id=1,
        name="A",
        language=Language.JAVASCRIPT,
        created_at=datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC),
        updated_at=datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC),
    )

    response = BotListResponse(items=[summary], total=1)

    assert response.total == 1
    assert response.items[0].name == "A"
