from app.core.exceptions.config import DomainException


class SharedBotNotFoundError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 404)
