from __future__ import annotations

import pytest

from app.core.exceptions import (
    BotAlreadyExistsError,
    BotNotFoundError,
    DomainException,
    EnqueueFailedError,
    InvalidCredentialsError,
    MatchNotFinishedError,
    MatchNotFoundError,
    ServiceUnhealthyError,
    UserAlreadyExistsError,
    UserNotFoundError,
)
from app.core.exceptions.config import ErrorResponse
from app.schemas.health import HealthCheckResult


def test_domain_exception_defaults_to_internal_server_error() -> None:
    error = DomainException("boom")

    assert error.status_code == 500
    assert error.detail == "boom"
    assert str(error) == "boom"


@pytest.mark.parametrize(
    ("exception_type", "expected_status"),
    [
        (InvalidCredentialsError, 401),
        (UserAlreadyExistsError, 409),
        (UserNotFoundError, 404),
        (BotNotFoundError, 404),
        (BotAlreadyExistsError, 409),
        (MatchNotFoundError, 404),
        (MatchNotFinishedError, 409),
        (EnqueueFailedError, 503),
    ],
)
def test_domain_exception_subclasses_expose_expected_status(
    exception_type: type[DomainException],
    expected_status: int,
) -> None:
    error = exception_type("error")

    assert error.status_code == expected_status


def test_service_unhealthy_error_serializes_components() -> None:
    components = [
        HealthCheckResult(name="database", is_healthy=False, message="down"),
        HealthCheckResult(name="redis", is_healthy=True, message="healthy"),
    ]

    error = ServiceUnhealthyError(components)

    assert error.status_code == 503
    assert error.detail == {
        "status": "unhealthy",
        "components": [
            {
                "name": "database",
                "is_healthy": False,
                "message": "down",
            },
            {
                "name": "redis",
                "is_healthy": True,
                "message": "healthy",
            },
        ],
    }


def test_error_response_to_dict_wraps_detail() -> None:
    response = ErrorResponse(detail={"reason": "invalid"})

    assert response.to_dict() == {"detail": {"reason": "invalid"}}
