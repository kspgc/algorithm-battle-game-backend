# backend/battle-platform-service/app/api/security.py

from collections.abc import Callable
from typing import Annotated
from fastapi import Cookie, Depends
from fastapi.security import HTTPAuthorizationCredentials, HTTPBearer

from app.api.deps import UserRepositoryDep
from app.core.exceptions import InvalidCredentialsError
from app.libs.cookies import ACCESS_TOKEN_COOKIE_KEY
from app.libs.jwt import decode_access_token
from app.models.user import Role, User

bearer_scheme = HTTPBearer(auto_error=False)
BearerCredsDep = Annotated[
    HTTPAuthorizationCredentials | None, Depends(bearer_scheme)
]
CookieTokenDep = Annotated[str | None, Cookie(alias=ACCESS_TOKEN_COOKIE_KEY)]


def get_current_user(
    user_repo: UserRepositoryDep,
    credentials: BearerCredsDep = None,
    cookie_token: CookieTokenDep = None,
) -> User:
    token = credentials.credentials if credentials else cookie_token
    if not token:
        raise InvalidCredentialsError("未提供登入憑證，請先登入")

    payload = decode_access_token(token)
    user = user_repo.get_by_id(payload.user_id)
    if not user:
        raise InvalidCredentialsError("該使用者不存在或已被停用")

    return user


CurrentUserDep = Annotated[User, Depends(get_current_user)]


def require_roles(*allowed_roles: Role) -> Callable[[User], User]:
    def _checker(current_user: CurrentUserDep) -> User:
        if current_user.role not in allowed_roles:
            raise PermissionError("權限不足，無法執行此操作")
        return current_user

    return _checker


OperatorUserDep = Annotated[
    User, Depends(require_roles(Role.OPERATOR, Role.ADMIN))
]
AdminUserDep = Annotated[User, Depends(require_roles(Role.ADMIN))]
