"""可插拔内核能力的共享模块接口。"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Protocol, runtime_checkable


@dataclass(frozen=True)
class KernelContext:
    """模块生命周期钩子收到的共享上下文。

    第一版骨架保持为空，避免模块意外依赖尚未完成的服务。
    后续阶段会通过显式字段加入配置、事件总线、存储和注册表。
    """


@runtime_checkable
class KernelModule(Protocol):
    id: str
    version: str
    dependencies: tuple[str, ...]

    def register_api(self, router: Any) -> None:
        """把模块 HTTP 路由挂载到内核 router。"""

    def register_events(self, event_bus: Any) -> None:
        """注册模块事件订阅或发布能力。"""

    def register_tools(self, tool_registry: Any) -> None:
        """向内核工具注册表贡献工具。"""

    def on_startup(self, context: KernelContext) -> None:
        """启动模块持有的后台资源。"""

    def on_shutdown(self, context: KernelContext) -> None:
        """释放模块持有的后台资源。"""


@dataclass(frozen=True)
class NoopKernelModule:
    id: str
    version: str = "0.1.0"
    dependencies: tuple[str, ...] = field(default_factory=tuple)

    def register_api(self, router: Any) -> None:
        return None

    def register_events(self, event_bus: Any) -> None:
        return None

    def register_tools(self, tool_registry: Any) -> None:
        return None

    def on_startup(self, context: KernelContext) -> None:
        return None

    def on_shutdown(self, context: KernelContext) -> None:
        return None
