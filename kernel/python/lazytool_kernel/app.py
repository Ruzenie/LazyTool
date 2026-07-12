"""LazyTool Python 内核的 FastAPI 应用工厂。"""

from __future__ import annotations

import asyncio
import os
from collections.abc import AsyncIterator
from collections.abc import Callable
from contextlib import asynccontextmanager

from fastapi import APIRouter, FastAPI
from fastapi.responses import StreamingResponse

from . import KERNEL_VERSION
from .auth import InternalAuth, KernelError, install_error_handlers
from .config import KernelSettings
from .contracts import ErrorEnvelope, HealthResponse, ShutdownResponse
from .events import EventBus, EventEnvelope
from .modules import builtin_modules
from .modules.base import KernelContext, KernelModule, ToolRegistry
from .modules.container import ModuleContainer


def create_app(
    settings: KernelSettings,
    event_bus: EventBus | None = None,
    modules: list[KernelModule] | None = None,
    shutdown_request: Callable[[], None] | None = None,
) -> FastAPI:
    auth = InternalAuth(settings)
    bus = event_bus or EventBus()
    module_list = modules if modules is not None else builtin_modules()
    tools = ToolRegistry()
    context = KernelContext(settings=settings, event_bus=bus, tools=tools)
    container = ModuleContainer(module_list)

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        await container.start(context)
        await bus.publish(
            EventEnvelope(
                type="kernel.started",
                payload={"pid": os.getpid(), "kernel_version": KERNEL_VERSION},
            )
        )
        try:
            yield
        finally:
            await bus.publish(EventEnvelope(type="kernel.stopping", payload={"pid": os.getpid()}))
            await container.stop(context)

    app = FastAPI(title="LazyTool Kernel", version=KERNEL_VERSION, lifespan=lifespan)
    install_error_handlers(app)
    app.state.event_bus = bus
    app.state.kernel_modules = container.ordered_modules
    app.state.kernel_context = context
    app.state.module_container = container

    api = APIRouter(
        prefix="/api",
        dependencies=[auth.dependency],
        responses={
            401: {"model": ErrorEnvelope, "description": "Invalid internal token"},
            422: {"model": ErrorEnvelope, "description": "Invalid request"},
            500: {"model": ErrorEnvelope, "description": "Internal Kernel error"},
        },
    )
    container.register(api, bus, tools)

    @api.get("/health", response_model=HealthResponse)
    async def health() -> HealthResponse:
        return HealthResponse(kernel_version=KERNEL_VERSION)

    @api.post("/system/shutdown", response_model=ShutdownResponse, status_code=202)
    async def shutdown() -> ShutdownResponse:
        if shutdown_request is None:
            raise KernelError(
                503,
                ErrorEnvelope.create(
                    "kernel.shutdown_unavailable",
                    "Graceful shutdown is unavailable in this host",
                ),
            )
        shutdown_request()
        return ShutdownResponse()

    @api.get(
        "/events",
        response_class=StreamingResponse,
        responses={
            200: {
                "description": "One EventEnvelope per NDJSON line",
                "content": {
                    "application/x-ndjson": {
                        "schema": EventEnvelope.model_json_schema(mode="serialization")
                    }
                },
            }
        },
    )
    async def events(after_event_id: str | None = None) -> StreamingResponse:
        return StreamingResponse(
            _stream_events(bus, after_event_id),
            media_type="application/x-ndjson",
        )

    app.include_router(api)

    return app


async def _stream_events(bus: EventBus, after_event_id: str | None = None) -> AsyncIterator[str]:
    subscription = bus.subscribe(after_event_id=after_event_id)
    try:
        if subscription.gap:
            yield EventEnvelope(
                type="stream.gap",
                payload={"after_event_id": after_event_id},
            ).to_ndjson()
        while True:
            try:
                event = await subscription.get()
            except StopAsyncIteration:
                return
            yield event.to_ndjson()
            await asyncio.sleep(0)
    finally:
        bus.unsubscribe(subscription)
