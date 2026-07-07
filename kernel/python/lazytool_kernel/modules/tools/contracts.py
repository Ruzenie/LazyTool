"""Tools 模块骨架对外暴露的契约。"""

from dataclasses import dataclass


@dataclass(frozen=True)
class ToolRef:
    """已注册工具的稳定引用。"""

    name: str
    title: str
