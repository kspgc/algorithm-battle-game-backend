# backend/battle-platform-service/app/core/global_exception_handler.py

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse
from loguru import logger

from app.core.exceptions.config import *


class GlobalExceptionHandler:
    def __init__(self, app: FastAPI) -> None:
        self.app: FastAPI = app
        self._register_handlers()

    def _register_handlers(self) -> None:
        self.app.add_exception_handler(DomainException, self.handle_domain_exception)
        self.app.add_exception_handler(ValueError, self.handle_value_error)
        self.app.add_exception_handler(PermissionError, self.handle_permission_error)

    def handle_domain_exception(self, request: Request, exc: Exception) -> JSONResponse:
        """全域攔截所有 DomainException 及其子類別"""
        domain_exc = self._cast_to_domain_exception(exc)

        self._log_exception(request, domain_exc)

        return self._build_json_response(
            status_code=domain_exc.status_code,
            detail=domain_exc.detail
        )

    def handle_value_error(self, request: Request, exc: Exception) -> JSONResponse:
        return self._handle_builtin_exception(request, exc, status_code=400)

    def handle_permission_error(self, request: Request, exc: Exception) -> JSONResponse:
        return self._handle_builtin_exception(request, exc, status_code=403)

    def _handle_builtin_exception(
        self, request: Request, exc: Exception, *, status_code: int
    ) -> JSONResponse:
        logger.warning(
            f"[{exc.__class__.__name__}] triggered on {request.url.path}: {exc}"
        )
        return self._build_json_response(
            status_code=status_code,
            detail=str(exc),
        )

    def _cast_to_domain_exception(self, exc: Exception) -> DomainException:
        assert isinstance(exc, DomainException)
        return exc

    def _log_exception(self, request: Request, exc: DomainException) -> None:
        error_class = exc.__class__.__name__
        logger.warning(f"[{error_class}] triggered on {request.url.path}: {exc.detail}")

    def _build_json_response(self, status_code: int, detail: object) -> JSONResponse:
        error_response = ErrorResponse(detail=detail)
        return JSONResponse(
            status_code=status_code,
            content=error_response.to_dict()
        )
