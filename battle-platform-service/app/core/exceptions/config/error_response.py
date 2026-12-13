# backend/battle-platform-service/app/core/expections/config/error_response.py

from dataclasses import asdict, dataclass
from typing import cast


@dataclass(frozen=True)
class ErrorResponse:
    detail: object

    def to_dict(self) -> dict[str, object]:
        return cast(dict[str, object], asdict(self))


__all__ = ["ErrorResponse"]
