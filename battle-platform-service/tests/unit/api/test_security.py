from __future__ import annotations

from typing import cast

import pytest
from fastapi.security import HTTPAuthorizationCredentials

from app.api.security import get_current_user, require_roles
from app.core.exceptions import InvalidCredentialsError
from app.libs.jwt import create_access_token
from app.models.user import Role, User
from app.repositories.user import UserRepository


class StubUserRepository:
    def __init__(self, users: list[User]) -> None:
        self.users: dict[int, User] = {user.uid: user for user in users}

    def get_by_id(self, id: int) -> User | None:
        return self.users.get(id)


def as_repository(repository: StubUserRepository) -> UserRepository:
    return cast(UserRepository, cast(object, repository))


def make_user(user_id: int, role: Role = Role.USER) -> User:
    return User(
        id=user_id,
        user_name=f"user_{user_id}",
        hash_password="hashed-password",
        role=role,
    )


def bearer_credentials(token: str) -> HTTPAuthorizationCredentials:
    return HTTPAuthorizationCredentials(scheme="Bearer", credentials=token)


def test_get_current_user_with_bearer_token() -> None:
    user = make_user(1)
    repository = as_repository(StubUserRepository([user]))
    token = create_access_token(user.uid, user.role)

    current_user = get_current_user(
        repository,
        credentials=bearer_credentials(token),
        cookie_token=None,
    )

    assert current_user is user


def test_get_current_user_with_cookie_token() -> None:
    user = make_user(1)
    repository = as_repository(StubUserRepository([user]))
    token = create_access_token(user.uid, user.role)

    current_user = get_current_user(
        repository,
        credentials=None,
        cookie_token=token,
    )

    assert current_user is user


def test_bearer_token_takes_precedence_over_cookie() -> None:
    bearer_user = make_user(1)
    cookie_user = make_user(2)
    repository = as_repository(StubUserRepository([bearer_user, cookie_user]))
    bearer_token = create_access_token(bearer_user.uid, bearer_user.role)
    cookie_token = create_access_token(cookie_user.uid, cookie_user.role)

    current_user = get_current_user(
        repository,
        credentials=bearer_credentials(bearer_token),
        cookie_token=cookie_token,
    )

    assert current_user is bearer_user


def test_get_current_user_without_credentials_raises() -> None:
    repository = as_repository(StubUserRepository([]))

    with pytest.raises(InvalidCredentialsError):
        _ = get_current_user(repository, credentials=None, cookie_token=None)


def test_get_current_user_with_invalid_token_raises() -> None:
    repository = as_repository(StubUserRepository([]))

    with pytest.raises(InvalidCredentialsError):
        _ = get_current_user(
            repository,
            credentials=bearer_credentials("invalid-token"),
            cookie_token=None,
        )


def test_get_current_user_with_unknown_subject_raises() -> None:
    repository = as_repository(StubUserRepository([]))
    token = create_access_token(999, Role.USER)

    with pytest.raises(InvalidCredentialsError):
        _ = get_current_user(
            repository,
            credentials=bearer_credentials(token),
            cookie_token=None,
        )


@pytest.mark.parametrize(
    ("role", "allowed"),
    [
        (Role.USER, False),
        (Role.OPERATOR, True),
        (Role.ADMIN, True),
    ],
)
def test_require_operator_or_admin_roles(role: Role, allowed: bool) -> None:
    user = make_user(1, role=role)
    checker = require_roles(Role.OPERATOR, Role.ADMIN)

    if allowed:
        assert checker(user) is user
    else:
        with pytest.raises(PermissionError):
            _ = checker(user)
