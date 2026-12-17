# backend/battle-platform-service/app/services/health_service.py

from collections.abc import Callable, Sequence
from dataclasses import dataclass

from loguru import logger

from app.core.exceptions import ServiceUnhealthyError
from app.schemas.health import HealthCheckResult, ReadinessResponse


@dataclass
class HealthProbe:
    name: str
    ping_fn: Callable[[], bool]


class HealthCheckService:
    def __init__(self, probes: list[HealthProbe]) -> None:
        self.probes: list[HealthProbe] = probes

    def check_readiness(self) -> ReadinessResponse:
        components = [self._evaluate_probe(probe) for probe in self.probes]

        if self._has_unhealthy_component(components):
            logger.warning("Service readiness check failed.")
            raise ServiceUnhealthyError(components=components)

        logger.info("Service readiness check status: ready.")
        return ReadinessResponse(status="ready", components=components)

    @staticmethod
    def _evaluate_probe(probe: HealthProbe) -> HealthCheckResult:
        try:
            is_ok = probe.ping_fn()
        except Exception as exc:
            logger.warning(f"Health probe '{probe.name}' raised an exception: {exc}")
            is_ok = False

        return HealthCheckResult(
            name=probe.name,
            is_healthy=is_ok,
            message="healthy" if is_ok else f"{probe.name} is not responding",
        )

    @staticmethod
    def _has_unhealthy_component(components: Sequence[HealthCheckResult]) -> bool:
        return any(not c.is_healthy for c in components)
