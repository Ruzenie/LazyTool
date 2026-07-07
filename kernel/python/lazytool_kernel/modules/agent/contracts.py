from dataclasses import dataclass


@dataclass(frozen=True)
class AgentRunRef:
    """Stable reference to a user-visible Agent run."""

    run_id: str
    session_id: str | None = None
