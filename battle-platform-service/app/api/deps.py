# backend/battle-platform-service/app/api/deps.py

from typing import Annotated

from fastapi import Depends
from sqlmodel import Session

from app.libs.db import get_session, ping_database
from app.services.health_service import HealthCheckService, HealthProbe

SessionDep = Annotated[Session, Depends(get_session)]


def get_health_service(db: SessionDep) -> HealthCheckService:
    probes = [
        HealthProbe(name="database", ping_fn=lambda: ping_database(db)),
        #...
    ]
    return HealthCheckService(probes=probes)


HealthServiceDep = Annotated[HealthCheckService, Depends(get_health_service)]
