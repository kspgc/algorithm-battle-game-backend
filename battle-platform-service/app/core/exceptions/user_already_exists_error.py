# backend/battle-platform-service/app/core/exceptions/user_already_exists_error.py

from typing import Any

from app.core.exceptions.config import DomainException


class UserAlreadyExistsError(DomainException):
    def __init__(self, detail: Any):
        super().__init__(detail, 409)
