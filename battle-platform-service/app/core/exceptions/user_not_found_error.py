# backend/battle-platform-service/app/core/exceptions/user_not_found_error.py

from typing import Any

from app.core.exceptions.config import DomainException


class UserNotFoundError(DomainException):
    def __init__(self, detail: Any):
        super().__init__(detail, 404)
