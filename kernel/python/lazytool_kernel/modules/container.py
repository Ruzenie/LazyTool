"""Kernel 模块依赖解析、注册与生命周期管理。"""

from __future__ import annotations

import heapq
import inspect
from dataclasses import dataclass

from .base import KernelContext, KernelModule, ToolRegistry


class ModuleGraphError(ValueError):
    pass


@dataclass(frozen=True)
class ModuleShutdownFailure:
    module_id: str
    error: Exception


class ModuleShutdownError(RuntimeError):
    def __init__(self, failures: list[ModuleShutdownFailure]) -> None:
        self.failures = failures
        module_ids = ", ".join(failure.module_id for failure in failures)
        super().__init__(f"module shutdown failed: {module_ids}")


class ModuleContainer:
    def __init__(self, modules: list[KernelModule]) -> None:
        self.ordered_modules = self._order_modules(modules)
        self._started: list[KernelModule] = []

    @staticmethod
    def _order_modules(modules: list[KernelModule]) -> list[KernelModule]:
        by_id: dict[str, KernelModule] = {}
        positions: dict[str, int] = {}
        for position, module in enumerate(modules):
            if module.id in by_id:
                raise ModuleGraphError(f"duplicate module id: {module.id}")
            by_id[module.id] = module
            positions[module.id] = position

        dependents: dict[str, list[str]] = {module_id: [] for module_id in by_id}
        remaining_dependencies: dict[str, int] = {}
        for module in modules:
            remaining_dependencies[module.id] = len(module.dependencies)
            for dependency in module.dependencies:
                if dependency not in by_id:
                    raise ModuleGraphError(f"{module.id} requires missing module: {dependency}")
                dependents[dependency].append(module.id)

        available: list[tuple[int, str]] = [
            (positions[module_id], module_id)
            for module_id, count in remaining_dependencies.items()
            if count == 0
        ]
        heapq.heapify(available)
        ordered: list[KernelModule] = []

        while available:
            _, module_id = heapq.heappop(available)
            ordered.append(by_id[module_id])
            for dependent_id in dependents[module_id]:
                remaining_dependencies[dependent_id] -= 1
                if remaining_dependencies[dependent_id] == 0:
                    heapq.heappush(available, (positions[dependent_id], dependent_id))

        if len(ordered) != len(modules):
            cyclic_ids = sorted(
                module_id
                for module_id, count in remaining_dependencies.items()
                if count > 0
            )
            raise ModuleGraphError(f"module dependency cycle: {', '.join(cyclic_ids)}")
        return ordered

    def register(self, router: object, event_bus: object, tools: ToolRegistry) -> None:
        for module in self.ordered_modules:
            module.register_api(router)  # type: ignore[arg-type]
            module.register_events(event_bus)  # type: ignore[arg-type]
            module.register_tools(tools)

    async def start(self, context: KernelContext) -> None:
        if self._started:
            return
        for module in self.ordered_modules:
            try:
                await _await_if_needed(module.on_startup(context))
            except Exception:
                await self._rollback_startup(context)
                raise
            self._started.append(module)

    async def stop(self, context: KernelContext) -> None:
        failures: list[ModuleShutdownFailure] = []
        for module in reversed(self._started):
            try:
                await _await_if_needed(module.on_shutdown(context))
            except Exception as error:
                failures.append(ModuleShutdownFailure(module.id, error))
        self._started.clear()
        if failures:
            raise ModuleShutdownError(failures)

    async def _rollback_startup(self, context: KernelContext) -> None:
        for module in reversed(self._started):
            try:
                await _await_if_needed(module.on_shutdown(context))
            except Exception:
                continue
        self._started.clear()


async def _await_if_needed(result: object) -> None:
    if inspect.isawaitable(result):
        await result
