# backend/battle-platform-service/app/schemas/health.py

from dataclasses import asdict, dataclass
from typing import cast


@dataclass
class HealthCheckResult:
    name: str
    is_healthy: bool
    message: str

    def to_dict(self) -> dict[str, object]:
        return cast(dict[str, object], asdict(self))


@dataclass(frozen=True)
class ReadinessResponse:
    status: str
    components: list[HealthCheckResult]

    def to_dict(self) -> dict[str, object]:
        return cast(dict[str, object], asdict(self))
