from app.core.exceptions.config import DomainException


class SharedBotAlreadyExistsError(DomainException):
    def __init__(self, detail: object) -> None:
        super().__init__(detail, 409)
