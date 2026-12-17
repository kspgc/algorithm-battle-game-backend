# backend/battle-platform-service/app/services/queue_producer.py

from app.libs.queue import MATCH_TASK_QUEUE, push_json
from app.schemas.match_queue import MatchTaskMessage


async def enqueue_match_task(message: MatchTaskMessage) -> None:
    await push_json(MATCH_TASK_QUEUE, message.model_dump(mode="json"))
