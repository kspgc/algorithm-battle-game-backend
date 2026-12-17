from __future__ import annotations

import pytest

from app.models.user import Role, User


def make_user(role: Role = Role.USER, user_id: int | None = None) -> User:
    return User(
        id=user_id,
        user_name=f"user_{role.value}_{user_id or 'new'}",
        hash_password="hashed-password",
        role=role,
    )


def test_register_creates_user_with_default_role_and_hashed_password() -> None:
    user = User.register("alice_01", "password123")

    assert user.user_name == "alice_01"
    assert user.role is Role.USER
    assert user.hash_password != "password123"
    assert user.verify_password("password123")


def test_register_accepts_explicit_role() -> None:
    user = User.register("alice_02", "password123", role=Role.ADMIN)

    assert user.role is Role.ADMIN


@pytest.mark.parametrize("user_name", ["abc", "a" * 20, "user_name_1"])
def test_register_accepts_valid_usernames(user_name: str) -> None:
    user = User.register(user_name, "password123")

    assert user.user_name == user_name


@pytest.mark.parametrize(
    "user_name",
    ["", "ab", "a" * 21, "user name", "user-name", "使用者名稱", "user@name"],
)
def test_register_rejects_invalid_usernames(user_name: str) -> None:
    with pytest.raises(ValueError):
        _ = User.register(user_name, "password123")


@pytest.mark.parametrize("password", ["a" * 8, "a" * 128])
def test_register_accepts_valid_password_lengths(password: str) -> None:
    user = User.register("alice_03", password)

    assert user.verify_password(password)


@pytest.mark.parametrize("password", ["a" * 7, "a" * 129])
def test_register_rejects_invalid_password_lengths(password: str) -> None:
    with pytest.raises(ValueError):
        _ = User.register("alice_04", password)


def test_password_property_is_write_only() -> None:
    user = User.register("alice_05", "password123")

    with pytest.raises(AttributeError):
        _ = user.password


def test_change_password_updates_hash_and_invalidates_old_password() -> None:
    user = User.register("alice_06", "password123")

    user.change_password("password123", "new-password123")

    assert not user.verify_password("password123")
    assert user.verify_password("new-password123")


def test_change_password_with_wrong_old_password_raises() -> None:
    user = User.register("alice_07", "password123")

    with pytest.raises(ValueError, match="舊密碼不正確"):
        user.change_password("wrong-password", "new-password123")


def test_change_password_with_same_password_raises() -> None:
    user = User.register("alice_08", "password123")

    with pytest.raises(ValueError, match="新密碼不能與舊密碼相同"):
        user.change_password("password123", "password123")


def test_change_password_with_too_short_new_password_raises() -> None:
    user = User.register("alice_09", "password123")

    with pytest.raises(ValueError):
        user.change_password("password123", "short")


def test_change_username_updates_username() -> None:
    user = User.register("alice_10", "password123")

    user.change_username("alice_renamed")

    assert user.user_name == "alice_renamed"


def test_change_username_rejects_same_username() -> None:
    user = User.register("alice_11", "password123")

    with pytest.raises(ValueError, match="新名稱不能與原名稱相同"):
        user.change_username("alice_11")


def test_change_username_rejects_invalid_username() -> None:
    user = User.register("alice_12", "password123")

    with pytest.raises(ValueError):
        user.change_username("invalid name")


def test_promote_to_operator_updates_role() -> None:
    target = make_user(role=Role.USER, user_id=1)
    admin = make_user(role=Role.ADMIN, user_id=2)

    target.promote_to_operator(admin)

    assert target.role is Role.OPERATOR


def test_promote_self_raises() -> None:
    admin = make_user(role=Role.ADMIN, user_id=1)

    with pytest.raises(ValueError, match="無法對自己執行權限變更"):
        admin.promote_to_operator(admin)


def test_promote_separate_instances_with_same_id_raises() -> None:
    target = make_user(role=Role.USER, user_id=1)
    admin = make_user(role=Role.ADMIN, user_id=1)

    with pytest.raises(ValueError, match="無法對自己執行權限變更"):
        target.promote_to_operator(admin)


def test_promote_by_non_admin_raises_permission_error() -> None:
    target = make_user(role=Role.USER, user_id=1)
    non_admin = make_user(role=Role.USER, user_id=2)

    with pytest.raises(PermissionError):
        target.promote_to_operator(non_admin)


def test_promote_admin_target_raises() -> None:
    target = make_user(role=Role.ADMIN, user_id=1)
    admin = make_user(role=Role.ADMIN, user_id=2)

    with pytest.raises(ValueError, match="無法降級管理員權限"):
        target.promote_to_operator(admin)


@pytest.mark.parametrize(
    ("role", "is_admin", "is_operator_or_admin"),
    [
        (Role.USER, False, False),
        (Role.OPERATOR, False, True),
        (Role.ADMIN, True, True),
    ],
)
def test_role_properties(
    role: Role,
    is_admin: bool,
    is_operator_or_admin: bool,
) -> None:
    user = make_user(role=role)

    assert user.is_admin is is_admin
    assert user.is_operator_or_admin is is_operator_or_admin


def test_uid_raises_when_user_is_not_persisted() -> None:
    user = make_user()

    with pytest.raises(RuntimeError):
        _ = user.uid


def test_uid_returns_id_for_persisted_user() -> None:
    user = make_user(user_id=7)

    assert user.uid == 7
