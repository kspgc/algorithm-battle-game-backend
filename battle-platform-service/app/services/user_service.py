# backend/battle-platform-service/app/services/user_service.py

from app.core.exceptions import UserAlreadyExistsError, InvalidCredentialsError
from app.libs.jwt import create_access_token
from app.models.user import Role, User
from app.repositories.user import UserRepository
from app.schemas.user import UserRegisterRequest, UserLoginRequest, TokenResponse, UserResponse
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

    def _save_user(self, user: User) -> User:
        created_user = self._user_repository.create_user(user)
        self._user_repository.commit()
        return created_user

    def login(self, command: UserLoginRequest) -> TokenResponse:
        user = self._user_repository.get_by_username(command.user_name)
        
        if not user or not user.verify_password(command.password):
            raise InvalidCredentialsError("帳號或密碼錯誤")
        assert user.id is not None

        token = create_access_token(user_id=user.id, role=user.role.value)
        return TokenResponse(
            access_token=token,
            user=UserResponse.model_validate(user),
        )
