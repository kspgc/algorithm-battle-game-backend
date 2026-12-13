# backend/battle-platform-service/app/libs/jwt.py

import jwt
from datetime import UTC, datetime, timedelta
from dataclasses import dataclass

from app.core.config import settings
from app.core.exceptions import InvalidCredentialsError
from app.models.user import Role


SECRET_KEY = settings.jwt_key
ALGORITHM = "HS256"
ACCESS_TOKEN_EXPIRE_MINUTES = 60 * 24


@dataclass(frozen=True, slots=True)
class TokenPayload:
  user_id: int
  role: Role
  exp: datetime


def create_access_token(user_id: int, role: str) -> str:
    expire = datetime.now(UTC) + timedelta(minutes=ACCESS_TOKEN_EXPIRE_MINUTES)
    payload = {
        "sub": str(user_id),  # JWT 標準規範 sub 得為字串
        "role": role,
        "exp": expire,
    }
    return jwt.encode(payload, SECRET_KEY, algorithm=ALGORITHM)


def decode_access_token(token: str) -> TokenPayload:
    try:
        raw = jwt.decode(token, SECRET_KEY, algorithms=[ALGORITHM])
        return TokenPayload(
            user_id=int(raw["sub"]),
            role=Role(raw["role"]),
            exp=datetime.fromtimestamp(raw["exp"], tz=UTC),
        )
    except (jwt.PyJWTError, KeyError, ValueError) as e:
        raise InvalidCredentialsError("無效或已過期的登入憑證") from e