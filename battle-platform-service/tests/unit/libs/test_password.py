from __future__ import annotations

import pytest

from app.libs.password import get_password_hash, verify_password


@pytest.mark.parametrize(
    "raw_password",
    [
        "password123",
        "中文密碼八個字",
        "!@#$%^&*()",
    ],
)
def test_hashed_password_verifies_against_original(raw_password: str) -> None:
    hashed_password = get_password_hash(raw_password)

    assert hashed_password != raw_password
    assert verify_password(raw_password, hashed_password)


def test_wrong_password_does_not_verify() -> None:
    hashed_password = get_password_hash("password123")

    assert not verify_password("wrong-password", hashed_password)


def test_same_password_produces_different_hashes() -> None:
    first_hash = get_password_hash("password123")
    second_hash = get_password_hash("password123")

    assert first_hash != second_hash
