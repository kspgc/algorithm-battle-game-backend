# backend/battle-platform-service/app/libs/cookies.py

from fastapi import Response

ACCESS_TOKEN_COOKIE_KEY = "access_token"
ACCESS_TOKEN_MAX_AGE = 60 * 60 * 24  # 24hr

def set_auth_cookie(response: Response, token: str, *, is_secure: bool = False) -> None:
    response.set_cookie(
        key=ACCESS_TOKEN_COOKIE_KEY,
        value=token,
        httponly=True,
        secure=is_secure,
        samesite="lax",
        max_age=ACCESS_TOKEN_MAX_AGE,
    )

def clear_auth_cookie(response: Response) -> None:
    response.delete_cookie(
        key=ACCESS_TOKEN_COOKIE_KEY,
        httponly=True,
        samesite="lax",
    )