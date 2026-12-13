from __future__ import annotations

from app.schemas.health import HealthCheckResult, ReadinessResponse


def test_health_check_result_to_dict() -> None:
    result = HealthCheckResult(name="database", is_healthy=True, message="healthy")

    assert result.to_dict() == {
        "name": "database",
        "is_healthy": True,
        "message": "healthy",
    }


def test_readiness_response_to_dict_serializes_components() -> None:
    response = ReadinessResponse(
        status="ready",
        components=[
            HealthCheckResult(name="database", is_healthy=True, message="healthy")
        ],
    )

    assert response.to_dict() == {
        "status": "ready",
        "components": [
            {
                "name": "database",
                "is_healthy": True,
                "message": "healthy",
            }
        ],
    }


def test_readiness_response_to_dict_supports_empty_components() -> None:
    response = ReadinessResponse(status="ready", components=[])

    assert response.to_dict() == {"status": "ready", "components": []}
