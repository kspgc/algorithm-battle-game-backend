# backend/battle-platform-service/app/api/v1/user.py

from fastapi import APIRouter, Response, status

from app.api.deps import UserServiceDep
from app.api.security import CurrentUserDep
from app.libs.cookies import set_auth_cookie, clear_auth_cookie
from app.models import User
from app.schemas.user import (
    UserRegisterRequest, UserResponse, UserLoginRequest, TokenResponse,
    UserChangeUsernameRequest    
)

router = APIRouter(prefix="/user", tags=["User"])

@router.post("/register", response_model=UserResponse, status_code=status.HTTP_201_CREATED)
def register_user(service: UserServiceDep, requset: UserRegisterRequest) -> User:
    return service.register(requset)

@router.post("/login", response_model=TokenResponse)
def login(request: UserLoginRequest, response: Response, service: UserServiceDep) -> TokenResponse:
    token_data = service.login(request)
    set_auth_cookie(response, token_data.access_token)
    return token_data

@router.post("/logout")
def logout(response: Response) -> dict[str, str]:
  clear_auth_cookie(response)
  return {"detail": "已成功登出"}

@router.get("/me", response_model=UserResponse)
def get_my_profile(current_user: CurrentUserDep) -> User:
    """取得目前登入使用者的個人資料"""
    return current_user

@router.patch("/me/username", response_model=UserResponse)
def change_username(
    request: UserChangeUsernameRequest,
    current_user: CurrentUserDep,
    service: UserServiceDep
) -> User:
    assert current_user.id is not None
    return service.change_username(current_user, request)