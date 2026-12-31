# backend/battle-platform-service/app/libs/db.py

from collections.abc import Generator
from typing import cast

from loguru import logger
from sqlalchemy import inspect as sqlalchemy_inspect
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
    ensure_language_enum_values()
    logger.info("Data sheet check completed")


def ensure_language_enum_values() -> None:
    """Add newly supported language values to an existing PostgreSQL enum."""
    dialect = getattr(engine, "dialect", None)
    if getattr(dialect, "name", None) != "postgresql":
        return

    from app.models.bot import Bot

    enum_type = Bot.__table__.c.language.type
    type_name = getattr(enum_type, "name", None)
    expected_values = list(getattr(enum_type, "enums", None) or [])
    if not type_name or not expected_values:
        return

    quoted_type_name = '"' + str(type_name).replace('"', '""') + '"'
    with engine.connect().execution_options(
        isolation_level="AUTOCOMMIT"
    ) as connection:
        labels: set[str] = set()
        for enum_info in sqlalchemy_inspect(connection).get_enums():
            if enum_info.get("name") == type_name:
                labels.update(enum_info.get("labels", []))
                break
        if not labels:
            return

        missing_values = [
            value for value in expected_values if value not in labels
        ]
        for value in missing_values:
            escaped_value = str(value).replace("'", "''")
            connection.execute(
                text(
                    f"ALTER TYPE {quoted_type_name} "
                    f"ADD VALUE IF NOT EXISTS '{escaped_value}'"
                )
            )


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
