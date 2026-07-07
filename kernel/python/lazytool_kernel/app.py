"""LazyTool Python 内核的 FastAPI 应用工厂。"""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.responses import StreamingResponse

from . import KERNEL_VERSION
from .auth import InternalAuth, InternalAuthError, internal_auth_exception_handler
from .config import KernelSettings
from .events import EventBus
from .modules import builtin_modules
from .modules.base import KernelContext, KernelModule


def create_app(
    settings: KernelSettings,
    event_bus: EventBus | None = None,
    modules: list[KernelModule] | None = None,
) -> FastAPI:
    auth = InternalAuth(settings)
    bus = event_bus or EventBus()
    module_list = modules or builtin_modules()
    context = KernelContext()

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        for module in module_list:
            module.on_startup(context)
        try:
            yield
        finally:
            for module in reversed(module_list):
                module.on_shutdown(context)

    app = FastAPI(title="LazyTool Kernel", version=KERNEL_VERSION, lifespan=lifespan)
    app.add_exception_handler(InternalAuthError, internal_auth_exception_handler)
    app.state.event_bus = bus
    app.state.kernel_modules = module_list

    for module in module_list:
        module.register_api(app)
        module.register_events(bus)
        module.register_tools(None)

    @app.get("/api/health", dependencies=[auth.dependency])
    async def health() -> dict[str, str]:
        return {"status": "ok", "kernel_version": KERNEL_VERSION}

    @app.get("/api/events", dependencies=[auth.dependency])
    async def events() -> StreamingResponse:
        return StreamingResponse(
            _stream_events(bus),
            media_type="application/x-ndjson",
        )

    return app


async def _stream_events(bus: EventBus) -> AsyncIterator[str]:
    queue = bus.subscribe()
    try:
        while True:
            event = await queue.get()
            yield event.to_ndjson()
            await asyncio.sleep(0)
    finally:
        bus.unsubscribe(queue)
