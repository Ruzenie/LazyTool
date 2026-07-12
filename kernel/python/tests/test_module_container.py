import asyncio
from dataclasses import dataclass, field

import pytest

from lazytool_kernel.config import KernelSettings
from lazytool_kernel.events import EventBus
from lazytool_kernel.modules.base import KernelContext, NoopKernelModule, ToolRegistry
from lazytool_kernel.modules.container import (
    ModuleContainer,
    ModuleGraphError,
    ModuleShutdownError,
)


def context() -> KernelContext:
    return KernelContext(
        settings=KernelSettings(
            auth_token="secret-token",
            listen_mode="tcp",
            host="127.0.0.1",
            port=0,
        ),
        event_bus=EventBus(),
        tools=ToolRegistry(),
    )


def test_container_orders_modules_by_dependencies_stably() -> None:
    modules = [
        NoopKernelModule(id="agent", dependencies=("tools",)),
        NoopKernelModule(id="storage"),
        NoopKernelModule(id="tools", dependencies=("storage",)),
        NoopKernelModule(id="independent"),
    ]

    ordered = ModuleContainer(modules).ordered_modules

    assert [module.id for module in ordered] == ["storage", "tools", "agent", "independent"]


def test_container_rejects_duplicate_module_ids() -> None:
    with pytest.raises(ModuleGraphError, match="duplicate module id: repeated"):
        ModuleContainer([NoopKernelModule(id="repeated"), NoopKernelModule(id="repeated")])


def test_container_rejects_missing_dependencies() -> None:
    with pytest.raises(ModuleGraphError, match="agent requires missing module: tools"):
        ModuleContainer([NoopKernelModule(id="agent", dependencies=("tools",))])


def test_container_rejects_dependency_cycles() -> None:
    with pytest.raises(ModuleGraphError, match="module dependency cycle"):
        ModuleContainer(
            [
                NoopKernelModule(id="agent", dependencies=("tools",)),
                NoopKernelModule(id="tools", dependencies=("agent",)),
            ]
        )


@dataclass
class RecordingModule(NoopKernelModule):
    calls: list[str] = field(default_factory=list, compare=False)
    fail_start: bool = field(default=False, compare=False)
    fail_stop: bool = field(default=False, compare=False)
    asynchronous: bool = field(default=False, compare=False)

    def on_startup(self, context: KernelContext):  # type: ignore[no-untyped-def]
        async def start() -> None:
            self.calls.append(f"start:{self.id}")
            if self.fail_start:
                raise RuntimeError(f"start failed: {self.id}")

        if self.asynchronous:
            return start()
        self.calls.append(f"start:{self.id}")
        if self.fail_start:
            raise RuntimeError(f"start failed: {self.id}")
        return None

    def on_shutdown(self, context: KernelContext):  # type: ignore[no-untyped-def]
        async def stop() -> None:
            self.calls.append(f"stop:{self.id}")
            if self.fail_stop:
                raise RuntimeError(f"stop failed: {self.id}")

        if self.asynchronous:
            return stop()
        self.calls.append(f"stop:{self.id}")
        if self.fail_stop:
            raise RuntimeError(f"stop failed: {self.id}")
        return None


def test_container_supports_sync_and_async_lifecycle_hooks() -> None:
    calls: list[str] = []
    first = RecordingModule(id="first", calls=calls)
    second = RecordingModule(id="second", dependencies=("first",), calls=calls, asynchronous=True)
    container = ModuleContainer([second, first])

    async def scenario() -> None:
        await container.start(context())
        await container.stop(context())

    asyncio.run(scenario())

    assert calls == ["start:first", "start:second", "stop:second", "stop:first"]


def test_container_rolls_back_started_modules_when_startup_fails() -> None:
    calls: list[str] = []
    first = RecordingModule(id="first", calls=calls)
    second = RecordingModule(id="second", dependencies=("first",), calls=calls, fail_start=True)
    container = ModuleContainer([first, second])

    with pytest.raises(RuntimeError, match="start failed: second"):
        asyncio.run(container.start(context()))

    assert calls == ["start:first", "start:second", "stop:first"]


def test_container_collects_shutdown_failures_and_continues_cleanup() -> None:
    calls: list[str] = []
    first = RecordingModule(id="first", calls=calls, fail_stop=True)
    second = RecordingModule(
        id="second",
        dependencies=("first",),
        calls=calls,
        fail_stop=True,
    )
    container = ModuleContainer([first, second])

    async def scenario() -> None:
        await container.start(context())
        with pytest.raises(ModuleShutdownError) as captured:
            await container.stop(context())
        assert [failure.module_id for failure in captured.value.failures] == ["second", "first"]

    asyncio.run(scenario())

    assert calls[-2:] == ["stop:second", "stop:first"]


def test_tool_registry_rejects_duplicate_names() -> None:
    registry = ToolRegistry()
    registry.register("search", object())

    with pytest.raises(ValueError, match="duplicate tool: search"):
        registry.register("search", object())
