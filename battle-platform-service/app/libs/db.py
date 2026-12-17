# backend/battle-platform-service/app/libs/db.py

from collections.abc import Generator
from typing import cast

from loguru import logger
from sqlalchemy.exc import SQLAlchemyError
from sqlalchemy.orm import sessionmaker
from sqlmodel import Session, SQLModel, create_engine, text

from app.core.config import settings

engine = create_engine(
    settings.database_url,
    echo=False,
    pool_size=15,
    max_overflow=10,
    pool_timeout=30,
    pool_recycle=1800,
    pool_pre_ping=True,
)

SessionLocal = sessionmaker(
    bind=engine,
    class_=Session,
    expire_on_commit=False,
    autoflush=False,
)


def get_session() -> Generator[Session]:
    with SessionLocal() as session:
        try:
            yield session
            session.commit()
        except Exception:
            session.rollback()
            raise


def create_db_and_tables() -> None:
    from app import models

    _ = models  # 確保所有 Model 註冊進 SQLModel.metadata，並避免頂部循環依賴

    logger.info("Checking and creating data tables in the cloud database...")
    SQLModel.metadata.create_all(engine)
    logger.info("Data sheet check completed")


def ping_database(db: Session) -> bool:
    try:
        return cast(object, db.scalar(text("SELECT 1"))) == 1
    except SQLAlchemyError as e:
        logger.warning(f"Database ping failed (SQLAlchemyError): {e}")
        return False
    except Exception as e:  # noqa: BLE001  Health check must catch all driver/network errors and return False
        logger.warning(f"Database ping failed (Unexpected): {e}")
        return False


__all__ = ["create_db_and_tables", "get_session", "ping_database"]
