# backend/battle-platform-service/app/models/user.py

import re
from datetime import UTC, datetime
from enum import StrEnum
from typing import Any, Self

from sqlmodel import Field, SQLModel

from app.libs import password


def utc_now() -> datetime:
    return datetime.now(UTC)


class Role(StrEnum):
    USER = "user"
    OPERATOR = "operator"
    ADMIN = "admin"


class User(SQLModel, table=True):
    __tablename__: Any = "user"

    id: int | None = Field(default=None, primary_key=True)
    user_name: str = Field(
        index=True, unique=True, nullable=False, max_length=20
    )
    hash_password: str = Field(nullable=False, max_length=255)
    role: Role = Field(default=Role.USER, nullable=False)

    created_at: datetime = Field(default_factory=utc_now, nullable=False)
    updated_at: datetime = Field(
        default_factory=utc_now,
        nullable=False,
        sa_column_kwargs={"onupdate": utc_now},
    )

    @property
    def uid(self) -> int:
        if self.id is None:
            raise RuntimeError("使用者尚未寫入資料庫，無法取得 ID")
        return self.id

    @staticmethod
    def _validate_username(user_name: str) -> None:
        if not (3 <= len(user_name) <= 20):
            raise ValueError("使用者名稱長度必須在 3 到 20 字元之間")
        if not re.match(r"^[a-zA-Z0-9_]+$", user_name):
            raise ValueError("使用者名稱只能包含英數字與底線")

    @staticmethod
    def _validate_password(raw_password: str) -> None:
        if len(raw_password) < 8:
            raise ValueError("密碼長度至少要 8 字元")
        if len(raw_password) > 128:
            raise ValueError("密碼長度不可超過 128 字元")

    @classmethod
    def register(
        cls, user_name: str, raw_password: str, role: Role = Role.USER
    ) -> Self:
        cls._validate_username(user_name)
        user = cls(user_name=user_name, hash_password="", role=role)
        user.password = raw_password  # 會自動加密
        return user

    @property
    def password(self) -> str:
        raise AttributeError("密碼屬唯寫屬性，無法讀取明文")

    @password.setter
    def password(self, raw_password: str) -> None:
        self._validate_password(raw_password)
        self.hash_password = password.get_password_hash(raw_password)

    def verify_password(self, raw_password: str) -> bool:
        return password.verify_password(raw_password, self.hash_password)

    def change_password(self, old_password: str, new_password: str) -> None:
        if not self.verify_password(old_password):
            raise ValueError("舊密碼不正確")
        if old_password == new_password:
            raise ValueError("新密碼不能與舊密碼相同")
        self.password = new_password

    def change_username(self, new_username: str) -> None:
        self._validate_username(new_username)
        if self.user_name == new_username:
            raise ValueError("新名稱不能與原名稱相同")
        self.user_name = new_username

    def promote_to_operator(self, operator: Self) -> None:
        if self._is_same_user(operator):
            raise ValueError("無法對自己執行權限變更")
        if not operator.is_admin:
            raise PermissionError("只有管理員可以指派營運人員")
        if self.role == Role.ADMIN:
            raise ValueError("無法降級管理員權限")
        self.role = Role.OPERATOR

    @property
    def is_admin(self) -> bool:
        return self.role == Role.ADMIN

    @property
    def is_operator_or_admin(self) -> bool:
        return self.role in (Role.OPERATOR, Role.ADMIN)

    def _is_same_user(self, other: Self) -> bool:
        return self is other or (self.id is not None and self.id == other.id)
