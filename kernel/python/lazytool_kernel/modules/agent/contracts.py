"""Agent 模块骨架对外暴露的契约。"""

from dataclasses import dataclass


@dataclass(frozen=True)
class AgentRunRef:
    """用户可见 Agent 运行实例的稳定引用。"""

    run_id: str
    session_id: str | None = None
