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




def test_admin_promotes_regular_user(
    client: TestClient,
    db_session: Session,
    admin_user: User,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.patch(
        f"/user/{regular_user.uid}/promote",
        headers=auth_headers_factory(admin_user),
    )

    db_session.refresh(regular_user)
    assert response.status_code == 200
    assert response.json()["role"] == "operator"
    assert regular_user.role is Role.OPERATOR


def test_promote_missing_user_returns_not_found(
    client: TestClient,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.patch(
        "/user/999/promote",
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 404


def test_promote_without_auth_returns_unauthorized(client: TestClient) -> None:
    response = client.patch("/user/1/promote")

    assert response.status_code == 401


def test_promote_by_non_admin_returns_forbidden(
    client_allow_5xx: TestClient,
    regular_user: User,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    target = user_factory(user_name="target")

    response = client_allow_5xx.patch(
        f"/user/{target.uid}/promote",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 403


def test_promote_by_operator_returns_forbidden(
    client_allow_5xx: TestClient,
    operator_user: User,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    target = user_factory(user_name="target")

    response = client_allow_5xx.patch(
        f"/user/{target.uid}/promote",
        headers=auth_headers_factory(operator_user),
    )

    assert response.status_code == 403


def test_admin_promoting_self_returns_bad_request(
    client_allow_5xx: TestClient,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client_allow_5xx.patch(
        f"/user/{admin_user.uid}/promote",
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 400


def test_admin_promoting_another_admin_returns_bad_request(
    client_allow_5xx: TestClient,
    admin_user: User,
    user_factory: UserFactory,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    another_admin = user_factory(user_name="another_admin", role=Role.ADMIN)

    response = client_allow_5xx.patch(
        f"/user/{another_admin.uid}/promote",
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 400


def test_promote_already_operator_is_idempotent(
    client: TestClient,
    admin_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.patch(
        f"/user/{operator_user.uid}/promote",
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 200
    assert response.json()["role"] == "operator"
