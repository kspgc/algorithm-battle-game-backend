# backend/battle-platform-service/app/repositories/user.py

from sqlmodel import Session, select

from app.models import User


class UserRepository:

    _db: Session

    def __init__(self, db: Session) -> None:
        self._db = db

    def refresh(self) -> None:
        self._db.refresh(User)

    def commit(self) -> None:
        self._db.commit()

    def get_by_id(self, id: int) -> User | None:
        return self._db.get(User, id)

    def get_by_username(self, name: str) -> User | None:
        statement = select(User).where(User.user_name == name)
        return self._db.exec(statement).first()

    def create_user(self, user: User) -> User:
        self._db.add(user)
        self._db.flush()
        return user
