# backend/battle-platform-service/tests/conftest.py

from collections.abc import Callable, Generator
from itertools import count
import os
from typing import Protocol

import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, text
from sqlalchemy.engine import make_url
from sqlalchemy.orm import sessionmaker
from sqlmodel import Session, SQLModel

_ = os.environ.setdefault(
    "DATABASE_URL",
    "postgresql+psycopg://postgres:postgres@127.0.0.1:5433/algorithm_battle",
)
_ = os.environ.setdefault("REDIS_URL", "redis://127.0.0.1:6380/0")

from app.core.config import settings
from app.libs.db import get_session
from app.libs.jwt import create_access_token
from app.main import app
from app.models.user import Role, User

TEST_DB_NAME = "battle-platform-pytest-db"
TEST_BASE_URL = "http://localhost/api/v1"
DEFAULT_PASSWORD = "password123"


class UserFactory(Protocol):
    def __call__(
        self,
        *,
        user_name: str | None = None,
        password: str = DEFAULT_PASSWORD,
        role: Role = Role.USER,
    ) -> User: ...


TokenFactory = Callable[[User], str]
AuthHeadersFactory = Callable[[User], dict[str, str]]


def build_db_url(database_name: str) -> str:
    url = make_url(settings.database_url)
    return url.set(database=database_name).render_as_string(hide_password=False)


@pytest.fixture(scope="session")
def setup_test_database() -> Generator[str, None, None]:
    """按需建立與銷毀獨立測試資料庫"""
    admin_url = build_db_url("postgres")
    admin_engine = create_engine(admin_url, isolation_level="AUTOCOMMIT")

    with admin_engine.connect() as conn:
        _ = conn.execute(text(f'DROP DATABASE IF EXISTS "{TEST_DB_NAME}";'))
        _ = conn.execute(text(f'CREATE DATABASE "{TEST_DB_NAME}";'))

    test_db_url = build_db_url(TEST_DB_NAME)
    yield test_db_url

    with admin_engine.connect() as conn:
        _ = conn.execute(
            text(
                f"""
                SELECT pg_terminate_backend(pid)
                FROM pg_stat_activity
                WHERE datname = '{TEST_DB_NAME}' AND pid <> pg_backend_pid();
                """
            )
        )
        _ = conn.execute(text(f'DROP DATABASE IF EXISTS "{TEST_DB_NAME}";'))
    admin_engine.dispose()


@pytest.fixture(scope="function")
def db_session(setup_test_database: str) -> Generator[Session, None, None]:
    engine = create_engine(setup_test_database, echo=False)
    SQLModel.metadata.create_all(engine)

    TestingSessionLocal = sessionmaker(
        bind=engine, class_=Session, expire_on_commit=False
    )

    with TestingSessionLocal() as session:
        yield session

    SQLModel.metadata.drop_all(engine)
    engine.dispose()


def _install_session_override(db_session: Session) -> None:
    def _override_get_session() -> Generator[Session, None, None]:
        try:
            yield db_session
            db_session.commit()
        except Exception:
            db_session.rollback()
            raise

    app.dependency_overrides[get_session] = _override_get_session


@pytest.fixture(scope="function")
def client(
    db_session: Session, monkeypatch: pytest.MonkeyPatch
) -> Generator[TestClient, None, None]:
    monkeypatch.setattr("app.main.create_db_and_tables", lambda: None)
    _install_session_override(db_session)

    try:
        with TestClient(app=app, base_url=TEST_BASE_URL) as test_client:
            yield test_client
    finally:
        app.dependency_overrides.clear()


@pytest.fixture(scope="function")
def client_allow_5xx(
    db_session: Session, monkeypatch: pytest.MonkeyPatch
) -> Generator[TestClient, None, None]:
    monkeypatch.setattr("app.main.create_db_and_tables", lambda: None)
    _install_session_override(db_session)

    try:
        with TestClient(
            app=app,
            base_url=TEST_BASE_URL,
            raise_server_exceptions=False,
        ) as test_client:
            yield test_client
    finally:
        app.dependency_overrides.clear()


@pytest.fixture(scope="function")
def user_factory(db_session: Session) -> UserFactory:
    sequence = count(1)

    def _create_user(
        *,
        user_name: str | None = None,
        password: str = DEFAULT_PASSWORD,
        role: Role = Role.USER,
    ) -> User:
        resolved_name = user_name or f"user{next(sequence):04d}"
        user = User.register(
            user_name=resolved_name,
            raw_password=password,
            role=role,
        )
        db_session.add(user)
        db_session.commit()
        db_session.refresh(user)
        return user

    return _create_user


@pytest.fixture(scope="function")
def regular_user(user_factory: UserFactory) -> User:
    return user_factory(role=Role.USER)


@pytest.fixture(scope="function")
def operator_user(user_factory: UserFactory) -> User:
    return user_factory(role=Role.OPERATOR)


@pytest.fixture(scope="function")
def admin_user(user_factory: UserFactory) -> User:
    return user_factory(role=Role.ADMIN)


@pytest.fixture(scope="function")
def token_factory() -> TokenFactory:
    def _create_token(user: User) -> str:
        return create_access_token(user_id=user.uid, role=user.role)

    return _create_token


@pytest.fixture(scope="function")
def auth_headers_factory(
    token_factory: TokenFactory,
) -> AuthHeadersFactory:
    def _create_headers(user: User) -> dict[str, str]:
        return {"Authorization": f"Bearer {token_factory(user)}"}

    return _create_headers
