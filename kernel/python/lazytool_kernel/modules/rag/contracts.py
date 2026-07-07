"""RAG 模块骨架对外暴露的契约。"""

from dataclasses import dataclass


@dataclass(frozen=True)
class KnowledgeSourceRef:
    """已配置知识源的稳定引用。"""

    source_id: str
    title: str
