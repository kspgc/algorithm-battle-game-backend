# backend/battle-platform-service/app/api/deps.py

from typing import Annotated

from fastapi import Depends
from sqlmodel import Session

from app.libs.db import get_session, ping_database
from app.libs.redis import ping_redis
from app.repositories.bot import BotRepository
from app.repositories.match import MatchRepository
from app.repositories.shared_bot import SharedBotRepository
from app.repositories.user import UserRepository
from app.services.bot_service import BotService
from app.services.health_service import HealthCheckService, HealthProbe
from app.services.match_service import MatchService
from app.services.preset_bot_service import PresetBotService
from app.services.shared_bot_service import SharedBotService
from app.services.user_service import UserService

SessionDep = Annotated[Session, Depends(get_session)]


# --- Repositories ---
def get_user_repository(db: SessionDep) -> UserRepository:
  return UserRepository(db)


UserRepositoryDep = Annotated[UserRepository, Depends(get_user_repository)]


def get_bot_repository(db: SessionDep) -> BotRepository:
  return BotRepository(db)


BotRepositoryDep = Annotated[BotRepository, Depends(get_bot_repository)]


def get_match_repository(db: SessionDep) -> MatchRepository:
  return MatchRepository(db)


MatchRepositoryDep = Annotated[MatchRepository, Depends(get_match_repository)]


def get_shared_bot_repository(db: SessionDep) -> SharedBotRepository:
  return SharedBotRepository(db)


SharedBotRepositoryDep = Annotated[
  SharedBotRepository, Depends(get_shared_bot_repository)
]


# --- Services ---
def get_health_service(db: SessionDep) -> HealthCheckService:
  probes = [
      HealthProbe(name="database", ping_fn=lambda: ping_database(db)),
      HealthProbe(name="redis", ping_fn=ping_redis),
  ]
  return HealthCheckService(probes=probes)


HealthServiceDep = Annotated[HealthCheckService, Depends(get_health_service)]


def get_user_service(user_repository: UserRepositoryDep) -> UserService:
  return UserService(user_repository)


UserServiceDep = Annotated[UserService, Depends(get_user_service)]


def get_bot_service(
  bot_repository: BotRepositoryDep,
  shared_bot_repository: SharedBotRepositoryDep,
) -> BotService:
  return BotService(bot_repository, shared_bot_repository)


BotServiceDep = Annotated[BotService, Depends(get_bot_service)]


def get_match_service(
  match_repository: MatchRepositoryDep,
  bot_repository: BotRepositoryDep,
  user_repository: UserRepositoryDep,
) -> MatchService:
  return MatchService(match_repository, bot_repository, user_repository)


MatchServiceDep = Annotated[MatchService, Depends(get_match_service)]


def get_shared_bot_service(
  shared_bot_repository: SharedBotRepositoryDep,
  bot_repository: BotRepositoryDep,
  user_repository: UserRepositoryDep,
  match_service: MatchServiceDep,
) -> SharedBotService:
  return SharedBotService(
    shared_bot_repository,
    bot_repository,
    user_repository,
    match_service,
  )


SharedBotServiceDep = Annotated[
  SharedBotService, Depends(get_shared_bot_service)
]


def get_preset_bot_service() -> PresetBotService:
  return PresetBotService()


PresetBotServiceDep = Annotated[
  PresetBotService, Depends(get_preset_bot_service)
]
