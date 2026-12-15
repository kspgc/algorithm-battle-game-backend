# backend/battle-platform-service/app/models/bot.py

from datetime import datetime
from enum import StrEnum
from typing import Self

from sqlalchemy import Column, Text
from sqlmodel import Field, SQLModel

from app.libs.time import utc_now

NAME_MAX_LENGTH = 50
SOURCE_CODE_MAX_BYTES = 65536


class Language(StrEnum):
    PYTHON = "python"
    CPP = "cpp"
    JAVASCRIPT = "javascript"
    TYPESCRIPT = "typescript"


class Bot(SQLModel, table=True):
    id: int | None = Field(default=None, primary_key=True)
    owner_id: int = Field(foreign_key="user.id", index=True, nullable=False)
    name: str = Field(nullable=False, max_length=NAME_MAX_LENGTH)
    language: Language = Field(nullable=False)
    source_code: str = Field(sa_column=Column(Text, nullable=False))

    created_at: datetime = Field(default_factory=utc_now, nullable=False)
    updated_at: datetime = Field(
        default_factory=utc_now,
        nullable=False,
        sa_column_kwargs={"onupdate": utc_now},
    )

    @staticmethod
    def _validate_name(name: str) -> str:
        stripped = name.strip()
        if not (1 <= len(stripped) <= NAME_MAX_LENGTH):
            raise ValueError(
                f"Bot 名稱長度必須在 1 到 {NAME_MAX_LENGTH} 字元之間"
            )
        return stripped

    @staticmethod
    def _validate_source_code(source_code: str) -> None:
        if not source_code:
            raise ValueError("程式碼不可為空")
        if len(source_code.encode("utf-8")) > SOURCE_CODE_MAX_BYTES:
            raise ValueError(
                f"程式碼不可超過 {SOURCE_CODE_MAX_BYTES} bytes"
            )

    @classmethod
    def create(
        cls,
        *,
        owner_id: int,
        name: str,
        language: Language,
        source_code: str,
    ) -> Self:
        validated_name = cls._validate_name(name)
        cls._validate_source_code(source_code)
        return cls(
            owner_id=owner_id,
            name=validated_name,
            language=language,
            source_code=source_code,
        )

    def update(
        self,
        *,
        name: str | None = None,
        language: Language | None = None,
        source_code: str | None = None,
    ) -> None:
        if name is None and language is None and source_code is None:
            raise ValueError("至少需要更新一個欄位")

        validated_name = self._validate_name(name) if name is not None else None
        if source_code is not None:
            self._validate_source_code(source_code)

        if validated_name is not None:
            self.name = validated_name
        if language is not None:
            self.language = language
        if source_code is not None:
            self.source_code = source_code
