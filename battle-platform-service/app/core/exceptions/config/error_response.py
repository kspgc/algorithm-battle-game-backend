# backend/battle-platform-service/app/core/expections/config/error_response.py

from dataclasses import asdict, dataclass
from typing import Any


@dataclass(frozen=True)
class ErrorResponse:
    detail: Any

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


__all__ = ["ErrorResponse"]
