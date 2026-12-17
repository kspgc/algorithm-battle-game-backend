# backend/battle-platform-service/app/services/user_service.py

from app.core.exceptions import (
    InvalidCredentialsError,
    UserAlreadyExistsError,
    UserNotFoundError,
)
from app.libs.jwt import create_access_token
from app.models.user import Role, User
from app.repositories.user import UserRepository
from app.schemas.user import (
    TokenResponse,
    UserChangePasswordRequest,
    UserChangeUsernameRequest,
    UserLoginRequest,
    UserRegisterRequest,
    UserResponse,
)
from app.utils.locks import synchronized_write


class UserService:

    _user_repository: UserRepository

    def __init__(self, user_repository: UserRepository) -> None:
        self._user_repository = user_repository

    @synchronized_write
    def register(self, command: UserRegisterRequest, role: Role = Role.USER) -> User:
        if self._user_repository.get_by_username(command.user_name):
            raise UserAlreadyExistsError(f"使用者名稱 '{command.user_name}' 已被使用")

        user = User.register(
            user_name=command.user_name,
            raw_password=command.password,
            role=role,
        )
        return self._save_user(user)

    def login(self, command: UserLoginRequest) -> TokenResponse:
        user = self._user_repository.get_by_username(command.user_name)

        if not user or not user.verify_password(command.password):
            raise InvalidCredentialsError("帳號或密碼錯誤")

        token = create_access_token(user_id=user.uid, role=user.role)
        return TokenResponse(
            access_token=token,
            user=UserResponse.model_validate(user),
        )

    def change_password(self, user: User, command: UserChangePasswordRequest) -> User:
        user.change_password(
            old_password=command.old_password,
            new_password=command.new_password,
        )
        return self._save_user(user)

    @synchronized_write
    def change_username(self, user: User, command: UserChangeUsernameRequest) -> User:
        if self._user_repository.get_by_username(command.new_username):
            raise UserAlreadyExistsError(f"使用者名稱 '{command.new_username}' 已被使用")
        
        user.change_username(command.new_username)
        return self._save_user(user)

    def promote_to_operator(self, target_user_id: int, operator: User) -> User:
        target_user = self._get_user_or_raise(target_user_id)
        target_user.promote_to_operator(operator)
        return self._save_user(target_user)

    def _get_user_or_raise(self, user_id: int) -> User:
        user = self._user_repository.get_by_id(user_id)
        if not user:
            raise UserNotFoundError(f"找不到 ID 為 {user_id} 的使用者")
        return user

    def _save_user(self, user: User) -> User:
        created_user = self._user_repository.create_user(user)
        self._user_repository.commit()
        return created_user
