# backend/battle-platform-service/tests/conftest.py

from collections.abc import Generator
import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, text
from sqlalchemy.engine import make_url
from sqlalchemy.orm import sessionmaker
from sqlmodel import Session, SQLModel

import app.models  # noqa: F401
from app.core.config import settings
from app.libs.db import get_session
from app.main import app

TEST_DB_NAME = "battle-platform-pytest-db"

def pytest_configure(config: pytest.Config) -> None:
    config.addinivalue_line("markers", "db: 標記需要使用真實 PostgreSQL 測試資料庫的測試")

def build_db_url(database_name: str) -> str:
    url = make_url(settings.database_url)
    return url.set(database=database_name).render_as_string(hide_password=False)

@pytest.fixture(scope="session")
def setup_test_database() -> Generator[str, None, None]:
    """按需建立與銷毀獨立測試資料庫"""
    admin_url = build_db_url("postgres")
    admin_engine = create_engine(admin_url, isolation_level="AUTOCOMMIT")

    with admin_engine.connect() as conn:
        conn.execute(text(f'DROP DATABASE IF EXISTS "{TEST_DB_NAME}";'))
        conn.execute(text(f'CREATE DATABASE "{TEST_DB_NAME}";'))

    test_db_url = build_db_url(TEST_DB_NAME)
    yield test_db_url

    with admin_engine.connect() as conn:
        conn.execute(
            text(
                f"""
                SELECT pg_terminate_backend(pid)
                FROM pg_stat_activity
                WHERE datname = '{TEST_DB_NAME}' AND pid <> pg_backend_pid();
                """
            )
        )
        conn.execute(text(f'DROP DATABASE IF EXISTS "{TEST_DB_NAME}";'))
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

@pytest.fixture(scope="function")
def client(db_session: Session) -> Generator[TestClient, None, None]:
    def _override_get_session() -> Generator[Session, None, None]:
        try:
            yield db_session
            db_session.commit()
        except Exception:
            db_session.rollback()
            raise

    app.dependency_overrides[get_session] = _override_get_session
    with TestClient(app=app, base_url="http://localhost/api/v1") as ac:
        yield ac
    app.dependency_overrides.clear()
