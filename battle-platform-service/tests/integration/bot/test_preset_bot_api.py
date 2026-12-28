from __future__ import annotations

from collections.abc import Callable

import pytest
from fastapi.testclient import TestClient

from app.models.user import User

pytestmark = pytest.mark.db

AuthHeadersFactory = Callable[[User], dict[str, str]]


def test_list_preset_bots_requires_authentication(client: TestClient) -> None:
    response = client.get("/bots/presets")

    assert response.status_code == 401


def test_list_preset_bots_returns_builtin_presets(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get(
        "/bots/presets",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 200
    items = response.json()["items"]
    assert [item["id"] for item in items] == [-1, -2, -3]
    assert [item["name"] for item in items] == ["Easy", "Normal", "Hard"]
    assert all(item["language"] == "python" for item in items)
    assert all("source_code" not in item for item in items)
