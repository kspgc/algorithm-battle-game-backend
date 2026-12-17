from app.core.exceptions.config import DomainException


class BotAlreadyExistsError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 409)
