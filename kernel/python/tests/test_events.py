import asyncio

import httpx
from fastapi import FastAPI

from lazytool_kernel.app import _stream_events, create_app
from lazytool_kernel.config import KernelSettings
from lazytool_kernel.events import EventBus, EventEnvelope


def settings() -> KernelSettings:
    return KernelSettings(auth_token="secret-token", listen_mode="tcp", host="127.0.0.1", port=0)


def get(app: FastAPI, path: str, headers: dict[str, str] | None = None) -> httpx.Response:
    async def request() -> httpx.Response:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://testserver") as client:
            return await client.get(path, headers=headers)

    return asyncio.run(request())


def test_event_envelope_serializes_as_ndjson_line() -> None:
    event = EventEnvelope(type="kernel.started", payload={"pid": 123}, run_id=None)
    line = event.to_ndjson()
    assert line.endswith("\n")
    assert '"type":"kernel.started"' in line
    assert '"payload":{"pid":123}' in line


def test_event_bus_delivers_published_event_to_subscriber() -> None:
    async def scenario() -> None:
        bus = EventBus()
        subscription = bus.subscribe()
        await bus.publish(EventEnvelope(type="kernel.started", payload={"ready": True}, run_id=None))
        event = await asyncio.wait_for(subscription.get(), timeout=1)
        assert event.type == "kernel.started"
        assert event.payload == {"ready": True}
        bus.unsubscribe(subscription)

    asyncio.run(scenario())


def test_event_bus_replays_events_after_last_seen_id() -> None:
    async def scenario() -> None:
        bus = EventBus(replay_capacity=3, subscriber_capacity=2)
        first = EventEnvelope(type="first", payload={})
        second = EventEnvelope(type="second", payload={})
        third = EventEnvelope(type="third", payload={})
        await bus.publish(first)
        await bus.publish(second)
        await bus.publish(third)

        subscription = bus.subscribe(after_event_id=second.event_id)

        assert subscription.gap is False
        assert (await subscription.get()).event_id == third.event_id
        bus.unsubscribe(subscription)

    asyncio.run(scenario())


def test_event_bus_reports_gap_when_resume_id_fell_out_of_buffer() -> None:
    async def scenario() -> None:
        bus = EventBus(replay_capacity=2, subscriber_capacity=2)
        first = EventEnvelope(type="first", payload={})
        second = EventEnvelope(type="second", payload={})
        third = EventEnvelope(type="third", payload={})
        await bus.publish(first)
        await bus.publish(second)
        await bus.publish(third)

        subscription = bus.subscribe(after_event_id=first.event_id)

        assert subscription.gap is True
        assert (await subscription.get()).event_id == second.event_id
        assert (await subscription.get()).event_id == third.event_id
        bus.unsubscribe(subscription)

    asyncio.run(scenario())


def test_event_bus_closes_slow_subscriber_without_blocking_publishers() -> None:
    async def scenario() -> None:
        bus = EventBus(replay_capacity=2, subscriber_capacity=1)
        subscription = bus.subscribe()

        await bus.publish(EventEnvelope(type="first", payload={}))
        await bus.publish(EventEnvelope(type="second", payload={}))

        assert subscription.closed is True

    asyncio.run(scenario())


def test_stream_emits_gap_before_replayed_events() -> None:
    async def scenario() -> None:
        bus = EventBus(replay_capacity=2, subscriber_capacity=2)
        first = EventEnvelope(type="first", payload={})
        second = EventEnvelope(type="second", payload={})
        third = EventEnvelope(type="third", payload={})
        await bus.publish(first)
        await bus.publish(second)
        await bus.publish(third)

        stream = _stream_events(bus, first.event_id)
        gap_line = await anext(stream)
        replay_line = await anext(stream)
        await stream.aclose()

        assert '"type":"stream.gap"' in gap_line
        assert first.event_id in gap_line
        assert second.event_id in replay_line

    asyncio.run(scenario())


def test_app_lifespan_publishes_kernel_lifecycle_events() -> None:
    async def scenario() -> None:
        bus = EventBus(replay_capacity=4)
        app = create_app(settings(), event_bus=bus, modules=[])

        async with app.router.lifespan_context(app):
            subscription = bus.subscribe(after_event_id="evt_missing")
            assert subscription.gap is True
            assert (await subscription.get()).type == "kernel.started"

        subscription = bus.subscribe(after_event_id="evt_missing")
        assert [
            (await subscription.get()).type,
            (await subscription.get()).type,
        ] == ["kernel.started", "kernel.stopping"]

    asyncio.run(scenario())


def test_health_requires_auth_and_returns_kernel_version() -> None:
    response = get(create_app(settings()), "/api/health", headers={"Authorization": "Bearer secret-token"})
    assert response.status_code == 200
    assert response.json()["status"] == "ok"
    assert response.json()["kernel_version"] == "0.1.0"


def test_events_requires_auth() -> None:
    response = get(create_app(settings()), "/api/events")
    assert response.status_code == 401
    assert response.json()["error"]["code"] == "auth.invalid_token"
