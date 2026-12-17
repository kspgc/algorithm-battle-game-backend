# backend/battle-platform-service/app/core/exceptions/user_not_found_error.py

from app.core.exceptions.config import DomainException


class UserNotFoundError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 404)
