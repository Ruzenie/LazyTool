"""有界、可恢复的 Kernel 内存事件分发。"""

from __future__ import annotations

import asyncio
from collections import deque

from .contracts import EventEnvelope


class EventSubscription:
    def __init__(
        self,
        replay: list[EventEnvelope],
        *,
        capacity: int,
        gap: bool,
    ) -> None:
        self._replay = deque(replay)
        self._queue: asyncio.Queue[EventEnvelope] = asyncio.Queue(maxsize=capacity)
        self.gap = gap
        self.closed = False

    async def get(self) -> EventEnvelope:
        if self._replay:
            return self._replay.popleft()
        if self.closed and self._queue.empty():
            raise StopAsyncIteration
        return await self._queue.get()

    def offer(self, event: EventEnvelope) -> bool:
        if self.closed:
            return False
        try:
            self._queue.put_nowait(event)
        except asyncio.QueueFull:
            self.close()
            return False
        return True

    def close(self) -> None:
        self.closed = True


class EventBus:
    def __init__(self, *, replay_capacity: int = 1024, subscriber_capacity: int = 256) -> None:
        if replay_capacity < 1:
            raise ValueError("replay_capacity must be positive")
        if subscriber_capacity < 1:
            raise ValueError("subscriber_capacity must be positive")
        self._replay: deque[EventEnvelope] = deque(maxlen=replay_capacity)
        self._subscriber_capacity = subscriber_capacity
        self._subscribers: set[EventSubscription] = set()

    def subscribe(self, after_event_id: str | None = None) -> EventSubscription:
        replay, gap = self._events_after(after_event_id)
        subscription = EventSubscription(
            replay,
            capacity=self._subscriber_capacity,
            gap=gap,
        )
        self._subscribers.add(subscription)
        return subscription

    def unsubscribe(self, subscription: EventSubscription) -> None:
        subscription.close()
        self._subscribers.discard(subscription)

    async def publish(self, event: EventEnvelope) -> None:
        self._replay.append(event)
        for subscription in list(self._subscribers):
            if not subscription.offer(event):
                self._subscribers.discard(subscription)

    def _events_after(self, event_id: str | None) -> tuple[list[EventEnvelope], bool]:
        if event_id is None:
            return [], False
        replay = list(self._replay)
        for index, event in enumerate(replay):
            if event.event_id == event_id:
                return replay[index + 1 :], False
        return replay, bool(replay)


__all__ = ["EventBus", "EventEnvelope", "EventSubscription"]
