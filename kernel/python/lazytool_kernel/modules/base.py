"""可插拔 Kernel 能力的类型安全模块接口。"""

from __future__ import annotations

from collections.abc import Awaitable
from dataclasses import dataclass, field
from typing import TYPE_CHECKING, Any, Protocol, runtime_checkable

if TYPE_CHECKING:
    from fastapi import APIRouter

    from lazytool_kernel.config import KernelSettings
    from lazytool_kernel.events import EventBus


class ToolRegistry:
    def __init__(self) -> None:
        self._tools: dict[str, object] = {}

    def register(self, name: str, tool: object) -> None:
        if name in self._tools:
            raise ValueError(f"duplicate tool: {name}")
        self._tools[name] = tool

    def get(self, name: str) -> object:
        return self._tools[name]

    def names(self) -> tuple[str, ...]:
        return tuple(self._tools)


@dataclass(frozen=True)
class KernelContext:
    settings: KernelSettings
    event_bus: EventBus
    tools: ToolRegistry


LifecycleResult = None | Awaitable[None]


@runtime_checkable
class KernelModule(Protocol):
    id: str
    version: str
    dependencies: tuple[str, ...]

    def register_api(self, router: APIRouter) -> None:
        """把模块 HTTP 路由挂载到受保护的 API router。"""

    def register_events(self, event_bus: EventBus) -> None:
        """注册模块事件订阅或发布能力。"""

    def register_tools(self, tool_registry: ToolRegistry) -> None:
        """向 Kernel 工具注册表贡献工具。"""

    def on_startup(self, context: KernelContext) -> LifecycleResult:
        """启动模块持有的资源。"""

    def on_shutdown(self, context: KernelContext) -> LifecycleResult:
        """释放模块持有的资源。"""


@dataclass
class NoopKernelModule:
    id: str
    version: str = "0.1.0"
    dependencies: tuple[str, ...] = field(default_factory=tuple)

    def register_api(self, router: Any) -> None:
        return None

    def register_events(self, event_bus: Any) -> None:
        return None

    def register_tools(self, tool_registry: ToolRegistry) -> None:
        return None

    def on_startup(self, context: KernelContext) -> LifecycleResult:
        return None

    def on_shutdown(self, context: KernelContext) -> LifecycleResult:
        return None
