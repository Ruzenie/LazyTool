from dataclasses import dataclass


@dataclass(frozen=True)
class ToolRef:
    """Stable reference to a registered tool."""

    name: str
    title: str
