# backend/battle-platform-service/app/core/exceptions/invalid_credentials_error.py

from typing import Any

from app.core.exceptions.config import DomainException


class InvalidCredentialsError(DomainException):
    def __init__(self, detail: Any):
        super().__init__(detail, 401)
