from __future__ import annotations

from typing import cast

import pytest
from sqlmodel import Session

from app.api import deps
from app.repositories.user import UserRepository
from app.services.health_service import HealthCheckService
from app.services.user_service import UserService


class FakeSession:
    def __init__(self) -> None:
        self.pinged: bool = False


def as_session(value: object) -> Session:
    return cast(Session, value)


def test_get_user_repository_returns_repository() -> None:
    repository = deps.get_user_repository(as_session(FakeSession()))

    assert isinstance(repository, UserRepository)


def test_get_health_service_builds_database_probe(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    session = as_session(FakeSession())

    def fake_ping_database(_db: Session) -> bool:
        return True

    monkeypatch.setattr(deps, "ping_database", fake_ping_database)

    service = deps.get_health_service(session)

    assert isinstance(service, HealthCheckService)
    assert [probe.name for probe in service.probes] == ["database", "redis"]
    assert service.probes[0].ping_fn() is True


def test_get_user_service_returns_service() -> None:
    repository = deps.get_user_repository(as_session(FakeSession()))

    service = deps.get_user_service(repository)

    assert isinstance(service, UserService)
