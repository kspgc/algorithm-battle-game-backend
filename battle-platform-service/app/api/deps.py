# backend/battle-platform-service/app/api/deps.py

from typing import Annotated

from fastapi import Depends
from sqlmodel import Session

from app.libs.db import get_session, ping_database
from app.repositories.user import UserRepository
from app.services.health_service import HealthCheckService, HealthProbe
from app.services.user_service import UserService

SessionDep = Annotated[Session, Depends(get_session)]


# --- Repositories ---
def get_user_repository(db: SessionDep) -> UserRepository:
  return UserRepository(db)


UserRepositoryDep = Annotated[UserRepository, Depends(get_user_repository)]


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
