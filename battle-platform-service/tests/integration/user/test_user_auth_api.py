# pyright: reportUnknownMemberType=false, reportUnknownVariableType=false, reportUnknownArgumentType=false, reportAny=false
from __future__ import annotations

from collections.abc import Callable
from datetime import UTC, datetime, timedelta
from http.cookies import SimpleCookie

import jwt
import pytest
from fastapi.testclient import TestClient
from httpx import Response

from app.libs.cookies import ACCESS_TOKEN_COOKIE_KEY
from app.libs.jwt import ALGORITHM, SECRET_KEY
from app.models.user import User

pytestmark = pytest.mark.db

AuthHeadersFactory = Callable[[User], dict[str, str]]
TokenFactory = Callable[[User], str]

REGISTER_PAYLOAD = {"user_name": "alice", "password": "password123"}


def parse_cookie_header(response: Response) -> SimpleCookie:
    cookie: SimpleCookie = SimpleCookie()
    cookie.load(response.headers["set-cookie"])
    return cookie


def test_register_returns_created_user_without_password(client: TestClient) -> None:
    response = client.post("/user/register", json=REGISTER_PAYLOAD)

    assert response.status_code == 201
    body = response.json()
    assert body["user_name"] == "alice"
    assert body["role"] == "user"
    assert isinstance(body["id"], int)
    assert "password" not in body
    assert "hash_password" not in body


def test_register_with_duplicate_username_returns_conflict(
    client: TestClient,
) -> None:
    client.post("/user/register", json=REGISTER_PAYLOAD)

    response = client.post("/user/register", json=REGISTER_PAYLOAD)

    assert response.status_code == 409
    assert response.json() == {
        "detail": "使用者名稱 'alice' 已被使用",
    }


@pytest.mark.parametrize(
    "payload",
    [
        {"user_name": "ab", "password": "password123"},
        {"user_name": "a" * 21, "password": "password123"},
        {"user_name": "alice", "password": "short"},
        {"user_name": "alice", "password": "a" * 129},
    ],
)
def test_register_with_invalid_payload_returns_unprocessable_entity(
    client: TestClient,
    payload: dict[str, str],
) -> None:
    response = client.post("/user/register", json=payload)

    assert response.status_code == 422


def test_register_with_illegal_username_chars_returns_422(
    client_allow_5xx: TestClient,
) -> None:
    response = client_allow_5xx.post(
        "/user/register",
        json={"user_name": "alice!", "password": "password123"},
    )

    assert response.status_code == 422


def test_login_returns_token_and_sets_auth_cookie(client: TestClient) -> None:
    client.post("/user/register", json=REGISTER_PAYLOAD)

    response = client.post(
        "/user/login",
        json={"user_name": "alice", "password": "password123"},
    )

    assert response.status_code == 200
    body = response.json()
    assert body["token_type"] == "bearer"
    assert body["user"]["user_name"] == "alice"
    cookie = parse_cookie_header(response)
    assert cookie[ACCESS_TOKEN_COOKIE_KEY].value == body["access_token"]
    assert bool(cookie[ACCESS_TOKEN_COOKIE_KEY]["httponly"]) is True


@pytest.mark.parametrize(
    "payload",
    [
        {"user_name": "alice", "password": "wrong-password"},
        {"user_name": "unknown", "password": "password123"},
    ],
)
def test_login_with_invalid_credentials_returns_unauthorized(
    client: TestClient,
    payload: dict[str, str],
) -> None:
    client.post("/user/register", json=REGISTER_PAYLOAD)

    response = client.post("/user/login", json=payload)

    assert response.status_code == 401


def test_login_with_missing_fields_returns_unprocessable_entity(
    client: TestClient,
) -> None:
    response = client.post("/user/login", json={"user_name": "alice"})

    assert response.status_code == 422


def test_logout_clears_auth_cookie(client: TestClient) -> None:
    client.post("/user/register", json=REGISTER_PAYLOAD)
    client.post(
        "/user/login",
        json={"user_name": "alice", "password": "password123"},
    )

    response = client.post("/user/logout")

    assert response.status_code == 200
    cookie = parse_cookie_header(response)
    assert cookie[ACCESS_TOKEN_COOKIE_KEY].value == ""
    assert int(cookie[ACCESS_TOKEN_COOKIE_KEY]["max-age"]) == 0


def test_me_returns_profile_with_bearer_token(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get("/user/me", headers=auth_headers_factory(regular_user))

    assert response.status_code == 200
    assert response.json()["user_name"] == regular_user.user_name


def test_me_returns_profile_with_login_cookie(client: TestClient) -> None:
    client.post("/user/register", json=REGISTER_PAYLOAD)
    client.post(
        "/user/login",
        json={"user_name": "alice", "password": "password123"},
    )

    response = client.get("/user/me")

    assert response.status_code == 200
    assert response.json()["user_name"] == "alice"


def test_me_without_credentials_returns_unauthorized(client: TestClient) -> None:
    response = client.get("/user/me")

    assert response.status_code == 401


def test_me_with_invalid_token_returns_unauthorized(client: TestClient) -> None:
    response = client.get(
        "/user/me",
        headers={"Authorization": "Bearer invalid-token"},
    )

    assert response.status_code == 401


def test_me_with_expired_token_returns_unauthorized(client: TestClient) -> None:
    expired_token = jwt.encode(
        {
            "sub": "1",
            "role": "user",
            "exp": datetime.now(UTC) - timedelta(seconds=1),
        },
        SECRET_KEY,
        algorithm=ALGORITHM,
    )

    response = client.get(
        "/user/me",
        headers={"Authorization": f"Bearer {expired_token}"},
    )

    assert response.status_code == 401


def test_bearer_token_takes_precedence_over_cookie(
    client: TestClient,
    regular_user: User,
    admin_user: User,
    token_factory: TokenFactory,
) -> None:
    client.cookies.set(ACCESS_TOKEN_COOKIE_KEY, token_factory(admin_user))

    response = client.get(
        "/user/me",
        headers={"Authorization": f"Bearer {token_factory(regular_user)}"},
    )

    assert response.status_code == 200
    assert response.json()["user_name"] == regular_user.user_name
