# pyright: reportUnknownMemberType=false, reportUnknownVariableType=false
from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app.api.deps import get_health_service
from app.main import app
from app.services.health_service import HealthCheckService, HealthProbe

pytestmark = pytest.mark.db


def test_liveness_returns_ok(client: TestClient) -> None:
    response = client.get("/health/liveness")

    assert response.status_code == 200
    assert response.json() == {"status": "ok", "service": "up"}


def test_readiness_returns_ready_with_healthy_database(client: TestClient) -> None:
    response = client.get("/health/readiness")

    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "ready"
    assert body["components"] == [
        {
            "name": "database",
            "is_healthy": True,
            "message": "healthy",
        },
        {
            "name": "redis",
            "is_healthy": True,
            "message": "healthy",
        },
    ]


def test_readiness_returns_service_unavailable_for_unhealthy_probe(
    client: TestClient,
) -> None:
    app.dependency_overrides[get_health_service] = lambda: HealthCheckService(
        [HealthProbe(name="database", ping_fn=lambda: False)]
    )

    response = client.get("/health/readiness")

    assert response.status_code == 503
    assert response.json() == {
        "detail": {
            "status": "unhealthy",
            "components": [
                {
                    "name": "database",
                    "is_healthy": False,
                    "message": "database is not responding",
                }
            ],
        }
    }
