# pyright: reportUnknownMemberType=false
from __future__ import annotations

from datetime import UTC, datetime, timedelta
import jwt
import pytest

from app.core.exceptions import InvalidCredentialsError
from app.libs.jwt import (
    ACCESS_TOKEN_EXPIRE_MINUTES,
    ALGORITHM,
    SECRET_KEY,
    create_access_token,
    decode_access_token,
)
from app.models.user import Role


def encode_payload(payload: dict[str, object], secret: str = SECRET_KEY) -> str:
    return jwt.encode(payload, secret, algorithm=ALGORITHM)


def future_timestamp() -> datetime:
    return datetime.now(UTC) + timedelta(minutes=ACCESS_TOKEN_EXPIRE_MINUTES)


def test_created_token_round_trips_user_identity() -> None:
    token = create_access_token(user_id=42, role=Role.ADMIN)

    payload = decode_access_token(token)

    assert payload.user_id == 42
    assert payload.role is Role.ADMIN
    assert payload.exp > datetime.now(UTC)


@pytest.mark.parametrize("role", list(Role))
def test_created_token_round_trips_all_roles(role: Role) -> None:
    token = create_access_token(user_id=7, role=role)

    payload = decode_access_token(token)

    assert payload.role is role


def test_expired_token_raises_invalid_credentials_error() -> None:
    token = encode_payload(
        {
            "sub": "1",
            "role": Role.USER.value,
            "exp": datetime.now(UTC) - timedelta(seconds=1),
        }
    )

    with pytest.raises(InvalidCredentialsError):
        _ = decode_access_token(token)


@pytest.mark.parametrize(
    "payload",
    [
        {"role": Role.USER.value, "exp": future_timestamp()},
        {"sub": "1", "exp": future_timestamp()},
        {"sub": "not-an-int", "role": Role.USER.value, "exp": future_timestamp()},
        {"sub": "1", "role": "superuser", "exp": future_timestamp()},
    ],
)
def test_invalid_token_payload_raises_invalid_credentials_error(
    payload: dict[str, object],
) -> None:
    token = encode_payload(payload)

    with pytest.raises(InvalidCredentialsError):
        _ = decode_access_token(token)


def test_wrong_signature_raises_invalid_credentials_error() -> None:
    token = encode_payload(
        {
            "sub": "1",
            "role": Role.USER.value,
            "exp": future_timestamp(),
        },
        secret="wrong-secret-" + "x" * 32,
    )

    with pytest.raises(InvalidCredentialsError):
        _ = decode_access_token(token)


def test_malformed_token_raises_invalid_credentials_error() -> None:
    with pytest.raises(InvalidCredentialsError):
        _ = decode_access_token("not-a-token")
