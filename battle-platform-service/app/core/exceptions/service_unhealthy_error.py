# backend/battle-platform-service/app/core/exceptions/service_unhealthy_error.py

from collections.abc import Sequence

from app.core.exceptions.config import DomainException
from app.schemas.health import HealthCheckResult


class ServiceUnhealthyError(DomainException):
    def __init__(self, components: Sequence[HealthCheckResult]) -> None:
        serialized_data = self._serialize_components(components)
        unhealthy_detail = self._build_error_detail(serialized_data)

        super().__init__(detail=unhealthy_detail, status_code=503)

    def _serialize_components(
        self,
        components: Sequence[HealthCheckResult],
    ) -> list[dict[str, object]]:
        return [component.to_dict() for component in components]

    def _build_error_detail(
        self,
        serialized_components: list[dict[str, object]],
    ) -> dict[str, object]:
        return {
            "status": "unhealthy",
            "components": serialized_components,
        }
