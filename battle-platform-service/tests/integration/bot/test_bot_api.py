from __future__ import annotations

from collections.abc import Callable
from datetime import UTC, datetime, timedelta

import pytest
from fastapi.testclient import TestClient
from sqlmodel import Session

from app.models.bot import Bot, Language
from app.models.user import User

pytestmark = pytest.mark.db

AuthHeadersFactory = Callable[[User], dict[str, str]]

CREATE_PAYLOAD = {
    "name": "貪心坦克",
    "language": "python",
    "source_code": "print(1)",
}


def create_bot_via_api(
    client: TestClient,
    headers: dict[str, str],
    *,
    name: str = "貪心坦克",
) -> dict[str, object]:
    response = client.post(
        "/bots",
        json={**CREATE_PAYLOAD, "name": name},
        headers=headers,
    )
    assert response.status_code == 201
    return response.json()


def test_create_bot_returns_created_bot(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.post(
        "/bots",
        json=CREATE_PAYLOAD,
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    body = response.json()
    assert body["name"] == "貪心坦克"
    assert body["language"] == "python"
    assert body["source_code"] == "print(1)"
    assert isinstance(body["id"], int)


def test_create_bot_trims_name(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.post(
        "/bots",
        json={**CREATE_PAYLOAD, "name": "  貪心坦克  "},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    assert response.json()["name"] == "貪心坦克"


def test_create_bot_requires_authentication(client: TestClient) -> None:
    response = client.post("/bots", json=CREATE_PAYLOAD)

    assert response.status_code == 401


def test_create_duplicate_bot_name_returns_conflict(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    _ = create_bot_via_api(client, headers, name="A")

    response = client.post(
        "/bots",
        json={**CREATE_PAYLOAD, "name": " A "},
        headers=headers,
    )

    assert response.status_code == 409
    assert response.json() == {"detail": "Bot 名稱 'A' 已被使用"}


def test_create_same_bot_name_for_other_user_succeeds(
    client: TestClient,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    _ = create_bot_via_api(client, auth_headers_factory(regular_user), name="A")

    response = client.post(
        "/bots",
        json={**CREATE_PAYLOAD, "name": "A"},
        headers=auth_headers_factory(operator_user),
    )

    assert response.status_code == 201


@pytest.mark.parametrize(
    "payload",
    [
        {**CREATE_PAYLOAD, "name": "   "},
        {**CREATE_PAYLOAD, "source_code": ""},
        {**CREATE_PAYLOAD, "source_code": "a" * 65537},
    ],
)
def test_create_bot_with_invalid_business_fields_returns_bad_request(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    payload: dict[str, object],
) -> None:
    response = client.post(
        "/bots",
        json=payload,
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 400


def test_create_bot_with_invalid_language_returns_422(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.post(
        "/bots",
        json={**CREATE_PAYLOAD, "language": "ruby"},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 422


def test_list_bots_returns_only_own_bots_without_source_code(
    client: TestClient,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    own_headers = auth_headers_factory(regular_user)
    _ = create_bot_via_api(client, own_headers, name="A")
    _ = create_bot_via_api(client, auth_headers_factory(operator_user), name="B")

    response = client.get("/bots", headers=own_headers)

    assert response.status_code == 200
    body = response.json()
    assert body["total"] == 1
    assert body["items"][0]["name"] == "A"
    assert "source_code" not in body["items"][0]


def test_list_bots_orders_by_created_at_desc_then_id_asc(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    base = datetime(2026, 12, 15, 10, 0, 0, tzinfo=UTC)
    older = Bot.create(
        owner_id=regular_user.uid,
        name="older",
        language=Language.PYTHON,
        source_code="print(1)",
    )
    older.created_at = base
    first = Bot.create(
        owner_id=regular_user.uid,
        name="first",
        language=Language.PYTHON,
        source_code="print(1)",
    )
    first.created_at = base + timedelta(seconds=1)
    second = Bot.create(
        owner_id=regular_user.uid,
        name="second",
        language=Language.PYTHON,
        source_code="print(1)",
    )
    second.created_at = base + timedelta(seconds=1)
    db_session.add(older)
    db_session.add(first)
    db_session.add(second)
    db_session.commit()

    response = client.get("/bots", headers=auth_headers_factory(regular_user))

    assert response.status_code == 200
    ids = [item["id"] for item in response.json()["items"]]
    assert ids == [first.id, second.id, older.id]


def test_list_bots_supports_pagination(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    _ = create_bot_via_api(client, headers, name="A")
    _ = create_bot_via_api(client, headers, name="B")

    response = client.get("/bots?limit=1&offset=1", headers=headers)

    assert response.status_code == 200
    body = response.json()
    assert body["total"] == 2
    assert len(body["items"]) == 1


def test_list_bots_requires_authentication(client: TestClient) -> None:
    response = client.get("/bots")

    assert response.status_code == 401


def test_list_bots_with_invalid_pagination_and_auth_returns_422(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get(
        "/bots?limit=101",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 422


def test_get_own_bot_returns_source_code(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    created = create_bot_via_api(client, headers)

    response = client.get(f"/bots/{created['id']}", headers=headers)

    assert response.status_code == 200
    assert response.json() == created


def test_admin_can_view_other_users_bot(
    client: TestClient,
    regular_user: User,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    created = create_bot_via_api(client, auth_headers_factory(regular_user))

    response = client.get(
        f"/bots/{created['id']}",
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 200
    assert response.json()["id"] == created["id"]


def test_get_other_users_bot_returns_forbidden(
    client: TestClient,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    created = create_bot_via_api(client, auth_headers_factory(regular_user))

    response = client.get(
        f"/bots/{created['id']}",
        headers=auth_headers_factory(operator_user),
    )

    assert response.status_code == 403


def test_get_missing_bot_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get(
        "/bots/999",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404


def test_update_bot_returns_updated_bot(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    created = create_bot_via_api(client, headers)

    response = client.patch(
        f"/bots/{created['id']}",
        json={
            "name": "新名稱",
            "language": "cpp",
            "source_code": "int main(){}",
        },
        headers=headers,
    )

    assert response.status_code == 200
    body = response.json()
    assert body["name"] == "新名稱"
    assert body["language"] == "cpp"
    assert body["source_code"] == "int main(){}"


def test_update_bot_with_empty_body_returns_bad_request(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    created = create_bot_via_api(client, headers)

    response = client.patch(
        f"/bots/{created['id']}",
        json={},
        headers=headers,
    )

    assert response.status_code == 400


def test_update_bot_to_existing_name_returns_conflict(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    _ = create_bot_via_api(client, headers, name="A")
    created = create_bot_via_api(client, headers, name="B")

    response = client.patch(
        f"/bots/{created['id']}",
        json={"name": "A"},
        headers=headers,
    )

    assert response.status_code == 409


def test_update_other_users_bot_returns_forbidden(
    client: TestClient,
    regular_user: User,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    created = create_bot_via_api(client, auth_headers_factory(regular_user))

    response = client.patch(
        f"/bots/{created['id']}",
        json={"name": "B"},
        headers=auth_headers_factory(admin_user),
    )

    assert response.status_code == 403


def test_update_missing_bot_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.patch(
        "/bots/999",
        json={"name": "B"},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404


def test_delete_bot_returns_detail_and_removes_bot(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    headers = auth_headers_factory(regular_user)
    created = create_bot_via_api(client, headers)

    response = client.delete(f"/bots/{created['id']}", headers=headers)

    assert response.status_code == 200
    assert response.json() == {"detail": "已刪除 Bot"}
    assert client.get(f"/bots/{created['id']}", headers=headers).status_code == 404


def test_delete_other_users_bot_returns_forbidden(
    client: TestClient,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    created = create_bot_via_api(client, auth_headers_factory(regular_user))

    response = client.delete(
        f"/bots/{created['id']}",
        headers=auth_headers_factory(operator_user),
    )

    assert response.status_code == 403


def test_delete_missing_bot_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.delete(
        "/bots/999",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404
