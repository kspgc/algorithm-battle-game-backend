# backend/battle-platform-service/app/core/exceptions/invalid_credentials_error.py

from app.core.exceptions.config import DomainException


class InvalidCredentialsError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 401)
