# backend/battle-platform-service/app/repositories/match.py

from sqlalchemy import func, or_
from sqlmodel import Session, col, select

from app.models import Match
from app.models.match import MatchStatus


class MatchRepository:

    _db: Session

    def __init__(self, db: Session) -> None:
        self._db = db

    def commit(self) -> None:
        self._db.commit()

    def add(self, match: Match) -> Match:
        self._db.add(match)
        self._db.flush()
        return match

    def get_by_id(self, match_id: str) -> Match | None:
        return self._db.get(Match, match_id)

    def list_matches(
        self,
        *,
        limit: int,
        offset: int,
        status: MatchStatus | None = None,
        mine_user_id: int | None = None,
    ) -> list[Match]:
        statement = select(Match)
        if status is not None:
            statement = statement.where(Match.status == status)
        if mine_user_id is not None:
            statement = statement.where(
                or_(
                    col(Match.player_one_user_id) == mine_user_id,
                    col(Match.player_two_user_id) == mine_user_id,
                )
            )
        statement = (
            statement.order_by(col(Match.created_at).desc(), col(Match.id).asc())
            .offset(offset)
            .limit(limit)
        )
        return list(self._db.exec(statement).all())

    def count_matches(
        self,
        *,
        status: MatchStatus | None = None,
        mine_user_id: int | None = None,
    ) -> int:
        statement = select(func.count()).select_from(Match)
        if status is not None:
            statement = statement.where(Match.status == status)
        if mine_user_id is not None:
            statement = statement.where(
                or_(
                    col(Match.player_one_user_id) == mine_user_id,
                    col(Match.player_two_user_id) == mine_user_id,
                )
            )
        return self._db.exec(statement).one()
