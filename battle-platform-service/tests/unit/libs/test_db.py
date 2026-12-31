from __future__ import annotations

from types import TracebackType
from typing import Self, cast

import pytest
from sqlalchemy.exc import SQLAlchemyError
from sqlmodel import Session, SQLModel

from app.libs import db as db_module


class FakeSession:
    def __init__(self) -> None:
        self.committed: bool = False
        self.rolled_back: bool = False
        self.closed: bool = False

    def __enter__(self) -> Self:
        return self

    def __exit__(
        self,
        _exc_type: type[BaseException] | None,
        _exc: BaseException | None,
        _tb: TracebackType | None,
    ) -> None:
        self.closed = True

    def commit(self) -> None:
        self.committed = True

    def rollback(self) -> None:
        self.rolled_back = True


class FakeScalarSession:
    def __init__(self, result: object) -> None:
        self.result: object = result

    def scalar(self, _statement: object) -> object:
        return self.result


class RaisingScalarSession:
    def __init__(self, error: Exception) -> None:
        self.error: Exception = error

    def scalar(self, _statement: object) -> object:
        raise self.error


def as_session(value: object) -> Session:
    return cast(Session, value)


def test_get_session_commits_after_success(monkeypatch: pytest.MonkeyPatch) -> None:
    fake_session = FakeSession()
    monkeypatch.setattr(db_module, "SessionLocal", lambda: fake_session)

    generator = db_module.get_session()
    assert next(generator) is fake_session

    with pytest.raises(StopIteration):
        _ = next(generator)

    assert fake_session.committed is True
    assert fake_session.rolled_back is False
    assert fake_session.closed is True


def test_get_session_rolls_back_when_exception_is_thrown(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_session = FakeSession()
    monkeypatch.setattr(db_module, "SessionLocal", lambda: fake_session)

    generator = db_module.get_session()
    assert next(generator) is fake_session

    with pytest.raises(RuntimeError, match="boom"):
        _ = generator.throw(RuntimeError("boom"))

    assert fake_session.committed is False
    assert fake_session.rolled_back is True
    assert fake_session.closed is True


def test_ping_database_returns_true_when_select_one_succeeds() -> None:
    session = as_session(FakeScalarSession(1))

    assert db_module.ping_database(session) is True


@pytest.mark.parametrize("result", [0, None, "1"])
def test_ping_database_returns_false_for_unexpected_result(result: object) -> None:
    session = as_session(FakeScalarSession(result))

    assert db_module.ping_database(session) is False


@pytest.mark.parametrize(
    "error",
    [
        SQLAlchemyError("connection failed"),
        RuntimeError("unexpected driver error"),
    ],
)
def test_ping_database_returns_false_when_query_raises(error: Exception) -> None:
    session = as_session(RaisingScalarSession(error))

    assert db_module.ping_database(session) is False


def test_create_db_and_tables_delegates_to_metadata_create_all(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_engine = object()
    created_with: list[object] = []

    def fake_create_all(engine: object, **_kwargs: object) -> None:
        created_with.append(engine)

    monkeypatch.setattr(db_module, "engine", fake_engine)
    monkeypatch.setattr(SQLModel.metadata, "create_all", fake_create_all)

    db_module.create_db_and_tables()
    db_module.create_db_and_tables()

    assert created_with == [fake_engine, fake_engine]


class FakeDialect:
    name = "postgresql"


class FakeConnection:
    def __init__(self) -> None:
        self.isolation_level: str | None = None
        self.statements: list[str] = []

    def __enter__(self) -> Self:
        return self

    def __exit__(
        self,
        _exc_type: type[BaseException] | None,
        _exc: BaseException | None,
        _tb: TracebackType | None,
    ) -> None:
        pass

    def execution_options(self, *, isolation_level: str) -> Self:
        self.isolation_level = isolation_level
        return self

    def execute(self, statement: object) -> None:
        self.statements.append(str(statement))


class FakeEngine:
    def __init__(self, connection: FakeConnection) -> None:
        self.dialect = FakeDialect()
        self.connection = connection

    def connect(self) -> FakeConnection:
        return self.connection


class FakeInspector:
    def __init__(self, enums: list[dict[str, object]]) -> None:
        self.enums = enums

    def get_enums(self, schema: str | None = None) -> list[dict[str, object]]:
        _ = schema
        return self.enums


def install_fake_postgres_enum(
    monkeypatch: pytest.MonkeyPatch, labels: list[str]
) -> FakeConnection:
    fake_connection = FakeConnection()
    fake_engine = FakeEngine(fake_connection)
    monkeypatch.setattr(db_module, "engine", fake_engine)
    monkeypatch.setattr(
        db_module,
        "sqlalchemy_inspect",
        lambda _connection: FakeInspector([
            {"name": "language", "labels": labels}
        ]),
    )
    return fake_connection


def test_ensure_language_enum_values_adds_missing_rust_value(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_connection = install_fake_postgres_enum(
        monkeypatch, ["PYTHON", "CPP", "JAVASCRIPT", "TYPESCRIPT"]
    )

    db_module.ensure_language_enum_values()

    assert fake_connection.isolation_level == "AUTOCOMMIT"
    assert fake_connection.statements == [
        "ALTER TYPE \"language\" ADD VALUE IF NOT EXISTS 'RUST'"
    ]


def test_ensure_language_enum_values_skips_when_all_values_exist(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    fake_connection = install_fake_postgres_enum(
        monkeypatch, ["PYTHON", "CPP", "JAVASCRIPT", "RUST", "TYPESCRIPT"]
    )

    db_module.ensure_language_enum_values()

    assert fake_connection.statements == []


def test_ensure_language_enum_values_ignores_non_postgres(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(db_module, "engine", object())

    db_module.ensure_language_enum_values()
