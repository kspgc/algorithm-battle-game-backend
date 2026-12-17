# backend/battle-platform-service/app/worker/result_consumer.py

from typing import Any

from loguru import logger
from pydantic import ValidationError
from sqlmodel import Session

from app.libs.db import SessionLocal
from app.libs.queue import MATCH_RESULT_QUEUE, queue_consumer
from app.repositories.match import MatchRepository
from app.schemas.match_queue import MatchResultMessage


def apply_match_result(message: MatchResultMessage, session: Session) -> bool:
    repository = MatchRepository(session)
    match = repository.get_by_id(message.match_id)
    if match is None:
        logger.warning(f"忽略未知對局的結果訊息: match_id={message.match_id}")
        return False

    if message.status == "running":
        changed = match.mark_running()
    elif message.status == "finished":
        if message.report is None:
            logger.warning(f"finished 事件缺少 report: match_id={message.match_id}")
            return False
        changed = match.mark_finished(message.report)
    else:
        if message.error is None:
            logger.warning(f"failed 事件缺少 error: match_id={message.match_id}")
            return False
        error_message = f"{message.error.code}: {message.error.message}"
        changed = match.mark_failed(error_message)

    if not changed:
        logger.warning(
            f"忽略重複或無效的對局事件: match_id={message.match_id}, "
            f"status={message.status}"
        )
        return False

    repository.commit()
    return True


async def handle_match_result(message: dict[str, Any]) -> None:
    try:
        parsed = MatchResultMessage.model_validate(message)
    except ValidationError:
        logger.warning(f"丟棄格式不正確的對局結果訊息: {message!r}")
        return

    with SessionLocal() as session:
        try:
            _ = apply_match_result(parsed, session)
        except Exception:
            session.rollback()
            raise


run_result_consumer = queue_consumer(MATCH_RESULT_QUEUE)(handle_match_result)


__all__ = [
    "apply_match_result",
    "handle_match_result",
    "run_result_consumer",
]
