from dataclasses import dataclass


@dataclass(frozen=True)
class KnowledgeSourceRef:
    """Stable reference to a configured knowledge source."""

    source_id: str
    title: str
