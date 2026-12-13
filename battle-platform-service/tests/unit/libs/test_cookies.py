# pyright: reportAny=false
from __future__ import annotations

from http.cookies import SimpleCookie

import pytest
from fastapi import Response

from app.libs.cookies import (
    ACCESS_TOKEN_COOKIE_KEY,
    ACCESS_TOKEN_MAX_AGE,
    clear_auth_cookie,
    set_auth_cookie,
)


def parse_cookie(response: Response) -> SimpleCookie:
    cookie: SimpleCookie = SimpleCookie()
    cookie.load(response.headers["set-cookie"])
    return cookie


@pytest.mark.parametrize(("is_secure", "expected_secure"), [(False, False), (True, True)])
def test_set_auth_cookie_uses_secure_attributes(
    is_secure: bool, expected_secure: bool
) -> None:
    response = Response()

    set_auth_cookie(response, "token-value", is_secure=is_secure)

    cookie = parse_cookie(response)
    morsel = cookie[ACCESS_TOKEN_COOKIE_KEY]
    assert morsel.value == "token-value"
    assert bool(morsel["httponly"]) is True
    assert morsel["samesite"].lower() == "lax"
    assert int(morsel["max-age"]) == ACCESS_TOKEN_MAX_AGE
    assert bool(morsel["secure"]) is expected_secure


def test_clear_auth_cookie_expires_access_token() -> None:
    response = Response()

    clear_auth_cookie(response)

    cookie = parse_cookie(response)
    morsel = cookie[ACCESS_TOKEN_COOKIE_KEY]
    assert morsel.value == ""
    assert int(morsel["max-age"]) == 0
    assert bool(morsel["httponly"]) is True
    assert morsel["samesite"].lower() == "lax"
