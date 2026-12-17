# backend/battle-platform-service/app/core/exceptions/user_already_exists_error.py

from app.core.exceptions.config import DomainException


class UserAlreadyExistsError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 409)
