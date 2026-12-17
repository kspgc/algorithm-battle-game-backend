from __future__ import annotations

from typing import cast

import pytest

from app.core.exceptions import (
    InvalidCredentialsError,
    UserAlreadyExistsError,
    UserNotFoundError,
)
from app.libs.jwt import decode_access_token
from app.models.user import Role, User
from app.repositories.user import UserRepository
from app.schemas.user import (
    UserChangePasswordRequest,
    UserChangeUsernameRequest,
    UserLoginRequest,
    UserRegisterRequest,
)
from app.services.user_service import UserService


class InMemoryUserRepository:
    def __init__(self) -> None:
        self.users: dict[int, User] = {}
        self.created_users: list[User] = []
        self.commit_count: int = 0
        self._next_id: int = 1

    def get_by_id(self, id: int) -> User | None:
        return self.users.get(id)

    def get_by_username(self, name: str) -> User | None:
        return next(
            (user for user in self.users.values() if user.user_name == name),
            None,
        )

    def create_user(self, user: User) -> User:
        if user.id is None:
            user.id = self._next_id
            self._next_id += 1
        self.users[user.uid] = user
        self.created_users.append(user)
        return user

    def commit(self) -> None:
        self.commit_count += 1


@pytest.fixture
def repository() -> InMemoryUserRepository:
    return InMemoryUserRepository()


@pytest.fixture
def service(repository: InMemoryUserRepository) -> UserService:
    return UserService(cast(UserRepository, cast(object, repository)))


def register_request(user_name: str = "alice", password: str = "password123") -> UserRegisterRequest:
    return UserRegisterRequest(user_name=user_name, password=password)


def test_register_saves_user_with_hashed_password(
    service: UserService, repository: InMemoryUserRepository
) -> None:
    user = service.register(register_request())

    assert user.id is not None
    assert user.role is Role.USER
    assert user.verify_password("password123")
    assert repository.created_users == [user]
    assert repository.commit_count == 1


def test_register_with_explicit_role_saves_requested_role(
    service: UserService,
) -> None:
    user = service.register(register_request("admin_user"), role=Role.ADMIN)

    assert user.role is Role.ADMIN


def test_register_with_duplicate_username_raises_error(
    service: UserService, repository: InMemoryUserRepository
) -> None:
    _ = service.register(register_request())

    with pytest.raises(UserAlreadyExistsError):
        _ = service.register(register_request())

    assert len(repository.users) == 1
    assert repository.commit_count == 1


def test_login_returns_token_and_user(service: UserService) -> None:
    user = service.register(register_request())

    response = service.login(UserLoginRequest(user_name="alice", password="password123"))

    token_payload = decode_access_token(response.access_token)
    assert token_payload.user_id == user.uid
    assert token_payload.role is Role.USER
    assert response.user.user_name == "alice"


@pytest.mark.parametrize(
    ("user_name", "password"),
    [
        ("alice", "wrong-password"),
        ("unknown", "password123"),
    ],
)
def test_login_with_invalid_credentials_raises_error(
    service: UserService,
    user_name: str,
    password: str,
) -> None:
    _ = service.register(register_request())

    with pytest.raises(InvalidCredentialsError):
        _ = service.login(UserLoginRequest(user_name=user_name, password=password))


def test_change_password_updates_hash(
    service: UserService,
) -> None:
    user = service.register(register_request())

    updated = service.change_password(
        user,
        UserChangePasswordRequest(
            old_password="password123",
            new_password="new-password123",
        ),
    )

    assert updated.verify_password("new-password123")
    assert not updated.verify_password("password123")


def test_change_password_with_wrong_old_password_raises(
    service: UserService,
) -> None:
    user = service.register(register_request())

    with pytest.raises(ValueError, match="舊密碼不正確"):
        _ = service.change_password(
            user,
            UserChangePasswordRequest(
                old_password="wrong-password",
                new_password="new-password123",
            ),
        )


def test_change_username_updates_name(
    service: UserService,
) -> None:
    user = service.register(register_request())

    updated = service.change_username(
        user,
        UserChangeUsernameRequest(new_username="alice_renamed"),
    )

    assert updated.user_name == "alice_renamed"


def test_change_username_to_taken_name_raises_error(
    service: UserService,
) -> None:
    user = service.register(register_request("alice"))
    _ = service.register(register_request("bob"))

    with pytest.raises(UserAlreadyExistsError):
        _ = service.change_username(
            user,
            UserChangeUsernameRequest(new_username="bob"),
        )


def test_promote_to_operator_raises_when_target_is_missing(
    service: UserService,
) -> None:
    admin = service.register(register_request("admin"), role=Role.ADMIN)

    with pytest.raises(UserNotFoundError):
        _ = service.promote_to_operator(999, admin)


def test_promote_to_operator_succeeds_for_admin_actor(
    service: UserService,
) -> None:
    admin = service.register(register_request("admin"), role=Role.ADMIN)
    target = service.register(register_request("target"))

    promoted = service.promote_to_operator(target.uid, admin)

    assert promoted.role is Role.OPERATOR


def test_promote_self_raises_value_error(
    service: UserService,
) -> None:
    admin = service.register(register_request("admin"), role=Role.ADMIN)

    with pytest.raises(ValueError, match="無法對自己執行權限變更"):
        _ = service.promote_to_operator(admin.uid, admin)


def test_promote_by_non_admin_raises_permission_error(
    service: UserService,
) -> None:
    actor = service.register(register_request("actor"))
    target = service.register(register_request("target"))

    with pytest.raises(PermissionError):
        _ = service.promote_to_operator(target.uid, actor)


def test_promote_admin_target_raises_value_error(
    service: UserService,
) -> None:
    admin = service.register(register_request("admin"), role=Role.ADMIN)
    another_admin = service.register(
        register_request("another_admin"),
        role=Role.ADMIN,
    )

    with pytest.raises(ValueError, match="無法降級管理員權限"):
        _ = service.promote_to_operator(another_admin.uid, admin)
