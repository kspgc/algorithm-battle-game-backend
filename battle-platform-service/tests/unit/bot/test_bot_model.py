from __future__ import annotations

import pytest

from app.models.bot import SOURCE_CODE_MAX_BYTES, Bot, Language


def make_bot(
    *,
    name: str = "貪心坦克",
    language: Language = Language.PYTHON,
    source_code: str = "print(1)",
) -> Bot:
    return Bot.create(
        owner_id=1,
        name=name,
        language=language,
        source_code=source_code,
    )


def test_create_sets_fields_and_strips_name() -> None:
    bot = make_bot(name="  貪心坦克  ")

    assert bot.name == "貪心坦克"
    assert bot.language is Language.PYTHON
    assert bot.source_code == "print(1)"
    assert bot.owner_id == 1


@pytest.mark.parametrize("name", ["a", "a" * 50])
def test_create_accepts_boundary_name_lengths(name: str) -> None:
    bot = make_bot(name=name)

    assert bot.name == name


@pytest.mark.parametrize("name", ["", "   ", "a" * 51])
def test_create_rejects_invalid_name(name: str) -> None:
    with pytest.raises(ValueError):
        _ = make_bot(name=name)


def test_create_rejects_empty_source_code() -> None:
    with pytest.raises(ValueError):
        _ = make_bot(source_code="")


def test_create_accepts_source_code_at_byte_limit() -> None:
    code = "a" * SOURCE_CODE_MAX_BYTES

    bot = make_bot(source_code=code)

    assert bot.source_code == code


def test_create_measures_source_code_limit_in_utf8_bytes() -> None:
    code = "中" * (SOURCE_CODE_MAX_BYTES // 3 + 1)

    with pytest.raises(ValueError):
        _ = make_bot(source_code=code)


def test_update_changes_provided_fields() -> None:
    bot = make_bot()

    bot.update(
        name="  新名字 ",
        language=Language.CPP,
        source_code="int main() {}",
    )

    assert bot.name == "新名字"
    assert bot.language is Language.CPP
    assert bot.source_code == "int main() {}"


def test_update_with_no_fields_raises() -> None:
    bot = make_bot()

    with pytest.raises(ValueError, match="至少需要更新一個欄位"):
        bot.update()


def test_update_validates_all_fields_before_mutating() -> None:
    bot = make_bot(name="原名稱", source_code="print(1)")

    with pytest.raises(ValueError):
        bot.update(name="新名稱", source_code="")

    assert bot.name == "原名稱"
    assert bot.source_code == "print(1)"


def test_update_allows_unchanged_values() -> None:
    bot = make_bot()

    bot.update(name=bot.name, source_code=bot.source_code)

    assert bot.name == "貪心坦克"
    assert bot.source_code == "print(1)"
