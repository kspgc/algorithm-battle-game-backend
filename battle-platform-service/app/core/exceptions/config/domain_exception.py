from __future__ import annotations


class DomainException(Exception):
    def __init__(self, detail: object, status_code: int = 500) -> None:
        super().__init__(str(detail))
        self._status_code: int = status_code
        self._detail: object = detail

    @property
    def status_code(self) -> int:
        return self._status_code

    @property
    def detail(self) -> object:
        return self._detail


__all__ = ["DomainException"]
