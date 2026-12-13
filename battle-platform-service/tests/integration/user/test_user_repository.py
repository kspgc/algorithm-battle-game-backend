# pyright: reportUnknownMemberType=false, reportUnknownVariableType=false
from __future__ import annotations

import pytest
from sqlalchemy.exc import IntegrityError
from sqlmodel import Session

from app.models.user import User
from app.repositories.user import UserRepository

pytestmark = pytest.mark.db


def test_create_user_assigns_id_and_persists_after_commit(db_session: Session) -> None:
    repository = UserRepository(db_session)
    user = User.register("repository_user", "password123")

    created = repository.create_user(user)
    repository.commit()

    assert created.id is not None
    assert repository.get_by_id(created.uid) is created


def test_get_by_id_returns_none_for_missing_user(db_session: Session) -> None:
    repository = UserRepository(db_session)

    assert repository.get_by_id(999) is None


def test_get_by_username_returns_matching_user(db_session: Session) -> None:
    repository = UserRepository(db_session)
    user = repository.create_user(User.register("repository_alice", "password123"))
    repository.commit()

    found = repository.get_by_username("repository_alice")

    assert found is user


def test_get_by_username_returns_none_for_missing_user(db_session: Session) -> None:
    repository = UserRepository(db_session)

    assert repository.get_by_username("missing_user") is None


def test_username_lookup_is_case_sensitive(db_session: Session) -> None:
    repository = UserRepository(db_session)
    _ = repository.create_user(User.register("RepositoryAlice", "password123"))
    repository.commit()

    assert repository.get_by_username("repositoryalice") is None


def test_create_duplicate_username_raises_integrity_error(db_session: Session) -> None:
    repository = UserRepository(db_session)
    _ = repository.create_user(User.register("duplicate_user", "password123"))
    repository.commit()

    with pytest.raises(IntegrityError):
        _ = repository.create_user(User.register("duplicate_user", "password123"))

    db_session.rollback()
