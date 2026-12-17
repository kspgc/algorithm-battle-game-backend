from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.models.user import Role, User
from app.schemas.user import (
    TokenResponse,
    UserChangePasswordRequest,
    UserChangeUsernameRequest,
    UserLoginRequest,
    UserRegisterRequest,
    UserResponse,
)


@pytest.mark.parametrize(
    ("user_name", "password"),
    [
        ("abc", "a" * 8),
        ("a" * 20, "a" * 128),
    ],
)
def test_register_request_accepts_boundary_values(
    user_name: str, password: str
) -> None:
    request = UserRegisterRequest(user_name=user_name, password=password)

    assert request.user_name == user_name
    assert request.password == password


@pytest.mark.parametrize(
    "payload",
    [
        {"user_name": "ab", "password": "password123"},
        {"user_name": "a" * 21, "password": "password123"},
        {"user_name": "alice", "password": "a" * 7},
        {"user_name": "alice", "password": "a" * 129},
    ],
)
def test_register_request_rejects_out_of_range_values(
    payload: dict[str, object],
) -> None:
    with pytest.raises(ValidationError):
        _ = UserRegisterRequest.model_validate(payload)


def test_login_request_accepts_minimum_lengths() -> None:
    request = UserLoginRequest(user_name="a", password="a")

    assert request.user_name == "a"
    assert request.password == "a"


@pytest.mark.parametrize(
    "payload",
    [
        {"user_name": "", "password": "password123"},
        {"user_name": "a" * 21, "password": "password123"},
        {"user_name": "alice", "password": ""},
        {"user_name": "alice", "password": "a" * 129},
    ],
)
def test_login_request_rejects_invalid_values(payload: dict[str, object]) -> None:
    with pytest.raises(ValidationError):
        _ = UserLoginRequest.model_validate(payload)


@pytest.mark.parametrize("new_password", ["a" * 8, "a" * 128])
def test_change_password_request_accepts_boundary_values(
    new_password: str,
) -> None:
    request = UserChangePasswordRequest(
        old_password="old-password",
        new_password=new_password,
    )

    assert request.new_password == new_password


@pytest.mark.parametrize("new_password", ["a" * 7, "a" * 129])
def test_change_password_request_rejects_invalid_new_password(
    new_password: str,
) -> None:
    with pytest.raises(ValidationError):
        _ = UserChangePasswordRequest(
            old_password="old-password",
            new_password=new_password,
        )


@pytest.mark.parametrize("new_username", ["abc", "a" * 20])
def test_change_username_request_accepts_boundary_values(
    new_username: str,
) -> None:
    request = UserChangeUsernameRequest(new_username=new_username)

    assert request.new_username == new_username


@pytest.mark.parametrize("new_username", ["ab", "a" * 21])
def test_change_username_request_rejects_invalid_values(
    new_username: str,
) -> None:
    with pytest.raises(ValidationError):
        _ = UserChangeUsernameRequest(new_username=new_username)


def test_user_response_can_be_built_from_orm_user() -> None:
    user = User(
        id=1,
        user_name="alice",
        hash_password="hashed-password",
        role=Role.OPERATOR,
    )

    response = UserResponse.model_validate(user)

    assert response.id == 1
    assert response.user_name == "alice"
    assert response.role is Role.OPERATOR


def test_token_response_defaults_to_bearer_type() -> None:
    user_response = UserResponse(
        id=1,
        user_name="alice",
        role=Role.USER,
        created_at=User(id=1, user_name="alice", hash_password="x").created_at,
        updated_at=User(id=1, user_name="alice", hash_password="x").updated_at,
    )

    response = TokenResponse(access_token="token", user=user_response)

    assert response.token_type == "bearer"

@pytest.mark.parametrize("user_name", ["alice!", "使用者名稱", "alice-name"])
def test_register_request_rejects_illegal_username_chars(user_name: str) -> None:
    with pytest.raises(ValidationError):
        _ = UserRegisterRequest(user_name=user_name, password="password123")


@pytest.mark.parametrize("new_username", ["alice!", "使用者名稱", "alice-name"])
def test_change_username_request_rejects_illegal_username_chars(
    new_username: str,
) -> None:
    with pytest.raises(ValidationError):
        _ = UserChangeUsernameRequest(new_username=new_username)
