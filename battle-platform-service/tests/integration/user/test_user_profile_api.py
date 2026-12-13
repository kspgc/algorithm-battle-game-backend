# pyright: reportUnknownMemberType=false, reportUnknownVariableType=false
from __future__ import annotations

from collections.abc import Callable
from typing import Protocol

import pytest
from fastapi.testclient import TestClient
from sqlmodel import Session

from app.models.user import Role, User

pytestmark = pytest.mark.db

AuthHeadersFactory = Callable[[User], dict[str, str]]
class UserFactory(Protocol):
    def __call__(
        self,
        *,
        user_name: str | None = None,
        password: str = "password123",
        role: Role = Role.USER,
    ) -> User: ...




def test_change_username_updates_profile(
    client: TestClient,
    db_session: Session,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client.patch(
        "/user/me/username",
        json={"new_username": "alice_renamed"},
        headers=headers,
    )

    db_session.refresh(user)
    assert response.status_code == 200
    assert response.json()["user_name"] == "alice_renamed"
    assert user.user_name == "alice_renamed"


def test_change_username_allows_login_with_new_name(
    client: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)
    client.patch(
        "/user/me/username",
        json={"new_username": "alice_renamed"},
        headers=headers,
    )

    old_login = client.post(
        "/user/login",
        json={"user_name": "alice", "password": "password123"},
    )
    new_login = client.post(
        "/user/login",
        json={"user_name": "alice_renamed", "password": "password123"},
    )

    assert old_login.status_code == 401
    assert new_login.status_code == 200


def test_change_username_to_taken_name_returns_conflict(
    client: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    _ = user_factory(user_name="bob")
    headers = auth_headers_factory(user)

    response = client.patch(
        "/user/me/username",
        json={"new_username": "bob"},
        headers=headers,
    )

    assert response.status_code == 409


def test_change_username_to_same_name_returns_conflict(
    client: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client.patch(
        "/user/me/username",
        json={"new_username": "alice"},
        headers=headers,
    )

    assert response.status_code == 409


def test_change_username_with_illegal_chars_returns_422(
    client_allow_5xx: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client_allow_5xx.patch(
        "/user/me/username",
        json={"new_username": "alice!"},
        headers=headers,
    )

    assert response.status_code == 422


def test_change_username_without_auth_returns_unauthorized(
    client: TestClient,
) -> None:
    response = client.patch(
        "/user/me/username",
        json={"new_username": "alice_renamed"},
    )

    assert response.status_code == 401


def test_change_password_updates_login_credentials(
    client: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client.patch(
        "/user/me/password",
        json={
            "old_password": "password123",
            "new_password": "new-password123",
        },
        headers=headers,
    )

    old_login = client.post(
        "/user/login",
        json={"user_name": "alice", "password": "password123"},
    )
    new_login = client.post(
        "/user/login",
        json={"user_name": "alice", "password": "new-password123"},
    )
    assert response.status_code == 200
    assert old_login.status_code == 401
    assert new_login.status_code == 200


def test_change_password_with_wrong_old_password_returns_400(
    client_allow_5xx: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client_allow_5xx.patch(
        "/user/me/password",
        json={
            "old_password": "wrong-password",
            "new_password": "new-password123",
        },
        headers=headers,
    )

    assert response.status_code == 400


def test_change_password_to_same_password_returns_400(
    client_allow_5xx: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client_allow_5xx.patch(
        "/user/me/password",
        json={
            "old_password": "password123",
            "new_password": "password123",
        },
        headers=headers,
    )

    assert response.status_code == 400


def test_change_password_with_short_new_password_returns_422(
    client: TestClient,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    user = user_factory(user_name="alice")
    headers = auth_headers_factory(user)

    response = client.patch(
        "/user/me/password",
        json={
            "old_password": "password123",
            "new_password": "short",
        },
        headers=headers,
    )

    assert response.status_code == 422


def test_change_password_without_auth_returns_unauthorized(
    client: TestClient,
) -> None:
    response = client.patch(
        "/user/me/password",
        json={
            "old_password": "password123",
            "new_password": "new-password123",
        },
    )

    assert response.status_code == 401
