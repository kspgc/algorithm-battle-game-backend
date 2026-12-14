# backend/battle-platform-service/app/api/v1/user.py

from fastapi import APIRouter, Response, status

from app.api.deps import UserServiceDep
from app.api.security import CurrentUserDep, AdminUserDep
from app.libs.cookies import set_auth_cookie, clear_auth_cookie
from app.models import User
from app.schemas.user import (
    UserRegisterRequest, UserResponse, UserLoginRequest, TokenResponse,
    UserChangeUsernameRequest, UserChangePasswordRequest  
)

router = APIRouter(prefix="/user", tags=["User"])

@router.post("/register", response_model=UserResponse, status_code=status.HTTP_201_CREATED)
def register_user(service: UserServiceDep, requset: UserRegisterRequest) -> User:
    """註冊新使用者（角色固定為 user）。

    - user_name: 3-20 字元，僅英數字與底線
    - password: 8-128 字元
    """
    return service.register(requset)

@router.post("/login", response_model=TokenResponse)
def login(request: UserLoginRequest, response: Response, service: UserServiceDep) -> TokenResponse:
    """登入並簽發 Token，同時以 Cookie 寫入 access_token。

    - user_name / password: 帳號密碼
    """
    token_data = service.login(request)
    set_auth_cookie(response, token_data.access_token)
    return token_data

@router.post("/logout")
def logout(response: Response) -> dict[str, str]:
  """登出並清除 access_token Cookie。"""
  clear_auth_cookie(response)
  return {"detail": "已成功登出"}

@router.get("/me", response_model=UserResponse)
def get_my_profile(current_user: CurrentUserDep) -> User:
    """取得目前登入使用者的個人資料（需登入：Bearer Token 或 access_token Cookie）。"""
    return current_user

@router.patch("/me/username", response_model=UserResponse)
def change_username(
    request: UserChangeUsernameRequest,
    current_user: CurrentUserDep,
    service: UserServiceDep
) -> User:
    """修改目前使用者的使用者名稱（需登入）。

    - new_username: 3-20 字元，僅英數字與底線，不可與原名相同
    """
    return service.change_username(current_user, request)

@router.patch("/me/password", response_model=UserResponse)
def change_my_password(
    request: UserChangePasswordRequest,
    current_user: CurrentUserDep,
    service: UserServiceDep,
) -> User:
    """修改目前使用者的密碼（需登入）。

    - old_password: 目前密碼
    - new_password: 8-128 字元，不可與舊密碼相同
    """
    return service.change_password(current_user, request)

@router.patch("/{target_user_id}/promote", response_model=UserResponse)
def promote_to_operator(
    target_user_id: int,
    admin_user: AdminUserDep,
    service: UserServiceDep,
) -> User:
    """將指定使用者提升為 operator（需 admin 權限）。

    - target_user_id: 目標使用者 ID，不可為自己或 admin
    """
    return service.promote_to_operator(target_user_id, admin_user)