"""结构化事件信封和内存事件分发。"""

from __future__ import annotations

import asyncio
import json
import uuid
from dataclasses import dataclass, field
from datetime import UTC, datetime


@dataclass(frozen=True)
class EventEnvelope:
    type: str
    payload: dict[str, object]
    run_id: str | None = None
    event_id: str = field(default_factory=lambda: f"evt_{uuid.uuid4().hex}")
    created_at: datetime = field(default_factory=lambda: datetime.now(UTC))

    def as_dict(self) -> dict[str, object]:
        return {
            "event_id": self.event_id,
            "run_id": self.run_id,
            "type": self.type,
            "payload": self.payload,
            "created_at": self.created_at.isoformat().replace("+00:00", "Z"),
        }

    def to_ndjson(self) -> str:
        return json.dumps(self.as_dict(), separators=(",", ":"), ensure_ascii=False) + "\n"


class EventBus:
    def __init__(self) -> None:
        self._subscribers: set[asyncio.Queue[EventEnvelope]] = set()

    def subscribe(self) -> asyncio.Queue[EventEnvelope]:
        queue: asyncio.Queue[EventEnvelope] = asyncio.Queue()
        self._subscribers.add(queue)
        return queue

    def unsubscribe(self, queue: asyncio.Queue[EventEnvelope]) -> None:
        self._subscribers.discard(queue)

    async def publish(self, event: EventEnvelope) -> None:
        for queue in list(self._subscribers):
            await queue.put(event)
