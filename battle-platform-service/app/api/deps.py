# backend/battle-platform-service/app/api/deps.py

from typing import Annotated

from fastapi import Depends
from sqlmodel import Session

from app.libs.db import get_session, ping_database
from app.repositories.bot import BotRepository
from app.repositories.user import UserRepository
from app.services.bot_service import BotService
from app.services.health_service import HealthCheckService, HealthProbe
from app.services.user_service import UserService

SessionDep = Annotated[Session, Depends(get_session)]


# --- Repositories ---
def get_user_repository(db: SessionDep) -> UserRepository:
  return UserRepository(db)


UserRepositoryDep = Annotated[UserRepository, Depends(get_user_repository)]


def get_bot_repository(db: SessionDep) -> BotRepository:
  return BotRepository(db)


BotRepositoryDep = Annotated[BotRepository, Depends(get_bot_repository)]


# --- Services ---
def get_health_service(db: SessionDep) -> HealthCheckService:
  probes = [
      HealthProbe(name="database", ping_fn=lambda: ping_database(db)),
      # ...
  ]
  return HealthCheckService(probes=probes)


HealthServiceDep = Annotated[HealthCheckService, Depends(get_health_service)]


def get_user_service(user_repository: UserRepositoryDep) -> UserService:
  return UserService(user_repository)


UserServiceDep = Annotated[UserService, Depends(get_user_service)]


def get_bot_service(bot_repository: BotRepositoryDep) -> BotService:
  return BotService(bot_repository)


BotServiceDep = Annotated[BotService, Depends(get_bot_service)]
