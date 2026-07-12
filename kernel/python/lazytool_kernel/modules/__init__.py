"""Kernel 模块扩展点。

只有具备真实行为的模块才应加入内置列表，避免空模块制造虚假的能力边界。
"""

from __future__ import annotations

from .base import KernelModule


def builtin_modules() -> list[KernelModule]:
    return []


__all__ = ["KernelModule", "builtin_modules"]
