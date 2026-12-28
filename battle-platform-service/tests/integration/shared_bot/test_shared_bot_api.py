from __future__ import annotations

from collections.abc import Callable

import pytest
from fastapi.testclient import TestClient
from sqlmodel import Session

from app.models.bot import Bot, Language
from app.models.user import User
from app.schemas.match_queue import MatchTaskMessage

pytestmark = pytest.mark.db

AuthHeadersFactory = Callable[[User], dict[str, str]]


class QueueStub:
    def __init__(self) -> None:
        self.messages: list[MatchTaskMessage] = []

    async def __call__(self, message: MatchTaskMessage) -> None:
        self.messages.append(message)


@pytest.fixture
def queue_stub(monkeypatch: pytest.MonkeyPatch) -> QueueStub:
    stub = QueueStub()
    monkeypatch.setattr("app.services.match_service.enqueue_match_task", stub)
    return stub


def make_bot(
    db_session: Session,
    owner_id: int,
    name: str,
    *,
    language: Language = Language.PYTHON,
    source_code: str = "print(1)",
) -> Bot:
    bot = Bot.create(
        owner_id=owner_id,
        name=name,
        language=language,
        source_code=source_code,
    )
    db_session.add(bot)
    db_session.commit()
    return bot


def publish_bot(
    client: TestClient,
    headers: dict[str, str],
    bot_id: int,
) -> dict[str, object]:
    response = client.post(
        "/shared-bots",
        json={"bot_id": bot_id},
        headers=headers,
    )
    assert response.status_code == 201
    return response.json()


def test_publish_shared_bot_returns_metadata_without_source_code(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "公開王", source_code="secret()")

    response = client.post(
        "/shared-bots",
        json={"bot_id": bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    body = response.json()
    assert body["bot_id"] == bot.id
    assert body["user_id"] == regular_user.uid
    assert body["bot_name"] == "公開王"
    assert body["language"] == "python"
    assert body["owner_name"] == regular_user.user_name
    assert body["battle_count"] == 0
    assert "source_code" not in body


def test_publish_other_users_bot_returns_forbidden(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    other_bot = make_bot(db_session, operator_user.uid, "別人的")

    response = client.post(
        "/shared-bots",
        json={"bot_id": other_bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 403


def test_publish_missing_bot_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.post(
        "/shared-bots",
        json={"bot_id": 999},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404


def test_publish_same_bot_twice_returns_conflict(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    headers = auth_headers_factory(regular_user)
    _ = publish_bot(client, headers, bot.id or 0)

    response = client.post(
        "/shared-bots",
        json={"bot_id": bot.id or 0},
        headers=headers,
    )

    assert response.status_code == 409


def test_publish_typescript_bot_returns_bad_request(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    bot = make_bot(
        db_session,
        regular_user.uid,
        "TS",
        language=Language.TYPESCRIPT,
    )

    response = client.post(
        "/shared-bots",
        json={"bot_id": bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 400


def test_list_shared_bots_requires_authentication(client: TestClient) -> None:
    response = client.get("/shared-bots")

    assert response.status_code == 401


def test_list_shared_bots_supports_language_sort_and_mine_filters(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    regular_headers = auth_headers_factory(regular_user)
    operator_headers = auth_headers_factory(operator_user)

    py_bot = make_bot(db_session, regular_user.uid, "PY")
    cpp_bot = make_bot(
        db_session,
        operator_user.uid,
        "CPP",
        language=Language.CPP,
    )
    _ = publish_bot(client, regular_headers, py_bot.id or 0)
    _ = publish_bot(client, operator_headers, cpp_bot.id or 0)

    response = client.get("/shared-bots", headers=regular_headers)
    assert response.status_code == 200
    body = response.json()
    assert body["total"] == 2
    assert {item["bot_name"] for item in body["items"]} == {"PY", "CPP"}
    assert all("source_code" not in item for item in body["items"])

    cpp_response = client.get(
        "/shared-bots?language=cpp",
        headers=regular_headers,
    )
    assert cpp_response.status_code == 200
    assert [item["bot_name"] for item in cpp_response.json()["items"]] == ["CPP"]

    mine_response = client.get("/shared-bots?mine=true", headers=regular_headers)
    assert mine_response.status_code == 200
    mine_body = mine_response.json()
    assert mine_body["total"] == 1
    assert mine_body["items"][0]["bot_name"] == "PY"


def test_challenge_creates_match_and_increments_battle_count(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    my_bot = make_bot(db_session, regular_user.uid, "我的")
    shared_bot_model = make_bot(db_session, operator_user.uid, "對手")
    shared = publish_bot(
        client,
        auth_headers_factory(operator_user),
        shared_bot_model.id or 0,
    )
    shared_id = int(shared["id"])  # type: ignore[arg-type]

    response = client.post(
        f"/shared-bots/{shared_id}/matches",
        json={
            "player_one_bot_id": my_bot.id or 0,
            "seed": 12345,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    body = response.json()
    assert body["status"] == "queued"
    assert body["seed"] == 12345
    assert body["player_one"]["bot_id"] == my_bot.id
    assert body["player_one"]["user_id"] == regular_user.uid
    assert body["player_two"]["bot_id"] == shared_bot_model.id
    assert body["player_two"]["user_id"] == operator_user.uid
    assert len(queue_stub.messages) == 1
    assert queue_stub.messages[0].player_one_code == "print(1)"
    assert queue_stub.messages[0].player_two_code == "print(1)"

    list_response = client.get(
        "/shared-bots",
        headers=auth_headers_factory(regular_user),
    )
    assert list_response.status_code == 200
    item = list_response.json()["items"][0]
    assert item["battle_count"] == 1


def test_challenge_with_other_users_bot_returns_forbidden_and_does_not_count(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    others_bot = make_bot(db_session, admin_user.uid, "別人的")
    shared_bot_model = make_bot(db_session, operator_user.uid, "對手")
    shared = publish_bot(
        client,
        auth_headers_factory(operator_user),
        shared_bot_model.id or 0,
    )
    shared_id = int(shared["id"])  # type: ignore[arg-type]

    response = client.post(
        f"/shared-bots/{shared_id}/matches",
        json={"player_one_bot_id": others_bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 403
    assert queue_stub.messages == []

    list_response = client.get(
        "/shared-bots",
        headers=auth_headers_factory(regular_user),
    )
    assert list_response.json()["items"][0]["battle_count"] == 0


def test_challenge_missing_shared_bot_returns_not_found(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    my_bot = make_bot(db_session, regular_user.uid, "我的")

    response = client.post(
        "/shared-bots/999/matches",
        json={"player_one_bot_id": my_bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404
    assert queue_stub.messages == []


def test_challenge_enqueue_failure_returns_503_and_does_not_increment(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    async def fail_enqueue(_message: MatchTaskMessage) -> None:
        raise ConnectionError("redis down")

    monkeypatch.setattr("app.services.match_service.enqueue_match_task", fail_enqueue)

    my_bot = make_bot(db_session, regular_user.uid, "我的")
    shared_bot_model = make_bot(db_session, operator_user.uid, "對手")
    shared = publish_bot(
        client,
        auth_headers_factory(operator_user),
        shared_bot_model.id or 0,
    )
    shared_id = int(shared["id"])  # type: ignore[arg-type]

    response = client.post(
        f"/shared-bots/{shared_id}/matches",
        json={"player_one_bot_id": my_bot.id or 0},
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 503

    list_response = client.get(
        "/shared-bots",
        headers=auth_headers_factory(regular_user),
    )
    assert list_response.json()["items"][0]["battle_count"] == 0


def test_delete_shared_bot_owner_admin_and_forbidden(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    admin_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    regular_headers = auth_headers_factory(regular_user)
    shared = publish_bot(client, regular_headers, bot.id or 0)
    shared_id = int(shared["id"])  # type: ignore[arg-type]

    forbidden = client.delete(
        f"/shared-bots/{shared_id}",
        headers=auth_headers_factory(operator_user),
    )
    assert forbidden.status_code == 403

    admin_delete = client.delete(
        f"/shared-bots/{shared_id}",
        headers=auth_headers_factory(admin_user),
    )
    assert admin_delete.status_code == 200

    missing = client.delete(
        f"/shared-bots/{shared_id}",
        headers=regular_headers,
    )
    assert missing.status_code == 404


def test_deleting_bot_also_removes_shared_entry(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    headers = auth_headers_factory(regular_user)
    _ = publish_bot(client, headers, bot.id or 0)

    delete_response = client.delete(f"/bots/{bot.id}", headers=headers)
    assert delete_response.status_code == 200

    list_response = client.get("/shared-bots", headers=headers)
    assert list_response.status_code == 200
    assert list_response.json()["total"] == 0
