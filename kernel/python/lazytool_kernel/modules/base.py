from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Protocol, runtime_checkable


@dataclass(frozen=True)
class KernelContext:
    """Shared handles passed to modules during lifecycle hooks.

    The first skeleton keeps this empty so modules cannot accidentally depend on
    unfinished services. Later phases will add config, event bus, stores, and
    registries here through explicit fields.
    """


@runtime_checkable
class KernelModule(Protocol):
    id: str
    version: str
    dependencies: tuple[str, ...]

    def register_api(self, router: Any) -> None:
        """Attach module HTTP routes to the kernel router."""

    def register_events(self, event_bus: Any) -> None:
        """Subscribe or publish module event types."""

    def register_tools(self, tool_registry: Any) -> None:
        """Contribute tools to the kernel tool registry."""

    def on_startup(self, context: KernelContext) -> None:
        """Start module-owned background resources."""

    def on_shutdown(self, context: KernelContext) -> None:
        """Release module-owned background resources."""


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
