from __future__ import annotations

from collections.abc import Callable

import pytest
from fastapi.testclient import TestClient
from sqlmodel import Session, select

from app.models.bot import Bot, Language
from app.models.match import Match, MatchStatus, Winner
from app.models.match_report import GameReport, MatchReport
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


def make_game_report(game_number: int) -> GameReport:
    return GameReport(
        game_number=game_number,
        first_mover="player_one" if game_number == 1 else "player_two",
        winner=Winner.PLAYER_ONE,
        player_one_score=1,
        player_two_score=0,
        termination_reason="max_steps_exceeded",
        replay_frames=[{"type": "init"}],
        player_one_stderr="err",
    )


def make_report(match: Match) -> MatchReport:
    return MatchReport(
        match_id=match.id,
        seed=match.seed,
        winner=Winner.PLAYER_ONE,
        player_one_total_score=2,
        player_two_total_score=0,
        games=[make_game_report(1), make_game_report(2)],
    )


def finish_match(db_session: Session, match_id: str) -> Match:
    match = db_session.get(Match, match_id)
    assert match is not None
    _ = match.mark_finished(make_report(match))
    db_session.commit()
    return match


def test_create_match_returns_queued_detail_and_enqueues_task(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0
    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
            "seed": 812736451,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    body = response.json()
    assert body["status"] == "queued"
    assert body["seed"] == 812736451
    assert body["games"] == []
    assert body["player_one"]["bot_id"] == bot_id
    assert body["player_one"]["user_name"] == regular_user.user_name
    assert len(queue_stub.messages) == 1
    assert queue_stub.messages[0].match_id == body["id"]
    assert queue_stub.messages[0].player_one_code == "print(1)"


def test_create_match_without_seed_generates_int64_seed(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 201
    seed = response.json()["seed"]
    assert 0 <= seed <= 2**63 - 1
    assert queue_stub.messages[0].seed == seed


def test_create_match_with_missing_bot_returns_not_found(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": 999,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404


def test_create_match_with_other_users_bot_returns_forbidden(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    own_bot = make_bot(db_session, regular_user.uid, "A")
    other_bot = make_bot(db_session, operator_user.uid, "B")

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": own_bot.id or 0,
            "player_two_bot_id": other_bot.id or 0,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 403


def test_operator_can_create_match_with_other_users_bots(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    first = make_bot(db_session, regular_user.uid, "A")
    second = make_bot(db_session, regular_user.uid, "B")

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": first.id or 0,
            "player_two_bot_id": second.id or 0,
        },
        headers=auth_headers_factory(operator_user),
    )

    assert response.status_code == 201


def test_create_match_with_seed_outside_int64_returns_bad_request(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
            "seed": 2**63,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 400


def test_create_match_requires_authentication(client: TestClient) -> None:
    response = client.post(
        "/matches",
        json={"player_one_bot_id": 1, "player_two_bot_id": 1},
    )

    assert response.status_code == 401


def test_enqueue_failure_returns_503_and_marks_match_failed(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0

    async def fail_enqueue(_message: MatchTaskMessage) -> None:
        raise ConnectionError("redis down")

    monkeypatch.setattr("app.services.match_service.enqueue_match_task", fail_enqueue)

    response = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
        },
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 503
    matches = list(db_session.exec(select(Match)).all())
    assert len(matches) == 1
    assert matches[0].status is MatchStatus.FAILED
    assert matches[0].error_message == "enqueue_failed"


def test_list_matches_returns_all_matches_with_filters(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    operator_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    alice_bot = make_bot(db_session, regular_user.uid, "A")
    bob_bot = make_bot(db_session, operator_user.uid, "B")
    alice_headers = auth_headers_factory(regular_user)
    bob_headers = auth_headers_factory(operator_user)
    _ = client.post(
        "/matches",
        json={
            "player_one_bot_id": alice_bot.id or 0,
            "player_two_bot_id": alice_bot.id or 0,
        },
        headers=alice_headers,
    )
    _ = client.post(
        "/matches",
        json={
            "player_one_bot_id": bob_bot.id or 0,
            "player_two_bot_id": bob_bot.id or 0,
        },
        headers=bob_headers,
    )

    all_response = client.get("/matches", headers=alice_headers)
    mine_response = client.get("/matches?mine=true", headers=alice_headers)
    status_response = client.get(
        "/matches?status=finished",
        headers=alice_headers,
    )

    assert all_response.status_code == 200
    assert all_response.json()["total"] == 2
    assert mine_response.json()["total"] == 1
    assert mine_response.json()["items"][0]["player_one"]["user_name"] == regular_user.user_name
    assert status_response.json()["total"] == 0


def test_list_matches_requires_authentication(client: TestClient) -> None:
    response = client.get("/matches")

    assert response.status_code == 401


def test_get_match_detail_returns_games_after_finish(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0
    created = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
        },
        headers=auth_headers_factory(regular_user),
    ).json()
    _ = finish_match(db_session, created["id"])

    response = client.get(
        f"/matches/{created['id']}",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "finished"
    assert len(body["games"]) == 2
    assert body["games"][0]["has_replay"] is True
    assert "replay_frames" not in body["games"][0]


def test_get_missing_match_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get(
        "/matches/missing",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404


def test_get_replay_before_finish_returns_conflict(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0
    created = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
        },
        headers=auth_headers_factory(regular_user),
    ).json()

    response = client.get(
        f"/matches/{created['id']}/replay",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 409
    assert response.json() == {"detail": "對局尚未完成"}


def test_get_replay_after_finish_returns_games_with_frames(
    client: TestClient,
    db_session: Session,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
    queue_stub: QueueStub,
) -> None:
    bot = make_bot(db_session, regular_user.uid, "A")
    bot_id = bot.id or 0
    created = client.post(
        "/matches",
        json={
            "player_one_bot_id": bot_id,
            "player_two_bot_id": bot_id,
        },
        headers=auth_headers_factory(regular_user),
    ).json()
    _ = finish_match(db_session, created["id"])

    response = client.get(
        f"/matches/{created['id']}/replay",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 200
    body = response.json()
    assert len(body["games"]) == 2
    assert body["games"][0]["replay_frames"] == [{"type": "init"}]
    assert body["player_one"]["bot_id"] == bot_id


def test_get_replay_for_missing_match_returns_not_found(
    client: TestClient,
    regular_user: User,
    auth_headers_factory: AuthHeadersFactory,
) -> None:
    response = client.get(
        "/matches/missing/replay",
        headers=auth_headers_factory(regular_user),
    )

    assert response.status_code == 404
