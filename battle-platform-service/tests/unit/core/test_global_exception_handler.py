from __future__ import annotations

import json
import pytest
from fastapi import FastAPI
from starlette.requests import Request
from starlette.types import Scope

from app.core.exceptions import (
    DomainException,
    InvalidCredentialsError,
    UserAlreadyExistsError,
    UserNotFoundError,
)
from app.core.global_exception_handler import GlobalExceptionHandler


def build_request(path: str = "/test") -> Request:
    scope: Scope = {
        "type": "http",
        "asgi": {"version": "3.0"},
        "http_version": "1.1",
        "method": "GET",
        "scheme": "http",
        "path": path,
        "raw_path": path.encode(),
        "query_string": b"",
        "root_path": "",
        "headers": [],
        "client": ("testclient", 123),
        "server": ("testserver", 80),
    }
    return Request(scope)


def test_exception_handler_registers_domain_exception() -> None:
    app = FastAPI()
    handler = GlobalExceptionHandler(app)

    assert handler.app is app
    assert DomainException in app.exception_handlers
    assert ValueError in app.exception_handlers
    assert PermissionError in app.exception_handlers


@pytest.mark.parametrize(
    ("error", "expected_status"),
    [
        (InvalidCredentialsError("bad credentials"), 401),
        (UserAlreadyExistsError("duplicate"), 409),
        (UserNotFoundError("missing"), 404),
    ],
)
def test_handle_domain_exception_returns_expected_response(
    error: DomainException,
    expected_status: int,
) -> None:
    handler = GlobalExceptionHandler(FastAPI())

    response = handler.handle_domain_exception(build_request(), error)

    assert response.status_code == expected_status
    assert json.loads(bytes(response.body)) == {"detail": error.detail}


def test_handle_value_error_returns_bad_request() -> None:
    handler = GlobalExceptionHandler(FastAPI())

    response = handler.handle_value_error(
        build_request(),
        ValueError("invalid value"),
    )

    assert response.status_code == 400
    assert json.loads(bytes(response.body)) == {"detail": "invalid value"}


def test_handle_permission_error_returns_forbidden() -> None:
    handler = GlobalExceptionHandler(FastAPI())

    response = handler.handle_permission_error(
        build_request(),
        PermissionError("forbidden"),
    )

    assert response.status_code == 403
    assert json.loads(bytes(response.body)) == {"detail": "forbidden"}
