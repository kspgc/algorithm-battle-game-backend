from __future__ import annotations

from typing import TypedDict, cast

import pytest

from app.core.exceptions import ServiceUnhealthyError
from app.schemas.health import HealthCheckResult
from app.services.health_service import HealthCheckService, HealthProbe


class UnhealthyComponent(TypedDict):
    name: str
    is_healthy: bool
    message: str


class UnhealthyDetail(TypedDict):
    status: str
    components: list[UnhealthyComponent]


def probe(name: str, is_healthy: bool) -> HealthProbe:
    return HealthProbe(name=name, ping_fn=lambda: is_healthy)


def test_all_healthy_probes_return_ready() -> None:
    service = HealthCheckService([probe("database", True), probe("redis", True)])

    response = service.check_readiness()

    assert response.status == "ready"
    assert [component.name for component in response.components] == [
        "database",
        "redis",
    ]
    assert all(component.is_healthy for component in response.components)


def test_unhealthy_probe_raises_service_unhealthy_error() -> None:
    service = HealthCheckService([probe("database", False)])

    with pytest.raises(ServiceUnhealthyError) as exc_info:
        _ = service.check_readiness()

    error = exc_info.value
    detail = cast(UnhealthyDetail, error.detail)
    assert error.status_code == 503
    assert detail == {
        "status": "unhealthy",
        "components": [
            {
                "name": "database",
                "is_healthy": False,
                "message": "database is not responding",
            }
        ],
    }


def test_single_unhealthy_probe_marks_entire_service_unhealthy() -> None:
    service = HealthCheckService([probe("database", True), probe("redis", False)])

    with pytest.raises(ServiceUnhealthyError) as exc_info:
        _ = service.check_readiness()

    detail = cast(UnhealthyDetail, exc_info.value.detail)

    assert [component["is_healthy"] for component in detail["components"]] == [True, False]


def test_empty_probe_list_is_ready() -> None:
    service = HealthCheckService([])

    response = service.check_readiness()

    assert response.status == "ready"
    assert response.components == []


def test_probe_components_keep_probe_order() -> None:
    probes = [probe("first", True), probe("second", True), probe("third", True)]
    service = HealthCheckService(probes)

    response = service.check_readiness()

    assert [component.name for component in response.components] == [
        "first",
        "second",
        "third",
    ]


def test_health_check_result_message_describes_failure() -> None:
    service = HealthCheckService([probe("database", False)])

    with pytest.raises(ServiceUnhealthyError) as exc_info:
        _ = service.check_readiness()

    detail = cast(UnhealthyDetail, exc_info.value.detail)

    assert detail["components"][0]["message"] == "database is not responding"


def test_health_check_result_is_healthy_message() -> None:
    service = HealthCheckService([probe("database", True)])

    response = service.check_readiness()

    assert response.components[0] == HealthCheckResult(
        name="database",
        is_healthy=True,
        message="healthy",
    )


def test_probe_exception_is_treated_as_unhealthy() -> None:
    def raise_connection_error() -> bool:
        raise ConnectionError("redis down")

    service = HealthCheckService(
        [HealthProbe(name="redis", ping_fn=raise_connection_error)]
    )

    with pytest.raises(ServiceUnhealthyError) as exc_info:
        _ = service.check_readiness()

    detail = cast(UnhealthyDetail, exc_info.value.detail)
    assert detail["components"] == [
        {
            "name": "redis",
            "is_healthy": False,
            "message": "redis is not responding",
        }
    ]
