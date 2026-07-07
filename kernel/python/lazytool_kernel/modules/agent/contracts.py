"""Agent 模块骨架对外暴露的契约。"""

from collections.abc import AsyncIterator
from dataclasses import dataclass
from typing import Protocol, runtime_checkable


@dataclass(frozen=True)
class AgentRunRequest:
    """提交给图编排引擎的 Agent 运行请求。"""

    prompt: str
    session_id: str | None = None
    metadata: dict[str, object] | None = None


@dataclass(frozen=True)
class AgentRunRef:
    """用户可见 Agent 运行实例的稳定引用。"""

    run_id: str
    session_id: str | None = None


@dataclass(frozen=True)
class AgentEvent:
    """Agent 编排层产出的事件，由 LazyTool Runtime 统一转发和审计。"""

    run_id: str
    type: str
    payload: dict[str, object]


@runtime_checkable
class AgentGraphEngine(Protocol):
    """图编排框架适配接口。

    LangGraph 或其他编排框架只能实现这个协议，不能直接成为 LazyTool
    顶层运行时契约。
    """

    async def run(self, request: AgentRunRequest) -> AgentRunRef:
        """启动一次 Agent 图运行。"""

    def stream(self, run_id: str) -> AsyncIterator[AgentEvent]:
        """返回指定 run 的事件流。"""

    async def cancel(self, run_id: str) -> None:
        """取消指定 run。"""
