import asyncio

import httpx
from fastapi import FastAPI

from lazytool_kernel.app import create_app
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
        queue = bus.subscribe()
        await bus.publish(EventEnvelope(type="kernel.started", payload={"ready": True}, run_id=None))
        event = await asyncio.wait_for(queue.get(), timeout=1)
        assert event.type == "kernel.started"
        assert event.payload == {"ready": True}
        bus.unsubscribe(queue)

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
